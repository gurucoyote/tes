//go:build windows

package main

import (
	"os"

	"github.com/spf13/cobra"
)

// Options of the application readers.
var (
	excelRange    string
	excelSheets   bool
	excelNames    bool
	excelJSON     bool
	excelWorkbook string
	excelSet      string

	wordJSON   bool
	wordAppend string
)

func newExcelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "excel",
		Short: "Read the open Excel workbook",
		// The reader reaches Excel over COM and finds the window over Win32;
		// it never touches the UIA tree, so it must not pay for the UIA start
		// (tes-edx, review A2).
		Annotations: map[string]string{"noUIA": "true", "needsCOM": "true"},
		Long: `Read sheets, cells and formats from the Excel window that is open. Cells are
not named elements in the UI Automation tree, so --find and --check cannot
see them; this is the way to them.

A workbook that Excel opened through \\wsl.localhost\... sits in protected
view. tes then reports "application reached via grid window EXCEL7" and
reads no cells; press "Bearbeitung aktivieren" once to leave protected view.

With more than one workbook open, name the one you mean: --workbook TEXT.
Without it, --sheets, --names and --range answer for the workbook that Excel has
in front; a cell without a range comes from that window's active cell too, so it
is not meaningful while Excel sits behind another window.`,
		Example: `  tes excel
  tes excel --sheets
  tes excel --range A1:D20 --workbook Timeline
  tes excel --range A1:D20 --json
  tes excel --set A1=42`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if excelSet != "" {
				os.Exit(modeExcelSet(excelSet, excelWorkbook).exitCode())
			}
			return modeExcel(excelRange, excelSheets, excelNames, excelJSON, excelWorkbook)
		},
	}
	f := cmd.Flags()
	f.StringVar(&excelSet, "set", "", "write one cell through COM, for example A1=42")
	f.StringVar(&excelRange, "range", "", "read this range, for example A1:D20")
	f.BoolVar(&excelSheets, "sheets", false, "list the sheets")
	f.BoolVar(&excelNames, "names", false, "list the defined names")
	f.BoolVar(&excelJSON, "json", false, "print the result as JSON")
	f.StringVar(&excelWorkbook, "workbook", "", "workbook to read when several are open")
	f.StringVar(&excelWorkbook, "in", "", "same as --workbook")
	cmd.MarkFlagsMutuallyExclusive("set", "range", "sheets", "names")
	cmd.MarkFlagsMutuallyExclusive("set", "json")
	return cmd
}

func newWordCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:         "word",
		Annotations: map[string]string{"noUIA": "true", "needsCOM": "true"},
		Short:       "Read the open Word document",
		Long: `Read the document body of the open Word window: paragraphs, styles and font.
The body is an Edit element with the AutomationId "Body"; it offers no
ValuePattern, so writing goes through "tes send-text".`,
		Example: `  tes word
  tes word --json
  tes word --append "Notiz von tes"`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if wordAppend != "" {
				os.Exit(modeWordAppend(wordAppend).exitCode())
			}
			modeWord(wordJSON)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&wordAppend, "append", "", "write one paragraph at the end of the document through COM")
	f.BoolVar(&wordJSON, "json", false, "print the result as JSON")
	cmd.MarkFlagsMutuallyExclusive("append", "json")
	return cmd
}
