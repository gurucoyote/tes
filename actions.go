//go:build windows

package main

// Actions. The entry is deliberately small and without typing: press, tick
// a box, select an entry, expand and collapse, close a window.
//
// Three rules are fixed from here on:
//
//  1. Before every action the foreground window is remembered and given back
//     afterwards, because UIA actions pull the target window to the front.
//     Proven on 09.11.2026 on an Office dialog (NetUIButton).
//  2. Only what matches exactly by name is hit. No partial matches:
//     "OK" should press OK and not Outlook.
//  3. --dry-run shows beforehand what would be hit and does nothing.

import (
	"fmt"
	"os"
	"strconv"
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
	UIA_LegacyPatternId         = 10018
)

var (
	procSetForeground     = user32.NewProc("SetForegroundWindow")
	procIsWindow          = user32.NewProc("IsWindow")
	procAttachThreadInput = user32.NewProc("AttachThreadInput")
	procSwitchToWindow    = user32.NewProc("SwitchToThisWindow")
	procKeybdEvent        = user32.NewProc("keybd_event")
	procGetCurrentThread  = kernel32.NewProc("GetCurrentThreadId")
)

// patternMethod calls a method of a UIA pattern through the vtable. The
// method number counts from the first pattern method; the three IUnknown
// methods before it are added. Order from uiautomationclient.idl:
//
//	Invoke           0 = Invoke
//	Toggle           0 = Toggle
//	SelectionItem    0 = Select, 1 = AddToSelection, 2 = RemoveFromSelection
//	ExpandCollapse   0 = Expand, 1 = Collapse
//	Window           0 = Close, 1 = WaitForInputIdle, 2 = SetWindowVisualState
func patternMethod(e *wa.IUIAutomationElement, patternID int32, method int) (uintptr, error) {
	p, hr := currentPattern(e, wa.PATTERNID(patternID))
	if p == nil {
		if hr == 0 {
			return 0, fmt.Errorf("pattern %d absent (S_OK without pointer)", patternID)
		}
		return hr, fmt.Errorf("pattern %d not available (HRESULT 0x%08x)", patternID, uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 1, uintptr(unsafe.Pointer(p)), 0, 0)
	if hr != 0 {
		return hr, fmt.Errorf("call failed (HRESULT 0x%08x)", uint32(hr))
	}
	return 0, nil
}

// Restoring the focus puts the window back in front. A single attempt is not
// enough, and plain SetForegroundWindow is refused by Windows: the call
// returns 0 while GetLastError reports success (measured 10.11.2026). Only a
// synthetic ALT press right before it makes the process count as the input
// owner and the call return 1. Hence a loop for up to two seconds through four
// ways in this order: SetForegroundWindow, attach to the current foreground
// thread, ALT + SetForegroundWindow, SwitchToThisWindow.
func restoreFocus(target uintptr) bool {
	if target == 0 {
		return false
	}
	deadline := time.Now().Add(2 * time.Second)
	ownTid, _, _ := procGetCurrentThread.Call()
	debug := os.Getenv("CHEN_DEBUG_RESTORE") != ""
	attempt := 0
	for {
		if foregroundWindow() == target {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		attempt++
		r, _, e := procSetForeground.Call(target)
		if debug {
			fmt.Printf("restore %d: SetForegroundWindow ret=%d err=%v\n", attempt, r, e)
		}
		time.Sleep(60 * time.Millisecond)
		if foregroundWindow() == target {
			return true
		}
		var pid uint32
		front := foregroundWindow()
		frontTid, _, _ := procGetWindowThread.Call(front, uintptr(unsafe.Pointer(&pid)))
		if front != 0 && frontTid != 0 {
			procAttachThreadInput.Call(ownTid, frontTid, 1)
			ar, _, ae := procSetForeground.Call(target)
			procAttachThreadInput.Call(ownTid, frontTid, 0)
			if debug {
				fmt.Printf("restore %d: attach(front tid %d)+SetForegroundWindow ret=%d err=%v\n", attempt, frontTid, ar, ae)
			}
			time.Sleep(60 * time.Millisecond)
			if foregroundWindow() == target {
				return true
			}
		}
		procKeybdEvent.Call(0x12, 0, 0, 0)
		procKeybdEvent.Call(0x12, 0, 2, 0)
		time.Sleep(30 * time.Millisecond)
		r, _, e = procSetForeground.Call(target)
		if debug {
			fmt.Printf("restore %d: alt+SetForegroundWindow ret=%d err=%v\n", attempt, r, e)
		}
		time.Sleep(60 * time.Millisecond)
		if foregroundWindow() == target {
			return true
		}
		procSwitchToWindow.Call(target, 1)
		time.Sleep(120 * time.Millisecond)
	}
}

// ancestorDialogHandle walks up from an element to the enclosing dialog or
// window element and returns its native handle. A dialog inside a window does
// not change the window set when it closes, so its own handle has to be
// watched; without that a pressed OK looked like "not confirmed" (measured
// 10.11.2026 on an Excel dialog).

// focusGuard runs one action and reports whether the foreground moved to the
// target while it ran, restoring it if it did. It is the honest version of
// withFocusGuard: a caller that must know whether the window came to the front
// (the actor's raised flag) asks this one.
func focusGuard(tun func() error) (bool, error) {
	before := foregroundWindow()
	err := tun()
	if before == 0 {
		return false, err
	}
	raised := false
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		if foregroundWindow() != before {
			raised = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !raised {
		return false, err
	}
	if restoreFocus(before) {
		fmt.Fprintln(os.Stderr, "focus restored.")
	} else {
		fmt.Fprintf(os.Stderr, "warning: focus stayed with the target, restoring it failed (wanted 0x%x, now 0x%x).\n", before, foregroundWindow())
	}
	return true, err
}

func withFocusGuard(tun func() error) error {
	_, err := focusGuard(tun)
	return err
}

// patternMethodArg is patternMethod with one extra argument, needed for
// ILegacyIAccessiblePattern.Select(flags), which takes a LONG. Vtable order
// from mingw-w64 uiautomationclient.h: Select 0, DoDefaultAction 1, SetValue 2.
// SELFLAG_TAKESELECTION = 2 (oleacc.h); adding TAKEFOCUS would raise the window.
func patternMethodArg(e *wa.IUIAutomationElement, patternID int32, method int, arg uintptr) (uintptr, error) {
	p, hr := currentPattern(e, wa.PATTERNID(patternID))
	if p == nil {
		if hr == 0 {
			return 0, fmt.Errorf("pattern %d absent (S_OK without pointer)", patternID)
		}
		return hr, fmt.Errorf("pattern %d not available (HRESULT 0x%08x)", patternID, uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 2, uintptr(unsafe.Pointer(p)), arg, 0)
	if hr != 0 {
		return hr, fmt.Errorf("call failed (HRESULT 0x%08x)", uint32(hr))
	}
	return 0, nil
}

// elementGone is the witness for elements that simply disappear: a dialog
// button that was pressed takes its dialog with it, while the enclosing window
// stays and the window set does not change (measured 10.11.2026 on an Excel
// dialog). Searching for the name again is cheap and needs no handle.
func elementGone(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name, kind string, maxDepth int, onlyIn string) (bool, string) {
	el, _, _, _, _ := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	if el == nil {
		return true, "element gone: " + name
	}
	el.Release()
	return false, ""
}

// findElementByName searches for an element with exactly this name. An empty
// kind means: any kind. If nothing is found, similar names come back as a hint.
func findElementByName(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, kind string) (*wa.IUIAutomationElement, string, []string) {
	elem, path, similar, _, _ := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	return elem, path, similar
}

// legacyWait bounds how long a caller waits for the legacy layer. A legacy
// call on a control that opens a modal dialog does not return until that dialog
// is closed (measured 12.11.2026: 128886 ms, the probe form hung afterwards),
// and the actor handles orders serially - waiting would freeze every later
// order and with it the whole background control.
const legacyWait = 1500 * time.Millisecond

// legacyAction runs the legacy layer action and reports whether it returned
// inside legacyWait. When it did not, the call is left running in the target
// process; the caller looks for the dialog itself instead of waiting.
func legacyAction(elem *wa.IUIAutomationElement, patternID int32) (bool, error) {
	type callResult struct{ err error }
	done := make(chan callResult, 1)
	go func() {
		var err error
		if patternID == UIA_SelectionItemPatternId {
			_, err = patternMethodArg(elem, UIA_LegacyPatternId, 0, 2) // Select(SELFLAG_TAKESELECTION)
		} else {
			_, err = patternMethod(elem, UIA_LegacyPatternId, 1) // DoDefaultAction
		}
		done <- callResult{err}
	}()
	select {
	case r := <-done:
		return true, r.err
	case <-time.After(legacyWait):
		return false, nil
	}
}

// findElementByNameFull additionally returns the window handle of the finding
// site. That tells beforehand whether an action would pull the window to the
// front - that is disruptive and needs explicit permission.
func findElementByNameFull(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, kind string) (*wa.IUIAutomationElement, string, []string, string, int32) {
	want := strings.ToLower(strings.TrimSpace(name))
	// "id:Body" matches the automation id instead of the name. Word's document
	// body is an Edit called "1-Seiteninhalt", which changes with the page
	// number; its id Body does not (measured 10.11.2026).
	wantID := false
	if strings.HasPrefix(want, "id:") {
		wantID = true
		want = strings.TrimPrefix(want, "id:")
	}
	onlyIn = strings.ToLower(strings.TrimSpace(onlyIn))
	var matches *wa.IUIAutomationElement
	var pathText string
	var similar []string
	var windowTitle string
	var windowPID int32

	// onlyIn is a title part, or pid:<number> to stay inside one process.
	// The second form is what a dialog inside a program window needs: the
	// dialog is called "Microsoft Excel" while the window carries the file
	// name, so the title never matches (measured 10.11.2026).
	wantPid := int32(-1)
	if strings.HasPrefix(onlyIn, "pid:") {
		if n, err := strconv.Atoi(strings.TrimPrefix(onlyIn, "pid:")); err == nil {
			wantPid = int32(n)
		}
	}
	header := ""
	winTitle, winPID := "", int32(0)
	var walk func(x *wa.IUIAutomationElement, depth int, path string) bool
	walk = func(x *wa.IUIAutomationElement, depth int, path string) bool {
		// A branch that is too deep ends, but the search goes on with the
		// next sibling. Returning false here used to abort the whole level,
		// and one deep branch (Word's ribbon) hid everything behind it - the
		// document body was never reached (found 10.11.2026).
		if depth > maxDepth {
			return true
		}
		if matches != nil {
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
				if wantID && strings.ToLower(strings.TrimSpace(nd.autoID)) == want {
					child.AddRef()
					matches = child
					pathText = header + " " + via
					windowTitle, windowPID = winTitle, winPID
					return false
				}
				if !wantID && kand == want {
					child.AddRef()
					matches = child
					pathText = header + " " + via
					windowTitle, windowPID = winTitle, winPID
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
	scanWindows(root, walker, func(w winRef) bool {
		if matches != nil {
			return true
		}
		if wantPid >= 0 && w.node.pid != wantPid {
			return true
		}
		// header is what the path text is built from: the window, or the
		// embedded dialog when the search runs inside one.
		header = w.header()
		winTitle, winPID = w.node.name, w.node.pid
		windowMatched := wantPid >= 0 || onlyIn == "" ||
			strings.Contains(strings.ToLower(header), onlyIn)
		if !windowMatched {
			// A dialog embedded in a program window carries a title of its own
			// while the program window carries the file name: Word's "Drucken"
			// lives inside "einrueckung.docx - Word". The report collected
			// those dialogs from the start, act did not, so a button the report
			// listed came back as "not found" (chen-gn3, measured 13.11.2026).
			if emb := embeddedDialog(w.elem, walker, 4); emb != nil {
				nd, _ := cachedNode(emb)
				embTitle := nd.name
				if embTitle != "" && strings.Contains(strings.ToLower(embTitle), onlyIn) {
					header = embTitle + " (" + w.header() + ")"
					walk(emb, 1, "")
					emb.Release()
					return true
				}
				emb.Release()
			}
			return true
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
	actLogLine(action, target, window, pid, path, stage, result, finding)
}

// handleAction is the common flow for all element actions.
func handleAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	word string, name string, dryRun bool, maxDepth int, onlyIn string, kind string,
	patternID int32, method int, yes bool) {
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
	// For expand/collapse the method names the command, the state names the
	// result, and the two numberings are opposite: Expand = 0, Collapse = 1,
	// while the state is 0 = collapsed, 1 = expanded. So the wanted state is
	// 1 - method (measured 10.11.2026: using method directly turned the
	// directions around).
	want := -1
	if patternID == UIA_ExpandCollapsePatternId {
		want = 1 - method
	}
	windowsBefore, titleBefore := windowSet()

	// Background stage: try the legacy layer first. It changes the element
	// without raising the window (measured 10.11.2026: tick, button, selection).
	if stage == stageBackground {
		// Snapshot the window titles through user32, not UIA: if the call
		// blocks in a modal dialog, UIA does not answer for that process.
		pid32 := elementProcessID(elem)
		titlesBefore32 := topLevelTitlesOfProcess(pid32)
		returned, err := legacyAction(elem, patternID)
		raisedByLegacy := fgBefore != foregroundWindow()
		if !returned {
			// The call did not come back: a modal dialog is holding it. Take
			// that dialog as the effect and go on, so the actor stays free for
			// other orders.
			if fresh := newTitlesWin32(titlesBefore32, topLevelTitlesOfProcess(pid32)); len(fresh) > 0 {
				fmt.Printf("raised: %v\n", raisedByLegacy)
				fmt.Printf("check: confirmed - dialog opened: %s\n", strings.Join(fresh, ", "))
				logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "confirmed", "dialog opened via legacy layer: "+strings.Join(fresh, ", "))
				return
			}
			fmt.Printf("raised: %v\n", raisedByLegacy)
			fmt.Println("check: unverifiable - the legacy call did not return within 1500 ms, a modal dialog is holding it. The call was not waited for.")
			logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "unverifiable", "legacy call still running after 1500 ms")
			return
		}
		if err == nil {
			confirmed, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
			if !confirmed {
				if gone, msg := elementGone(root, walker, nd.name, nd.kind, maxDepth, onlyIn); gone {
					confirmed, finding = true, msg
				}
			}
			if confirmed {
				fmt.Printf("raised: %v\n", raisedByLegacy || fgBefore != foregroundWindow())
				fmt.Println("check: confirmed -", finding, "(legacy layer)")
				logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "confirmed", "via legacy layer: "+finding)
				return
			}
			if stateBefore >= 0 {
				if !yes {
					fmt.Println("no effect in the background window; repeat with --yes to raise the window and use the pattern.")
					logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "not confirmed", "no effect in the background window (legacy layer)")
					os.Exit(3)
				}
				fmt.Println("legacy layer had no effect; raising the window and using the pattern.")
			} else {
				fmt.Printf("raised: %v\n", raisedByLegacy || fgBefore != foregroundWindow())
				fmt.Println("check: unverifiable -", finding, "(legacy layer, no readable state).")
				fmt.Println("The old layer ran, but this element has no state to read back, so the effect cannot be confirmed. Read the window to see the result.")
				logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "unverifiable", "via legacy layer: "+finding)
				return
			}
		} else if !yes {
			fmt.Println("error: legacy layer failed:", err, "- repeat with --yes to raise the window.")
			logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "error", "legacy layer: "+err.Error())
			return
		} else {
			fmt.Println("legacy layer failed, raising the window:", err)
		}
		stage = stageDisruptive
		fmt.Printf("policy: stage %s\n", stage)
	}
	raisedByPattern, err := focusGuard(func() error { _, e := patternMethod(elem, patternID, method); return e })
	if err != nil {
		fmt.Println("error:", err)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "error", err.Error())
		return
	}
	fmt.Printf("raised: %v (foreground was 0x%x, now 0x%x)\n", raisedByPattern || fgBefore != foregroundWindow(), fgBefore, foregroundWindow())
	confirmed, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
	if !confirmed {
		if gone, msg := elementGone(root, walker, nd.name, nd.kind, maxDepth, onlyIn); gone {
			confirmed, finding = true, msg
		}
	}
	if confirmed {
		fmt.Println("check: confirmed -", finding)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "confirmed", finding)
		return
	}
	fmt.Println("check: not confirmed -", finding)
	logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), "not confirmed", finding)
}

// modePress presses a button that is named as given.
func modePress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, onlyIn string, yes bool) {
	handleAction(root, walker, "press", name, dryRun, maxDepth, onlyIn, "Button",
		UIA_InvokePatternId, 0, yes)
}

// modeAction covers the patterns that work without typing.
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

// modeClose closes a window through the WindowPattern.
func modeClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, dryRun bool) {
	var target *wa.IUIAutomationElement
	var header string
	var windowTitle string
	var windowPID int32
	scanWindows(root, walker, func(w winRef) bool {
		if target != nil {
			return true
		}
		hit := false
		if index > 0 {
			hit = w.index == index
		} else if title != "" {
			hit = strings.Contains(strings.ToLower(w.node.name), strings.ToLower(title))
		}
		if hit {
			w.elem.AddRef()
			target = w.elem
			header = w.header()
			windowTitle, windowPID = w.node.name, w.node.pid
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
	_, titleBefore := windowSet()
	// The window handle is the only reliable witness: comparing the whole
	// window set counts any disappearing window as success, so a vanishing
	// overlay next to a window that stays put looked like a close (measured
	// 10.11.2026, ticket chen-nny).
	var windowHandle uintptr
	if h, herr := target.Get_CurrentNativeWindowHandle(); herr == nil {
		windowHandle = uintptr(h)
	}
	err := withFocusGuard(func() error { _, e := patternMethod(target, UIA_WindowPatternId, 0); return e })
	target.Release()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("close triggered. foreground was 0x%x, now 0x%x\n", fgBefore, foregroundWindow())
	confirmed, finding := waitWindowGone(windowHandle, windowTitle, root, walker, titleBefore)
	if confirmed {
		fmt.Println("check: confirmed -", finding)
		logAction("close", header, header, windowPID, "", "-", "confirmed", finding)
		return
	}
	fmt.Println("check: not confirmed -", finding)
	logAction("close", header, header, windowPID, "", "-", "not confirmed", finding)
}

// modeCheck says beforehand what the policy would say about an action -
// without acting. Output in English like the rest of the policy.
func modeCheck(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, yes bool) {
	elem, path, _, windowTitle, windowPID := findElementByNameFull(root, walker, name, maxDepth, onlyIn, "")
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

// patternTable maps the IDs to the names as they stand in the IDL.
// Needed for --patterns: instead of guessing which pattern an element
// offers, chen asks for all known ones and names the present ones.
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

// modePatterns names the patterns that an element offers.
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

// modeDefault calls the default action of the legacy accessibility layer.
func modeDefault(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, dryRun bool, maxDepth int, onlyIn string, yes bool) {
	handleAction(root, walker, "default", name, dryRun, maxDepth, onlyIn, "",
		10018, 1, yes) // LegacyIAccessible.DoDefaultAction
}

// waitWindowGone watches whether the closed window itself disappears. The
// handle is checked with IsWindow; when there is none, the title has to vanish
// from the window list. Other changes in the window set are only reported as a
// hint, never as success.
func waitWindowGone(windowHandle uintptr, windowTitle string, root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker, titleBefore string) (bool, string) {
	deadline := time.Now().Add(confirmationWait)
	lower := strings.ToLower(strings.TrimSpace(windowTitle))
	for {
		gone := false
		if windowHandle != 0 {
			ok, _, _ := procIsWindow.Call(windowHandle)
			gone = ok == 0
		} else if lower != "" {
			gone = true
			scanWindows(root, walker, func(w winRef) bool {
				if strings.ToLower(strings.TrimSpace(w.node.name)) == lower {
					gone = false
					return false
				}
				return true
			})
		}
		_, title := windowSet()
		added, _ := difference(titleBefore, title)
		hint := ""
		if added != "" {
			hint = ", new: " + added
		}
		if gone {
			return true, "window gone: " + windowTitle + hint
		}
		if time.Now().After(deadline) {
			return false, "window still there: " + windowTitle + hint
		}
		time.Sleep(confirmationStep)
	}
}
