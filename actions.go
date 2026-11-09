//go:build windows

package main

// Aktionen: bislang bewusst nicht vorhanden. Der Einstieg ist der kleinste
// sinnvolle Schritt, ein Knopf. Zwei Regeln gelten ab hier fest:
//
//  1. Vor jeder Aktion wird das Vordergrundfenster gemerkt und danach
//     zurückgegeben, denn UIA-Invoke auf einen Dialogknopf holt dessen Fenster
//     nach vorn. Belegt am 09.11.2026 an einem Office-Dialog (NetUIButton).
//  2. Ohne --dry-run wird nur gedrückt, was namentlich genau passt; die
//     Trockenübung zeigt vorher, was getroffen würde.

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

const UIA_InvokePatternId = 10000

// IID_InvokePattern aus uiautomationclient.idl, IUIAutomationInvokePattern.
var IID_InvokePattern = &ole.GUID{0xfb377fbe, 0x8ea6, 0x46d5,
	[8]byte{0x9c, 0x73, 0x64, 0x99, 0x64, 0x2d, 0x30, 0x59}}

var (
	procSetForeground = user32.NewProc("SetForegroundWindow")
	procIsWindow      = user32.NewProc("IsWindow")
)

// invokeElement drückt ein Element über das Invoke-Muster. Der Aufruf geht über
// den Vtable-Zeiger, weil das Muster nur diese eine Methode hat.
func invokeElement(e *wa.IUIAutomationElement) (uintptr, error) {
	p, hr := currentPattern(e, wa.PATTERNID(UIA_InvokePatternId))
	if p == nil {
		return hr, fmt.Errorf("kein Invoke-Muster (HRESULT 0x%08x)", uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	invoke := *(*uintptr)(unsafe.Pointer(vtbl + 3*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(invoke, 1, uintptr(unsafe.Pointer(p)), 0, 0)
	if hr != 0 {
		return hr, fmt.Errorf("Invoke gescheitert (HRESULT 0x%08x)", uint32(hr))
	}
	return 0, nil
}

// withFocusGuard führt die Aktion aus und gibt danach den Fokus zurück.
func withFocusGuard(tun func() error) error {
	vorher := foregroundWindow()
	err := tun()
	if vorher == 0 {
		return err
	}
	time.Sleep(250 * time.Millisecond)
	jetzt := foregroundWindow()
	if jetzt == vorher {
		return err
	}
	procSetForeground.Call(vorher)
	time.Sleep(120 * time.Millisecond)
	if foregroundWindow() == vorher {
		fmt.Println("Fokus zurückgegeben.")
	} else {
		fmt.Println("Achtung: Fokus blieb beim Ziel, Windows hat das Zurückholen abgelehnt.")
	}
	return err
}

// findButtonByName sucht einen Knopf mit genau diesem Namen. Es gibt keine
// Teiltreffer: "OK" soll OK drücken und nicht Outlook. Wird nichts gefunden,
// kommen die ähnlichen Namen als Hinweis zurück.
func findButtonByName(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, nurIn string) (*wa.IUIAutomationElement, string, []string) {
	want := strings.ToLower(strings.TrimSpace(name))
	nurIn = strings.ToLower(strings.TrimSpace(nurIn))
	var treffer *wa.IUIAutomationElement
	var pfadText string
	var aehnlich []string

	scanWindows(root, walker, func(w winRef) bool {
		if treffer != nil {
			return true
		}
		if nurIn != "" && !strings.Contains(strings.ToLower(w.header()), nurIn) {
			return true
		}
		var walk func(x *wa.IUIAutomationElement, depth int, pfad string) bool
		walk = func(x *wa.IUIAutomationElement, depth int, pfad string) bool {
			if depth > maxDepth || treffer != nil {
				return false
			}
			child, err := walker.GetFirstChildElement(x)
			if err != nil || child == nil {
				return true
			}
			for {
				nd, _ := cachedNode(child)
				weg := pfad + "/" + nd.kind
				if nd.kind == "Button" {
					kand := strings.ToLower(strings.TrimSpace(nd.name))
					if kand == want {
						child.AddRef()
						treffer = child
						pfadText = w.header() + " " + weg
						return false
					}
					if kand != "" && strings.Contains(kand, want) && len(aehnlich) < 5 {
						aehnlich = append(aehnlich, nd.name)
					}
				}
				if !walk(child, depth+1, weg) {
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
	return treffer, pfadText, aehnlich
}

// modePress drückt einen Knopf, der so heißt wie angegeben.
func modePress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, nurIn string) {
	if strings.TrimSpace(name) == "" {
		fmt.Println("Bitte einen Knopfnamen angeben, etwa: --press OK")
		return
	}
	elem, pfad, aehnlich := findButtonByName(root, walker, name, maxDepth, nurIn)
	if elem == nil {
		if nurIn != "" {
			fmt.Printf("Kein Knopf mit %q in Fenstern, die %q enthalten.\n", name, nurIn)
		} else {
			fmt.Printf("Kein Knopf mit %q gefunden.\n", name)
		}
		for _, a := range aehnlich {
			fmt.Printf("  ähnlich: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("Gefunden: Button %q\n  bei: %s\n", nd.name, pfad)
	if dryRun {
		fmt.Println("Trockenübung: nichts gedrückt.")
		return
	}
	fgVorher := foregroundWindow()
	err := withFocusGuard(func() error { _, err := invokeElement(elem); return err })
	if err != nil {
		fmt.Println("Fehler:", err)
		return
	}
	fmt.Printf("Gedrückt. Vordergrund war 0x%x, jetzt 0x%x\n", fgVorher, foregroundWindow())
}
