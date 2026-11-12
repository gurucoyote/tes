//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options of the application readers.
var (
	excelRange    string
	excelSheets   bool
	excelNames    bool
	excelJSON     bool
	excelWorkbook string

	wordJSON bool
)

func newExcelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "excel",
		Short: "Read the open Excel workbook",
		Long: `Read sheets, cells and formats from the Excel window that is open. Cells are
not named elements in the UI Automation tree, so --find and --check cannot
see them; this is the way to them.

A workbook that Excel opened through \\wsl.localhost\... sits in protected
view. chen then reports "application reached via grid window EXCEL7" and
reads no cells; press "Bearbeitung aktivieren" once to leave protected view.

With more than one workbook open, name the one you mean: --workbook TEXT.`,
		Example: `  chen excel
  chen excel --sheets
  chen excel --range A1:D20 --workbook Timeline
  chen excel --range A1:D20 --json`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			modeExcel(uiaRoot, uiaWalker, excelRange, excelSheets, excelNames, excelJSON, excelWorkbook)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&excelRange, "range", "", "read this range, for example A1:D20")
	f.BoolVar(&excelSheets, "sheets", false, "list the sheets")
	f.BoolVar(&excelNames, "names", false, "list the defined names")
	f.BoolVar(&excelJSON, "json", false, "print the result as JSON")
	f.StringVar(&excelWorkbook, "workbook", "", "workbook to read when several are open")
	f.StringVar(&excelWorkbook, "in", "", "same as --workbook")
	return cmd
}

func newWordCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "word",
		Short: "Read the open Word document",
		Long: `Read the document body of the open Word window: paragraphs, styles and font.
The body is an Edit element with the AutomationId "Body"; it offers no
ValuePattern, so writing goes through "chen send-text".`,
		Example: `  chen word
  chen word --json`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			modeWord(uiaRoot, uiaWalker, wordJSON)
			return nil
		},
	}
	f := cmd.Flags()
	f.BoolVar(&wordJSON, "json", false, "print the result as JSON")
	return cmd
}
