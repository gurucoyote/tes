//go:build windows

package main

// Tree diff and focus: only name what changed, instead of repeating the
// whole tree every time. The model is the diffing that agent-browser and
// roderik do for the DOM.

import (
	"fmt"
	"sort"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procGetForeground = user32.NewProc("GetForegroundWindow")
)

// foregroundWindow returns the window the user is working in right now.
func foregroundWindow() uintptr {
	h, _, _ := procGetForeground.Call()
	return h
}

// snapNode is a node in the flat comparison state. The path of child
// indices is the key: between two snapshots taken shortly after each other
// it is stable as long as the structure is not rebuilt.
type snapNode struct {
	path      string
	kind      string
	name      string
	autoID    string
	class     string
	offscreen bool
}

func (n snapNode) signature() string {
	return n.kind + "|" + n.name + "|" + n.autoID + "|" + n.class + "|" + strconv.FormatBool(n.offscreen)
}

// snapshot reads the tree flat.
func snapshot(target *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget) []snapNode {
	var out []snapNode
	var walk func(e *wa.IUIAutomationElement, depth int, path string) bool
	walk = func(e *wa.IUIAutomationElement, depth int, path string) bool {
		if depth > maxDepth || b.over() {
			return false
		}
		child, err := walker.GetFirstChildElement(e)
		if err != nil || child == nil {
			return true
		}
		for i := 1; ; i++ {
			nd, _ := cachedNode(child)
			p := path + "/" + strconv.Itoa(i)
			out = append(out, snapNode{
				path:      p,
				kind:      nd.kind,
				name:      nd.name,
				autoID:    nd.autoID,
				class:     nd.class,
				offscreen: nd.offscreen,
			})
			if !walk(child, depth+1, p) {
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
	walk(target, 1, "")
	return out
}

// diffSnapshots compares two states and prints only the differences.
// Return: number of changes.
func diffSnapshots(old, current []snapNode, stamp string) int {
	previous := make(map[string]snapNode, len(old))
	for _, n := range old {
		previous[n.path] = n
	}
	now := make(map[string]snapNode, len(current))
	for _, n := range current {
		now[n.path] = n
	}

	var added, via, geaendert []string
	for p, n := range now {
		if a, ok := previous[p]; !ok {
			added = append(added, p+": "+describe(n))
		} else if a.signature() != n.signature() {
			geaendert = append(geaendert, p+": "+describe(a)+" -> "+describe(n))
		}
	}
	for p, a := range previous {
		if _, ok := now[p]; !ok {
			via = append(via, p+": "+describe(a))
		}
	}
	sort.Strings(added)
	sort.Strings(via)
	sort.Strings(geaendert)

	total := len(added) + len(via) + len(geaendert)
	if total == 0 {
		return 0
	}
	fmt.Printf("[%s] %d changes\n", stamp, total)
	for _, s := range added {
		fmt.Println("  + " + s)
	}
	for _, s := range via {
		fmt.Println("  - " + s)
	}
	for _, s := range geaendert {
		fmt.Println("  ~ " + s)
	}
	return total
}

func describe(n snapNode) string {
	s := n.kind
	if n.name != "" {
		s += " " + strconv.Quote(n.name)
	}
	if n.offscreen {
		s += " (offscreen)"
	}
	return s
}

// modeWatch keeps a baseline and afterwards reports only changes.
func modeWatch(target *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth, interval, rounds int) {
	// A watch has no end of its own: it runs the rounds it was given, so the
	// snapshot gets nil, the explicit "no limit" (Phase 8).
	before := snapshot(target, walker, maxDepth, nil)
	fmt.Printf("baseline: %d nodes, then only changes every %ds\n\n", len(before), interval)
	total := 0
	for r := 1; r <= rounds; r++ {
		time.Sleep(time.Duration(interval) * time.Second)
		now := snapshot(target, walker, maxDepth, nil)
		stamp := time.Now().Format("15:04:05")
		n := diffSnapshots(before, now, stamp)
		if n > 0 {
			fmt.Println()
		}
		total += n
		before = now
	}
	fmt.Printf("%d rounds, %d changes in total\n", rounds, total)
}

// guiThreadInfo is the part of GUITHREADINFO that we need.
type guiThreadInfo struct {
	cbSize        uint32
	flags         uint32
	hwndActive    uintptr
	hwndFocus     uintptr
	hwndCapture   uintptr
	hwndMenuOwner uintptr
	hwndMoveSize  uintptr
	hwndCaret     uintptr
	rcCaret       struct{ left, top, right, bottom int32 }
}

var (
	procGetGUIThreadInfo = user32.NewProc("GetGUIThreadInfo")
	procGetClassNameW    = user32.NewProc("GetClassNameW")
	procGetWindowThread  = user32.NewProc("GetWindowThreadProcessId")
)

func className(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// modeFocused shows which window the user is working in right now and which
// child element there has the focus. The basis is the Windows foreground
// window, not the UIA focus query: that crashes in the 32-bit build.
func modeFocused(auto *wa.IUIAutomation, root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker) {
	fg := foregroundWindow()
	if fg == 0 {
		fmt.Println("no foreground window")
		return
	}

	// Look for the matching top-level element.
	var matches *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
		if uintptr(hwnd) == fg {
			w.elem.AddRef()
			matches = w.elem
			return false
		}
		return true
	})

	if matches != nil {
		defer matches.Release()
		nd, _ := cachedNode(matches)
		kind, _ := kindLabel(nd.class)
		if kind == "" {
			kind = "Window"
		}
		fmt.Printf("foreground: %s %q pid=%d %s\n", kind, nd.name, nd.pid, processName(nd.pid))
	} else {
		fmt.Printf("foreground: window 0x%x (not found in the tree)\n", fg)
	}

	// Focused child and window class directly from Windows.
	var gti guiThreadInfo
	gti.cbSize = uint32(unsafe.Sizeof(gti))
	ok, _, _ := procGetGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&gti)))
	if ok != 0 && gti.hwndFocus != 0 {
		cls := className(gti.hwndFocus)
		if cls == "" {
			cls = "no class"
		}
		fmt.Printf("focus inside: class %q, window 0x%x\n", cls, gti.hwndFocus)
	}
	fmt.Printf("window handle: 0x%x\n", fg)
}

// focusedElement calls GetFocusedElement directly through the vtable.
func focusedElement(auto *wa.IUIAutomation) (*wa.IUIAutomationElement, uintptr) {
	var e *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(auto.VTable().GetFocusedElement, 1,
		uintptr(unsafe.Pointer(auto)), uintptr(unsafe.Pointer(&e)), 0)
	if hr != 0 {
		return nil, hr
	}
	return e, 0
}

// parentElement calls GetParentElement of the tree walker.
func parentElement(w *wa.IUIAutomationTreeWalker, e *wa.IUIAutomationElement) (*wa.IUIAutomationElement, error) {
	var p *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(w.VTable().GetParentElement, 2,
		uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&p)))
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	return p, nil
}
