//go:build windows

package main

// TextPattern-Pfad: der Text von Terminals und Dokumenten steht nicht im Baum.
// Er kommt über IUIAutomationTextPattern -> DocumentRange -> GetText.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

var (
	IID_IUIAutomationTextPattern = &ole.GUID{0x32eba289, 0x3583, 0x42c9, [8]byte{0x9c, 0x59, 0x3b, 0x6d, 0x9a, 0x1e, 0x9b, 0x6a}}
	// IUIAutomationTextPattern: RangeFromPoint, RangeFromChild, GetSelection,
	// GetVisibleRanges, get_DocumentRange, get_SupportedTextSelection
	// IUIAutomationTextRange: Clone, Compare, CompareEndpoints,
	// ExpandToEnclosingUnit, FindAttribute, FindText, GetAttributeValue,
	// GetBoundingRectangles, GetEnclosingElement, GetText
)

type textPatternVtbl struct {
	ole.IUnknownVtbl
	RangeFromPoint            uintptr
	RangeFromChild            uintptr
	GetSelection              uintptr
	GetVisibleRanges          uintptr
	GetDocumentRange          uintptr
	GetSupportedTextSelection uintptr
}

type textRangeVtbl struct {
	ole.IUnknownVtbl
	Clone                 uintptr
	Compare               uintptr
	CompareEndpoints      uintptr
	ExpandToEnclosingUnit uintptr
	FindAttribute         uintptr
	FindText              uintptr
	GetAttributeValue     uintptr
	GetBoundingRectangles uintptr
	GetEnclosingElement   uintptr
	GetText               uintptr
}

// textPatternState sagt, ob ein Element Text anbietet (Known), nicht anbietet
// (Absent) oder ob die Abfrage gescheitert ist (Unknown). Die drei Fälle
// werden nicht auf zwei zusammengedrückt.
type textPatternState int

const (
	textUnknown textPatternState = iota
	textAbsent
	textKnown
)

// currentPattern ruft GetCurrentPattern direkt auf, damit rohe HRESULTs
// sichtbar bleiben: "Muster nicht vorhanden" und "Lesen gescheitert" sind
// zwei verschiedene Antworten und dürfen nicht zusammenfallen.
func currentPattern(e *wa.IUIAutomationElement, id wa.PATTERNID) (*ole.IUnknown, uintptr) {
	var p *ole.IUnknown
	hr, _, _ := syscall.Syscall(e.VTable().GetCurrentPattern, 3,
		uintptr(unsafe.Pointer(e)), uintptr(id), uintptr(unsafe.Pointer(&p)))
	if hr != 0 {
		return nil, hr
	}
	return p, 0
}

func unhide(hr uintptr) int32 { return int32(hr) }

func textOfElement(e *wa.IUIAutomationElement) (string, textPatternState, int32) {
	p, hr := currentPattern(e, wa.PATTERNID(wa.UIA_TextPatternId))
	if hr == 0 && p == nil {
		// S_OK mit leerem Zeiger ist die Antwort "hat kein TextPattern" -
		// belegt am 09.11.2026 an XAML-Elementen (Tab, List, TabItem, Pane).
		// Das ist Absent, nicht Unknown.
		return "", textAbsent, 0
	}
	if hr != 0 {
		// UIA_E_ELEMENTNOTAVAILABLE und E_FAIL heißen: der Anbieter hat
		// geantwortet und hat kein TextPattern. Alles andere ist Unknown.
		switch int32(hr) {
		case -2147220991, -2147467259, -2147024891: // 0x80040201, 0x80004005, 0x80070005
			return "", textAbsent, int32(hr)
		}
		return "", textUnknown, int32(hr)
	}
	defer p.Release()
	if p.RawVTable == nil {
		fmt.Fprintf(os.Stderr, "debug: GetCurrentPattern returned a pointer without a vtable\n")
		return "", textUnknown, -3
	}

	q, err := p.QueryInterface(IID_IUIAutomationTextPattern)
	if err != nil {
		return "", textUnknown, -2
	}
	defer q.Release()

	tp := (*textPatternVtbl)(unsafe.Pointer(q.RawVTable))
	var rng *ole.IUnknown
	hr, _, _ = syscall.Syscall(tp.GetDocumentRange, 2,
		uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&rng)), 0)
	if hr != 0 || rng == nil {
		return "", textUnknown, unhide(hr)
	}
	defer rng.Release()

	tr := (*textRangeVtbl)(unsafe.Pointer(rng.RawVTable))
	var b *uint16
	hr, _, _ = syscall.Syscall(tr.GetText, 3,
		uintptr(unsafe.Pointer(rng)),
		^uintptr(0), // maxLength = -1: alles
		uintptr(unsafe.Pointer(&b)))
	if hr != 0 {
		return "", textUnknown, unhide(hr)
	}
	if b == nil {
		return "", textKnown, 0
	}
	s := ole.BstrToString(b)
	ole.SysFreeString((*int16)(unsafe.Pointer(b)))
	return s, textKnown, 0
}

// dumpText geht den Baum ab und gibt fuer jeden Knoten mit TextPattern den
// Text aus. Abbruch bei Zeitgrenze, mit ehrlicher Marke.
func dumpText(target *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, maxDepth int, deadline func() bool) {
	var walk func(e *wa.IUIAutomationElement, depth int) bool
	walk = func(e *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth || deadline() {
			return false
		}
		child, err := walker.GetFirstChildElement(e)
		if err != nil || child == nil {
			return true
		}
		for {
			nd, _ := cachedNode(child)
			txt, state, code := textOfElement(child)
			switch state {
			case textKnown:
				nodes++
				fmt.Printf("%s%s\n", indent(depth), nd.line())
				fmt.Printf("%sTextPattern: %d characters, HRESULT 0x%08x\n", indent(depth+1), len(txt), uint32(code))
				for _, line := range splitLines(txt, 60) {
					fmt.Printf("%s| %s\n", indent(depth+1), line)
				}
			case textAbsent:
				kAbsent++
				if enc := encodingNote(child); enc != "" {
					fmt.Printf("%s%s  [no TextPattern, HRESULT 0x%08x]%s\n", indent(depth), nd.line(), uint32(code), enc)
				}
			case textUnknown:
				kUnknown++
				fmt.Printf("%s%s  [TextPattern query FAILED, HRESULT 0x%08x - Unknown, not Absent]\n", indent(depth), nd.line(), uint32(code))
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
	walk(target, 1)
	fmt.Printf("\ntextPattern: %d nodes with text (known), %d without the pattern (absent), %d query failed (unknown)\n", nodes, kAbsent, kUnknown)
}

func indent(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "  "
	}
	return s
}

func splitLines(s string, max int) []string {
	// Zeilenenden können CRLF, LF oder nur CR sein. Zieht man nur auf \n,
	// kleben CR-getrennte Zeilen zusammen (belegt 2026-11-09 an RichEdit).
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			out = append(out, cur.String())
			cur.Reset()
		case '\n':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	out = append(out, cur.String())
	if len(out) > max {
		out = append(out[:max], fmt.Sprintf("... %d Zeilen mehr", len(out)-max))
	}
	return out
}
