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
		return hr, hresultError(hr, fmt.Sprintf("pattern %d not available (HRESULT 0x%08x)", patternID, uint32(hr)))
	}
	// The pattern object is a COM reference; without this the actor leaks one
	// per action (chen-69d, review A5).
	defer p.Release()
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 1, uintptr(unsafe.Pointer(p)), 0, 0)
	if hr != 0 {
		return hr, hresultError(hr, fmt.Sprintf("call failed (HRESULT 0x%08x)", uint32(hr)))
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

// elementHWND returns the native window handle of an element, 0 when unknown.
func elementHWND(e *wa.IUIAutomationElement) uintptr {
	if e == nil {
		return 0
	}
	h, err := e.Get_CurrentNativeWindowHandle()
	if err != nil {
		return 0
	}
	return uintptr(h)
}

// focusGuardOn is focusGuard for a target that is already in front: nothing can
// be raised, so the wait and the restore are skipped. Without this the guard
// fought the dialog it had just opened itself - a modal child dialog of a
// focused window looked like focus theft, and two seconds of synthetic ALT
// presses went into it (chen-35x, review F2).
func focusGuardOn(target uintptr, tun func() error) (bool, error) {
	if target != 0 && foregroundWindow() == target {
		return false, tun()
	}
	return focusGuard(tun)
}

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
		return hr, hresultError(hr, fmt.Sprintf("pattern %d not available (HRESULT 0x%08x)", patternID, uint32(hr)))
	}
	defer p.Release()
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.Syscall(fn, 2, uintptr(unsafe.Pointer(p)), arg, 0)
	if hr != 0 {
		return hr, hresultError(hr, fmt.Sprintf("call failed (HRESULT 0x%08x)", uint32(hr)))
	}
	return 0, nil
}

// elementGone is the witness for elements that simply disappear: a dialog
// button that was pressed takes its dialog with it, while the enclosing window
// stays and the window set does not change (measured 10.11.2026 on an Excel
// dialog). Searching for the name again is cheap and needs no handle.
func elementGone(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name, kind string, maxDepth int, onlyIn string) (bool, string) {
	f := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	if f.elem == nil {
		return true, "element gone: " + name
	}
	f.discard()
	return false, ""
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
	name string, maxDepth int, onlyIn string, kind string) finding {
	n := parseNeedle(name)
	scope := parseWindowScope(onlyIn)
	var f finding

	// probe walks one window and records hits. deep adds the embedded-dialog
	// widening; it costs a four-level walk of the window.
	probe := func(w winRef, deep bool) {
		hit, ok := scope.resolve(w, walker, deep)
		if !ok {
			return
		}
		// A branch that is too deep ends, but the search goes on with the
		// next sibling. Returning false there used to abort the whole level,
		// and one deep branch (Word's ribbon) hid everything behind it - the
		// document body was never reached (found 10.11.2026).
		//
		// The first hit is kept, the walk goes on until a second one is found.
		// One hit is proof, two are a refusal: chen cannot tell which one was
		// meant, and neither can the person who reads the names.
		walkTree(hit.elem, walker, maxDepth, nil, func(child *wa.IUIAutomationElement, nd node, depth int, via string) bool {
			if kind != "" && nd.kind != kind {
				return true
			}
			if n.exact(nd) {
				if f.elem == nil {
					child.AddRef()
					f.elem = child
					f.path = hit.header + " " + via
					f.window, f.pid = w.node.name, w.node.pid
				}
				f.hits = append(f.hits, hit.header+" "+via)
				return len(f.hits) < 2
			}
			kand := strings.ToLower(strings.TrimSpace(nd.name))
			if kand != "" && strings.Contains(kand, n.text) && len(f.similar) < 5 {
				f.similar = append(f.similar, nd.kind+" "+nd.name)
			}
			return true
		})
		if hit.borrowed {
			hit.elem.Release()
		}
	}

	// Windows the --in text names are probed first. Scanning in index order made
	// every foreign window pay the embedded-dialog walk before the target was
	// even looked at (chen-t0x, measured 14.11.2026: 3-5 s for a unique button
	// in window 10, with 13 nodes). The others keep their original order and
	// follow, so a name that only lives in an embedded dialog is still found.
	var later []winRef
	scanWindows(root, walker, func(w winRef) bool {
		if len(f.hits) >= 2 {
			return false
		}
		if !scope.titleMatches(w) {
			w.elem.AddRef()
			later = append(later, w)
			return true
		}
		probe(w, len(f.hits) == 0)
		return len(f.hits) < 2
	})
	for _, w := range later {
		probe(w, len(f.hits) == 0)
		w.elem.Release()
	}
	return f
}

// logAction writes one protocol line per action. It is the recording: which
// action ran on which element and window, under which policy stage, and
// whether anything showed for it. Lines start with "act:" so a reader can tell
// them apart from observations.
func logAction(action, target, window string, pid int32, path, stage string,
	v verdict, result, finding string) {
	fmt.Printf("act: %s %q window=%q pid=%d stage=%s result=%s path=%q finding=%q\n",
		action, target, window, pid, stage, result, path, finding)
	actLogLine(action, target, window, pid, path, stage, v, result, finding)
}

// handleAction is the common flow for all element actions.
func handleAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	word string, name string, dryRun bool, maxDepth int, onlyIn string, kind string,
	patternID int32, method int, yes bool) {
	if strings.TrimSpace(name) == "" {
		fmt.Printf("name required, for example: --%s OK\n", word)
		return
	}
	f := findElementByNameFull(root, walker, name, maxDepth, onlyIn, kind)
	if f.ambiguous() {
		fmt.Print(f.ambiguity(word, name))
		logAction(word, name, f.window, f.pid, "", "-", notDelivered, "refused",
			fmt.Sprintf("ambiguous: %d hits", len(f.hits)))
		f.discard()
		os.Exit(3)
	}
	elem, path, similar, windowTitle, windowPID := f.elem, f.path, f.similar, f.window, f.pid
	if elem == nil {
		if onlyIn != "" {
			fmt.Printf("no %s %q in windows containing %q.\n", word, name, onlyIn)
		} else {
			fmt.Printf("no %s %q found.\n", word, name)
		}
		for _, a := range similar {
			fmt.Printf("  similar: %q\n", a)
		}
		// Nothing found is its own outcome, not a success and not a refusal:
		// the element is not there at all (chen-hdh).
		logAction(word, name, "", 0, "", "-", notDelivered, "not found", "")
		os.Exit(exitNotFound)
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("found: %s %q\n  at: %s\n", nd.kind, nd.name, path)
	inFront := sameAsForeground(root, walker, windowTitle, windowPID)
	allowed, stage, reason := permission(patternID, nd.name, onlyIn, elementInDialog(elem), inFront, yes)
	if !allowed {
		fmt.Println(reason)
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), notDelivered, "refused", reason)
		elem.Release()
		os.Exit(3)
	}
	fmt.Printf("policy: stage %s\n", stage)
	if dryRun {
		fmt.Println("dry run: nothing done.")
		logAction(word, nd.name, windowTitle, windowPID, path, stage.String(), notDelivered, "dry-run", "")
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

	// Phase 7: the order of the stages is a slice, the escalation rule lives in
	// runRungs, and every rung leaves one line that says whether it was skipped
	// or tried. The words in the act line stay what they were.
	rungs := []rung{
		{
			label: "legacy",
			gate:  func() bool { return stage == stageBackground },
			run: func(delivered bool) rungResult {
				st := stage.String()
				// Snapshot the window titles through user32, not UIA: if the call
				// blocks in a modal dialog, UIA does not answer for that process.
				pid32 := elementProcessID(elem)
				titlesBefore32 := topLevelTitlesOfProcess(pid32)
				returned, err := legacyAction(elem, patternID)
				raisedByLegacy := fgBefore != foregroundWindow()
				if !returned {
					// The call did not come back: a modal dialog is holding it.
					// Take that dialog as the effect and go on, so the actor
					// stays free for other orders.
					if fresh := newTitlesWin32(titlesBefore32, topLevelTitlesOfProcess(pid32)); len(fresh) > 0 {
						fmt.Printf("raised: %v\n", raisedByLegacy)
						opened := strings.Join(fresh, ", ")
						fmt.Printf("check: confirmed - dialog opened: %s\n", opened)
						return rungResult{verdict: deliveredVerified, result: "confirmed", stage: st,
							finding: "dialog opened via legacy layer: " + opened, stop: true}
					}
					fmt.Printf("raised: %v\n", raisedByLegacy)
					fmt.Println("check: unverifiable - the legacy call did not return within 1500 ms, a modal dialog is holding it. The call was not waited for.")
					fmt.Println("outcome:", outcomeNoReturn, "-", outcomeNoReturn.explain())
					return rungResult{verdict: deliveredUnverified, result: "unverifiable", stage: st,
						finding: "legacy call still running after 1500 ms", stop: true}
				}
				if err != nil {
					if !yes {
						fmt.Println("error: legacy layer failed:", err, "- repeat with --yes to raise the window.")
						return rungResult{verdict: notDelivered, result: "error", stage: st,
							finding: "legacy layer: " + err.Error(), stop: true, code: 1}
					}
					fmt.Println("legacy layer failed, raising the window:", err)
					stage = stageDisruptive
					fmt.Printf("policy: stage %s\n", stage)
					return rungResult{stage: st}
				}
				v, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
				if v != deliveredVerified {
					if gone, msg := elementGone(root, walker, nd.name, nd.kind, maxDepth, onlyIn); gone {
						v, finding = deliveredVerified, msg
					}
				}
				if v == deliveredVerified {
					fmt.Printf("raised: %v\n", raisedByLegacy || fgBefore != foregroundWindow())
					fmt.Println("check: confirmed -", finding, "(legacy layer)")
					return rungResult{verdict: deliveredVerified, result: "confirmed", stage: st,
						finding: "via legacy layer: " + finding, stop: true}
				}
				if stateBefore >= 0 {
					if !yes {
						fmt.Println("no effect in the background window; repeat with --yes to raise the window and use the pattern.")
						// Delivered, not refused: the legacy call returned, the
						// program took it, and only the effect stayed unseen.
						return rungResult{verdict: deliveredUnverified, result: "not confirmed", stage: st,
							finding: "no effect in the background window (legacy layer)", stop: true}
					}
					fmt.Println("legacy layer had no effect; raising the window and using the pattern.")
					stage = stageDisruptive
					fmt.Printf("policy: stage %s\n", stage)
					return rungResult{verdict: deliveredUnverified, result: "no effect", stage: st}
				}
				fmt.Printf("raised: %v\n", raisedByLegacy || fgBefore != foregroundWindow())
				fmt.Println("check: unverifiable -", finding, "(legacy layer, no readable state).")
				fmt.Println("The old layer ran, but this element has no state to read back, so the effect cannot be confirmed. Read the window to see the result.")
				return rungResult{verdict: deliveredUnverified, result: "unverifiable", stage: st,
					finding: "via legacy layer: " + finding, stop: true}
			},
		},
		{
			label: "pattern",
			run: func(delivered bool) rungResult {
				st := stage.String()
				raisedByPattern, err := focusGuardOn(elementHWND(elem), func() error {
					_, e := patternMethod(elem, patternID, method)
					return e
				})
				if err != nil {
					// The outcome says whether repeating could ever help;
					// "absent" never can, and a caller that does not know that
					// waits for nothing (Phase 6, chen-p3x).
					fmt.Println("error:", err)
					fmt.Println("outcome:", outcomeOf(err), "-", outcomeOf(err).explain())
					if delivered {
						// The earlier stage already delivered; this one failed.
						// That is delivered and unverified, not a failure to
						// deliver.
						return rungResult{verdict: deliveredUnverified, result: "error", stage: st,
							finding: err.Error(), stop: true, code: 4}
					}
					return rungResult{verdict: notDelivered, result: "error", stage: st,
						finding: err.Error(), stop: true, code: 1}
				}
				fmt.Printf("raised: %v (foreground was 0x%x, now 0x%x)\n", raisedByPattern || fgBefore != foregroundWindow(), fgBefore, foregroundWindow())
				v, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
				if v != deliveredVerified {
					if gone, msg := elementGone(root, walker, nd.name, nd.kind, maxDepth, onlyIn); gone {
						v, finding = deliveredVerified, msg
					}
				}
				if v == deliveredVerified {
					fmt.Println("check: confirmed -", finding)
					return rungResult{verdict: deliveredVerified, result: "confirmed", stage: st, finding: finding, stop: true}
				}
				fmt.Println("check: not confirmed -", finding)
				// The call went through, only the effect is unproven. That is a
				// verdict of its own, and it has its own exit code.
				return rungResult{verdict: deliveredUnverified, result: "not confirmed", stage: st, finding: finding, stop: true}
			},
		},
	}

	end := runRungs(rungs)
	logAction(word, nd.name, windowTitle, windowPID, path, end.stage, end.verdict, end.result, end.finding)
	if end.code != 0 {
		os.Exit(end.code)
	}
	os.Exit(end.verdict.exitCode())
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
	// Every match is collected first: with two windows sharing a title part the
	// old loop closed the first one that came by (chen-edx, review A2).
	needle := strings.ToLower(title)
	var hits []winRef
	scanWindows(root, walker, func(w winRef) bool {
		hit := false
		if index > 0 {
			hit = w.index == index
		} else if title != "" {
			hit = strings.Contains(strings.ToLower(w.node.name), needle)
		}
		if hit {
			w.elem.AddRef()
			hits = append(hits, w)
		}
		return true
	})
	if len(hits) > 1 {
		for _, w := range hits {
			w.elem.Release()
		}
		fmt.Printf("refused: %q matches %d windows, none was closed:\n", title, len(hits))
		for _, w := range hits {
			fmt.Printf("  %d  %s\n", w.index, w.header())
		}
		fmt.Println("name a longer part of the title or use --pick N")
		os.Exit(3)
	}
	if len(hits) == 0 {
		fmt.Println("no matching window found.")
		return
	}
	target = hits[0].elem
	header = hits[0].header()
	windowTitle, windowPID = hits[0].node.name, hits[0].node.pid
	fmt.Printf("window: %s\n", header)
	if dryRun {
		fmt.Println("dry run: nothing closed.")
		logAction("close", header, header, 0, "", "-", notDelivered, "dry-run", "")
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
		logAction("close", header, header, windowPID, "", "-", deliveredVerified, "confirmed", finding)
		return
	}
	fmt.Println("check: not confirmed -", finding)
	logAction("close", header, header, windowPID, "", "-", deliveredUnverified, "not confirmed", finding)
}

// modeCheck says beforehand what the policy would say about an action -
// without acting. Output in English like the rest of the policy.
func modeCheck(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, onlyIn string, yes bool) {
	f := findElementByNameFull(root, walker, name, maxDepth, onlyIn, "")
	if f.ambiguous() {
		fmt.Print(f.ambiguity("element", name))
		f.discard()
		os.Exit(3)
	}
	elem, path, windowTitle, windowPID := f.elem, f.path, f.window, f.pid
	if elem == nil {
		fmt.Printf("not found: %q\n", name)
		os.Exit(exitNotFound)
	}
	defer elem.Release()
	nd, _ := cachedNode(elem)
	inFront := sameAsForeground(root, walker, windowTitle, windowPID)
	allowed, stage, reason := permission(UIA_InvokePatternId, nd.name, onlyIn,
		elementInDialog(elem), inFront, yes)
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
	f := findElementByNameFull(root, walker, name, maxDepth, onlyIn, "")
	if f.ambiguous() {
		fmt.Print(f.ambiguity("element", name))
		f.discard()
		os.Exit(3)
	}
	elem := f.elem
	if elem == nil {
		fmt.Printf("no element %q found.\n", name)
		for _, a := range f.similar {
			fmt.Printf("  similar: %q\n", a)
		}
		return
	}
	nd, _ := cachedNode(elem)
	fmt.Printf("element: %s %q\n  at: %s\n", nd.kind, nd.name, f.path)
	fmt.Println("patterns:")
	absent := 0
	for _, m := range patternTable {
		p, _ := currentPattern(elem, wa.PATTERNID(m.ID))
		if p != nil {
			p.Release()
			fmt.Printf("  available: %s  (%d)\n", m.Name, m.ID)
			continue
		}
		// A pattern the element does not offer is not a failure to repeat:
		// it is final. Named once per pattern, so a reader knows which one
		// before asking again (Phase 6, chen-p3x).
		absent++
		fmt.Printf("  absent: %s  (%d)\n", m.Name, m.ID)
	}
	if absent > 0 {
		fmt.Printf("  %d patterns absent: final, no repeat\n", absent)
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
			hint = ", new: " + displayTitles(added)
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
