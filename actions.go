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
	procIsWindowEnabled   = user32.NewProc("IsWindowEnabled")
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
	// per action (tes-69d, review A5).
	defer p.Release()
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ = syscall.SyscallN(fn, uintptr(unsafe.Pointer(p)))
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
	debug := os.Getenv("TES_DEBUG_RESTORE") != ""
	attempt := 0
	for {
		if foregroundWindow() == target {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		// A window that is closed, or locked by a dialog of its own, cannot
		// come to the front. Every further round would only send ALT presses
		// into the program that is there.
		if ok, _, _ := procIsWindowEnabled.Call(target); ok == 0 {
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
// presses went into it (tes-35x, review F2).
func focusGuardOn(target uintptr, tun func() error) (bool, error) {
	if target != 0 && foregroundWindow() == target {
		return false, tun()
	}
	return focusGuard(windowPID(target), tun)
}

// focusGuard runs one action and reports whether the foreground moved to the
// target while it ran, restoring it if it did. It is the honest version of
// withFocusGuard: a caller that must know whether the window came to the front
// (the actor's raised flag) asks this one.
//
// pid is the target's process, 0 when unknown. A window of any other program
// that comes to the front meanwhile was called by the person: pulling them
// back would be the very focus theft this guard is here to undo.
func focusGuard(pid uint32, tun func() error) (bool, error) {
	before := foregroundWindow()
	err := tun()
	if before == 0 {
		return false, err
	}
	raised := false
	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		// Zero means that Windows is between two windows, not that one was
		// raised.
		if now := foregroundWindow(); now != before && now != 0 && (pid == 0 || windowPID(now) == pid) {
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
	hr, _, _ = syscall.SyscallN(fn, uintptr(unsafe.Pointer(p)), arg)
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
	// An element without a name cannot be looked for again, and a tree that
	// does not answer holds nothing at all; neither is a witness.
	if strings.TrimSpace(name) == "" {
		return false, ""
	}
	first, err := walker.GetFirstChildElement(root)
	if err != nil || first == nil {
		return false, ""
	}
	first.Release()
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
	// The caller gives its reference back as soon as this returns, and after
	// legacyWait the call below may still be using the element.
	elem.AddRef()
	go func() {
		defer elem.Release()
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
	if n.text == "" {
		// "id:" alone would match every element that carries no id.
		return f
	}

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
		// One hit is proof, two are a refusal: tes cannot tell which one was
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
	// even looked at (tes-t0x, measured 14.11.2026: 3-5 s for a unique button
	// in window 10, with 13 nodes). The others keep their original order and
	// follow, so a name that only lives in an embedded dialog is still found.
	//
	// A window whose title is exactly the --in text is the one meant, also for
	// a title that comes from --pick: "Editor" must not reach into "Notes -
	// Editor" when the element is missing where it was looked for.
	var named, later []winRef
	var titles []string
	scanWindows(root, walker, func(w winRef) bool {
		w.elem.AddRef()
		if scope.titleMatches(w) {
			named = append(named, w)
			titles = append(titles, w.node.name)
		} else {
			later = append(later, w)
		}
		return true
	})
	order := append(named[:len(named):len(named)], later...)
	if exact := exactTitles(titles, scope.titlePart); len(exact) > 0 {
		order = nil
		for _, i := range exact {
			order = append(order, named[i])
		}
	}
	for _, w := range order {
		if len(f.hits) >= 2 {
			break
		}
		probe(w, len(f.hits) == 0)
	}
	for _, w := range append(named, later...) {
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

// handleAction is the command line on top of the one ladder in engine.go. It
// resolves the target, prints what was found, and hands the action over. Every
// decision about the stages lives in the engine.
func handleAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	word string, name string, dryRun bool, maxDepth int, onlyIn string, kind string,
	patternID int32, method int, yes bool) {

	spec := actionSpec{Action: word, PatternID: patternID, Method: method, Kind: kind, Yes: yes}
	t, refusal := resolveActionTarget(root, walker, spec, name, onlyIn, maxDepth, yes)
	if refusal != nil {
		switch {
		case refusal.Ambiguous:
			fmt.Print(refusal.ambiguity(word))
			logAction(word, name, refusal.Window, refusal.PID, "", "-", notDelivered, "refused",
				fmt.Sprintf("ambiguous: %d hits", len(refusal.Hits)))
			os.Exit(3)
		case refusal.Code == exitNotFound:
			if onlyIn != "" {
				fmt.Printf("no %s %q in windows containing %q.\n", word, name, onlyIn)
			} else {
				fmt.Printf("no %s %q found.\n", word, name)
			}
			for _, a := range refusal.Similar {
				fmt.Printf("  similar: %q\n", a)
			}
			// Nothing found is its own outcome, not a success and not a
			// refusal: the element is not there at all (tes-hdh).
			logAction(word, name, "", 0, "", "-", notDelivered, "not found", "")
			os.Exit(exitNotFound)
		default:
			fmt.Println(refusal.Finding)
			logAction(word, name, refusal.Window, refusal.PID, refusal.Path, "-",
				notDelivered, "refused", refusal.Finding)
			os.Exit(refusal.Code)
		}
	}
	defer t.release()

	fmt.Printf("found: %s %q\n  at: %s\n", t.kind, t.name, t.path)
	fmt.Printf("policy: stage %s\n", t.stage)
	if dryRun {
		fmt.Println("dry run: nothing done.")
		logAction(word, t.name, t.window, t.pid, t.path, t.stage.String(), notDelivered, "dry-run", "")
		return
	}

	out := t.perform()
	for _, n := range out.Notes {
		fmt.Println(n)
	}
	fmt.Printf("raised: %v\n", out.Raised)
	fmt.Println("check:", out.Result, "-", out.Finding)
	logAction(word, t.name, t.window, t.pid, t.path, out.Stage.String(),
		out.Verdict, out.Result, out.Finding)
	if out.Code != 0 {
		os.Exit(out.Code)
	}
	os.Exit(out.Verdict.exitCode())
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

// modeClose closes a window through the shared close ladder.
func modeClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, dryRun bool) {
	out := closeWindow(root, walker, title, index, dryRun)
	if out.NotFound {
		fmt.Println("no matching window found.")
		logAction("close", title, "", 0, "", "-", notDelivered, "not found", "")
		os.Exit(exitNotFound)
	}
	if out.Ambiguous {
		fmt.Printf("refused: %s\n", out.Finding)
		for _, c := range out.Candidates {
			fmt.Printf("  %s\n", c)
		}
		fmt.Println("name a longer part of the title or use --pick N")
		logAction("close", title, "", 0, "", "-", notDelivered, "refused", out.Finding)
		os.Exit(3)
	}
	if dryRun {
		fmt.Printf("window: %s\n", out.Header)
		fmt.Println("dry run: nothing closed.")
		logAction("close", out.Window, out.Window, out.PID, "", "-", notDelivered, "dry-run", "")
		return
	}
	fmt.Printf("window: %s\n", out.Header)
	for _, n := range out.Notes {
		fmt.Println(n)
	}
	fmt.Printf("close triggered. raised: %v\n", out.Raised)
	fmt.Println("check:", out.Result, "-", out.Finding)
	logAction("close", out.Window, out.Window, out.PID, "", "-", out.Verdict, out.Result, out.Finding)
	os.Exit(out.Verdict.exitCode())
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
// offers, tes asks for all known ones and names the present ones.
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
		os.Exit(exitNotFound)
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
		// before asking again (Phase 6, tes-p3x).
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
		added, _, _ := windowChanges(titleBefore, title, 0)
		hint := ""
		if len(added) > 0 {
			hint = ", new: " + strings.Join(added, ", ")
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
