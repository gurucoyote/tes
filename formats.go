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
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// paraInfo is one paragraph as chen reads it: text start, formatting and
// geometry. It is also the shape of the baseline file.
type paraInfo struct {
	Number int               `json:"number"`
	Text   string            `json:"text"`
	Format map[string]string `json:"format"`
	Box    [4]int            `json:"box"`
}

// baseline is one saved state of a document.
type baseline struct {
	Window     string     `json:"window"`
	Saved      string     `json:"saved"`
	Paragraphs []paraInfo `json:"paragraphs"`
}

// formatOrder keeps the report in a fixed, readable order instead of map order.
var formatOrder = []string{"style", "font", "size", "weight", "italic",
	"underline", "strikethrough", "lineSpacing"}

// saveBaseline writes the paragraphs to a file. Only on an explicit call: a
// baseline that renews itself cannot serve as a reference.
func saveBaseline(path string, header string, paras []paraInfo) error {
	b := baseline{Window: header, Saved: time.Now().Format("2006-01-02 15:04:05"), Paragraphs: paras}
	data, err := json.MarshalIndent(b, "", " ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

// compareBaseline names what differs from a saved state, paragraph by
// paragraph. It reports, it does not judge: whether a difference is wanted is
// the caller's question (decided 11.11.2026).
func compareBaseline(path string, paras []paraInfo) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var old baseline
	if err := json.Unmarshal(raw, &old); err != nil {
		return err
	}
	before := map[int]paraInfo{}
	for _, p := range old.Paragraphs {
		before[p.Number] = p
	}
	after := map[int]paraInfo{}
	for _, p := range paras {
		after[p.Number] = p
	}

	changedFormat, changedText, changedBox, missing, added := 0, 0, 0, 0, 0
	numbers := make([]int, 0, len(after))
	for n := range after {
		numbers = append(numbers, n)
	}
	numsOld := make([]int, 0, len(before))
	for n := range before {
		numsOld = append(numsOld, n)
	}
	// Every paragraph number once: a plain concatenation printed each of them
	// twice and doubled the counts (measured 11.11.2026).
	all := append(append([]int{}, numsOld...), numbers...)
	sort.Ints(all)

	seen := map[int]bool{}
	for _, n := range all {
		if seen[n] {
			continue
		}
		seen[n] = true
		b, hadBefore := before[n]
		a, hasNow := after[n]
		switch {
		case hadBefore && !hasNow:
			missing++
			fmt.Printf("paragraph %d is gone now: %q\n", n, b.Text)
			continue
		case !hadBefore && hasNow:
			added++
			fmt.Printf("paragraph %d is new: %q\n", n, a.Text)
			continue
		}
		var parts []string
		for _, key := range formatOrder {
			if b.Format[key] != a.Format[key] {
				parts = append(parts, fmt.Sprintf("%s %q auf %q", key, b.Format[key], a.Format[key]))
			}
		}
		if len(parts) > 0 {
			changedFormat++
			fmt.Printf("paragraph %d (%q): %s.\n", n, a.Text, strings.Join(parts, ", "))
		}
		if b.Text != a.Text {
			changedText++
			fmt.Printf("paragraph %d: different text, that is no format finding (%q to %q).\n", n, b.Text, a.Text)
		}
		if b.Box != a.Box {
			changedBox++
			fmt.Printf("paragraph %d: different position, before [%d,%d %dx%d], now [%d,%d %dx%d].\n", n,
				b.Box[0], b.Box[1], b.Box[2]-b.Box[0], b.Box[3]-b.Box[1],
				a.Box[0], a.Box[1], a.Box[2]-a.Box[0], a.Box[3]-a.Box[1])
		}
	}
	fmt.Printf("comparison against %s (saved %s): %d paragraphs with different format values, "+
		"%d with different text, %d with a different position, %d missing, %d new.\n",
		path, old.Saved, changedFormat, changedText, changedBox, missing, added)
	return nil
}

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
	title string, index int, jsonOut bool, savePath string, againstPath string) {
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

	var paras []paraInfo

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
		paras = append(paras, paraInfo{Number: i, Text: paragraphText(txt), Format: paragraphFormat(one), Box: box})
		one.Release()
		moved := rangeMove(cur, textUnitParagraph, 1)
		if moved < 1 {
			break
		}
	}

	if savePath != "" {
		if err := saveBaseline(savePath, header, paras); err != nil {
			fmt.Println("cannot write the baseline:", err)
			return
		}
		fmt.Printf("baseline saved: %s (%d paragraphs)\n", savePath, len(paras))
		return
	}
	if againstPath != "" {
		if err := compareBaseline(againstPath, paras); err != nil {
			fmt.Println("cannot compare with the baseline:", err)
		}
		return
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
