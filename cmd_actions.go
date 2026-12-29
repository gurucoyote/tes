//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options shared by the action commands. --in names the window the element
// lives in, because a button name alone is ambiguous across windows.
var (
	actIn     string
	actYes    bool
	actDryRun bool
	actDepth  int
)

func addActionFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&actIn, "in", "", "only look for the element in this window (title part or pid:N)")
	f.BoolVar(&actYes, "yes", false, "allow an action that needs the foreground or a confirmation")
	f.BoolVarP(&actDryRun, "dry-run", "n", false, "show what would happen, change nothing")
	f.IntVarP(&actDepth, "depth", "d", 14, "maximum search depth for the element")
}

func newPressCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "press NAME",
		Short: "Press a button by its name",
		Long: `Press a button or menu item by name. Without --yes tes only takes the
background path (legacy DoDefaultAction); anything that needs the window in
front is refused.

If the name is not found, --dry-run prints a list "similar: ..." with the real
names of the window. Menu band entries end with a dot ("Page setup..."), the
name without the dots hits the group, not the button.`,
		Example: `  tes press OK --in "Setup"
  tes press "Page setup..." --in "Bericht.docx" --yes
  tes press OK --in "Setup" --dry-run`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modePress(uiaRoot, uiaWalker, args[0], actDryRun, actDepth, actIn, actYes)
			return nil
		},
	}
	addActionFlags(cmd)
	return cmd
}

func actionCmd(word, short string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   word + " NAME",
		Short: short,
		Long: `Run the ` + word + ` pattern on an element by name. Check first with
"tes check NAME" which patterns the element really offers: Excel view buttons
answer only toggle, not invoke.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeAction(uiaRoot, uiaWalker, word, args[0], actDryRun, actDepth, actIn, actYes)
			return nil
		},
	}
	addActionFlags(cmd)
	return cmd
}

func newToggleCmd() *cobra.Command {
	return actionCmd("toggle", "Flip a checkbox or a switch")
}

func newSelectCmd() *cobra.Command {
	return actionCmd("select", "Select a list or tab item")
}

func newExpandCmd() *cobra.Command {
	return actionCmd("expand", "Expand a collapsible element")
}

func newCollapseCmd() *cobra.Command {
	return actionCmd("collapse", "Collapse an expanded element")
}

func newDefaultCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "default NAME",
		Short: "Run the default action through the legacy layer",
		Long: `Run IUIAutomationLegacyIAccessiblePattern.DoDefaultAction. This is the path
that works in the background: the target window stays where it is.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeDefault(uiaRoot, uiaWalker, args[0], actDryRun, actDepth, actIn, actYes)
			return nil
		},
	}
	addActionFlags(cmd)
	return cmd
}

func newCloseCmd() *cobra.Command {
	var pick int
	cmd := &cobra.Command{
		Use:   "close [WINDOW]",
		Short: "Close a window",
		Long: `Close a window with the WindowPattern. The target is checked through its
window handle, not through the window count: a foreign window that disappears
is only a hint, not a confirmation.`,
		Example: `  tes close "Notepad"
  tes close --pick 3`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			title := ""
			if len(args) > 0 {
				title = args[0]
			}
			if title == "" && pick == 0 {
				return errNeedTarget()
			}
			modeClose(uiaRoot, uiaWalker, title, pick, actDryRun)
			return nil
		},
	}
	f := cmd.Flags()
	// close has no --in: the window comes from the argument or --pick.
	f.BoolVar(&actYes, "yes", false, "accepted like everywhere, not needed: closing never raises the window")
	f.BoolVarP(&actDryRun, "dry-run", "n", false, "show what would happen, change nothing")
	f.IntVar(&pick, "pick", 0, "window number from the window list")
	return cmd
}

func newCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check NAME",
		Short: "Show which patterns an element offers and its state",
		Long: `List the available patterns, the current state and the default button flag of
an element. Use it before an action instead of guessing the way.`,
		Example: `  tes check "Seite einrichten..." --in "Bericht.docx"
  tes check OK --in "Setup"`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeCheck(uiaRoot, uiaWalker, args[0], actDepth, actIn, actYes)
			return nil
		},
	}
	addActionFlags(cmd)
	return cmd
}

func newPatternsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "patterns NAME",
		Short: "List the UIA patterns of an element",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modePatterns(uiaRoot, uiaWalker, args[0], actDepth, actIn)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&actIn, "in", "", "only look for the element in this window")
	f.IntVarP(&actDepth, "depth", "d", 14, "maximum search depth for the element")
	return cmd
}
