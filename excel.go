//go:build windows

package main

// Live-Zustand von Excel und Word lesen: nicht der gespeicherte Stand, sondern
// das, was gerade in der Anwendung steht. Der Weg ist derselbe, den NVDA geht:
// AccessibleObjectFromWindow mit OBJID_NATIVEOM liefert die IDispatch-Schnitt-
// stelle der laufenden Anwendung, danach späte Bindung über die Objektnamen.

import (
	"fmt"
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
func zellenBereich(sheet *ole.IDispatch, bereich string, maxZellen int) {
	v, err := oleutil.GetProperty(sheet, "Range", bereich)
	if err != nil || v == nil {
		fmt.Println("Bereich nicht lesbar:", bereich)
		return
	}
	r := v.ToIDispatch()
	if r == nil {
		fmt.Println("Bereich nicht lesbar:", bereich)
		return
	}
	zeilen := propZahl(r, "Rows", "Count")
	spalten := propZahl(r, "Columns", "Count")
	fmt.Printf("Bereich %s: %d Zeilen, %d Spalten\n", bereich, zeilen, spalten)
	if zeilen*spalten > maxZellen {
		fmt.Printf("Zu groß (%d Zellen), Grenze ist %d. Bitte kleiner wählen.\n", zeilen*spalten, maxZellen)
		return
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
			format := prop(c, "NumberFormat")
			fett := ""
			if f := sub(c, "Font"); f != nil {
				if prop(f, "Bold") == "ja" {
					fett = "  fett"
				}
			}
			fmt.Printf("  %s:%d  %q  %s%s\n", spalteName(j), i, text, format, fett)
		}
	}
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

// modeExcel liest die laufende Excel-Anwendung: aktive Zelle, Blätter oder
// einen genannten Bereich.
func modeExcel(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	bereich string, blaetter bool) {
	hwnd := findWindowByClass(root, walker, "XLMAIN")
	if hwnd == 0 {
		fmt.Println("Kein Excel-Fenster offen (Klasse XLMAIN nicht gefunden).")
		return
	}
	fmt.Printf("Excel-Fenster: 0x%x\n\n", hwnd)

	app, weg := appDispatch(hwnd, "Excel.Application")
	if app == nil {
		fmt.Println("Keine Verbindung zur laufenden Anwendung:", weg)
		return
	}
	fmt.Println("Anwendung erreicht über:", weg)

	if wb := sub(app, "ActiveWorkbook"); wb != nil {
		fmt.Printf("Mappe:    %s\n", prop(wb, "Name"))
		fmt.Printf("Pfad:     %s\n", prop(wb, "FullName"))
		fmt.Printf("Geändert: gespeichert=%s\n", prop(wb, "Saved"))
	}
	if blaetter {
		blaetterListe(app)
		return
	}

	ws := sub(app, "ActiveSheet")
	if ws != nil {
		fmt.Printf("Blatt:    %s\n", prop(ws, "Name"))
	}

	if bereich != "" {
		if ws == nil {
			fmt.Println("Kein Blatt lesbar.")
			return
		}
		fmt.Println()
		zellenBereich(ws, bereich, 200)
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
