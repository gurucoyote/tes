//go:build windows

package main

// Baum-Diff und Fokus: nur nennen, was sich geändert hat, statt jedes Mal den
// ganzen Baum zu wiederholen. Vorbild ist das Diffing, das agent-browser und
// roderik für den DOM machen.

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

// foregroundWindow liefert das Fenster, in dem der Nutzer gerade arbeitet.
func foregroundWindow() uintptr {
	h, _, _ := procGetForeground.Call()
	return h
}

// snapNode ist ein Knoten im flachen Vergleichsstand. Der Pfad aus
// Kind-Indizes ist der Schlüssel: er ist zwischen zwei Aufnahmen kurz
// hintereinander stabil, solange die Struktur nicht umgebaut wird.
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

// snapshot liest den Baum flach aus.
func snapshot(target *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool) []snapNode {
	var out []snapNode
	var walk func(e *wa.IUIAutomationElement, depth int, path string) bool
	walk = func(e *wa.IUIAutomationElement, depth int, path string) bool {
		if depth > maxDepth || deadline() {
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

// diffSnapshots vergleicht zwei Stände und gibt nur die Unterschiede aus.
// Rückgabe: Anzahl der Änderungen.
func diffSnapshots(old, neu []snapNode, stamp string) int {
	alt := make(map[string]snapNode, len(old))
	for _, n := range old {
		alt[n.path] = n
	}
	jetzt := make(map[string]snapNode, len(neu))
	for _, n := range neu {
		jetzt[n.path] = n
	}

	var hinzu, weg, geaendert []string
	for p, n := range jetzt {
		if a, ok := alt[p]; !ok {
			hinzu = append(hinzu, p+": "+beschreibe(n))
		} else if a.signature() != n.signature() {
			geaendert = append(geaendert, p+": "+beschreibe(a)+" -> "+beschreibe(n))
		}
	}
	for p, a := range alt {
		if _, ok := jetzt[p]; !ok {
			weg = append(weg, p+": "+beschreibe(a))
		}
	}
	sort.Strings(hinzu)
	sort.Strings(weg)
	sort.Strings(geaendert)

	gesamt := len(hinzu) + len(weg) + len(geaendert)
	if gesamt == 0 {
		return 0
	}
	fmt.Printf("[%s] %d Änderungen\n", stamp, gesamt)
	for _, s := range hinzu {
		fmt.Println("  + " + s)
	}
	for _, s := range weg {
		fmt.Println("  - " + s)
	}
	for _, s := range geaendert {
		fmt.Println("  ~ " + s)
	}
	return gesamt
}

func beschreibe(n snapNode) string {
	s := n.kind
	if n.name != "" {
		s += " " + strconv.Quote(n.name)
	}
	if n.offscreen {
		s += " (offscreen)"
	}
	return s
}

// modeWatch hält einen Ausgangsstand und meldet danach nur Änderungen.
func modeWatch(target *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth, interval, rounds int) {
	deadline := func() bool { return false }
	vorher := snapshot(target, walker, maxDepth, deadline)
	fmt.Printf("Ausgangsstand: %d Knoten, danach alle %ds nur Änderungen\n\n", len(vorher), interval)
	gesamt := 0
	for r := 1; r <= rounds; r++ {
		time.Sleep(time.Duration(interval) * time.Second)
		jetzt := snapshot(target, walker, maxDepth, deadline)
		stamp := time.Now().Format("15:04:05")
		n := diffSnapshots(vorher, jetzt, stamp)
		if n > 0 {
			fmt.Println()
		}
		gesamt += n
		vorher = jetzt
	}
	fmt.Printf("%d Runden, %d Änderungen insgesamt\n", rounds, gesamt)
}

// guiThreadInfo ist der Ausschnitt von GUITHREADINFO, den wir brauchen.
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

// modeFocused zeigt, in welchem Fenster der Nutzer gerade arbeitet, und welches
// Kindelement dort den Fokus hat. Grundlage ist das Vordergrundfenster von
// Windows, nicht die UIA-Fokusabfrage: die stürzt in der 32-Bit-Fassung ab.
func modeFocused(auto *wa.IUIAutomation, root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker) {
	fg := foregroundWindow()
	if fg == 0 {
		fmt.Println("kein Vordergrundfenster")
		return
	}

	// Das passende Top-Level-Element suchen.
	var treffer *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
		if uintptr(hwnd) == fg {
			w.elem.AddRef()
			treffer = w.elem
			return false
		}
		return true
	})

	if treffer != nil {
		defer treffer.Release()
		nd, _ := cachedNode(treffer)
		kind, _ := kindLabel(nd.class)
		if kind == "" {
			kind = "Fenster"
		}
		fmt.Printf("Vordergrund: %s %q pid=%d %s\n", kind, nd.name, nd.pid, processName(nd.pid))
	} else {
		fmt.Printf("Vordergrund: Fenster 0x%x (nicht im Baum gefunden)\n", fg)
	}

	// Fokussiertes Kind und Fensterklasse direkt von Windows.
	var gti guiThreadInfo
	gti.cbSize = uint32(unsafe.Sizeof(gti))
	ok, _, _ := procGetGUIThreadInfo.Call(0, uintptr(unsafe.Pointer(&gti)))
	if ok != 0 && gti.hwndFocus != 0 {
		cls := className(gti.hwndFocus)
		if cls == "" {
			cls = "ohne Klasse"
		}
		fmt.Printf("Fokus darin: Klasse %q, Fenster 0x%x\n", cls, gti.hwndFocus)
	}
	fmt.Printf("Fensterhandle: 0x%x\n", fg)
}

// focusedElement ruft GetFocusedElement direkt über den Vtable auf.
func focusedElement(auto *wa.IUIAutomation) (*wa.IUIAutomationElement, uintptr) {
	var e *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(auto.VTable().GetFocusedElement, 1,
		uintptr(unsafe.Pointer(auto)), uintptr(unsafe.Pointer(&e)), 0)
	if hr != 0 {
		return nil, hr
	}
	return e, 0
}

// parentElement ruft GetParentElement des TreeWalkers auf.
func parentElement(w *wa.IUIAutomationTreeWalker, e *wa.IUIAutomationElement) (*wa.IUIAutomationElement, error) {
	var p *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(w.VTable().GetParentElement, 2,
		uintptr(unsafe.Pointer(w)), uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&p)))
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	return p, nil
}
