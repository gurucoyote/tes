//go:build windows

package main

// Paragraph formatting from the TextPattern. The text range is grown to the
// enclosing paragraph and its features are read one by one. This is the
// measuring side only: whether two documents are formatted alike stays the
// caller's question (decided 11.11.2026).
//
// Order of the methods from uiautomationclient.idl, IUIAutomationTextRange:
// Clone 0, Compare 1, CompareEndpoints 2, ExpandToEnclosingUnit 3,
// FindAttribute 4, FindText 5, GetAttributeValue 6, GetBoundingRectangles 7,
// GetEnclosingElement 8, GetText 9, Move 10, MoveEndpointByUnit 11.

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

const (
	textUnitParagraph = 4
	textUnitDocument  = 6
	maxParagraphs     = 800
)

// rangeMove moves the range by whole units and returns the reached position.
// Move(unit, count, *int).
func rangeMove(r *ole.IUnknown, unit int32, count int32) int32 {
	vtbl := *(*uintptr)(unsafe.Pointer(r))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+10)*unsafe.Sizeof(uintptr(0))))
	var moved int32
	syscall.Syscall6(fn, 4,
		uintptr(unsafe.Pointer(r)),
		uintptr(unit),
		uintptr(count),
		uintptr(unsafe.Pointer(&moved)), 0, 0)
	return moved
}

// safeArray is the 1-dimensional SAFEARRAY as the automation API hands it out.
type safeArray struct {
	Dims       uint16
	Features   uint16
	ElemSize   uint32
	Locks      uint32
	Data       uintptr
	Count      uint32
	LowerBound int32
}

// rangeRects returns the bounding rectangles of a range, four doubles per line
// (left, top, right, bottom). Alignment and indents are not text attributes in
// Word (measured 11.11.2026: unchanged over left, centered and right
// paragraphs), so the geometry is the way to see them.
func rangeRects(r *ole.IUnknown) []float64 {
	vtbl := *(*uintptr)(unsafe.Pointer(r))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+7)*unsafe.Sizeof(uintptr(0))))
	var sa *safeArray
	hr, _, _ := syscall.Syscall(fn, 2,
		uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(&sa)), 0)
	if hr != 0 || sa == nil || sa.Count == 0 || sa.Data == 0 {
		return nil
	}
	out := make([]float64, sa.Count)
	src := unsafe.Slice((*float64)(unsafe.Pointer(sa.Data)), sa.Count)
	copy(out, src)
	return out
}

// rangeBox summarises a range as one box. Each rectangle from
// GetBoundingRectangles is left, top, width, height - not right and bottom
// (measured 11.11.2026).
func rangeBox(r *ole.IUnknown) (float64, float64, float64, float64, bool) {
	rects := rangeRects(r)
	if len(rects) < 4 {
		return 0, 0, 0, 0, false
	}
	left, top, width := rects[0], rects[1], rects[2]
	right, bottom := left+width, top+rects[3]
	for i := 4; i+3 < len(rects); i += 4 {
		if rects[i] < left {
			left = rects[i]
		}
		if rects[i+1] < top {
			top = rects[i+1]
		}
		if rects[i]+rects[i+2] > right {
			right = rects[i] + rects[i+2]
		}
		if rects[i+1]+rects[i+3] > bottom {
			bottom = rects[i+1] + rects[i+3]
		}
	}
	return left, top, right, bottom, true
}

// rangeClone copies a range, so the original can stay at its place.
func rangeClone(r *ole.IUnknown) *ole.IUnknown {
	vtbl := *(*uintptr)(unsafe.Pointer(r))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+0)*unsafe.Sizeof(uintptr(0))))
	var out *ole.IUnknown
	hr, _, _ := syscall.Syscall(fn, 2,
		uintptr(unsafe.Pointer(r)), uintptr(unsafe.Pointer(&out)), 0)
	if hr != 0 || out == nil {
		return nil
	}
	return out
}

// paragraphText shortens a paragraph for the report: one line, at most 60
// characters, so the reader hears a label instead of a wall of text.
func paragraphText(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(s)
	if len(s) > 60 {
		s = s[:60] + "..."
	}
	return s
}

// paragraphAttributes is what a paragraph carries beyond the font: the name of
// the format template and the line spacing, both read from the text range
// (measured 11.11.2026: 40033 gives "Überschrift 1", 40040 gives "Einfach").
var paragraphAttributes = append(append([]struct {
	ID   int32
	Name string
}{}, fontAttributes...),
	struct {
		ID   int32
		Name string
	}{40033, "style"},
	struct {
		ID   int32
		Name string
	}{40040, "lineSpacing"},
)

// paragraphFormat reads the font features of one paragraph.
func paragraphFormat(r *ole.IUnknown) map[string]string {
	out := map[string]string{}
	for _, a := range paragraphAttributes {
		v, hr := rangeAttribut(r, a.ID)
		if hr != 0 {
			out[a.Name] = ""
			continue
		}
		out[a.Name] = describeAttribute(a.ID, v)
		ole.VariantClear(&v)
	}
	return out
}

// modeFormats lists every paragraph with its formatting.
func modeFormats(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, jsonOut bool) {
	kind, header := findTargetWindow(root, walker, title, index)
	if kind == nil {
		fmt.Println("no element found. Use --pick or give a title.")
		return
	}
	defer kind.Release()

	doc := textRangeSelection(kind, false)
	if doc == nil {
		fmt.Println("no TextPattern or no document range.")
		return
	}
	defer doc.Release()

	type para struct {
		Number int               `json:"number"`
		Text   string            `json:"text"`
		Format map[string]string `json:"format"`
		Box    [4]int            `json:"box"`
	}
	var paras []para

	cur := rangeClone(doc)
	if cur == nil {
		fmt.Println("cannot copy the document range.")
		return
	}
	defer cur.Release()
	// First to the very beginning, then collapse into the first paragraph: from
	// a document-wide range a move by paragraphs would jump to the end.
	rangeMove(cur, textUnitDocument, 0)
	rangeMove(cur, textUnitParagraph, 0)

	for i := 1; i <= maxParagraphs; i++ {
		one := rangeClone(cur)
		if one == nil {
			break
		}
		expandToEnclosingUnit(one, textUnitParagraph)
		txt := rangeText(one)
		// Empty paragraphs are part of the document and get their own line;
		// the walk ends when the range cannot move any further.
		if len(txt) == 0 && i > 1 {
			one.Release()
			break
		}
		var box [4]int
		if l, t, r, b, ok := rangeBox(one); ok {
			box = [4]int{int(l), int(t), int(r), int(b)}
		}
		paras = append(paras, para{Number: i, Text: paragraphText(txt), Format: paragraphFormat(one), Box: box})
		one.Release()
		moved := rangeMove(cur, textUnitParagraph, 1)
		if moved < 1 {
			break
		}
	}

	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(map[string]any{"window": header, "paragraphs": paras}); err != nil {
			fmt.Println("json error:", err)
		}
		return
	}
	fmt.Printf("%s\n%d paragraphs\n", header, len(paras))
	for _, p := range paras {
		fmt.Printf("%d. %q [%d,%d %dx%d]\n", p.Number, p.Text,
			p.Box[0], p.Box[1], p.Box[2]-p.Box[0], p.Box[3]-p.Box[1])
		fmt.Printf("   %s, %s, weight %s, italic %s, underline %s, style %s, line spacing %s\n",
			p.Format["font"], p.Format["size"], p.Format["weight"],
			p.Format["italic"], p.Format["underline"], p.Format["style"], p.Format["lineSpacing"])
	}
}

// modeDumpAttributes asks the text range for every attribute id in a range and
// prints what comes back, including the refusal. Diagnostic only: it answers
// the question which values a program even offers (measured 11.11.2026).
func modeDumpAttributes(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, paragraph int) {
	kind, header := findTargetWindow(root, walker, title, index)
	if kind == nil {
		fmt.Println("no element found. Use --pick or give a title.")
		return
	}
	defer kind.Release()

	rng := textRange(kind)
	if rng == nil {
		if k := findTextKind(kind, walker, 10); k != nil {
			defer k.Release()
			rng = textRange(k)
		}
	}
	if rng == nil {
		fmt.Println("no TextPattern or no text range.")
		return
	}
	defer rng.Release()
	// Jump to the asked paragraph: the dump is used to find out which
	// attribute carries which value, and an empty paragraph inherits its
	// neighbour's formatting.
	rangeMove(rng, textUnitDocument, 0)
	rangeMove(rng, textUnitParagraph, 0)
	for i := 1; i < paragraph; i++ {
		if rangeMove(rng, textUnitParagraph, 1) < 1 {
			break
		}
	}
	expandToEnclosingUnit(rng, textUnitParagraph)
	fmt.Printf("%s\nparagraph %d: %q\n", header, paragraph, paragraphText(rangeText(rng)))
	for id := int32(40001); id <= 40040; id++ {
		v, hr := rangeAttribut(rng, id)
		if hr != 0 {
			fmt.Printf("  %d: unsupported (0x%08x)\n", id, uint32(hr))
			continue
		}
		fmt.Printf("  %d: %s\n", id, describeAttribute(id, v))
		ole.VariantClear(&v)
	}
}

// findTargetWindow returns the text element to read: the window named by title
// or index, or the foreground window when both are empty.
func findTargetWindow(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int) (*wa.IUIAutomationElement, string) {
	var win *wa.IUIAutomationElement
	var header string
	fg := foregroundWindow()
	scanWindows(root, walker, func(w winRef) bool {
		if win != nil {
			return true
		}
		hit := false
		if index > 0 {
			hit = w.index == index
		} else if title != "" {
			hit = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
		} else if h, _ := w.elem.Get_CurrentNativeWindowHandle(); uintptr(h) == fg {
			hit = true
		}
		if hit {
			// The scan releases its element after the callback, so take a
			// reference before walking below (crash 0xc0000005, measured
			// 11.11.2026).
			w.elem.AddRef()
			win = w.elem
			header = w.header()
		}
		return true
	})
	if win == nil {
		return nil, ""
	}
	kind := findTextKind(win, walker, 12)
	if kind == nil {
		return win, header
	}
	win.Release()
	return kind, header
}
