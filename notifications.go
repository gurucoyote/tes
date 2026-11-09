//go:build windows

package main

// Fenster erkennen und einordnen: Prozessname, Art (Dialog, Tooltip, Toast,
// Terminal, Browser) und gezieltes Auslesen eines Fensters.
//
// Hintergrund: Dialoge, Tooltips und Toasts sind für NVDA teils gar nicht
// erreichbar (Toasts sind nicht fokussierbar, siehe symptome.md). Über den
// UIA-Baum sind sie lesbar, weil sie normale Fenster mit normalen Elementen
// sind. Deshalb dieses Werkzeug statt einer NVDA-Erweiterung.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

// processName liefert den Dateinamen des Prozesses zu einer PID.
func processName(pid int32) string {
	const PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
	h, _, _ := procOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
	if h == 0 {
		return "?"
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 600)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(h, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return "?"
	}
	full := syscall.UTF16ToString(buf[:size])
	if i := strings.LastIndexAny(full, "\\/"); i >= 0 {
		return full[i+1:]
	}
	return full
}

// kindLabel ordnet eine Fensterklasse ein. Der zweite Wert sagt, ob das Fenster
// ein Kandidat für "etwas, was NVDA nicht oder schlecht erreicht" ist.
func kindLabel(class string) (string, bool) {
	switch class {
	case "#32770":
		return "Dialog", true
	case "tooltips_class32":
		return "Tooltip-Fenster", true
	case "Windows.UI.Core.CoreWindow":
		return "Toast/Benachrichtigung", true
	case "Xaml_WindowedPopupClass", "Microsoft.UI.Content.PopupWindowSiteBridge":
		return "Popup/Flyout", true
	case "Windows.UI.Composition.DesktopWindowContentBridge":
		return "XAML-Overlay", false
	case "CASCADIA_HOSTING_WINDOW_CLASS":
		return "Terminal", false
	case "ConsoleWindowClass":
		return "Konsole", false
	case "Chrome_WidgetWin_1":
		return "Chromium-Fenster", false
	case "Notepad":
		return "Editor", false
	case "CabinetWClass":
		return "Explorer", false
	case "Shell_TrayWnd":
		return "Taskleiste", false
	case "Progman":
		return "Desktop", false
	}
	return "", false
}

type winRef struct {
	index    int
	elem     *wa.IUIAutomationElement
	node     node
	process  string
	kind     string
	candidat bool
}

// scanWindows geht die Top-Level-Fenster durch. Der Rückruf bekommt einen
// gültigen Zeiger; wer ihn behalten will, ruft selbst AddRef.
func scanWindows(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	fn func(w winRef) bool) {
	i := 0
	e, err := walker.GetFirstChildElement(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erster Kindknoten:", err)
		return
	}
	for ; e != nil; i++ {
		nd, _ := cachedNode(e)
		kind, cand := kindLabel(nd.class)
		w := winRef{
			index:    i + 1,
			elem:     e,
			node:     nd,
			process:  processName(nd.pid),
			kind:     kind,
			candidat: cand,
		}
		weiter := fn(w)
		if !weiter {
			e.Release()
			return
		}
		next, err := walker.GetNextSiblingElement(e)
		e.Release()
		if err != nil || next == nil {
			return
		}
		e = next
	}
}

func (w winRef) header() string {
	kind := w.kind
	if kind == "" {
		kind = "Fenster"
	}
	name := w.node.name
	if name == "" {
		name = "(ohne Titel)"
	}
	s := fmt.Sprintf("[%d] %s  %s  pid=%d %s", w.index, kind, name, w.node.pid, w.process)
	if w.node.class != "" {
		s += "  {" + w.node.class + "}"
	}
	if w.node.offscreen {
		s += "  (offscreen)"
	}
	return s
}

// findWindowByIndex liefert das Fenster mit der Nummer aus der Liste.
func findWindowByIndex(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	index int) *wa.IUIAutomationElement {
	var keep *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		if w.index == index {
			w.elem.AddRef()
			keep = w.elem
			return false
		}
		return true
	})
	return keep
}

// dumpCompact gibt den Baum eines Fensters knapp aus: jede Zeile ein Knoten mit
// Art und Name, und wo ein TextPattern etwas hergibt, dessen erste Zeilen.
func dumpCompact(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool, indent string) {
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth || deadline() {
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			nd, _ := cachedNode(child)
			line := nd.kind
			if nd.name != "" {
				line += " " + strings.TrimSpace(nd.name)
			}
			fmt.Printf("%s%s%s\n", indent, strings.Repeat("  ", depth), line)
			if txt, state, _ := textOfElement(child); state == textKnown && strings.TrimSpace(txt) != "" {
				for _, l := range splitLines(txt, 8) {
					l = strings.TrimRight(l, " \t")
					if l == "" {
						continue
					}
					fmt.Printf("%s%s    %s\n", indent, strings.Repeat("  ", depth+1), l)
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
}

// embeddedDialog sucht in einem Fenster ein eingebettetes Dialogfenster.
func embeddedDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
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
			nd, _ := cachedNode(child)
			if nd.class == "NUIDialog" || nd.class == "NetUINetUIDialog" {
				child.AddRef()
				treffer = child
				child.Release()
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

// modeNotifications listet alle Kandidaten (Dialog, Tooltip, Toast, Popup) mit
// Inhalt. Das ist der Teil, den NVDA nicht oder nur mit Fokus erreicht.
func modeNotifications(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	gefunden := 0
	scanWindows(root, walker, func(w winRef) bool {
		if !w.candidat && w.node.name == "" && w.kind == "" {
			// Fenster ohne Titel und ohne Einordnung sind meist Hilfsfenster;
			// sie werden übergangen, sonst rauscht die Ausgabe.
			return true
		}
		if !w.candidat {
			return true
		}
		gefunden++
		fmt.Println(w.header())
		dumpCompact(w.elem, walker, maxDepth, func() bool {
			return time.Now().After(deadline)
		}, "    ")
		fmt.Println()
		return true
	})
	// Zweiter Durchgang: Office und ähnliche Programme setzen ihre Dialoge
	// nicht als eigenes Fenster in die Liste, sondern als Kindfenster mitten
	// im Programmfenster. Klasse NUIDialog, belegt am 09.11.2026 an Excel.
	scanWindows(root, walker, func(w winRef) bool {
		if time.Now().After(deadline) {
			return false
		}
		e := embeddedDialog(w.elem, walker, 4)
		if e == nil {
			return true
		}
		gefunden++
		nd, _ := cachedNode(e)
		fmt.Printf("[%d] Eingebetteter Dialog  %s  {%s}\n", w.index, nd.name, nd.class)
		dumpCompact(e, walker, maxDepth, func() bool {
			return time.Now().After(deadline)
		}, "    ")
		fmt.Println()
		e.Release()
		return true
	})
	if gefunden == 0 {
		fmt.Println("Kein Dialog, Tooltip, Toast oder Popup offen.")
	} else {
		fmt.Printf("%d Kandidaten.\n", gefunden)
	}
	if time.Now().After(deadline) {
		fmt.Printf("Zeitgrenze %ds erreicht, Liste unvollständig.\n", seconds)
	}
}

// modeFind sucht in allen Fenstern nach Elementen, deren Name den Text enthält.
func modeFind(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	needle string, maxDepth int, seconds int) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	lower := strings.ToLower(needle)
	treffer := 0
	scanWindows(root, walker, func(w winRef) bool {
		if time.Now().After(deadline) || treffer >= 50 {
			return false
		}
		var walk func(x *wa.IUIAutomationElement, depth int, pfad string) bool
		walk = func(x *wa.IUIAutomationElement, depth int, pfad string) bool {
			if depth > maxDepth || time.Now().After(deadline) || treffer >= 50 {
				return false
			}
			child, err := walker.GetFirstChildElement(x)
			if err != nil || child == nil {
				return true
			}
			for {
				nd, _ := cachedNode(child)
				neu := pfad + "/" + nd.kind
				if strings.Contains(strings.ToLower(nd.name), lower) {
					treffer++
					fmt.Printf("%s\n    bei: %s\n    Element: %s %q\n", w.header(), neu, nd.kind, nd.name)
				}
				if !walk(child, depth+1, neu) {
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
		walk(w.elem, 1, "")
		return true
	})
	if treffer == 0 {
		fmt.Printf("Kein Element mit %q gefunden.\n", needle)
	} else {
		fmt.Printf("\n%d Treffer.\n", treffer)
	}
}
