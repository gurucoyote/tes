//go:build windows

package main

// Turning a click coordinate into the element that was hit (tes-05w).
//
// The hook only knows the coordinate: it runs inside the input path of every
// program and must not block, and UI Automation can block for seconds on a
// program that is busy. So the coordinate is written down first and resolved
// afterwards, in one pass, on the thread that owns the automation object.
//
// The honest part is the part that matters: if the element cannot be read - the
// window is gone, the point is empty, the program does not answer - the log
// keeps the coordinate and says so. A click that is not understood must not
// look like one that is.

import (
	"errors"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// errNoElement means the point is over nothing UI Automation can name.
var errNoElement = errors.New("no element at that point")

// pointElement is what a click position shows.
type pointElement struct {
	Kind   string
	Name   string
	AutoID string
	Class  string
	PID    int32
	Path   string
	Note   string
}

// elementAtPoint asks UI Automation which element sits at screen pixel x/y.
// The coordinates are the ones the hook reports, which are real screen pixels.
func elementAtPoint(x, y int32) (pointElement, error) {
	var el *wa.IUIAutomationElement
	// ElementFromPoint(THIS, POINT, ELEMENT**): on the 32-bit build POINT is
	// two stack slots, so there are four arguments - Syscall alone carries only
	// three on this platform.
	hr, _, _ := syscall.SyscallN(uiaAuto.VTable().ElementFromPoint, uintptr(unsafe.Pointer(uiaAuto)), uintptr(x), uintptr(y), uintptr(unsafe.Pointer(&el)))
	if hr != 0 {
		return pointElement{}, ole.NewError(hr)
	}
	if el == nil {
		return pointElement{}, errNoElement
	}
	defer el.Release()

	n, err := cachedNode(el)
	if err != nil {
		return pointElement{}, err
	}
	pe := pointElement{
		Kind:   n.kind,
		Name:   n.name,
		AutoID: n.autoID,
		Class:  n.class,
		PID:    n.pid,
	}
	pe.Path = elementPath(el)
	if n.offscreen {
		pe.Note = "element is offscreen"
	}
	return pe, nil
}

// elementPath walks up from the element and joins the names, so a macro step
// can name its target the same way the tree does.
func elementPath(el *wa.IUIAutomationElement) string {
	const maxDepth = 8
	parts := make([]string, 0, maxDepth)
	cur := el
	cur.AddRef()
	// Whatever cur is at the end: a plain "defer cur.Release()" is bound to el
	// here and gave it back twice.
	defer func() { cur.Release() }()
	for range maxDepth {
		n, err := cachedNode(cur)
		if err != nil {
			break
		}
		label := n.kind
		if n.name != "" {
			label += " " + n.name
		}
		parts = append([]string{label}, parts...)
		parent, err := uiaWalker.GetParentElement(cur)
		if err != nil || parent == nil {
			break
		}
		cur.Release()
		cur = parent
	}
	var out strings.Builder
	for i, p := range parts {
		if i > 0 {
			out.WriteString(" > ")
		}
		out.WriteString(p)
	}
	return out.String()
}
