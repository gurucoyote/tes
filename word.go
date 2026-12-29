//go:build windows

package main

// Word through its own object model - the same idea as with Excel: do not
// knock on the tree, ask the program. What is read is the document, the
// paragraph at the cursor and its font.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/go-ole/go-ole"
)

// wordApplication fetches the running Word instance. Word registers itself in
// the running object table, so GetActiveObject is enough - unlike Excel,
// where only the grid window hands out the object.
func wordApplication() (*ole.IDispatch, string, error) {
	hwnd := findWindowByClassWin32("OpusApp")
	if hwnd != 0 {
		// As with Excel: fetch the native object model at the document window.
		// The way through the running object table crashes from the 32-bit
		// binary (0xc0000005 in getIDsOfName, proven 09.11.2026).
		if g := childWindowOfClass(hwnd, "_WwG"); g != 0 {
			if d, _ := nativeDispatch(g); d != nil {
				if app := sub(d, "Application"); app != nil {
					return app, "document window _WwG", nil
				}
			}
		}
		if d, _ := nativeDispatch(hwnd); d != nil {
			if app := sub(d, "Application"); app != nil {
				return app, "window object at the main window", nil
			}
		}
	}
	clsid, err := ole.CLSIDFromProgID("Word.Application")
	if err != nil {
		return nil, "", err
	}
	unk, err := ole.GetActiveObject(clsid, ole.IID_IDispatch)
	if err != nil {
		return nil, "", err
	}
	return (*ole.IDispatch)(unsafe.Pointer(unk)), "laufende Anwendung", nil
}

// paragraphAtCursor returns the text of the paragraph the cursor is in.
func paragraphAtCursor(app *ole.IDispatch) string {
	sel := sub(app, "Selection")
	if sel == nil {
		return ""
	}
	// .First instead of .Item(1): through late binding the paragraph list has
	// no named Item member (like the Excel name list), the property First on
	// the other hand returns (proven on 09.11.2026).
	paragraph := sub(sel, "Paragraphs")
	if paragraph == nil {
		if area := sub(sel, "Range"); area != nil {
			paragraph = sub(area, "Paragraphs")
		}
	}
	if paragraph == nil {
		return ""
	}
	p := sub(paragraph, "First")
	if p == nil {
		return ""
	}
	area := sub(p, "Range")
	if area == nil {
		return ""
	}
	return strings.TrimRight(prop(area, "Text"), "\r\a\n")
}

// wordFinding is the output of --word in machine form.
type wordFinding struct {
	Via       string       `json:"via"`
	Document  string       `json:"document"`
	Path      string       `json:"path"`
	Saved     bool         `json:"saved"`
	Paragraph string       `json:"paragraph"`
	FontColor *fontFinding `json:"font,omitempty"`
}

type fontFinding struct {
	Name          string `json:"name"`
	Size          string `json:"size"`
	Bold          bool   `json:"bold"`
	Italic        bool   `json:"italic"`
	Unterstrichen string `json:"underline"`
	Color         string `json:"color"`
	Alignment     string `json:"alignment"`
	// Mixed names the truth values that differ inside the selection; false
	// alone would claim that nothing in it is bold.
	Mixed []string `json:"mixed,omitempty"`
}

// wordUndefined is wdUndefined, Word's answer for a selection whose parts differ.
const wordUndefined = "9999999"

// orMixed translates a value unless Word says that the selection is mixed.
func orMixed(value string, show func(string) string) string {
	if value == wordUndefined {
		return "mixed"
	}
	return show(value)
}

// modeWord reads the running Word application: document, paragraph at the
// cursor and its font format. jsonOut true returns the same data as JSON.
func modeWord(jsonOut bool) error {
	defer guardForeground()()
	app, via, err := wordApplication()
	if err != nil {
		return fmt.Errorf("word not reachable: %w", err)
	}
	finding := wordFinding{Via: via}
	if docs := sub(app, "Documents"); docs == nil || prop(docs, "Count") == "0" {
		// No document open: ActiveDocument hands back an invalid dispatch and
		// the next call takes the process down (measured 12.11.2026: access
		// violation in getIDsOfName on a Word at its start screen).
		if jsonOut {
			writeJSON(finding)
			return nil
		}
		fmt.Println("no document open.")
		return nil
	}
	doc := sub(app, "ActiveDocument")
	if doc == nil {
		if jsonOut {
			writeJSON(finding)
			return nil
		}
		fmt.Println("no document open.")
		return nil
	}
	finding.Document = prop(doc, "Name")
	finding.Path = prop(doc, "FullName")
	finding.Saved = prop(doc, "Saved") == "yes"
	finding.Paragraph = paragraphAtCursor(app)

	if sel := sub(app, "Selection"); sel != nil {
		if font := sub(sel, "Font"); font != nil {
			bold, italic := yesNo(prop(font, "Bold")), yesNo(prop(font, "Italic"))
			finding.FontColor = &fontFinding{
				Name:          prop(font, "Name"),
				Size:          orMixed(prop(font, "Size"), func(s string) string { return s }),
				Bold:          bold == "yes",
				Italic:        italic == "yes",
				Unterstrichen: underline(prop(font, "Underline")),
				Color:         orMixed(prop(font, "Color"), colorFromNumber),
			}
			if bold == "mixed" {
				finding.FontColor.Mixed = append(finding.FontColor.Mixed, "bold")
			}
			if italic == "mixed" {
				finding.FontColor.Mixed = append(finding.FontColor.Mixed, "italic")
			}
			if p := sub(sel, "ParagraphFormat"); p != nil {
				finding.FontColor.Alignment = alignment(prop(p, "Alignment"))
			}
		}
	}

	if jsonOut {
		writeJSON(finding)
		return nil
	}
	fmt.Println("application reached via:", via)
	fmt.Println()
	fmt.Printf("document: %s\n", finding.Document)
	fmt.Printf("path:     %s\n", finding.Path)
	fmt.Printf("modified: saved=%s\n", yesNo(prop(doc, "Saved")))
	if finding.Paragraph == "" {
		fmt.Println("paragraph at the cursor is empty.")
		return nil
	}
	fmt.Printf("paragraph: %q\n", truncate(finding.Paragraph, 160))
	sch := finding.FontColor
	if sch == nil {
		return nil
	}
	fmt.Println("font:")
	fmt.Printf("  %-16s %s\n", "name:", sch.Name)
	fmt.Printf("  %-16s %s pt\n", "size:", sch.Size)
	fmt.Printf("  %-16s %s\n", "bold:", sch.truth("bold", sch.Bold))
	fmt.Printf("  %-16s %s\n", "italic:", sch.truth("italic", sch.Italic))
	fmt.Printf("  %-16s %s\n", "underline:", sch.Unterstrichen)
	fmt.Printf("  %-16s %s\n", "color:", sch.Color)
	fmt.Printf("  %-16s %s\n", "alignment:", sch.Alignment)
	return nil
}

// truth writes a truth value for the text output.
func (f *fontFinding) truth(name string, w bool) string {
	if slices.Contains(f.Mixed, name) {
		return "mixed"
	}
	if w {
		return "yes"
	}
	return "no"
}

// yesNo translates Word's truth values. Word returns -1 for true, not 1.
func yesNo(value string) string {
	switch value {
	case "-1", "1", "true":
		return "yes"
	case "0", "false", "":
		return "no"
	case wordUndefined:
		return "mixed"
	}
	return value
}

// truncate cuts long texts for the output and makes Word's soft line breaks
// readable.
func truncate(text string, length int) string {
	text = strings.ReplaceAll(text, "\v", " / ")
	text = strings.ReplaceAll(text, "\r", " ")
	return shorten(text, length)
}

// underline translates the numeric value of Font.Underline. 0 is none,
// 9999999 means "mixed".
func underline(value string) string {
	switch value {
	case "0", "":
		return "no"
	case wordUndefined:
		return "mixed"
	}
	return "yes (" + value + ")"
}

// alignment translates ParagraphFormat.Alignment.
func alignment(value string) string {
	switch value {
	case "0":
		return "left"
	case "1":
		return "center"
	case "2":
		return "right"
	case "3":
		return "justified"
	case wordUndefined:
		return "mixed"
	}
	return value
}

// colorFromNumber turns Word's BGR into RRGGBB.
func colorFromNumber(value string) string {
	// Excel hands out some colours as double (16777215) and prints them in
	// scientific notation; Word hands out integers. Both are BGR.
	var n int
	if _, err := fmt.Sscanf(value, "%d", &n); err != nil || n == 0 || strings.ContainsAny(value, "eE.") {
		if f, ferr := strconv.ParseFloat(value, 64); ferr == nil {
			n = int(f)
		} else if err != nil {
			return value
		}
	}
	if n < 0 {
		return "automatic"
	}
	if n > 0xFFFFFF {
		n &= 0xFFFFFF
	}
	return fmt.Sprintf("#%02X%02X%02X", n&0xFF, (n>>8)&0xFF, (n>>16)&0xFF)
}
