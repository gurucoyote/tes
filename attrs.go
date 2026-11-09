//go:build windows

package main

// Schriftformat aus dem TextPattern. Das ist der Weg, den NVDA für Word und
// Browser geht: nicht das Element beschreiben, sondern den Textbereich, und
// dessen Merkmale einzeln abfragen (GetAttributeValue je Attribut).
//
// Reihenfolge der Methoden aus uiautomationclient.idl, IUIAutomationTextRange:
// Clone, Compare, CompareEndpoints, ExpandToEnclosingUnit, FindAttribute,
// FindText, GetAttributeValue, GetBoundingRectangles, GetEnclosingElement,
// GetText.
//
// Gelesen wird die aktuelle Auswahl; gibt es keine, der ganze Dokumentbereich.

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// Attributkennungen aus der IDL.
var schriftAttribute = []struct {
	ID   int32
	Name string
}{
	{40005, "Schrift"},
	{40006, "Größe"},
	{40007, "Gewicht"},
	{40014, "kursiv"},
	{40016, "tiefgestellt"},
	{40017, "hochgestellt"},
	{40026, "durchgestrichen"},
	{40030, "Unterstreichung"},
}

// findeTextKind sucht das erste Kindelement mit TextPattern.
func findeTextKind(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int) *wa.IUIAutomationElement {
	var treffer *wa.IUIAutomationElement
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth || treffer != nil {
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			if _, state, _ := textOfElement(child); state == textKnown {
				child.AddRef()
				treffer = child
				return false
			}
			if !walk(child, depth+1) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(e, 1)
	return treffer
}

// textBereich liefert die aktuelle Auswahl, sonst den ganzen Dokumentbereich.
// TextPattern-Methoden: RangeFromPoint 0, RangeFromChild 1, GetSelection 2,
// GetVisibleRanges 3, DocumentRange 4. Bereichsliste: get_Length 3,
// GetElement 4.
func textBereich(e *wa.IUIAutomationElement) *ole.IUnknown {
	return textBereichWahl(e, true)
}

// textBereichWahl mit auswahl=false liefert immer den ganzen Dokumentbereich.
func textBereichWahl(e *wa.IUIAutomationElement, auswahl bool) *ole.IUnknown {
	p, hr := currentPattern(e, wa.PATTERNID(wa.UIA_TextPatternId))
	if p == nil || hr != 0 {
		return nil
	}
	defer p.Release()
	q, err := p.QueryInterface(IID_IUIAutomationTextPattern)
	if err != nil {
		return nil
	}
	defer q.Release()
	vtbl := *(*uintptr)(unsafe.Pointer(q))
	methode := func(i int) uintptr {
		return *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+i)*unsafe.Sizeof(uintptr(0))))
	}
	var liste *ole.IUnknown
	if auswahl {
		hr, _, _ = syscall.Syscall(methode(2), 2,
			uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&liste)), 0)
		if hr == 0 && liste != nil {
			lvtbl := *(*uintptr)(unsafe.Pointer(liste))
			anzahlMethode := *(*uintptr)(unsafe.Pointer(lvtbl + 3*unsafe.Sizeof(uintptr(0))))
			var anzahl int32
			syscall.Syscall(anzahlMethode, 2,
				uintptr(unsafe.Pointer(liste)), uintptr(unsafe.Pointer(&anzahl)), 0)
			if anzahl > 0 {
				elementMethode := *(*uintptr)(unsafe.Pointer(lvtbl + 4*unsafe.Sizeof(uintptr(0))))
				var rng *ole.IUnknown
				hr, _, _ = syscall.Syscall6(elementMethode, 3,
					uintptr(unsafe.Pointer(liste)), 0,
					uintptr(unsafe.Pointer(&rng)), 0, 0, 0)
				if hr == 0 && rng != nil {
					return rng
				}
			}
		}
	}
	var rng *ole.IUnknown
	hr, _, _ = syscall.Syscall(methode(4), 2,
		uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&rng)), 0)
	if hr != 0 || rng == nil {
		return nil
	}
	return rng
}

// rangeRechteck ist nur für die Vtbl-Rechnung da; die Felder davor zählen.
func rangeAttribut(e *ole.IUnknown, attrID int32) (ole.VARIANT, uintptr) {
	var v ole.VARIANT
	vtbl := *(*uintptr)(unsafe.Pointer(e))
	// IUnknown 3 + GetAttributeValue an Position 6
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+6)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.Syscall(fn, 3,
		uintptr(unsafe.Pointer(e)),
		uintptr(attrID),
		uintptr(unsafe.Pointer(&v)))
	return v, hr
}

// expandToEnclosingUnit wächst den Bereich auf die umgebende Einheit.
// TextUnit: Zeichen 0, Format 1, Wort 2, Zeile 3, Absatz 4, Seite 5, Dokument 6.
func expandToEnclosingUnit(r *ole.IUnknown, einheit int32) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(r))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+3)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.Syscall(fn, 2, uintptr(unsafe.Pointer(r)), uintptr(einheit), 0)
	return hr
}

// rangeText liefert den Text eines Bereichs (Methode GetText, Position 9).
func rangeText(e *ole.IUnknown) string {
	vtbl := *(*uintptr)(unsafe.Pointer(e))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+9)*unsafe.Sizeof(uintptr(0))))
	var b *uint16
	hr, _, _ := syscall.Syscall(fn, 3,
		uintptr(unsafe.Pointer(e)),
		^uintptr(0),
		uintptr(unsafe.Pointer(&b)))
	if hr != 0 || b == nil {
		return ""
	}
	s := ole.BstrToString(b)
	ole.SysFreeString((*int16)(unsafe.Pointer(b)))
	return s
}

// beschreibeAttribut macht aus einem VARIANT eine lesbare Angabe.
func beschreibeAttribut(id int32, v ole.VARIANT) string {
	roh := func() string {
		switch v.VT {
		case ole.VT_EMPTY, ole.VT_NULL:
			return "nicht gesetzt"
		case ole.VT_UNKNOWN:
			return "gemischt"
		}
		return fmt.Sprint(v.Value())
	}
	switch id {
	case 40007: // Gewicht
		n, ok := v.Value().(int32)
		if !ok {
			return roh()
		}
		switch {
		case n >= 700:
			return fmt.Sprintf("fett (%d)", n)
		case n >= 400:
			return fmt.Sprintf("normal (%d)", n)
		default:
			return fmt.Sprintf("dünn (%d)", n)
		}
	case 40030: // Unterstreichung
		n, _ := v.Value().(int32)
		if n == 0 {
			return "keine"
		}
		return fmt.Sprintf("ja (Art %d)", n)
	case 40026: // durchgestrichen
		n, _ := v.Value().(int32)
		if n == 0 {
			return "nein"
		}
		return "ja"
	case 40006: // Größe in Punkt
		if f, ok := v.Value().(float64); ok {
			return fmt.Sprintf("%.1f pt", f)
		}
		return roh()
	}
	if b, ok := v.Value().(bool); ok {
		if b {
			return "ja"
		}
		return "nein"
	}
	return roh()
}

// modeAttrs liest die Schriftmerkmale des fokussierten Textes bzw. Dokuments.
func modeAttrs(root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker, titel string, index int) {
	var ziel *wa.IUIAutomationElement
	var kopf string
	if index == 0 && titel == "" {
		// Ohne Angabe: das Vordergrundfenster. GetFocusedElement stürzt in
		// der 32-Bit-Binary ab (belegt 09.11.2026), deshalb dieser Weg.
		fg := foregroundWindow()
		scanWindows(root, walker, func(w winRef) bool {
			if ziel != nil {
				return true
			}
			if h, _ := w.elem.Get_CurrentNativeWindowHandle(); uintptr(h) == fg {
				w.elem.AddRef()
				ziel = w.elem
				kopf = w.header()
			}
			return true
		})
	} else {
		scanWindows(root, walker, func(w winRef) bool {
			if ziel != nil {
				return true
			}
			passt := false
			if index > 0 {
				passt = w.index == index
			} else {
				passt = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(titel))
			}
			if passt {
				w.elem.AddRef()
				ziel = w.elem
				kopf = w.header()
			}
			return true
		})
	}
	if ziel == nil {
		fmt.Println("Kein Element gefunden. Bitte --pick oder einen Titel angeben.")
		return
	}

	rng := textBereich(ziel)
	if rng == nil {
		// Text steht oft nicht am Fenster selbst, sondern in einem Kind
		// (Terminal: TermControl, Dokumente: RichEdit).
		if kind := findeTextKind(ziel, walker, 10); kind != nil {
			defer kind.Release()
			rng = textBereich(kind)
		}
	}
	if rng == nil {
		if kopf != "" {
			fmt.Println(kopf)
		}
		fmt.Println("Kein TextPattern oder kein Textbereich.")
		return
	}
	defer rng.Release()

	txt := rangeText(rng)
	if strings.TrimSpace(txt) == "" {
		// Keine Auswahl: der Cursor steht, ohne dass etwas markiert ist.
		// Dann auf die umgebende Zeile wachsen - das ist die Frage "ist diese
		// Zeile richtig formatiert", nicht "ist das Dokument einheitlich".
		expandToEnclosingUnit(rng, 3) // TextUnit_Line
		txt = rangeText(rng)
		if strings.TrimSpace(txt) != "" {
			fmt.Println("Hinweis: keine Auswahl, es gilt die Zeile am Cursor.")
		}
	}
	if strings.TrimSpace(txt) == "" {
		// Immer noch leer: ganzer Dokumentbereich.
		tr := ziel
		if kind := findeTextKind(ziel, walker, 10); kind != nil {
			tr = kind
			defer kind.Release()
		}
		if doc := textBereichWahl(tr, false); doc != nil {
			txt = rangeText(doc)
			rng.Release()
			rng = doc
			fmt.Println("Hinweis: keine Auswahl, es gilt der ganze Text.")
		}
	}
	if strings.TrimSpace(txt) == "" {
		fmt.Println("Der Textbereich ist leer.")
		return
	}
	ersteZeile := strings.SplitN(strings.TrimRight(txt, "\r\n"), "\n", 2)[0]
	ersteZeile = strings.TrimRight(ersteZeile, "\r")
	if len(ersteZeile) > 100 {
		ersteZeile = ersteZeile[:100] + "..."
	}
	fmt.Printf("Text: %q\n", ersteZeile)
	fmt.Println("Schrift:")
	for _, a := range schriftAttribute {
		v, hr := rangeAttribut(rng, a.ID)
		if hr != 0 {
			fmt.Printf("  %-16s Fehler 0x%08x\n", a.Name+":", uint32(hr))
			continue
		}
		fmt.Printf("  %-16s %s\n", a.Name+":", beschreibeAttribut(a.ID, v))
		ole.VariantClear(&v)
	}
}
