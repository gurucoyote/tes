//go:build windows

package main

// Live-Zustand von Excel und Word lesen: nicht der gespeicherte Stand, sondern
// das, was gerade in der Anwendung steht. Der Weg ist derselbe, den NVDA geht:
// AccessibleObjectFromWindow mit OBJID_NATIVEOM liefert die IDispatch-Schnitt-
// stelle der laufenden Anwendung, danach späte Bindung über die Objektnamen.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	OBJID_NATIVEOM = 0xFFFFFFF0
)

var (
	procEnumChildWindows = user32.NewProc("EnumChildWindows")

	oleacc                   = syscall.NewLazyDLL("oleacc.dll")
	procAccessibleFromWindow = oleacc.NewProc("AccessibleObjectFromWindow")

	IID_IDispatch = &ole.GUID{0x00020400, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

// nativeDispatch holt die IDispatch-Schnittstelle, die hinter dem Fenster liegt.
func nativeDispatch(hwnd uintptr) (*ole.IDispatch, uintptr) {
	var punk unsafe.Pointer
	hr, _, _ := procAccessibleFromWindow.Call(
		hwnd,
		uintptr(OBJID_NATIVEOM),
		uintptr(unsafe.Pointer(IID_IDispatch)),
		uintptr(unsafe.Pointer(&punk)))
	if hr != 0 || punk == nil {
		return nil, hr
	}
	return (*ole.IDispatch)(punk), 0
}

// childWindowOfClass sucht das erste Kindfenster dieser Klasse. Excel gibt das
// native Objektmodell nicht am Hauptfenster heraus, sondern am Gitterfenster.
func childWindowOfClass(parent uintptr, class string) uintptr {
	var treffer uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var buf [256]uint16
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		if n > 0 && strings.EqualFold(syscall.UTF16ToString(buf[:n]), class) {
			treffer = hwnd
			return 0
		}
		return 1
	})
	procEnumChildWindows.Call(parent, cb, 0)
	return treffer
}

// appDispatch holt die laufende Anwendung auf zwei Wegen: zuerst über das
// native Objektmodell des Fensters (wie NVDA), und wenn das an der Bitzahl
// scheitert, über die laufende Objekttabelle. Der zweite Weg geht durch das
// COM-Marshalling und damit auch aus einem 32-Bit-Prozess zu 64-Bit-Office.
func appDispatch(hwnd uintptr, progID string) (*ole.IDispatch, string) {
	if g := childWindowOfClass(hwnd, "EXCEL7"); g != 0 {
		if d, _ := nativeDispatch(g); d != nil {
			if app := sub(d, "Application"); app != nil {
				return app, "Gitterfenster EXCEL7"
			}
			return d, "Gitterfenster EXCEL7 (ohne Application)"
		}
	}
	if d, _ := nativeDispatch(hwnd); d != nil {
		return d, "Fensterobjekt am Hauptfenster"
	}
	clsid, err := ole.CLSIDFromProgID(progID)
	if err != nil {
		return nil, "ProgID nicht gefunden: " + err.Error()
	}
	unk, err := ole.GetActiveObject(clsid, ole.IID_IDispatch)
	if err != nil {
		return nil, "GetActiveObject gescheitert: " + err.Error()
	}
	return (*ole.IDispatch)(unsafe.Pointer(unk)), "laufende Anwendung (Running Object Table)"
}

// findWindowByClass sucht ein Top-Level-Fenster mit dieser Fensterklasse.
func findWindowByClass(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, class string) uintptr {
	var treffer uintptr
	scanWindows(root, walker, func(w winRef) bool {
		if strings.EqualFold(w.node.class, class) {
			hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
			treffer = uintptr(hwnd)
			return false
		}
		return true
	})
	return treffer
}

// prop liest eine Eigenschaft und gibt sie als Text zurück.
func prop(disp *ole.IDispatch, name string, params ...interface{}) string {
	v, err := oleutil.GetProperty(disp, name, params...)
	if err != nil || v == nil {
		return ""
	}
	switch v.VT {
	case ole.VT_BSTR:
		return v.ToString()
	case ole.VT_BOOL:
		if b, ok := v.Value().(bool); ok && b {
			return "ja"
		}
		return "nein"
	case ole.VT_EMPTY, ole.VT_NULL:
		return "(nicht gesetzt)"
	}
	return fmt.Sprint(v.Value())
}

// sub liest eine Unterobjekt-Eigenschaft, etwa Font oder Interior.
func sub(disp *ole.IDispatch, name string) *ole.IDispatch {
	v, err := oleutil.GetProperty(disp, name)
	if err != nil || v == nil {
		return nil
	}
	return v.ToIDispatch()
}

// zellenBereich liest einen Bereich Zelle für Zelle. Ganze Blätter wären über
// das Objektmodell schneller, aber Zelle für Zelle bleibt bei kleinen Bereichen
// berechenbar und liefert je Zelle Anzeige und Format.
type zellWert struct {
	Adresse  string `json:"adresse"`
	Text     string `json:"text"`
	Wert     string `json:"wert"`
	Format   string `json:"zahlenformat"`
	Fett     bool   `json:"fett"`
	Fuellung string `json:"fuellung"`
	Schrift  string `json:"schriftfarbe"`
}

type bereichDaten struct {
	Mappe       string     `json:"mappe"`
	Pfad        string     `json:"pfad"`
	Blatt       string     `json:"blatt"`
	Gespeichert bool       `json:"gespeichert"`
	Bereich     string     `json:"bereich"`
	Zellen      []zellWert `json:"zellen"`
}

func zellenBereich(sheet *ole.IDispatch, bereich string, maxZellen int, sammeln []zellWert) []zellWert {
	return zellenBereichLeise(sheet, bereich, maxZellen, sammeln, false)
}

// zellenBereichLeise sammelt die Zellen; bei json=true ohne Ausgabe je Zelle,
// damit stdout reines JSON bleibt.
func zellenBereichLeise(sheet *ole.IDispatch, bereich string, maxZellen int, sammeln []zellWert, jsonAus bool) []zellWert {
	v, err := oleutil.GetProperty(sheet, "Range", bereich)
	if err != nil || v == nil {
		fmt.Println("Bereich nicht lesbar:", bereich)
		return sammeln
	}
	r := v.ToIDispatch()
	if r == nil {
		fmt.Println("Bereich nicht lesbar:", bereich)
		return sammeln
	}
	zeilen := propZahl(r, "Rows", "Count")
	spalten := propZahl(r, "Columns", "Count")
	if !jsonAus {
		fmt.Printf("Bereich %s: %d Zeilen, %d Spalten\n", bereich, zeilen, spalten)
	}
	if zeilen*spalten > maxZellen {
		fmt.Printf("Zu groß (%d Zellen), Grenze ist %d. Bitte kleiner wählen.\n", zeilen*spalten, maxZellen)
		return sammeln
	}
	for i := 1; i <= zeilen; i++ {
		for j := 1; j <= spalten; j++ {
			cv, err := oleutil.GetProperty(r, "Item", i, j)
			if err != nil || cv == nil {
				continue
			}
			c := cv.ToIDispatch()
			if c == nil {
				continue
			}
			text := prop(c, "Text")
			// Rohwert neben der Anzeige: fuer den Abgleich mit der Datei,
			// die ebenfalls den Rohwert kennt (Anzeige waere formatiert).
			rohwert := prop(c, "Value")
			format := prop(c, "NumberFormat")
			istFett := false
			if f := sub(c, "Font"); f != nil {
				if prop(f, "Bold") == "ja" {
					istFett = true
				}
			}
			// Die Adresse kommt von Excel selbst. Selbst gerechnet wäre sie
			// bei einem Bereich, der nicht bei A1 beginnt, falsch: H1160
			// wurde als A1 gemeldet (gefunden am 09.11.2026).
			adresse := strings.ReplaceAll(prop(c, "Address"), "$", "")
			fuellung := farbeHex(c, "Interior")
			schrift := farbeHex(c, "Font")
			if !jsonAus {
				fett := ""
				if istFett {
					fett = "  fett"
				}
				fmt.Printf("  %-6s %q  %s%s  füllung %s  schrift %s\n",
					adresse, text, format, fett, fuellung, schrift)
			}
			sammeln = append(sammeln, zellWert{
				Adresse:  adresse,
				Text:     text,
				Wert:     rohwert,
				Format:   format,
				Fett:     istFett,
				Fuellung: fuellung,
				Schrift:  schrift,
			})
		}
	}
	return sammeln
}

// mappeAktivieren holt eine genannte Mappe nach vorn. Ohne das liest chen
// immer die zuletzt aktive Mappe, auch wenn eine andere gemeint ist
// (beobachtet am 09.11.2026: zwei Testdateien offen, chen las die aeltere).
func mappeAktivieren(app *ole.IDispatch, name string) error {
	liste := sub(app, "Workbooks")
	if liste == nil {
		return fmt.Errorf("keine Mappenliste")
	}
	v, err := oleutil.GetProperty(liste, "Count")
	if err != nil || v == nil {
		return fmt.Errorf("keine Mappenliste")
	}
	n, _ := v.Value().(int32)
	for i := 1; i <= int(n); i++ {
		// Die Namensliste hat kein benanntes Item-Mitglied; ueber spaete
		// Bindung ist der einzelne Eintrag nicht erreichbar (belegt am
		// 09.11.2026: "Mitglied nicht gefunden"). Deshalb nur die Anzahl -
		// ein Name laesst sich trotzdem direkt als Bereich lesen, weil Excel
		// ihn in Range() selbst aufloest: --excel --range "MeinName".
		eintrag, err := oleutil.GetProperty(liste, "Item", int32(i))
		if err != nil || eintrag == nil {
			continue
		}
		wb := eintrag.ToIDispatch()
		if wb == nil {
			continue
		}
		if strings.Contains(strings.ToLower(prop(wb, "Name")), strings.ToLower(name)) {
			_, err := oleutil.CallMethod(wb, "Activate")
			if err != nil {
				return err
			}
			return nil
		}
	}
	return fmt.Errorf("keine Mappe gefunden mit %q", name)
}

// farbeHex liest die Farbe eines Unterobjekts (Interior oder Font) und dreht
// Excels BGR in die gewohnte Reihenfolge RRGGBB.
func farbeHex(c *ole.IDispatch, objekt string) string {
	o := sub(c, objekt)
	if o == nil {
		return "?"
	}
	if objekt == "Interior" {
		if pv, perr := oleutil.GetProperty(o, "Pattern"); perr == nil && pv != nil {
			if pn, ok := pv.Value().(int32); ok && pn == -4142 {
				return "keine"
			}
		}
	}
	v, err := oleutil.GetProperty(o, "Color")
	if err != nil || v == nil {
		return "?"
	}
	// Excel liefert die Farbe je nach Zelle als Ganzzahl oder als Double
	// (VT_R8, gefunden am 09.11.2026: 1.6777215e+07 statt 16777215).
	var n int64
	switch w := v.Value().(type) {
	case int32:
		n = int64(w)
	case int64:
		n = w
	case float64:
		n = int64(w)
	default:
		return "?"
	}
	if n < 0 { // automatisch oder Systemfarbe
		switch n {
		case -4105, -4142, -16776961:
			return "automatisch"
		}
		return fmt.Sprintf("%d", n)
	}
	r := n & 0xFF
	g := (n >> 8) & 0xFF
	b := (n >> 16) & 0xFF
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// spalteName macht aus 1 ein A, aus 27 ein AA.
func spalteName(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}

// propZahl liest eine Zahl aus einem Unterobjekt, etwa Rows.Count.
func propZahl(disp *ole.IDispatch, objekt string, feld string) int {
	o := sub(disp, objekt)
	if o == nil {
		return 0
	}
	v, err := oleutil.GetProperty(o, feld)
	if err != nil || v == nil {
		return 0
	}
	if n, ok := v.Value().(int32); ok {
		return int(n)
	}
	if n, ok := v.Value().(int64); ok {
		return int(n)
	}
	return 0
}

// blaetterListe zeigt die Blätter der aktiven Mappe mit ihrem benutzten Bereich.
func blaetterListe(app *ole.IDispatch) {
	mappe := sub(app, "ActiveWorkbook")
	if mappe == nil {
		fmt.Println("Keine Mappe offen.")
		return
	}
	liste := sub(mappe, "Worksheets")
	if liste == nil {
		fmt.Println("Keine Blattliste lesbar.")
		return
	}
	n := 0
	if v, err := oleutil.GetProperty(liste, "Count"); err == nil && v != nil {
		if k, ok := v.Value().(int32); ok {
			n = int(k)
		}
	}
	fmt.Printf("Blätter: %d\n", n)
	for i := 1; i <= n; i++ {
		v, err := oleutil.GetProperty(liste, "Item", i)
		if err != nil || v == nil {
			continue
		}
		ws := v.ToIDispatch()
		if ws == nil {
			continue
		}
		marke := ""
		if a := sub(app, "ActiveSheet"); a != nil && prop(a, "Name") == prop(ws, "Name") {
			marke = "  (aktiv)"
		}
		benutzt := ""
		if u := sub(ws, "UsedRange"); u != nil {
			benutzt = prop(u, "Address")
		}
		fmt.Printf("  %d. %s%s  benutzt: %s\n", i, prop(ws, "Name"), marke, benutzt)
	}
}

// namenListe zeigt die benannten Bereiche der Mappe. Ein Name laesst sich
// danach direkt als Bereich verwenden: --excel --range "MeinBereich".
func namenListe(app *ole.IDispatch) {
	mappe := sub(app, "ActiveWorkbook")
	if mappe == nil {
		fmt.Println("Keine Mappe offen.")
		return
	}
	liste := sub(mappe, "Names")
	if liste == nil {
		fmt.Println("Keine Namensliste lesbar.")
		return
	}
	v, err := oleutil.GetProperty(liste, "Count")
	if err != nil || v == nil {
		fmt.Println("Keine Namensliste lesbar.")
		return
	}
	n, _ := v.Value().(int32)
	fmt.Printf("Benannte Bereiche: %d\n", n)
	for i := 1; i <= int(n); i++ {
		// Die Namensliste hat kein benanntes Item-Mitglied; ueber spaete
		// Bindung ist der einzelne Eintrag nicht erreichbar (belegt am
		// 09.11.2026: "Mitglied nicht gefunden"). Deshalb nur die Anzahl -
		// ein Name laesst sich trotzdem direkt als Bereich lesen, weil Excel
		// ihn in Range() selbst aufloest: --excel --range "MeinName".
		eintrag, err := oleutil.GetProperty(liste, "Item", int32(i))
		if err != nil || eintrag == nil {
			continue
		}
		def := eintrag.ToIDispatch()
		if def == nil {
			continue
		}
		fmt.Printf("  %-24s %s\n", prop(def, "Name"), prop(def, "RefersTo"))
	}
}

// modeExcel liest die laufende Excel-Anwendung: aktive Zelle, Blätter oder
// einen genannten Bereich.
func modeExcel(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	bereich string, blaetter bool, namen bool, jsonAus bool, mappeWahl string) {
	defer guardForeground()()
	hwnd := findWindowByClass(root, walker, "XLMAIN")
	if hwnd == 0 {
		fmt.Fprintln(os.Stderr, "Kein Excel-Fenster offen (Klasse XLMAIN nicht gefunden).")
		return
	}
	if !jsonAus {
		fmt.Printf("Excel-Fenster: 0x%x\n\n", hwnd)
	}

	app, weg := appDispatch(hwnd, "Excel.Application")
	if app != nil && mappeWahl != "" {
		// Ohne Wechsel liest chen immer die zuletzt aktive Mappe, auch wenn
		// eine andere gemeint ist (beobachtet am 09.11.2026: zwei Testdateien
		// offen, gelesen wurde die aeltere).
		if err := mappeAktivieren(app, mappeWahl); err != nil {
			fmt.Println("Mappe nicht gewechselt:", err)
			return
		}
	}
	if app == nil {
		fmt.Println("Keine Verbindung zur laufenden Anwendung:", weg)
		return
	}
	if !jsonAus {
		fmt.Println("Anwendung erreicht über:", weg)
	}

	if mappeWahl != "" {
		if err := mappeAktivieren(app, mappeWahl); err != nil {
			fmt.Println("Mappe nicht gewechselt:", err)
			return
		}
	}
	mappe := sub(app, "ActiveWorkbook")
	if mappe != nil && !jsonAus {
		fmt.Printf("Mappe:    %s\n", prop(mappe, "Name"))
		fmt.Printf("Pfad:     %s\n", prop(mappe, "FullName"))
		fmt.Printf("Geändert: gespeichert=%s\n", prop(mappe, "Saved"))
	}
	if blaetter {
		blaetterListe(app)
		return
	}
	if namen {
		namenListe(app)
		return
	}

	ws := sub(app, "ActiveSheet")
	if ws != nil && !jsonAus {
		fmt.Printf("Blatt:    %s\n", prop(ws, "Name"))
	}

	if bereich != "" {
		if ws == nil {
			fmt.Println("Kein Blatt lesbar.")
			return
		}
		var zellen []zellWert
		if !jsonAus {
			fmt.Println()
		}
		zellen = zellenBereichLeise(ws, bereich, 200, zellen, jsonAus)
		if jsonAus {
			d := bereichDaten{
				Mappe:       prop(mappe, "Name"),
				Pfad:        prop(mappe, "FullName"),
				Blatt:       prop(ws, "Name"),
				Gespeichert: prop(mappe, "Saved") == "ja",
				Bereich:     bereich,
				Zellen:      zellen,
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(d); err != nil {
				fmt.Println("JSON-Fehler:", err)
			}
		}
		return
	}

	cell := sub(app, "ActiveCell")
	if cell == nil {
		fmt.Println("Keine aktive Zelle lesbar.")
		return
	}
	fmt.Printf("\nZelle:    %s\n", prop(cell, "Address"))
	fmt.Printf("Anzeige:  %q\n", prop(cell, "Text"))
	fmt.Printf("Inhalt:   %q\n", prop(cell, "Formula"))
	fmt.Printf("Zahlenformat: %q\n", prop(cell, "NumberFormat"))
	fmt.Printf("Ausrichtung:  waagerecht %s\n", prop(cell, "HorizontalAlignment"))

	if f := sub(cell, "Font"); f != nil {
		fmt.Printf("\nSchrift:  %s, %s pt, fett=%s, kursiv=%s, unterstrichen=%s, Farbe=%s\n",
			prop(f, "Name"), prop(f, "Size"), prop(f, "Bold"), prop(f, "Italic"),
			prop(f, "Underline"), prop(f, "Color"))
	}
	if in := sub(cell, "Interior"); in != nil {
		fmt.Printf("Füllung:  Muster=%s, Farbe=%s\n", prop(in, "Pattern"), prop(in, "Color"))
	}
	if b := sub(cell, "Borders"); b != nil {
		if e := sub(b, "Item"); e != nil {
			fmt.Printf("Rahmen:   Linienart=%s, Stärke=%s\n", prop(e, "LineStyle"), prop(e, "Weight"))
		}
	}
}
