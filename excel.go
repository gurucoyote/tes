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
	var matches uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		var buf [256]uint16
		n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
		if n > 0 && strings.EqualFold(syscall.UTF16ToString(buf[:n]), class) {
			matches = hwnd
			return 0
		}
		return 1
	})
	procEnumChildWindows.Call(parent, cb, 0)
	return matches
}

// appDispatch holt die laufende Anwendung auf zwei Wegen: zuerst über das
// native Objektmodell des Fensters (wie NVDA), und wenn das an der Bitzahl
// scheitert, über die laufende Objekttabelle. Der zweite Weg geht durch das
// COM-Marshalling und damit auch aus einem 32-Bit-Prozess zu 64-Bit-Office.
func appDispatch(hwnd uintptr, progID string) (*ole.IDispatch, string) {
	if g := childWindowOfClass(hwnd, "EXCEL7"); g != 0 {
		if d, _ := nativeDispatch(g); d != nil {
			if app := sub(d, "Application"); app != nil {
				return app, "grid window EXCEL7"
			}
			return d, "grid window EXCEL7 (without Application)"
		}
	}
	if d, _ := nativeDispatch(hwnd); d != nil {
		return d, "window object at the main window"
	}
	clsid, err := ole.CLSIDFromProgID(progID)
	if err != nil {
		return nil, "ProgID not found: " + err.Error()
	}
	unk, err := ole.GetActiveObject(clsid, ole.IID_IDispatch)
	if err != nil {
		return nil, "GetActiveObject gescheitert: " + err.Error()
	}
	return (*ole.IDispatch)(unsafe.Pointer(unk)), "laufende Anwendung (Running Object Table)"
}

// findWindowByClass sucht ein Top-Level-Fenster mit dieser Fensterklasse.
func findWindowByClass(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, class string) uintptr {
	var matches uintptr
	scanWindows(root, walker, func(w winRef) bool {
		if strings.EqualFold(w.node.class, class) {
			hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
			matches = uintptr(hwnd)
			return false
		}
		return true
	})
	return matches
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
			return "yes"
		}
		return "no"
	case ole.VT_EMPTY, ole.VT_NULL:
		return "(not set)"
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
	Adresse  string `json:"address"`
	Text     string `json:"text"`
	Wert     string `json:"value"`
	Format   string `json:"numberFormat"`
	Fett     bool   `json:"bold"`
	Fuellung string `json:"fill"`
	Schrift  string `json:"fontColor"`
}

type areaData struct {
	Mappe       string     `json:"workbook"`
	Pfad        string     `json:"path"`
	Blatt       string     `json:"sheet"`
	Gespeichert bool       `json:"saved"`
	Bereich     string     `json:"range"`
	Zellen      []zellWert `json:"cells"`
}

func cellRange(sheet *ole.IDispatch, area string, maxZellen int, collect []zellWert) []zellWert {
	return cellRangeQuiet(sheet, area, maxZellen, collect, false)
}

// zellenBereichLeise sammelt die Zellen; bei json=true ohne Ausgabe je Zelle,
// damit stdout reines JSON bleibt.
func cellRangeQuiet(sheet *ole.IDispatch, area string, maxZellen int, collect []zellWert, jsonAus bool) []zellWert {
	v, err := oleutil.GetProperty(sheet, "Range", area)
	if err != nil || v == nil {
		fmt.Println("range not readable:", area)
		return collect
	}
	r := v.ToIDispatch()
	if r == nil {
		fmt.Println("range not readable:", area)
		return collect
	}
	rows := propZahl(r, "Rows", "Count")
	columns := propZahl(r, "Columns", "Count")
	if !jsonAus {
		fmt.Printf("range %s: %d rows, %d columns\n", area, rows, columns)
	}
	if rows*columns > maxZellen {
		fmt.Printf("too large (%d cells), limit is %d. Choose a smaller range.\n", rows*columns, maxZellen)
		return collect
	}
	for i := 1; i <= rows; i++ {
		for j := 1; j <= columns; j++ {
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
			rawValue := prop(c, "Value")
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
			fuellung := colorHex(c, "Interior")
			font := colorHex(c, "Font")
			if !jsonAus {
				bold := ""
				if istFett {
					bold = "  fett"
				}
				fmt.Printf("  %-6s %q  %s%s  fill %s  font %s\n",
					adresse, text, format, bold, fuellung, font)
			}
			collect = append(collect, zellWert{
				Adresse:  adresse,
				Text:     text,
				Wert:     rawValue,
				Format:   format,
				Fett:     istFett,
				Fuellung: fuellung,
				Schrift:  font,
			})
		}
	}
	return collect
}

// mappeAktivieren holt eine genannte Mappe nach vorn. Ohne das liest chen
// immer die zuletzt aktive Mappe, auch wenn eine andere gemeint ist
// (beobachtet am 09.11.2026: zwei Testdateien offen, chen las die aeltere).
func activateWorkbook(app *ole.IDispatch, name string) error {
	liste := sub(app, "Workbooks")
	if liste == nil {
		return fmt.Errorf("no workbook list")
	}
	v, err := oleutil.GetProperty(liste, "Count")
	if err != nil || v == nil {
		return fmt.Errorf("no workbook list")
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
	return fmt.Errorf("no workbook found matching %q", name)
}

// farbeHex liest die Farbe eines Unterobjekts (Interior oder Font) und dreht
// Excels BGR in die gewohnte Reihenfolge RRGGBB.
func colorHex(c *ole.IDispatch, objekt string) string {
	o := sub(c, objekt)
	if o == nil {
		return "?"
	}
	if objekt == "Interior" {
		if pv, perr := oleutil.GetProperty(o, "Pattern"); perr == nil && pv != nil {
			if pn, ok := pv.Value().(int32); ok && pn == -4142 {
				return "none"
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
func columnName(n int) string {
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
	workbook := sub(app, "ActiveWorkbook")
	if workbook == nil {
		fmt.Println("no workbook open.")
		return
	}
	liste := sub(workbook, "Worksheets")
	if liste == nil {
		fmt.Println("sheet list not readable.")
		return
	}
	n := 0
	if v, err := oleutil.GetProperty(liste, "Count"); err == nil && v != nil {
		if k, ok := v.Value().(int32); ok {
			n = int(k)
		}
	}
	fmt.Printf("sheets: %d\n", n)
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
		fmt.Printf("  %d. %s%s  used: %s\n", i, prop(ws, "Name"), marke, benutzt)
	}
}

// namenListe zeigt die benannten Bereiche der Mappe. Ein Name laesst sich
// danach direkt als Bereich verwenden: --excel --range "MeinBereich".
func namenListe(app *ole.IDispatch) {
	workbook := sub(app, "ActiveWorkbook")
	if workbook == nil {
		fmt.Println("no workbook open.")
		return
	}
	liste := sub(workbook, "Names")
	if liste == nil {
		fmt.Println("name list not readable.")
		return
	}
	v, err := oleutil.GetProperty(liste, "Count")
	if err != nil || v == nil {
		fmt.Println("name list not readable.")
		return
	}
	n, _ := v.Value().(int32)
	fmt.Printf("named ranges: %d\n", n)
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
	area string, blaetter bool, namen bool, jsonAus bool, workbookChoice string) {
	defer guardForeground()()
	hwnd := findWindowByClass(root, walker, "XLMAIN")
	if hwnd == 0 {
		fmt.Fprintln(os.Stderr, "no Excel window open (class XLMAIN not found).")
		return
	}
	if !jsonAus {
		fmt.Printf("excel window: 0x%x\n\n", hwnd)
	}

	app, via := appDispatch(hwnd, "Excel.Application")
	if app != nil && workbookChoice != "" {
		// Ohne Wechsel liest chen immer die zuletzt aktive Mappe, auch wenn
		// eine andere gemeint ist (beobachtet am 09.11.2026: zwei Testdateien
		// offen, gelesen wurde die aeltere).
		if err := activateWorkbook(app, workbookChoice); err != nil {
			fmt.Println("workbook not switched:", err)
			return
		}
	}
	if app == nil {
		fmt.Println("no connection to the running application:", via)
		return
	}
	if !jsonAus {
		fmt.Println("application reached via:", via)
	}

	if workbookChoice != "" {
		if err := activateWorkbook(app, workbookChoice); err != nil {
			fmt.Println("workbook not switched:", err)
			return
		}
	}
	workbook := sub(app, "ActiveWorkbook")
	if workbook != nil && !jsonAus {
		fmt.Printf("workbook: %s\n", prop(workbook, "Name"))
		fmt.Printf("path:     %s\n", prop(workbook, "FullName"))
		fmt.Printf("modified: saved=%s\n", prop(workbook, "Saved"))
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
		fmt.Printf("sheet:    %s\n", prop(ws, "Name"))
	}

	if area != "" {
		if ws == nil {
			fmt.Println("no sheet readable.")
			return
		}
		var cells []zellWert
		if !jsonAus {
			fmt.Println()
		}
		cells = cellRangeQuiet(ws, area, 200, cells, jsonAus)
		if jsonAus {
			d := areaData{
				Mappe:       prop(workbook, "Name"),
				Pfad:        prop(workbook, "FullName"),
				Blatt:       prop(ws, "Name"),
				Gespeichert: prop(workbook, "Saved") == "ja",
				Bereich:     area,
				Zellen:      cells,
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(d); err != nil {
				fmt.Println("json error:", err)
			}
		}
		return
	}

	cell := sub(app, "ActiveCell")
	if cell == nil {
		fmt.Println("active cell not readable.")
		return
	}
	fmt.Printf("\ncell:     %s\n", prop(cell, "Address"))
	fmt.Printf("display:  %q\n", prop(cell, "Text"))
	fmt.Printf("content:  %q\n", prop(cell, "Formula"))
	fmt.Printf("number format: %q\n", prop(cell, "NumberFormat"))
	fmt.Printf("alignment: horizontal %s\n", prop(cell, "HorizontalAlignment"))

	if f := sub(cell, "Font"); f != nil {
		fmt.Printf("\nfont:     %s, %s pt, bold=%s, italic=%s, underline=%s, color=%s\n",
			prop(f, "Name"), prop(f, "Size"), prop(f, "Bold"), prop(f, "Italic"),
			prop(f, "Underline"), prop(f, "Color"))
	}
	if in := sub(cell, "Interior"); in != nil {
		fmt.Printf("fill:     pattern=%s, color=%s\n", prop(in, "Pattern"), prop(in, "Color"))
	}
	if b := sub(cell, "Borders"); b != nil {
		if e := sub(b, "Item"); e != nil {
			fmt.Printf("border:   line style=%s, weight=%s\n", prop(e, "LineStyle"), prop(e, "Weight"))
		}
	}
}
