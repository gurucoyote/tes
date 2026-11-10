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
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// Attributkennungen aus der IDL.
var fontAttributes = []struct {
	ID   int32
	Name string
}{
	{40005, "font"},
	{40006, "size"},
	{40007, "weight"},
	{40014, "italic"},
	{40016, "subscript"},
	{40017, "superscript"},
	{40026, "strikethrough"},
	{40030, "underline"},
}

// findeTextKind sucht das erste Kindelement mit TextPattern.
func findTextKind(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int) *wa.IUIAutomationElement {
	var matches *wa.IUIAutomationElement
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth || matches != nil {
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			if _, state, _ := textOfElement(child); state == textKnown {
				child.AddRef()
				matches = child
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
	return matches
}

// textBereich liefert die aktuelle Auswahl, sonst den ganzen Dokumentbereich.
// TextPattern-Methoden: RangeFromPoint 0, RangeFromChild 1, GetSelection 2,
// GetVisibleRanges 3, DocumentRange 4. Bereichsliste: get_Length 3,
// GetElement 4.
func textRange(e *wa.IUIAutomationElement) *ole.IUnknown {
	return textRangeSelection(e, true)
}

// textBereichWahl mit auswahl=false liefert immer den ganzen Dokumentbereich.
func textRangeSelection(e *wa.IUIAutomationElement, selection bool) *ole.IUnknown {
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
	var list *ole.IUnknown
	if selection {
		hr, _, _ = syscall.Syscall(methode(2), 2,
			uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&list)), 0)
		if hr == 0 && list != nil {
			lvtbl := *(*uintptr)(unsafe.Pointer(list))
			countMethod := *(*uintptr)(unsafe.Pointer(lvtbl + 3*unsafe.Sizeof(uintptr(0))))
			var count int32
			syscall.Syscall(countMethod, 2,
				uintptr(unsafe.Pointer(list)), uintptr(unsafe.Pointer(&count)), 0)
			if count > 0 {
				elementMethode := *(*uintptr)(unsafe.Pointer(lvtbl + 4*unsafe.Sizeof(uintptr(0))))
				var rng *ole.IUnknown
				hr, _, _ = syscall.Syscall6(elementMethode, 3,
					uintptr(unsafe.Pointer(list)), 0,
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
func describeAttribute(id int32, v ole.VARIANT) string {
	roh := func() string {
		switch v.VT {
		case ole.VT_EMPTY, ole.VT_NULL:
			return "not set"
		case ole.VT_UNKNOWN:
			return "mixed"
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
			return fmt.Sprintf("bold (%d)", n)
		case n >= 400:
			return fmt.Sprintf("normal (%d)", n)
		default:
			return fmt.Sprintf("thin (%d)", n)
		}
	case 40030: // Underline
		n, _ := v.Value().(int32)
		if n == 0 {
			return "none"
		}
		return fmt.Sprintf("yes (kind %d)", n)
	case 40026: // durchgestrichen
		n, _ := v.Value().(int32)
		if n == 0 {
			return "no"
		}
		return "yes"
	case 40006: // Größe in Punkt
		if f, ok := v.Value().(float64); ok {
			return fmt.Sprintf("%.1f pt", f)
		}
		return roh()
	}
	if b, ok := v.Value().(bool); ok {
		if b {
			return "yes"
		}
		return "no"
	}
	return roh()
}

// modeAttrs liest die Schriftmerkmale des fokussierten Textes bzw. Dokuments.
func modeAttrs(root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker, title string, index int, jsonOut bool) {
	var target *wa.IUIAutomationElement
	var header string
	if index == 0 && title == "" {
		// Ohne Angabe: das Vordergrundfenster. GetFocusedElement stürzt in
		// der 32-Bit-Binary ab (belegt 09.11.2026), deshalb dieser Weg.
		fg := foregroundWindow()
		scanWindows(root, walker, func(w winRef) bool {
			if target != nil {
				return true
			}
			if h, _ := w.elem.Get_CurrentNativeWindowHandle(); uintptr(h) == fg {
				w.elem.AddRef()
				target = w.elem
				header = w.header()
			}
			return true
		})
	} else {
		scanWindows(root, walker, func(w winRef) bool {
			if target != nil {
				return true
			}
			passt := false
			if index > 0 {
				passt = w.index == index
			} else {
				passt = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
			}
			if passt {
				w.elem.AddRef()
				target = w.elem
				header = w.header()
			}
			return true
		})
	}
	if target == nil {
		fmt.Println("no element found. Use --pick or give a title.")
		return
	}

	rng := textRange(target)
	if rng == nil {
		// Text steht oft nicht am Fenster selbst, sondern in einem Kind
		// (Terminal: TermControl, Dokumente: RichEdit).
		if kind := findTextKind(target, walker, 10); kind != nil {
			defer kind.Release()
			rng = textRange(kind)
		}
	}
	if rng == nil {
		if header != "" {
			fmt.Println(header)
		}
		fmt.Println("no TextPattern or no text range.")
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
			fmt.Println("note: no selection, using the line at the cursor.")
		}
	}
	if strings.TrimSpace(txt) == "" {
		// Immer noch leer: ganzer Dokumentbereich.
		tr := target
		if kind := findTextKind(target, walker, 10); kind != nil {
			tr = kind
			defer kind.Release()
		}
		if doc := textRangeSelection(tr, false); doc != nil {
			txt = rangeText(doc)
			rng.Release()
			rng = doc
			fmt.Println("note: no selection, using the whole text.")
		}
	}
	if strings.TrimSpace(txt) == "" {
		fmt.Println("the text range is empty.")
		return
	}
	firstLine := strings.SplitN(strings.TrimRight(txt, "\r\n"), "\n", 2)[0]
	firstLine = strings.TrimRight(firstLine, "\r")
	if len(firstLine) > 100 {
		firstLine = firstLine[:100] + "..."
	}
	if jsonOut {
		attrs := map[string]string{}
		for _, a := range fontAttributes {
			v, hr := rangeAttribut(rng, a.ID)
			if hr != 0 {
				attrs[a.Name] = fmt.Sprintf("error 0x%08x", uint32(hr))
				continue
			}
			attrs[a.Name] = describeAttribute(a.ID, v)
			ole.VariantClear(&v)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(map[string]any{"window": header, "text": firstLine, "font": attrs}); err != nil {
			fmt.Println("json error:", err)
		}
		return
	}
	fmt.Printf("text: %q\n", firstLine)
	fmt.Println("font attributes:")
	for _, a := range fontAttributes {
		v, hr := rangeAttribut(rng, a.ID)
		if hr != 0 {
			fmt.Printf("  %-16s error 0x%08x\n", a.Name+":", uint32(hr))
			continue
		}
		fmt.Printf("  %-16s %s\n", a.Name+":", describeAttribute(a.ID, v))
		ole.VariantClear(&v)
	}
}
