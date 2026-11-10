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
			return 0, fmt.Errorf("pattern %d absent (S_OK without pointer)", patternID)
		}
		return hr, fmt.Errorf("pattern %d not available (HRESULT 0x%08x)", patternID, uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+methode)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 1, uintptr(unsafe.Pointer(p)), 0, 0)
	if hr != 0 {
		return hr, fmt.Errorf("call failed (HRESULT 0x%08x)", uint32(hr))
	}
	return 0, nil
}

// fokusZurueck setzt das Fenster wieder nach vorn. SetForegroundWindow allein
// reicht oft nicht: Windows erlaubt es nur dem Prozess, der den Vordergrund
// besitzt oder gerade Eingaben bekommen hat. Belegt am 09.11.2026 an einem
// Office-Dialog, der den Vordergrund an sich zog und ihn nicht hergab.
// Deshalb zwei Stufen: erst die Eingabewarteschlangen verbinden (das gibt die
// Berechtigung), dann SwitchToThisWindow als letzter Weg.
func fokusZurueck(target uintptr) bool {
	if target == 0 {
		return false
	}
	if foregroundWindow() == target {
		return true
	}
	procSetForeground.Call(target)
	time.Sleep(80 * time.Millisecond)
	if foregroundWindow() == target {
		return true
	}
	var pid uint32
	targetTid, _, _ := procGetWindowThread.Call(target, uintptr(unsafe.Pointer(&pid)))
	eigeneTid, _, _ := procGetCurrentThread.Call()
	if targetTid != 0 {
		procAttachThreadInput.Call(eigeneTid, targetTid, 1)
		procSetForeground.Call(target)
		procAttachThreadInput.Call(eigeneTid, targetTid, 0)
		time.Sleep(80 * time.Millisecond)
		if foregroundWindow() == target {
			return true
		}
	}
	procSwitchToWindow.Call(target, 1)
	time.Sleep(80 * time.Millisecond)
	return foregroundWindow() == target
}

// withFocusGuard führt die Aktion aus und gibt danach den Fokus zurück.
func withFocusGuard(tun func() error) error {
	before := foregroundWindow()
	err := tun()
	if before == 0 {
		return err
	}
	time.Sleep(250 * time.Millisecond)
	jetzt := foregroundWindow()
	if jetzt == before {
		return err
	}
	if fokusZurueck(before) {
		fmt.Println("focus restored.")
	} else {
		fmt.Println("warning: focus stayed with the target, restoring it failed.")
	}
	return err
}

// findElementByName sucht ein Element mit genau diesem Namen. kind leer heißt:
// jede Art. Wird nichts gefunden, kommen ähnliche Namen als Hinweis zurück.
func findElementByName(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, kind string) (*wa.IUIAutomationElement, string, []string) {
	elem, path, similar, _, _ := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	return elem, path, similar
}

// findElementByNameFull liefert zusaetzlich das Fensterhandles des Fundorts.
// Damit laesst sich vorher sagen, ob eine Aktion das Fenster nach vorn holen
// wuerde - das ist disruptiv und braucht eine ausdrueckliche Erlaubnis.
func findElementByNameFull(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, kind string) (*wa.IUIAutomationElement, string, []string, string, int32) {
	want := strings.ToLower(strings.TrimSpace(name))
	onlyIn = strings.ToLower(strings.TrimSpace(onlyIn))
	var matches *wa.IUIAutomationElement
	var pathText string
	var similar []string
	var windowTitle string
	var windowPID int32

	scanWindows(root, walker, func(w winRef) bool {
		if matches != nil {
			return true
		}
		if onlyIn != "" && !strings.Contains(strings.ToLower(w.header()), onlyIn) {
			return true
		}
		var walk func(x *wa.IUIAutomationElement, depth int, path string) bool
		walk = func(x *wa.IUIAutomationElement, depth int, path string) bool {
			if depth > maxDepth || matches != nil {
				return false
			}
			child, err := walker.GetFirstChildElement(x)
			if err != nil || child == nil {
				return true
			}
			for {
				nd, _ := cachedNode(child)
				via := path + "/" + nd.kind
				if kind == "" || nd.kind == kind {
					kand := strings.ToLower(strings.TrimSpace(nd.name))
					if kand == want {
						child.AddRef()
						matches = child
						pathText = w.header() + " " + via
						windowTitle, windowPID = w.node.name, w.node.pid
						return false
					}
					if kand != "" && strings.Contains(kand, want) && len(similar) < 5 {
						similar = append(similar, nd.kind+" "+nd.name)
					}
				}
				if !walk(child, depth+1, via) {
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
	return matches, pathText, similar, windowTitle, windowPID
}

// logAction writes one protocol line per action. It is the recording: which
// action ran on which element and window, under which policy stage, and
// whether anything showed for it. Lines start with "act:" so a reader can tell
// them apart from observations.
func logAction(action, target, window string, pid int32, path, stage, result, finding string) {
	fmt.Printf("act: %s %q window=%q pid=%d stage=%s result=%s path=%q finding=%q\n",
		action, target, window, pid, stage, result, path, finding)
}

// handleAction ist der gemeinsame Ablauf für alle Element-Aktionen.
func handleAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	word string, name string, dryRun bool, maxDepth int, onlyIn string, kind string,
	patternID int32, methode int, yes bool) {
	if strings.TrimSpace(name) == "" {
		fmt.Printf("name required, for example: --%s OK\n", word)
		return
	}
	elem, path, similar, windowTitle, windowPID := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	if elem == nil {
		if onlyIn != "" {
			fmt.Printf("no %s %q in windows containing %q.\n", word, name, onlyIn)
		} else {
			fmt.Printf("no %s %q found.\n", word, name)
		}
		for _, a := range similar {
			fmt.Printf("  similar: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("found: %s %q\n  at: %s\n", nd.kind, nd.name, path)
	inFront := sameAsForeground(root, walker, windowTitle, windowPID)
	allowed, stage, reason := permission(patternID, nd.name, onlyIn, targetInDialog(root, walker, path), inFront, yes)
	if !allowed {
		fmt.Println(reason)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "refused", reason)
		elem.Release()
		os.Exit(3)
	}
	fmt.Printf("policy: stage %s\n", stage)
	if dryRun {
		fmt.Println("dry run: nothing done.")
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "dry-run", "")
		return
	}
	fgBefore := foregroundWindow()
	stateBefore := patternState(elem, patternID)
	windowsBefore, titleBefore := windowSet(root, walker)
	err := withFocusGuard(func() error { _, e := patternMethod(elem, patternID, methode); return e })
	if err != nil {
		fmt.Println("error:", err)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "error", err.Error())
		return
	}
	fmt.Printf("done. foreground was 0x%x, now 0x%x\n", fgBefore, foregroundWindow())
	confirmed, finding := confirmAction(root, walker, elem, patternID, stateBefore, windowsBefore, titleBefore)
	if confirmed {
		fmt.Println("check: confirmed -", finding)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "confirmed", finding)
		return
	}
	fmt.Println("check: not confirmed -", finding)
	logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "not confirmed", finding)
}

// modePress drückt einen Knopf, der so heißt wie angegeben.
func modePress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, onlyIn string, yes bool) {
	handleAction(root, walker, "press", name, dryRun, maxDepth, onlyIn, "Button",
		UIA_InvokePatternId, 0, yes)
}

// modeAction deckt die Muster ab, die ohne Tippen auskommen.
func modeAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	word string, name string, dryRun bool, maxDepth int, onlyIn string, yes bool) {
	switch word {
	case "toggle":
		handleAction(root, walker, word, name, dryRun, maxDepth, onlyIn, "", UIA_TogglePatternId, 0, yes)
	case "select":
		handleAction(root, walker, word, name, dryRun, maxDepth, onlyIn, "", UIA_SelectionItemPatternId, 0, yes)
	case "expand":
		handleAction(root, walker, word, name, dryRun, maxDepth, onlyIn, "", UIA_ExpandCollapsePatternId, 0, yes)
	case "collapse":
		handleAction(root, walker, word, name, dryRun, maxDepth, onlyIn, "", UIA_ExpandCollapsePatternId, 1, yes)
	}
}

// modeClose schließt ein Fenster über das WindowPattern.
func modeClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, dryRun bool) {
	var target *wa.IUIAutomationElement
	var header string
	scanWindows(root, walker, func(w winRef) bool {
		if target != nil {
			return true
		}
		passt := false
		if index > 0 {
			passt = w.index == index
		} else if title != "" {
			passt = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
		}
		if passt {
			w.elem.AddRef()
			target = w.elem
			header = w.header()
			return false
		}
		return true
	})
	if target == nil {
		fmt.Println("no matching window found.")
		return
	}
	fmt.Printf("window: %s\n", header)
	if dryRun {
		fmt.Println("dry run: nothing closed.")
		logAction("close", header, header, 0, "", "-", "dry-run", "")
		return
	}
	fgBefore := foregroundWindow()
	windowsBefore, titleBefore := windowSet(root, walker)
	state := patternState(target, UIA_WindowPatternId)
	err := withFocusGuard(func() error { _, e := patternMethod(target, UIA_WindowPatternId, 0); return e })
	target.Release()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("close triggered. foreground was 0x%x, now 0x%x\n", fgBefore, foregroundWindow())
	confirmed, finding := confirmAction(root, walker, nil, UIA_WindowPatternId, state, windowsBefore, titleBefore)
	if confirmed {
		fmt.Println("check: confirmed -", finding)
		logAction("close", header, header, 0, "", "-", "confirmed", finding)
		return
	}
	fmt.Println("check: not confirmed - window still there. Check for a follow-up dialog.")
	logAction("close", header, header, 0, "", "-", "not confirmed", finding)
}

// modeCheck sagt vorher, was die Politik zu einer Aktion sagen wuerde -
// ohne zu handeln. Ausgabe englisch wie die uebrige Politik.
func modeCheck(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, yes bool) {
	elem, path, _, windowTitle, windowPID := findElementByNameFull(root, walker, name, maxDepth, onlyIn, "Button")
	if elem == nil {
		fmt.Printf("not found: %q\n", name)
		os.Exit(1)
	}
	defer elem.Release()
	nd, _ := cachedNode(elem)
	inFront := sameAsForeground(root, walker, windowTitle, windowPID)
	allowed, stage, reason := permission(UIA_InvokePatternId, nd.name, onlyIn,
		targetInDialog(root, walker, path), inFront, yes)
	fmt.Printf("found: %s %q\n  at: %s\n", nd.kind, nd.name, path)
	fgTitle, fgPID := foregroundIdentity(root, walker)
	fmt.Printf("window in front: %v (target %q pid=%d, foreground %q pid=%d)\n", inFront, windowTitle, windowPID, fgTitle, fgPID)
	fmt.Printf("policy: stage %s\n", stage)
	if allowed {
		fmt.Println("decision: allowed")
		return
	}
	fmt.Println("decision: refused -", reason)
	os.Exit(3)
}

// musterTabelle ordnet die Kennungen den Namen zu, wie sie in der IDL stehen.
// Wird für --patterns gebraucht: statt zu raten, welches Muster ein Element
// anbietet, fragt chen alle bekannten ab und nennt die vorhandenen.
var patternTable = []struct {
	ID   int32
	Name string
}{
	{10000, "Invoke (press)"},
	{10001, "Selection (multi-select container)"},
	{10002, "Value (read/write)"},
	{10003, "RangeValue (number/slider)"},
	{10004, "Scroll"},
	{10005, "ExpandCollapse (expand/collapse)"},
	{10006, "Grid"},
	{10007, "GridItem (cell in a grid)"},
	{10008, "Table"},
	{10009, "Window (close, state)"},
	{10010, "SelectionItem (select entry)"},
	{10011, "Dock"},
	{10012, "Transform (move, resize)"},
	{10013, "Element (parent, siblings)"},
	{10014, "Text (TextPattern)"},
	{10015, "Toggle (checkbox, switch)"},
	{10016, "ItemContainer"},
	{10017, "Document"},
	{10018, "LegacyIAccessible (legacy layer)"},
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
	name string, maxDepth int, onlyIn string) {
	elem, path, similar := findElementByName(root, walker, name, maxDepth, onlyIn, "")
	if elem == nil {
		fmt.Printf("no element %q found.\n", name)
		for _, a := range similar {
			fmt.Printf("  similar: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("element: %s %q\n  at: %s\n", nd.kind, nd.name, path)
	fmt.Println("patterns:")
	for _, m := range patternTable {
		p, _ := currentPattern(elem, wa.PATTERNID(m.ID))
		if p != nil {
			fmt.Printf("  available: %s  (%d)\n", m.Name, m.ID)
		}
	}
}

// modeDefault ruft die Vordergrundaktion der alten Zugänglichkeitsschicht auf.
func modeDefault(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, onlyIn string, yes bool) {
	handleAction(root, walker, "default", name, dryRun, maxDepth, onlyIn, "",
		10018, 1, yes) // LegacyIAccessible.DoDefaultAction
}
