//go:build windows

package main

import (
	"fmt"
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
		Example: `  chen windows
  chen windows --filter excel`,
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
			fmt.Printf("chen %s\n", buildVersion)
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
	return fmt.Errorf("name a window or give --pick")
}

// resolveWindow finds exactly one window: by number from the list, or by a
// part of its title or class name. Numbers are short lived - the list order
// changes with every focus change - so a title is the safer handle.
func resolveWindow(title string, index int) (*wa.IUIAutomationElement, error) {
	if index > 0 {
		e := findWindowByIndex(uiaRoot, uiaWalker, index)
		if e == nil {
			return nil, fmt.Errorf("no window with number %d", index)
		}
		return e, nil
	}
	for e, err := uiaWalker.GetFirstChildElement(uiaRoot); err == nil && e != nil; {
		var hit *wa.IUIAutomationElement
		name, _ := e.Get_CurrentName()
		class, _ := e.Get_CurrentCurrentClassName()
		needle := strings.ToLower(title)
		if strings.Contains(strings.ToLower(name), needle) || strings.Contains(strings.ToLower(class), needle) {
			e.AddRef()
			hit = e
		}
		if hit != nil {
			return hit, nil
		}
		e = nextSibling(uiaWalker, e)
	}
	return nil, fmt.Errorf("no window %q found", title)
}
