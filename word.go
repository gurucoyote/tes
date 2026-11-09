//go:build windows

package main

// Word ueber sein eigenes Objektmodell - derselbe Gedanke wie bei Excel:
// nicht den Baum abklopfen, sondern das Programm fragen. Gelesen wird das
// Dokument, der Absatz am Cursor und dessen Schrift.

import (
	"fmt"
	"os"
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
					return app, "Dokumentfenster _WwG", nil
				}
			}
		}
		if d, _ := nativeDispatch(hwnd); d != nil {
			if app := sub(d, "Application"); app != nil {
				return app, "Fensterobjekt am Hauptfenster", nil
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
func absatzAmCursor(app *ole.IDispatch) string {
	sel := sub(app, "Selection")
	if sel == nil {
		return ""
	}
	// .First statt .Item(1): die Absatzliste hat ueber spaete Bindung kein
	// benanntes Item-Mitglied (wie die Excel-Namensliste), die Eigenschaft
	// First dagegen liefert (belegt am 09.11.2026).
	absatz := sub(sel, "Paragraphs")
	if absatz == nil {
		if bereich := sub(sel, "Range"); bereich != nil {
			absatz = sub(bereich, "Paragraphs")
		}
	}
	if absatz == nil {
		return ""
	}
	p := sub(absatz, "First")
	if p == nil {
		return ""
	}
	bereich := sub(p, "Range")
	if bereich == nil {
		return ""
	}
	return strings.TrimRight(prop(bereich, "Text"), "\r\a\n")
}

// modeWord liest die laufende Word-Anwendung: Dokument, Absatz am Cursor und
// dessen Schriftformat.
func modeWord(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) {
	app, weg, err := wordAnwendung(root, walker)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Word nicht erreichbar:", err)
		return
	}
	fmt.Println("Anwendung erreicht über:", weg)
	fmt.Println()
	doc := sub(app, "ActiveDocument")
	if doc == nil {
		fmt.Println("Kein Dokument offen.")
		return
	}
	fmt.Printf("Dokument: %s\n", prop(doc, "Name"))
	fmt.Printf("Pfad:     %s\n", prop(doc, "FullName"))
	fmt.Printf("Geändert: gespeichert=%s\n", prop(doc, "Saved"))

	absatz := absatzAmCursor(app)
	if absatz == "" {
		fmt.Println("Absatz am Cursor ist leer.")
		return
	}
	fmt.Printf("Absatz:   %q\n", kuerzen(absatz, 160))

	sel := sub(app, "Selection")
	if sel == nil {
		return
	}
	schrift := sub(sel, "Font")
	if schrift != nil {
		fmt.Println("Schrift:")
		fmt.Printf("  %-16s %s\n", "Name:", prop(schrift, "Name"))
		fmt.Printf("  %-16s %s pt\n", "Größe:", prop(schrift, "Size"))
		fmt.Printf("  %-16s %s\n", "fett:", jaNein(prop(schrift, "Bold")))
		fmt.Printf("  %-16s %s\n", "kursiv:", jaNein(prop(schrift, "Italic")))
		fmt.Printf("  %-16s %s\n", "unterstrichen:", unterstreichung(prop(schrift, "Underline")))
		fmt.Printf("  %-16s %s\n", "Farbe:", farbeAusZahl(prop(schrift, "Color")))
	}
	if p := sub(sel, "ParagraphFormat"); p != nil {
		fmt.Printf("  %-16s %s\n", "Ausrichtung:", ausrichtung(prop(p, "Alignment")))
	}
}

// jaNein uebersetzt Words Wahrheitswerte. Word liefert -1 fuer wahr, nicht 1.
func jaNein(wert string) string {
	switch wert {
	case "-1", "1", "true":
		return "ja"
	case "0", "false", "":
		return "nein"
	}
	return wert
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
func unterstreichung(wert string) string {
	switch wert {
	case "0", "":
		return "nein"
	case "9999999":
		return "gemischt"
	}
	return "ja (" + wert + ")"
}

// ausrichtung uebersetzt ParagraphFormat.Alignment.
func ausrichtung(wert string) string {
	switch wert {
	case "0":
		return "links"
	case "1":
		return "zentriert"
	case "2":
		return "rechts"
	case "3":
		return "Blocksatz"
	}
	return wert
}

// farbeAusZahl dreht Words BGR in RRGGBB.
func farbeAusZahl(wert string) string {
	var n int
	if _, err := fmt.Sscanf(wert, "%d", &n); err != nil {
		return wert
	}
	if n < 0 {
		return "automatisch"
	}
	return fmt.Sprintf("#%02X%02X%02X", n&0xFF, (n>>8)&0xFF, (n>>16)&0xFF)
}
