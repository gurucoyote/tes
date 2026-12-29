//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options of the three format readers.
var (
	fmtPick    int
	fmtJSON    bool
	fmtSave    string
	fmtAgainst string
	fmtPara    int
)

func addFormatTarget(cmd *cobra.Command) {
	f := cmd.Flags()
	f.IntVar(&fmtPick, "pick", 0, "window number from the window list")
}

func newAttrsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attrs [WINDOW]",
		Short: "Show font and paragraph attributes of the selected text",
		Long: `Read font and paragraph attributes of the marked text. Without a selection the
range grows to the line. A mixed selection reports "mixed" - that is the
answer, not an error.

Word does not hand out alignment, indents or paragraph spacing as attributes;
only the position comes through the bounding rectangles (left, top, width,
height - not right and bottom).`,
		Example: `  tes attrs "Bericht.docx"
  tes attrs --pick 2 --json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return refuseAmbiguous(modeAttrs(uiaRoot, uiaWalker, titleArg(args), fmtPick, fmtJSON))
		},
	}
	addFormatTarget(cmd)
	cmd.Flags().BoolVar(&fmtJSON, "json", false, "print the result as JSON")
	return cmd
}

func newFormatsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "formats [WINDOW]",
		Short: "List font and format per paragraph",
		Long: `List every paragraph with its start text, position, font, size, bold, italic,
style name (attribute 40033) and line spacing (40040).

--save writes the values as a baseline, --against compares against one and
names the paragraphs that differ.`,
		Example: `  tes formats "Bericht.docx"
  tes formats "Bericht.docx" --save base.json
  tes formats "Bericht.docx" --against base.json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return refuseAmbiguous(modeFormats(uiaRoot, uiaWalker, titleArg(args), fmtPick, fmtJSON, fmtSave, fmtAgainst))
		},
	}
	addFormatTarget(cmd)
	f := cmd.Flags()
	f.BoolVar(&fmtJSON, "json", false, "print the result as JSON")
	f.StringVar(&fmtSave, "save", "", "write the values to this file as a baseline")
	f.StringVar(&fmtAgainst, "against", "", "compare against this baseline file")
	cmd.MarkFlagsMutuallyExclusive("json", "save", "against")
	return cmd
}

func newDumpAttributesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dump-attributes [WINDOW]",
		Short: "Show which attribute ids Word answers for a paragraph",
		Long: `Print the attribute ids 40001 to 40040 that Word answers for one paragraph.
This is how new values are found instead of guessed.`,
		Example: `  tes dump-attributes "Bericht.docx" --para 3`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return refuseAmbiguous(modeDumpAttributes(uiaRoot, uiaWalker, titleArg(args), fmtPick, fmtPara))
		},
	}
	addFormatTarget(cmd)
	f := cmd.Flags()
	f.IntVar(&fmtPara, "para", 1, "paragraph number")
	return cmd
}

// titleArg is the optional window title in the single positional argument.
func titleArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}
