//go:build windows

package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
	"github.com/spf13/cobra"
)

// Options of the two tree readers. They are package level so runRead can be
// reached from the root command without arguments gymnastics.
var (
	readPick    int
	readDepth   int
	readSeconds int
)

func newReadCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "read [WINDOW]",
		Short: "Print the tree of one window",
		Long: `Print the accessibility tree of one window, by title part or by number from
"chen windows". WINDOW may be omitted when --pick is given.

Depth and seconds are positional after the window: "chen read Notepad 6 25"
reads six levels deep with a 25 second time limit.`,
		Example: `  chen read Notepad
  chen read "datei.xlsx - Excel" 10 30
  chen read --pick 3 --depth 6
  chen read Notepad --coords --reading-order`,
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return runRead(args)
		},
	}
	f := cmd.Flags()
	f.IntVar(&readPick, "pick", 0, "window number from the window list")
	f.IntVarP(&readDepth, "depth", "d", 8, "maximum depth of the tree")
	f.IntVarP(&readSeconds, "seconds", "s", 20, "time limit for the whole read")
	return cmd
}

func newTextCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "text [WINDOW]",
		Short: "Print the text of one window through the TextPattern",
		Long: `Print the text a window offers through the TextPattern. This is the way to
read terminals and rich edit controls: their text is not in the tree nodes,
only in the text pattern. Lines are padded to the terminal width and do not
always end with a newline.`,
		Example: `  chen text hermes 8 40
  chen text --pick 2`,
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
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
			deadline := time.Now().Add(time.Duration(seconds) * time.Second)
			known, absent, unknown := dumpText(target, uiaWalker, depth, func() bool { return time.Now().After(deadline) })
			fmt.Printf("\ntextPattern: %d nodes with text (known), %d without the pattern (absent), %d query failed (unknown)\n", known, absent, unknown)
			if time.Now().After(deadline) {
				fmt.Printf("\ntime limit %ds reached, tree incomplete\n", seconds)
			}
			fmt.Printf("\n%d nodes, max depth %d\n", known, depth)
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVar(&readPick, "pick", 0, "window number from the window list")
	f.IntVarP(&readDepth, "depth", "d", 8, "maximum depth of the tree")
	f.IntVarP(&readSeconds, "seconds", "s", 20, "time limit for the whole read")
	return cmd
}

// readArgs splits "TITEL [tiefe] [sekunden]" and fills the flag values.
func readArgs(args []string) (title string, index, depth, seconds int, err error) {
	depth, seconds = readDepth, readSeconds
	if len(args) == 0 && readPick == 0 {
		return "", 0, 0, 0, errors.New("name a window or give --pick")
	}
	if len(args) > 0 {
		title = args[0]
	}
	// Positional numbers after the title: depth first, then seconds.
	if len(args) > 1 {
		if v, e := strconv.Atoi(args[1]); e == nil {
			depth = v
		}
	}
	if len(args) > 2 {
		if v, e := strconv.Atoi(args[2]); e == nil {
			seconds = v
		}
	}
	return title, readPick, depth, seconds, nil
}

// runRead prints the tree. It is also the path for "chen WINDOW".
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
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	printTree(target, depth, seconds, deadline)
	return nil
}

// printTree walks the tree once, releasing every child it collected. The
// nextSibling helper releases the element it is given, so collected children
// must not be released twice.
func printTree(target *wa.IUIAutomationElement, maxDepth, seconds int, deadline time.Time) treeRun {
	run := treeRun{complete: true}
	// cut records why and where the run ended early. Only the first cut
	// counts: after it the walk stops, so every later one would be noise.
	cut := func(reason, at string) {
		if run.complete {
			run.complete = false
			run.reason = reason
			run.cutAt = at
		}
	}
	rootNode, _ := cachedNode(target)
	web := classIsChromium(rootNode.class)
	rawCap := maxDepth + 16
	var walk func(e *wa.IUIAutomationElement, depth int, rawDepth int, via string)
	walk = func(e *wa.IUIAutomationElement, depth, rawDepth int, via string) {
		if !run.complete {
			return
		}
		if depth > maxDepth || rawDepth > rawCap {
			// The depth limit is a cut like any other. It used to end the
			// branch silently, so a tree that stopped at -d 3 looked complete
			// (Phase 4, chen-qq5).
			cut(fmt.Sprintf("depth limit %d reached", maxDepth), via)
			return
		}
		children := []*wa.IUIAutomationElement{}
		for ch, err := uiaWalker.GetFirstChildElement(e); err == nil && ch != nil; {
			children = append(children, ch)
			if len(children) > 5000 {
				break
			}
			next, nerr := uiaWalker.GetNextSiblingElement(ch)
			if nerr != nil {
				break
			}
			ch = next
		}
		if len(children) == 0 {
			return
		}
		if readingOrder {
			children = inReadingOrder(children)
		}
		for sib := 0; sib < len(children); sib++ {
			child := children[sib]
			if time.Now().After(deadline) {
				cut(fmt.Sprintf("time limit %ds reached", seconds), via)
				child.Release()
				return
			}
			if sib > 5000 {
				cut("sibling limit 5000 reached", via)
				child.Release()
				return
			}
			if nd, err := cachedNode(child); err == nil {
				// An empty web shell holds no information, only depth:
				// it is not counted and does not deepen the indent
				// (Phase 5, chen-peo).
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
						line += fmt.Sprintf("  [%d,%d %dx%d]", r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top)
					}
				}
				fmt.Printf("%s%s\n", strings.Repeat("  ", logical), line)
				walk(child, logical, rawDepth+1, via+"/"+nd.kind)
			} else {
				run.unreadable++
				fmt.Printf("%s<unreadable: %v> [%s]\n", strings.Repeat("  ", depth), err, classifyReadError(err).explain())
			}
		}
		for _, ch := range children {
			ch.Release()
		}
	}
	walk(target, 1, 1, "")
	if line := run.summary(); line != "" {
		fmt.Println("\n" + line)
	}
	fmt.Printf("\n%d nodes, max depth %d\n", run.nodes, maxDepth)
	return run
}
