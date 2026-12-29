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

func newWindowsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "windows",
		Short: "List the open windows (root of the tree)",
		Long: `List every top level window with kind, process and PID. ">" marks the
foreground window, "*" a dialog. The numbers are what --pick uses.`,
		Example: `  tes windows
  tes windows --filter excel`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			listWindows(uiaRoot, uiaWalker)
			return nil
		},
	}
}

func newFocusedCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "focused",
		Short: "Read the foreground window",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			modeFocused(uiaAuto, uiaRoot, uiaWalker)
			return nil
		},
	}
}

func newVersionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "version",
		Short:        "Print the version",
		Args:         cobra.NoArgs,
		Annotations:  map[string]string{"noUIA": "true"},
		SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			fmt.Printf("tes %s\n", buildVersion)
			return nil
		},
	}
	return cmd
}

// windowByIndex turns a number from the window list into its title, so --pick
// can be used wherever a window name is wanted.
func windowByIndex(index int) string {
	return windowTitleByIndex(uiaRoot, uiaWalker, index)
}

// errNeedTarget is the mistake of every command that needs exactly one window.
func errNeedTarget() error {
	return &exitError{errors.New("name a window or give --pick"), 2}
}

// nodePID reads the process id of an element without keeping a reference.
func nodePID(e *wa.IUIAutomationElement) int32 {
	nd, err := cachedNode(e)
	if err != nil {
		return 0
	}
	return nd.pid
}

// resolveWindow finds exactly one window: by number from the list, or by a
// part of its title or class name. Numbers are short lived - the list order
// changes with every focus change - so a title is the safer handle.
//
// A title that matches several windows is refused with the candidate list and
// exit 3: taking the first match closed the wrong window and read the wrong
// tree on a desktop with two identically named windows (tes-edx, review A2).
func resolveWindow(title string, index int) (*wa.IUIAutomationElement, error) {
	if index > 0 {
		e := findWindowByIndex(uiaRoot, uiaWalker, index)
		if e == nil {
			return nil, &exitError{fmt.Errorf("no window with number %d", index), exitNotFound}
		}
		return e, nil
	}
	needle := strings.ToLower(title)
	var hits []*wa.IUIAutomationElement
	var lines []string
	for e, err := uiaWalker.GetFirstChildElement(uiaRoot); err == nil && e != nil; {
		name, _ := e.Get_CurrentName()
		class, _ := e.Get_CurrentCurrentClassName()
		if strings.Contains(strings.ToLower(name), needle) || strings.Contains(strings.ToLower(class), needle) {
			e.AddRef()
			hits = append(hits, e)
			lines = append(lines, fmt.Sprintf("%q  {%s}  %s", name, class, processName(nodePID(e))))
		}
		e = nextSibling(uiaWalker, e)
	}
	switch len(hits) {
	case 0:
		return nil, &exitError{fmt.Errorf("no window %q found", title), exitNotFound}
	case 1:
		return hits[0], nil
	}
	for _, h := range hits {
		h.Release()
	}
	fmt.Printf("refused: %q matches %d windows, that is not one target (tes-edx)\n", title, len(hits))
	for i, line := range lines {
		fmt.Printf("  %d  %s\n", i+1, line)
	}
	fmt.Println("use tes --pick N, or name a longer part of the title")
	os.Exit(3)
	return nil, nil
}
