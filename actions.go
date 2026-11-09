//go:build windows

package main

// Aktionen. Der Einstieg ist bewusst klein und ohne Tippen: drücken, Haken
// setzen, Eintrag wählen, auf- und zuklappen, Fenster schließen.
//
// Drei Regeln gelten ab hier fest:
//
//  1. Vor jeder Aktion wird das Vordergrundfenster gemerkt und danach
//     zurückgegeben, denn UIA-Aktionen holen das Zielfenster nach vorn.
//     Belegt am 09.11.2026 an einem Office-Dialog (NetUIButton).
//  2. Es wird nur getroffen, was namentlich genau passt. Keine Teiltreffer:
//     "OK" soll OK drücken und nicht Outlook.
//  3. --dry-run zeigt vorher, was getroffen würde, und tut nichts.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

const (
	UIA_InvokePatternId         = 10000
	UIA_ExpandCollapsePatternId = 10005
	UIA_WindowPatternId         = 10009
	UIA_SelectionItemPatternId  = 10010
	UIA_TogglePatternId         = 10015
)

var (
	procSetForeground     = user32.NewProc("SetForegroundWindow")
	procIsWindow          = user32.NewProc("IsWindow")
	procAttachThreadInput = user32.NewProc("AttachThreadInput")
	procSwitchToWindow    = user32.NewProc("SwitchToThisWindow")
	procGetCurrentThread  = kernel32.NewProc("GetCurrentThreadId")
)

// patternMethod ruft eine Methode eines UIA-Musters über den Vtable auf. Die
// Methodennummer zählt ab der ersten Mustermethode; die drei IUnknown-Methoden
// davor werden addiert. Reihenfolge aus uiautomationclient.idl:
//
//	Invoke           0 = Invoke
//	Toggle           0 = Toggle
//	SelectionItem    0 = Select, 1 = AddToSelection, 2 = RemoveFromSelection
//	ExpandCollapse   0 = Expand, 1 = Collapse
//	Window           0 = Close, 1 = WaitForInputIdle, 2 = SetWindowVisualState
func patternMethod(e *wa.IUIAutomationElement, patternID int32, methode int) (uintptr, error) {
	p, hr := currentPattern(e, wa.PATTERNID(patternID))
	if p == nil {
		if hr == 0 {
			return 0, fmt.Errorf("Muster %d nicht vorhanden (S_OK ohne Zeiger)", patternID)
		}
		return hr, fmt.Errorf("Muster %d nicht verfügbar (HRESULT 0x%08x)", patternID, uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+methode)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 1, uintptr(unsafe.Pointer(p)), 0, 0)
	if hr != 0 {
		return hr, fmt.Errorf("Aufruf gescheitert (HRESULT 0x%08x)", uint32(hr))
	}
	return 0, nil
}

// fokusZurueck setzt das Fenster wieder nach vorn. SetForegroundWindow allein
// reicht oft nicht: Windows erlaubt es nur dem Prozess, der den Vordergrund
// besitzt oder gerade Eingaben bekommen hat. Belegt am 09.11.2026 an einem
// Office-Dialog, der den Vordergrund an sich zog und ihn nicht hergab.
// Deshalb zwei Stufen: erst die Eingabewarteschlangen verbinden (das gibt die
// Berechtigung), dann SwitchToThisWindow als letzter Weg.
func fokusZurueck(ziel uintptr) bool {
	if ziel == 0 {
		return false
	}
	if foregroundWindow() == ziel {
		return true
	}
	procSetForeground.Call(ziel)
	time.Sleep(80 * time.Millisecond)
	if foregroundWindow() == ziel {
		return true
	}
	var pid uint32
	zielTid, _, _ := procGetWindowThread.Call(ziel, uintptr(unsafe.Pointer(&pid)))
	eigeneTid, _, _ := procGetCurrentThread.Call()
	if zielTid != 0 {
		procAttachThreadInput.Call(eigeneTid, zielTid, 1)
		procSetForeground.Call(ziel)
		procAttachThreadInput.Call(eigeneTid, zielTid, 0)
		time.Sleep(80 * time.Millisecond)
		if foregroundWindow() == ziel {
			return true
		}
	}
	procSwitchToWindow.Call(ziel, 1)
	time.Sleep(80 * time.Millisecond)
	return foregroundWindow() == ziel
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
	if fokusZurueck(vorher) {
		fmt.Println("Fokus zurückgegeben.")
	} else {
		fmt.Println("Achtung: Fokus blieb beim Ziel, das Zurückholen ist gescheitert.")
	}
	return err
}

// findElementByName sucht ein Element mit genau diesem Namen. kind leer heißt:
// jede Art. Wird nichts gefunden, kommen ähnliche Namen als Hinweis zurück.
func findElementByName(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, nurIn string, kind string) (*wa.IUIAutomationElement, string, []string) {
	elem, pfad, aehnlich, _, _ := findElementByNameFull(root, walker, name, maxDepth, nurIn, kind)
	return elem, pfad, aehnlich
}

// findElementByNameFull liefert zusaetzlich das Fensterhandles des Fundorts.
// Damit laesst sich vorher sagen, ob eine Aktion das Fenster nach vorn holen
// wuerde - das ist disruptiv und braucht eine ausdrueckliche Erlaubnis.
func findElementByNameFull(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, nurIn string, kind string) (*wa.IUIAutomationElement, string, []string, string, int32) {
	want := strings.ToLower(strings.TrimSpace(name))
	nurIn = strings.ToLower(strings.TrimSpace(nurIn))
	var treffer *wa.IUIAutomationElement
	var pfadText string
	var aehnlich []string
	var fensterTitel string
	var fensterPID int32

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
				if kind == "" || nd.kind == kind {
					kand := strings.ToLower(strings.TrimSpace(nd.name))
					if kand == want {
						child.AddRef()
						treffer = child
						pfadText = w.header() + " " + weg
						fensterTitel, fensterPID = w.node.name, w.node.pid
						return false
					}
					if kand != "" && strings.Contains(kand, want) && len(aehnlich) < 5 {
						aehnlich = append(aehnlich, nd.kind+" "+nd.name)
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
	return treffer, pfadText, aehnlich, fensterTitel, fensterPID
}

// handleAction ist der gemeinsame Ablauf für alle Element-Aktionen.
func handleAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	wort string, name string, dryRun bool, maxDepth int, nurIn string, kind string,
	patternID int32, methode int, yes bool) {
	if strings.TrimSpace(name) == "" {
		fmt.Printf("Bitte einen Namen angeben, etwa: --%s OK\n", wort)
		return
	}
	elem, pfad, aehnlich, fensterTitel, fensterPID := findElementByNameFull(root, walker, name, maxDepth, nurIn, kind)
	if elem == nil {
		if nurIn != "" {
			fmt.Printf("Kein %s mit %q in Fenstern, die %q enthalten.\n", wort, name, nurIn)
		} else {
			fmt.Printf("Kein %s mit %q gefunden.\n", wort, name)
		}
		for _, a := range aehnlich {
			fmt.Printf("  ähnlich: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("Gefunden: %s %q\n  bei: %s\n", nd.kind, nd.name, pfad)
	inFront := sameAsForeground(root, walker, fensterTitel, fensterPID)
	allowed, stufe, grund := permission(patternID, nd.name, nurIn, targetInDialog(root, walker, pfad), inFront, yes)
	if !allowed {
		fmt.Println(grund)
		elem.Release()
		os.Exit(3)
	}
	fmt.Printf("policy: stage %s\n", stufe)
	if dryRun {
		fmt.Println("Trockenübung: nichts getan.")
		return
	}
	fgVorher := foregroundWindow()
	zustandVorher := musterZustand(elem, patternID)
	fensterVorher, titelVorher := fensterStand(root, walker)
	err := withFocusGuard(func() error { _, e := patternMethod(elem, patternID, methode); return e })
	if err != nil {
		fmt.Println("Fehler:", err)
		return
	}
	fmt.Printf("Ausgeführt. Vordergrund war 0x%x, jetzt 0x%x\n", fgVorher, foregroundWindow())
	bestaetigt, befund := bestaetigeAktion(root, walker, elem, patternID, zustandVorher, fensterVorher, titelVorher)
	if bestaetigt {
		fmt.Println("Kontrolle: bestätigt -", befund)
		return
	}
	fmt.Println("Kontrolle: unbestätigt -", befund)
}

// modePress drückt einen Knopf, der so heißt wie angegeben.
func modePress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, nurIn string, yes bool) {
	handleAction(root, walker, "press", name, dryRun, maxDepth, nurIn, "Button",
		UIA_InvokePatternId, 0, yes)
}

// modeAction deckt die Muster ab, die ohne Tippen auskommen.
func modeAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	wort string, name string, dryRun bool, maxDepth int, nurIn string, yes bool) {
	switch wort {
	case "toggle":
		handleAction(root, walker, wort, name, dryRun, maxDepth, nurIn, "", UIA_TogglePatternId, 0, yes)
	case "select":
		handleAction(root, walker, wort, name, dryRun, maxDepth, nurIn, "", UIA_SelectionItemPatternId, 0, yes)
	case "expand":
		handleAction(root, walker, wort, name, dryRun, maxDepth, nurIn, "", UIA_ExpandCollapsePatternId, 0, yes)
	case "collapse":
		handleAction(root, walker, wort, name, dryRun, maxDepth, nurIn, "", UIA_ExpandCollapsePatternId, 1, yes)
	}
}

// modeClose schließt ein Fenster über das WindowPattern.
func modeClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	titel string, index int, dryRun bool) {
	var ziel *wa.IUIAutomationElement
	var kopf string
	scanWindows(root, walker, func(w winRef) bool {
		if ziel != nil {
			return true
		}
		passt := false
		if index > 0 {
			passt = w.index == index
		} else if titel != "" {
			passt = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(titel))
		}
		if passt {
			w.elem.AddRef()
			ziel = w.elem
			kopf = w.header()
			return false
		}
		return true
	})
	if ziel == nil {
		fmt.Println("Kein passendes Fenster gefunden.")
		return
	}
	fmt.Printf("Fenster: %s\n", kopf)
	if dryRun {
		fmt.Println("Trockenübung: nichts geschlossen.")
		return
	}
	fgVorher := foregroundWindow()
	fensterVorher, titelVorher := fensterStand(root, walker)
	zustand := musterZustand(ziel, UIA_WindowPatternId)
	err := withFocusGuard(func() error { _, e := patternMethod(ziel, UIA_WindowPatternId, 0); return e })
	ziel.Release()
	if err != nil {
		fmt.Println("Fehler:", err)
		return
	}
	fmt.Printf("Schließen ausgelöst. Vordergrund war 0x%x, jetzt 0x%x\n", fgVorher, foregroundWindow())
	bestaetigt, befund := bestaetigeAktion(root, walker, nil, UIA_WindowPatternId, zustand, fensterVorher, titelVorher)
	if bestaetigt {
		fmt.Println("Kontrolle: bestätigt -", befund)
		return
	}
	fmt.Println("Kontrolle: unbestätigt - Fenster noch da. Nachfragedialog prüfen.")
}

// modeCheck sagt vorher, was die Politik zu einer Aktion sagen wuerde -
// ohne zu handeln. Ausgabe englisch wie die uebrige Politik.
func modeCheck(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, nurIn string, yes bool) {
	elem, pfad, _, fensterTitel, fensterPID := findElementByNameFull(root, walker, name, maxDepth, nurIn, "Button")
	if elem == nil {
		fmt.Printf("not found: %q\n", name)
		os.Exit(1)
	}
	defer elem.Release()
	nd, _ := cachedNode(elem)
	inFront := sameAsForeground(root, walker, fensterTitel, fensterPID)
	allowed, stufe, grund := permission(UIA_InvokePatternId, nd.name, nurIn,
		targetInDialog(root, walker, pfad), inFront, yes)
	fmt.Printf("found: %s %q\n  at: %s\n", nd.kind, nd.name, pfad)
	fgTitel, fgPID := foregroundIdentity(root, walker)
	fmt.Printf("window in front: %v (target %q pid=%d, foreground %q pid=%d)\n", inFront, fensterTitel, fensterPID, fgTitel, fgPID)
	fmt.Printf("policy: stage %s\n", stufe)
	if allowed {
		fmt.Println("decision: allowed")
		return
	}
	fmt.Println("decision: refused -", grund)
	os.Exit(3)
}

// musterTabelle ordnet die Kennungen den Namen zu, wie sie in der IDL stehen.
// Wird für --patterns gebraucht: statt zu raten, welches Muster ein Element
// anbietet, fragt chen alle bekannten ab und nennt die vorhandenen.
var musterTabelle = []struct {
	ID   int32
	Name string
}{
	{10000, "Invoke (drücken)"},
	{10001, "Selection (Mehrfachauswahl-Container)"},
	{10002, "Value (Wert lesen/schreiben)"},
	{10003, "RangeValue (Zahl/Schieber)"},
	{10004, "Scroll"},
	{10005, "ExpandCollapse (auf/zuklappen)"},
	{10006, "Grid"},
	{10007, "GridItem (Zelle im Raster)"},
	{10008, "Table"},
	{10009, "Window (schließen, Zustand)"},
	{10010, "SelectionItem (Eintrag wählen)"},
	{10011, "Dock"},
	{10012, "Transform (verschieben, Größe)"},
	{10013, "Element (Eltern, Geschwister)"},
	{10014, "Text (TextPattern)"},
	{10015, "Toggle (Haken, Umschalter)"},
	{10016, "ItemContainer"},
	{10017, "Document"},
	{10018, "LegacyIAccessible (alte Schicht)"},
	{10019, "Annotation"},
	{10020, "Drag"},
	{10021, "DropTarget"},
	{10022, "TextChild"},
	{10023, "Text2"},
	{10024, "Styles"},
	{10025, "Spreadsheet"},
	{10026, "SpreadsheetItem"},
	{10027, "TextEdit"},
	{10028, "CustomNavigation"},
}

// modePatterns nennt die Muster, die ein Element anbietet.
func modePatterns(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, nurIn string) {
	elem, pfad, aehnlich := findElementByName(root, walker, name, maxDepth, nurIn, "")
	if elem == nil {
		fmt.Printf("Kein Element mit %q gefunden.\n", name)
		for _, a := range aehnlich {
			fmt.Printf("  ähnlich: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("Element: %s %q\n  bei: %s\n", nd.kind, nd.name, pfad)
	fmt.Println("Muster:")
	for _, m := range musterTabelle {
		p, _ := currentPattern(elem, wa.PATTERNID(m.ID))
		if p != nil {
			fmt.Printf("  vorhanden: %s  (%d)\n", m.Name, m.ID)
		}
	}
}

// modeDefault ruft die Vordergrundaktion der alten Zugänglichkeitsschicht auf.
func modeDefault(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, nurIn string, yes bool) {
	handleAction(root, walker, "default", name, dryRun, maxDepth, nurIn, "",
		10018, 1, yes) // LegacyIAccessible.DoDefaultAction
}
