//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options of the two typing commands.
var (
	typeField  string
	typeIn     string
	typePick   int
	typeYes    bool
	typeDryRun bool

	sendIn     string
	sendPick   int
	sendYes    bool
	sendDryRun bool
)

func newTypeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "type TEXT",
		Short: "Write text into a field through the ValuePattern",
		Long: `Write text into an editable field and read the value back. Only fields that
offer the ValuePattern are accepted. Password and secret fields stay locked,
also with --yes. A named window is mandatory; there is no keyboard path here.

If the hit carries the name of a label, the field to its right is taken.
Prefix the name with "id:" to match the AutomationId.`,
		Example: `  chen type "Berlin" --field Straße --in "Adresse"
  chen type "42" --field id:quantity --in "Bestellung" --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			scope := typeIn
			if scope == "" && typePick > 0 {
				scope = windowByIndex(typePick)
			}
			modeType(uiaRoot, uiaWalker, args[0], typeField, scope, typeYes, typeDryRun)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&typeField, "field", "", "name or id:NAME of the field")
	f.StringVar(&typeIn, "in", "", "window that holds the field")
	f.IntVar(&typePick, "pick", 0, "window number from the window list")
	f.BoolVar(&typeYes, "yes", false, "allow writing into the field")
	f.BoolVarP(&typeDryRun, "dry-run", "n", false, "show what would happen, change nothing")
	return cmd
}

func newSendTextCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "send-text TEXT",
		Short: "Send keystrokes into the window that is already in front",
		Long: `Send text as keystrokes, for windows without a ValuePattern (Word documents,
terminals). The window must already be in front; chen never pulls it forward.

Word and other programs process keys with a delay, so check the result by
reading the window, not immediately after the call.`,
		Example: `  chen send-text "Hallo Welt" --in "Bericht.docx" --yes`,
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			scope := sendIn
			if scope == "" && sendPick > 0 {
				scope = windowByIndex(sendPick)
			}
			modeSendText(uiaRoot, uiaWalker, args[0], scope, sendYes, sendDryRun)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&sendIn, "in", "", "window that gets the keys (must be in front)")
	f.IntVar(&sendPick, "pick", 0, "window number from the window list")
	f.BoolVar(&sendYes, "yes", false, "allow sending keys")
	f.BoolVarP(&sendDryRun, "dry-run", "n", false, "show what would happen, change nothing")
	return cmd
}
