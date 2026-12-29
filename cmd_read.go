//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	wa "github.com/hnakamur/w32uiautomation"
	"github.com/spf13/cobra"
)

// Options of the read command. One command, three modes: the tree, the text and
// the dialogs. They share the window choice, the depth and the time limit, so
// they share one set of flags (decided 15.11.2026, tes-rbz).
//
// The flags are package level so the root command can reach runRead without
// arguments gymnastics.
var (
	readPick    int
	readDepth   int
	readSeconds int

	readTree    bool
	readText    bool
	readDialogs bool

	// Flags of the dialogs mode only. They live here so --help shows one
	// command; readMode refuses them in the other two modes.
	readJSON   bool
	readPress  string
	readYes    bool
	readDryRun bool
	readStates bool
)

func newReadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "read [WINDOW]",
		Short: "Read a window: tree, text or dialogs",
		Long: `Read a window or the whole screen and print what it offers. One command,
three modes, one set of window and time flags:

  --tree      the accessibility tree, one element per line (the default)
  --text      the text through the TextPattern; this is the way to read
              terminals and rich edit controls, whose text is not in the tree
              nodes. Lines are padded to the terminal width and do not always
              end with a newline
  --dialogs   every open dialog with its texts, fields and buttons, in reading
              order (top to bottom, then left to right, 8 pixel tolerance)

Depth and seconds are positional after the window: "tes read Notepad 6 25"
reads six levels deep with a 25 second time limit. With --pick the window is
omitted and the numbers come first: "tes read --pick 4 6 30".

The dialogs mode looks at every window and takes no window argument. With
--press it reads and acts in one call: the target is a number from the report or
a button name. Without --yes only the background path is taken. --states adds
the state bits of every button, for diagnosing the default button
(STATE_SYSTEM_DEFAULT is 0x100). Word's classic dialogs (class bosa_sdm_*) are
child windows of the document window and are collected too; a duplicate label is
dropped. --json prints the report as one object.`,
		Example: `  tes read Notepad
  tes read Notepad --text
  tes read "datei.xlsx - Excel" 10 30
  tes read --pick 3 --depth 6 --coords
  tes read --dialogs
  tes read --dialogs --json
  tes read --dialogs --press "Nicht speichern" --yes --dry-run
  tes read --text hermes 8 40`,
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			mode, err := readMode(len(args) > 0)
			if err != nil {
				fmt.Fprintf(os.Stderr, "tes read: %s\n", err)
				os.Exit(2)
			}
			switch mode {
			case "text":
				return runText(args)
			case "dialogs":
				runDialogs()
				return nil
			}
			return runRead(args)
		},
	}
	f := cmd.Flags()
	f.IntVar(&readPick, "pick", 0, "window number from the window list")
	f.IntVarP(&readDepth, "depth", "d", 8, "maximum depth of the tree")
	f.IntVarP(&readSeconds, "seconds", "s", 20, "time limit for the whole read")
	f.BoolVar(&readTree, "tree", false, "read the accessibility tree (the default)")
	f.BoolVar(&readText, "text", false, "read the text through the TextPattern")
	f.BoolVar(&readDialogs, "dialogs", false, "describe the open dialogs")
	f.BoolVar(&readJSON, "json", false, "dialogs: print the report as one JSON object")
	f.StringVar(&readPress, "press", "", "dialogs: press this dialog number or button name")
	f.BoolVar(&readYes, "yes", false, "dialogs: allow an action that needs the foreground")
	f.BoolVarP(&readDryRun, "dry-run", "n", false, "dialogs: show what would happen, change nothing")
	f.BoolVar(&readStates, "states", false, "dialogs: add the state bits of every button")
	return cmd
}

// readMode says which of the three outputs was asked for and refuses flags that
// belong to another mode. Two modes at once were never a call anyone meant, and
// a --json on a tree would be a promise the output cannot keep.
func readMode(hasWindowArg bool) (string, error) {
	n := 0
	for _, on := range []bool{readTree, readText, readDialogs} {
		if on {
			n++
		}
	}
	if n > 1 {
		return "", errors.New("give one of --tree, --text, --dialogs")
	}
	mode := "tree"
	switch {
	case readText:
		mode = "text"
	case readDialogs:
		mode = "dialogs"
	}
	dialogsOnly := []struct {
		set  bool
		name string
	}{
		{readJSON, "--json"},
		{readPress != "", "--press"},
		{readYes, "--yes"},
		{readDryRun, "--dry-run"},
		{readStates, "--states"},
	}
	for _, f := range dialogsOnly {
		if f.set && mode != "dialogs" {
			return "", fmt.Errorf("%s belongs to --dialogs", f.name)
		}
	}
	// The dialogs come in reading order anyway.
	if coordsMode && mode != "tree" {
		return "", errors.New("--coords belongs to --tree")
	}
	if readingOrder && mode == "text" {
		return "", errors.New("--reading-order belongs to --tree")
	}
	if mode == "dialogs" {
		if hasWindowArg {
			return "", errors.New("--dialogs reads every window, name no window")
		}
		if readPick != 0 {
			return "", errors.New("--dialogs reads every window, --pick does not apply")
		}
	}
	return mode, nil
}

// readArgs reads the window and the limits from the arguments and the flags.
func readArgs(args []string) (title string, index, depth, seconds int, err error) {
	title, depth, seconds, err = readPositionals(args, readPick != 0, readDepth, readSeconds)
	return title, readPick, depth, seconds, err
}

// runText prints the text of one window through the TextPattern.
func runText(args []string) error {
	title, index, depth, seconds, err := readArgs(args)
	if err != nil {
		return err
	}
	target, err := resolveWindow(title, index)
	if err != nil {
		return err
	}
	defer target.Release()
	if tn, err := cachedNode(target); err == nil {
		fmt.Printf("window: %s\n\n", tn.line())
	}
	b := newBudget(seconds)
	known, absent, unknown, st := dumpText(target, uiaWalker, depth, b)
	fmt.Printf("\ntextPattern: %d nodes with text (known), %d without the pattern (absent), %d query failed (unknown)\n", known, absent, unknown)
	if st.cut > 0 {
		fmt.Printf("\n%s, tree incomplete\n", b.reason())
	}
	if st.deep {
		fmt.Printf("\ndepth limit %d reached, tree incomplete\n", depth)
	}
	if st.unreadable > 0 {
		fmt.Printf("\n%d elements could not be read, tree incomplete\n", st.unreadable)
	}
	fmt.Printf("\n%d nodes, max depth %d\n", known, depth)
	return nil
}

// runDialogs prints the dialog report, or reads and presses in one call.
func runDialogs() {
	if readStates {
		debugStates = true
	}
	if readPress != "" {
		modeReportPress(uiaRoot, uiaWalker, readPress, readDepth, readSeconds, readYes, readDryRun, readJSON)
		return
	}
	modeReport(uiaRoot, uiaWalker, readDepth, readSeconds, readJSON)
}

// runRead prints the tree. It is also the path for "tes WINDOW".
func runRead(args []string) error {
	title, index, depth, seconds, err := readArgs(args)
	if err != nil {
		return err
	}
	target, err := resolveWindow(title, index)
	if err != nil {
		return err
	}
	defer target.Release()

	if tn, err := cachedNode(target); err == nil {
		fmt.Printf("window: %s\n\n", tn.line())
	}
	printTree(target, depth, newBudget(seconds))
	return nil
}

// printTree walks the tree once, releasing every child it collected.
func printTree(target *wa.IUIAutomationElement, maxDepth int, b *budget) treeRun {
	run := treeRun{complete: true}
	// cut records why and where the run ended early. Only the first depth cut
	// counts, every later one would be noise.
	cut := func(reason, at string) {
		if run.complete {
			run.complete = false
			run.reason = reason
			run.cutAt = at
		}
	}
	rootNode, _ := cachedNode(target)
	// web is inherited down the tree: an embedded Chromium child sits under a
	// walk main window, so a test at the root alone kept the web shell rule off
	// in --embed mode (tes-7jj, 16.11.2026).
	web := classIsChromium(rootNode.class)
	rawCap := maxDepth + 16
	// stopped aborts the whole walk (budget, sibling limit). A depth limit is
	// NOT a stop: it ends its own branch only, so a shallow Ribbon or title
	// bar no longer hides the document body behind it (tes-69d, review A1).
	stopped := false
	stop := func(reason, at string) {
		stopped = true
		// It hides more than any depth cut before it, so it is the reason.
		run.complete = true
		cut(reason, at)
	}
	var walk func(e *wa.IUIAutomationElement, depth int, rawDepth int, via string, web bool)
	walk = func(e *wa.IUIAutomationElement, depth, rawDepth int, via string, web bool) {
		if stopped {
			return
		}
		if depth > maxDepth || rawDepth > rawCap {
			// The depth limit is a cut like any other. It used to end the
			// branch silently, so a tree that stopped at -d 3 looked complete
			// (Phase 4, tes-qq5). A branch that ends right here is not cut.
			if !run.complete || !hasChild(uiaWalker, e) {
				return
			}
			cut(fmt.Sprintf("depth limit %d reached", maxDepth), via)
			return
		}
		children := []*wa.IUIAutomationElement{}
		ch, err := uiaWalker.GetFirstChildElement(e)
		for err == nil && ch != nil {
			children = append(children, ch)
			// One more than the limit, so that reaching it is noticed below.
			// The loop makes one call per child, so it watches the time too.
			if len(children) > 5000 || b.over() {
				break
			}
			ch, err = uiaWalker.GetNextSiblingElement(ch)
		}
		if err != nil {
			run.unreadable++
		}
		if len(children) == 0 {
			return
		}
		defer func() {
			for _, ch := range children {
				ch.Release()
			}
		}()
		if readingOrder {
			children = inReadingOrder(children)
		}
		for sib := 0; sib < len(children); sib++ {
			child := children[sib]
			if b.over() {
				stop(b.reason(), via)
				return
			}
			if sib >= 5000 {
				stop("sibling limit 5000 reached", via)
				return
			}
			if nd, err := cachedNode(child); err == nil {
				// An empty web shell holds no information, only depth:
				// it is not counted and does not deepen the indent
				// (Phase 5, tes-peo).
				shell := web && isEmptyWebShell(nd)
				if !shell {
					run.nodes++
				}
				logical := depth + 1
				if shell {
					logical = depth
				}
				line := nd.line()
				if coordsMode {
					if r, rerr := child.Get_CurrentBoundingRectangle(); rerr == nil {
						line += fmt.Sprintf("  [%d,%d %dx%d]", int32(r.Left), int32(r.Top), r.Right-r.Left, r.Bottom-r.Top)
					}
				}
				fmt.Printf("%s%s\n", strings.Repeat("  ", logical), line)
				if hint := pageNotExposed(child, nd, web); hint != "" {
					fmt.Printf("%s<%s>\n", strings.Repeat("  ", logical+1), hint)
				}
				walk(child, logical, rawDepth+1, via+"/"+nd.kind, web || classIsChromium(nd.class))
			} else {
				run.unreadable++
				fmt.Printf("%s<unreadable: %v> [%s]\n", strings.Repeat("  ", depth), err, classifyReadError(err).explain())
			}
		}
	}
	walk(target, 1, 1, "", web)
	if line := run.summary(); line != "" {
		fmt.Println("\n" + line)
	}
	fmt.Printf("\n%d nodes, max depth %d\n", run.nodes, maxDepth)
	return run
}
