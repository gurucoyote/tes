//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options of the report command, which can also press a button.
var (
	reportDepth   int
	reportSeconds int
	reportJSON    bool
	reportPress   string
	reportYes     bool
	reportDryRun  bool
	reportStates  bool
)

func newReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Describe the dialogs on screen",
		Long: `Read every dialog on screen and print its fields, buttons and texts in reading
order (top to bottom, then left to right, 8 pixel tolerance).

With --press, report and act in one call: the target is a number from the
report or a button name. Without --yes only the background path is taken.

--states adds the state bits of every button, for diagnosing the default
button (STATE_SYSTEM_DEFAULT is 0x100). Word's classic dialogs (class
bosa_sdm_*) are child windows of the document window and are collected too;
a duplicate label is dropped.`,
		Example: `  chen report
  chen report --json
  chen report --press "Nicht speichern"
  chen report --press 1 --yes --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if reportStates {
				debugStates = true
			}
			if reportPress != "" {
				modeReportPress(uiaRoot, uiaWalker, reportPress, reportDepth, reportSeconds, reportYes, reportDryRun, reportJSON)
				return nil
			}
			modeReport(uiaRoot, uiaWalker, reportDepth, reportSeconds, reportJSON)
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVarP(&reportDepth, "depth", "d", 8, "maximum depth of the tree")
	f.IntVarP(&reportSeconds, "seconds", "s", 20, "time limit")
	f.BoolVar(&reportJSON, "json", false, "print the report as one JSON object")
	f.StringVar(&reportPress, "press", "", "press this dialog number or button name")
	f.BoolVar(&reportYes, "yes", false, "allow an action that needs the foreground")
	f.BoolVarP(&reportDryRun, "dry-run", "n", false, "show what would happen, change nothing")
	f.BoolVar(&reportStates, "states", false, "add the state bits of every button")
	return cmd
}
