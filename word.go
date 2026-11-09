//go:build windows

package main

// Word ueber sein eigenes Objektmodell - derselbe Gedanke wie bei Excel:
// nicht den Baum abklopfen, sondern das Programm fragen. Gelesen wird das
// Dokument, der Absatz am Cursor und dessen Schrift.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// wordAnwendung holt die laufende Word-Instanz. Word traegt sich in die
// laufende Objekttabelle ein, deshalb reicht GetActiveObject - anders als bei
// Excel, wo nur das Gitterfenster das Objekt herausgibt.
func wordAnwendung(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (*ole.IDispatch, string, error) {
	hwnd := findWindowByClass(root, walker, "OpusApp")
	if hwnd != 0 {
		// Wie bei Excel: das native Objektmodell am Dokumentfenster abholen.
		// Der Weg ueber die laufende Objekttabelle stuerzt aus der
		// 32-Bit-Binary ab (0xc0000005 in getIDsOfName, belegt 09.11.2026).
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

// absatzAmCursor liefert den Text des Absatzes, in dem der Cursor steht.
func paragraphAtCursor(app *ole.IDispatch) string {
	sel := sub(app, "Selection")
	if sel == nil {
		return ""
	}
	// .First statt .Item(1): die Absatzliste hat ueber spaete Bindung kein
	// benanntes Item-Mitglied (wie die Excel-Namensliste), die Eigenschaft
	// First dagegen liefert (belegt am 09.11.2026).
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

// wordBefund ist die Ausgabe von --word in der Maschinenform.
type wordBefund struct {
	Weg       string       `json:"via"`
	Dokument  string       `json:"document"`
	Path      string       `json:"path"`
	Saved     bool         `json:"saved"`
	Absatz    string       `json:"paragraph"`
	FontColor *fontFinding `json:"font,omitempty"`
}

type fontFinding struct {
	Name          string `json:"name"`
	Groesse       string `json:"size"`
	Bold          bool   `json:"bold"`
	Kursiv        bool   `json:"italic"`
	Unterstrichen string `json:"underline"`
	Farbe         string `json:"color"`
	Ausrichtung   string `json:"alignment"`
}

// modeWord liest die laufende Word-Anwendung: Dokument, Absatz am Cursor und
// dessen Schriftformat. jsonAus true liefert dieselben Angaben als JSON.
func modeWord(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, jsonAus bool) {
	defer guardForeground()()
	app, via, err := wordAnwendung(root, walker)
	if err != nil {
		fmt.Fprintln(os.Stderr, "word not reachable:", err)
		return
	}
	befund := wordBefund{Weg: via}
	doc := sub(app, "ActiveDocument")
	if doc == nil {
		if jsonAus {
			writeJSON(befund)
			return
		}
		fmt.Println("no document open.")
		return
	}
	befund.Dokument = prop(doc, "Name")
	befund.Path = prop(doc, "FullName")
	befund.Saved = prop(doc, "Saved") == "yes"
	befund.Absatz = paragraphAtCursor(app)

	if sel := sub(app, "Selection"); sel != nil {
		if font := sub(sel, "Font"); font != nil {
			befund.FontColor = &fontFinding{
				Name:          prop(font, "Name"),
				Groesse:       prop(font, "Size"),
				Bold:          jaNein(prop(font, "Bold")) == "yes",
				Kursiv:        jaNein(prop(font, "Italic")) == "yes",
				Unterstrichen: unterstreichung(prop(font, "Underline")),
				Farbe:         colorFromNumber(prop(font, "Color")),
			}
			if p := sub(sel, "ParagraphFormat"); p != nil {
				befund.FontColor.Ausrichtung = alignment(prop(p, "Alignment"))
			}
		}
	}

	if jsonAus {
		writeJSON(befund)
		return
	}
	fmt.Println("application reached via:", via)
	fmt.Println()
	fmt.Printf("document: %s\n", befund.Dokument)
	fmt.Printf("path:     %s\n", befund.Path)
	fmt.Printf("modified: saved=%s\n", jaNein(prop(doc, "Saved")))
	if befund.Absatz == "" {
		fmt.Println("paragraph at the cursor is empty.")
		return
	}
	fmt.Printf("paragraph: %q\n", kuerzen(befund.Absatz, 160))
	sch := befund.FontColor
	if sch == nil {
		return
	}
	fmt.Println("font:")
	fmt.Printf("  %-16s %s\n", "name:", sch.Name)
	fmt.Printf("  %-16s %s pt\n", "size:", sch.Groesse)
	fmt.Printf("  %-16s %s\n", "bold:", jaNeinBool(sch.Bold))
	fmt.Printf("  %-16s %s\n", "italic:", jaNeinBool(sch.Kursiv))
	fmt.Printf("  %-16s %s\n", "underline:", sch.Unterstrichen)
	fmt.Printf("  %-16s %s\n", "color:", sch.Farbe)
	fmt.Printf("  %-16s %s\n", "alignment:", sch.Ausrichtung)
}

// jaNeinBool ist die Gegenrichtung von jaNein fuer die Textausgabe.
func jaNeinBool(w bool) string {
	if w {
		return "yes"
	}
	return "no"
}

// jaNein uebersetzt Words Wahrheitswerte. Word liefert -1 fuer wahr, nicht 1.
func jaNein(value string) string {
	switch value {
	case "-1", "1", "true":
		return "yes"
	case "0", "false", "":
		return "no"
	}
	return value
}

// kuerzen schneidet lange Texte fuer die Ausgabe ab und macht die weichen
// Zeilenumbrueche von Word lesbar.
func kuerzen(text string, laenge int) string {
	text = strings.ReplaceAll(text, "\v", " / ")
	text = strings.ReplaceAll(text, "\r", " ")
	if len(text) <= laenge {
		return text
	}
	return text[:laenge] + "..."
}

// unterstreichung uebersetzt den Zahlenwert von Font.Underline. 0 ist keine,
// 9999999 bedeutet "gemischt".
func unterstreichung(value string) string {
	switch value {
	case "0", "":
		return "no"
	case "9999999":
		return "gemischt"
	}
	return "ja (" + value + ")"
}

// ausrichtung uebersetzt ParagraphFormat.Alignment.
func alignment(value string) string {
	switch value {
	case "0":
		return "links"
	case "1":
		return "zentriert"
	case "2":
		return "rechts"
	case "3":
		return "Blocksatz"
	}
	return value
}

// farbeAusZahl dreht Words BGR in RRGGBB.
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
