//go:build windows

package main

// Font format from the TextPattern. That is the way NVDA goes for Word and
// browsers: do not describe the element, but the text range, and query its
// features one by one (GetAttributeValue per attribute).
//
// Order of the methods from uiautomationclient.idl, IUIAutomationTextRange:
// Clone, Compare, CompareEndpoints, ExpandToEnclosingUnit, FindAttribute,
// FindText, GetAttributeValue, GetBoundingRectangles, GetEnclosingElement,
// GetText.
//
// What is read is the current selection; if there is none, the whole document
// range.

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

// Attribute IDs from the IDL.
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
	// Absatz-Attribute (chen-1v2). Die Nummern stehen so in der
	// UIAutomationClient.idl; nachgeprueft am 13.11.2026 gegen die bereits
	// benutzten Werte (40014 italic, 40026 strikethrough, 40030 underline).
	{40009, "alignment"},
	{40010, "indentFirstLine"},
	{40011, "indentLeading"},
	{40012, "indentTrailing"},
}

// findTextKind searches for the first child element with TextPattern.
func findTextKind(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int) *wa.IUIAutomationElement {
	var matches *wa.IUIAutomationElement
	bestLen := -1
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		// Too deep ends this branch only; the search continues with the next
		// sibling (see findElementByNameFull, fixed 10.11.2026).
		if depth > maxDepth {
			return true
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			// Not the first hit wins, but the biggest: Word's window exposes
			// text in the ribbon search box while the document body carries the
			// text that was marked. Taking the first hit gave an empty range
			// (measured 11.11.2026).
			if t, state, _ := textOfElement(child); state == textKnown {
				if len(t) > bestLen {
					if matches != nil {
						matches.Release()
					}
					child.AddRef()
					matches = child
					bestLen = len(t)
				}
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

// textRange returns the current selection, otherwise the whole document range.
// TextPattern methods: RangeFromPoint 0, RangeFromChild 1, GetSelection 2,
// GetVisibleRanges 3, DocumentRange 4. Range list: get_Length 3,
// GetElement 4.
func textRange(e *wa.IUIAutomationElement) *ole.IUnknown {
	return textRangeSelection(e, true)
}

// textRangeSelection with selection=false always returns the whole document
// range.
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
	method := func(i int) uintptr {
		return *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+i)*unsafe.Sizeof(uintptr(0))))
	}
	var list *ole.IUnknown
	if selection {
		hr, _, _ = syscall.Syscall(method(2), 2,
			uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&list)), 0)
		if hr == 0 && list != nil {
			lvtbl := *(*uintptr)(unsafe.Pointer(list))
			countMethod := *(*uintptr)(unsafe.Pointer(lvtbl + 3*unsafe.Sizeof(uintptr(0))))
			var count int32
			syscall.Syscall(countMethod, 2,
				uintptr(unsafe.Pointer(list)), uintptr(unsafe.Pointer(&count)), 0)
			if count > 0 {
				elementMethod := *(*uintptr)(unsafe.Pointer(lvtbl + 4*unsafe.Sizeof(uintptr(0))))
				var rng *ole.IUnknown
				hr, _, _ = syscall.Syscall6(elementMethod, 3,
					uintptr(unsafe.Pointer(list)), 0,
					uintptr(unsafe.Pointer(&rng)), 0, 0, 0)
				if hr == 0 && rng != nil {
					return rng
				}
			}
		}
	}
	var rng *ole.IUnknown
	hr, _, _ = syscall.Syscall(method(4), 2,
		uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&rng)), 0)
	if hr != 0 || rng == nil {
		return nil
	}
	return rng
}

// rangeAttribut is only there for the vtable arithmetic; the fields before it
// count.
func rangeAttribut(e *ole.IUnknown, attrID int32) (ole.VARIANT, uintptr) {
	var v ole.VARIANT
	vtbl := *(*uintptr)(unsafe.Pointer(e))
	// IUnknown 3 + GetAttributeValue at position 6
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+6)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.Syscall(fn, 3,
		uintptr(unsafe.Pointer(e)),
		uintptr(attrID),
		uintptr(unsafe.Pointer(&v)))
	return v, hr
}

// expandToEnclosingUnit grows the range to the enclosing unit.
// TextUnit: character 0, format 1, word 2, line 3, paragraph 4, page 5,
// document 6.
func expandToEnclosingUnit(r *ole.IUnknown, unit int32) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(r))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+3)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.Syscall(fn, 2, uintptr(unsafe.Pointer(r)), uintptr(unit), 0)
	return hr
}

// rangeText returns the text of a range (method GetText, position 9).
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

// describeAttribute turns a VARIANT into a readable statement.
func describeAttribute(id int32, v ole.VARIANT) string {
	raw := func() string {
		switch v.VT {
		case ole.VT_EMPTY, ole.VT_NULL:
			return "not set"
		case ole.VT_UNKNOWN:
			return "mixed"
		}
		return fmt.Sprint(v.Value())
	}
	switch id {
	case 40007: // weight
		n, ok := v.Value().(int32)
		if !ok {
			return raw()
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
	case 40026: // strikethrough
		n, _ := v.Value().(int32)
		if n == 0 {
			return "no"
		}
		return "yes"
	case 40009: // HorizontalTextAlignment
		n, ok := v.Value().(int32)
		if !ok {
			return raw()
		}
		switch n {
		case 0:
			return "left"
		case 1:
			return "centered"
		case 2:
			return "right"
		case 3:
			return "justified"
		default:
			return fmt.Sprintf("alignment %d", n)
		}
	case 40010, 40011, 40012: // Einzuege in Punkten
		if f, ok := v.Value().(float64); ok {
			return fmt.Sprintf("%.1f pt", f)
		}
		return raw()
	case 40006: // size in points
		if f, ok := v.Value().(float64); ok {
			return fmt.Sprintf("%.1f pt", f)
		}
		return raw()
	}
	if b, ok := v.Value().(bool); ok {
		if b {
			return "yes"
		}
		return "no"
	}
	return raw()
}

// modeAttrs reads the font features of the focused text or document.
func modeAttrs(root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker, title string, index int, jsonOut bool) {
	var target *wa.IUIAutomationElement
	var header string
	if index == 0 && title == "" {
		// Without an argument: the foreground window. GetFocusedElement crashes
		// in the 32-bit binary (proven 09.11.2026), hence this way.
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
			hit := false
			if index > 0 {
				hit = w.index == index
			} else {
				hit = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
			}
			if hit {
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
		// Text often is not on the window itself, but in a child
		// (terminal: TermControl, documents: RichEdit).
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
		// No selection: the cursor stands without anything being marked.
		// Then grow to the enclosing line - that is the question "is this
		// line formatted correctly", not "is the document uniform".
		expandToEnclosingUnit(rng, 3) // TextUnit_Line
		txt = rangeText(rng)
		if strings.TrimSpace(txt) != "" {
			fmt.Println("note: no selection, using the line at the cursor.")
		}
	}
	if strings.TrimSpace(txt) == "" {
		// Still empty: whole document range.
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
