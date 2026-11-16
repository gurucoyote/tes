//go:build windows

package main

// The actor is the one place where another window is made to do something.
// One goroutine, one STA thread with its own automation object, one request at
// a time, serialised per window. The GUI submits requests and gets a reply;
// nothing else in the process touches COM to act.
//
// Decision 2026-11-12 (docs/plan-hintergrund-steuerung-2026-11-12.md): the
// action is always attempted in the background first, the effect is read back
// afterwards, and the reply says whether the window came to the front.

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	ole "github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// actRequest is one order. The reply channel is not part of the wire format.
type actRequest struct {
	Num     int    `json:"num"`
	Action  string `json:"action"`
	Element string `json:"element"`
	Window  string `json:"window"`
	Value   string `json:"value,omitempty"`
	Yes     bool   `json:"yes"`
	Depth   int    `json:"depth,omitempty"`

	reply chan actReply
}

// actReply is the answer to one order. Verdict is one of confirmed, refuted,
// unverifiable, refused, notfound, ambiguous, error. Raised says the target window came
// to the front while the action ran.
type actReply struct {
	Num     int    `json:"num"`
	Action  string `json:"action"`
	Element string `json:"element"`
	Window  string `json:"window"`
	Path    string `json:"path,omitempty"`
	Verdict string `json:"verdict"`
	Finding string `json:"finding,omitempty"`
	Raised  bool   `json:"raised"`
	Ms      int64  `json:"ms"`
	Error   string `json:"error,omitempty"`
}

// windowLocks serialises access per window. The actor and a later observer
// thread share one of these, so no two threads work on the same application.
type windowLocks struct {
	mu sync.Mutex
	m  map[string]*sync.Mutex
}

func (w *windowLocks) lock(key string) func() {
	if key == "" {
		key = "*"
	}
	w.mu.Lock()
	if w.m == nil {
		w.m = map[string]*sync.Mutex{}
	}
	l, ok := w.m[key]
	if !ok {
		l = &sync.Mutex{}
		w.m[key] = l
	}
	w.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// tryLock takes a window lock without waiting. The observer uses it to skip a
// window that the actor is working on instead of queueing behind it.
func (w *windowLocks) tryLock(key string) bool {
	if key == "" {
		key = "*"
	}
	w.mu.Lock()
	if w.m == nil {
		w.m = map[string]*sync.Mutex{}
	}
	l, ok := w.m[key]
	if !ok {
		l = &sync.Mutex{}
		w.m[key] = l
	}
	w.mu.Unlock()
	return l.TryLock()
}

// unlock releases what tryLock took.
func (w *windowLocks) unlock(key string) {
	if key == "" {
		key = "*"
	}
	w.mu.Lock()
	l, ok := w.m[key]
	w.mu.Unlock()
	if ok {
		l.Unlock()
	}
}

type actor struct {
	req   chan actRequest
	locks windowLocks
	ready chan error
	stop  chan struct{}
	once  sync.Once
}

func newActor() *actor {
	return &actor{stop: make(chan struct{})}
}

// start brings up the actor thread and waits until its automation object is
// ready. A failure here is reported instead of leaving the GUI to guess.
func (a *actor) start() error {
	a.req = make(chan actRequest, 16)
	a.ready = make(chan error, 1)
	go a.loop()
	return <-a.ready
}

// shutdown ends the actor thread. Safe to call more than once, so a command can
// defer it without watching for double calls.
func (a *actor) shutdown() {
	a.once.Do(func() { close(a.stop) })
}

// submit hands one order to the actor and waits for its reply. A GUI that must
// stay responsive uses submitAsync instead.
func (a *actor) submit(r actRequest) actReply {
	r.reply = make(chan actReply, 1)
	select {
	case a.req <- r:
	case <-a.stop:
		return actReply{Num: r.Num, Action: r.Action, Verdict: "error", Error: "actor stopped"}
	}
	return <-r.reply
}

func (a *actor) loop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// The actor needs no window of its own, and UIA is a client API: a
	// multithreaded apartment needs no message pump. In an apartment with a
	// pump on another thread the tree came back empty (measured 12.11.2026,
	// chen-p64: "no element Testhaken" inside chen gui, same order fine from
	// chen act).
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		a.ready <- fmt.Errorf("CoInitializeEx: %w", err)
		return
	}
	defer ole.CoUninitialize()

	auto, err := wa.NewUIAutomation()
	if err != nil {
		a.ready <- fmt.Errorf("NewUIAutomation: %w", err)
		return
	}
	walker, err := wa.NewTreeWalker(auto)
	if err != nil {
		a.ready <- fmt.Errorf("NewTreeWalker: %w", err)
		return
	}
	root, err := auto.GetRootElement()
	if err != nil {
		a.ready <- fmt.Errorf("GetRootElement: %w", err)
		return
	}
	a.ready <- nil

	for {
		select {
		case <-a.stop:
			return
		case r := <-a.req:
			r.reply <- a.execute(root, walker, r)
		}
	}
}

// actionPattern maps an order to the UIA pattern, its method and the control
// type it is expected to hit.
func actionPattern(action string) (int32, int, string, bool) {
	switch action {
	case "toggle":
		return UIA_TogglePatternId, 0, "", true
	case "select":
		return UIA_SelectionItemPatternId, 0, "", true
	case "expand":
		return UIA_ExpandCollapsePatternId, 0, "", true
	case "collapse":
		return UIA_ExpandCollapsePatternId, 1, "", true
	case "press":
		return UIA_InvokePatternId, 0, "Button", true
	case "default":
		return UIA_LegacyPatternId, 1, "", true
	}
	return 0, 0, "", false
}

func (a *actor) execute(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	r actRequest) (out actReply) {
	started := time.Now()
	out = actReply{Num: r.Num, Action: r.Action, Element: r.Element, Window: r.Window}
	defer func() { out.Ms = time.Since(started).Milliseconds() }()

	unlock := a.locks.lock(r.Window)
	defer unlock()

	// Browser orders never touch the tree: they go straight to the page.
	if isBrowserOrder(r.Action) {
		return browserOrder(r, started)
	}
	if isOfficeOrder(r.Action) {
		// COM writes content without touching the window (chen-mrp).
		return officeOrder(root, walker, r, started)
	}

	if r.Action == "close" {
		return a.doClose(root, walker, r, out)
	}

	patternID, method, kind, ok := actionPattern(r.Action)
	if !ok {
		out.Verdict, out.Error = "error", "unknown action "+r.Action
		return
	}
	depth := r.Depth
	if depth <= 0 {
		depth = 12
	}
	f := findElementByNameFull(root, walker, r.Element, depth, r.Window, kind)
	if f.ambiguous() {
		f.discard()
		out.Verdict = "ambiguous"
		out.Finding = fmt.Sprintf("%q: %d hits, nothing done", r.Element, len(f.hits))
		return
	}
	elem, path, windowTitle, windowPID := f.elem, f.path, f.window, f.pid
	if elem == nil {
		out.Verdict = "notfound"
		out.Finding = "no element " + r.Element
		return
	}
	defer elem.Release()
	out.Window, out.Path = windowTitle, path

	nd, _ := cachedNode(elem)
	inFront := sameAsForeground(root, walker, windowTitle, windowPID)
	allowed, stage, reason := permission(patternID, nd.name, r.Window,
		elementInDialog(elem), inFront, r.Yes)
	if !allowed {
		out.Verdict, out.Finding = "refused", reason
		return
	}

	fgBefore := foregroundWindow()
	stateBefore := patternState(elem, patternID)
	want := -1
	if patternID == UIA_ExpandCollapsePatternId {
		want = 1 - method
	}
	windowsBefore, titleBefore := windowSet()

	// Background first: the legacy layer changes the element without raising
	// the window. Measured 2026-11-10 and 2026-11-12 for tick, button, select.
	if stage == stageBackground || patternID == UIA_LegacyPatternId {
		pid32 := elementProcessID(elem)
		titlesBefore32 := topLevelTitlesOfProcess(pid32)
		returned, err := legacyAction(elem, patternID)
		restored := fgBefore != foregroundWindow()
		if !returned {
			// A modal dialog is holding the call. Detect it through user32 -
			// UIA does not answer for a process stuck in a modal call - and
			// keep the actor free.
			fresh := newTitlesWin32(titlesBefore32, topLevelTitlesOfProcess(pid32))
			if len(fresh) > 0 {
				out.Raised = restored
				out.Verdict, out.Finding = "confirmed", "dialog opened via legacy layer: "+strings.Join(fresh, ", ")
				return
			}
			out.Raised = restored
			out.Verdict, out.Finding = "unverifiable", "legacy call did not return within 1500 ms, a modal dialog is holding it"
			return
		}
		if err != nil {
			// The legacy layer did not run (element offers no
			// LegacyIAccessible). Falling through to the pattern path here
			// raised the window without --yes (chen-69d, review F1): the
			// background attempt ends unverifiable instead, and --yes is what
			// authorises the raise.
			out.Raised = restored || fgBefore != foregroundWindow()
			if !r.Yes {
				out.Verdict = "unverifiable"
				out.Finding = "legacy layer not available (" + err.Error() + ") and the pattern path raises the window; repeat with --yes if that is acceptable"
				return
			}
		}
		if err == nil {
			v, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
			if v != deliveredVerified {
				if gone, msg := elementGone(root, walker, nd.name, nd.kind, depth, r.Window); gone {
					v, finding = deliveredVerified, msg
				}
			}
			switch {
			case v == deliveredVerified:
				out.Raised = restored || fgBefore != foregroundWindow()
				out.Verdict, out.Finding = "confirmed", "legacy layer: "+finding
				return
			case stateBefore < 0:
				// No readable state: the legacy call already ran, so repeating
				// the action through the pattern would act twice. Report that
				// the effect cannot be read instead.
				out.Raised = restored || fgBefore != foregroundWindow()
				out.Verdict, out.Finding = "unverifiable", "legacy layer: "+finding
				return
			case !r.Yes:
				// No permission to raise the window. Only a pattern the
				// measurement matrix released may fall through to the
				// pattern path anyway.
				if safe, _ := backgroundRelease(patternID); !safe {
					out.Raised = restored || fgBefore != foregroundWindow()
					out.Verdict, out.Finding = "unverifiable", "no effect in the background, legacy layer: "+finding
					return
				}
			}
			// A readable state that did not change, or --yes: the pattern path
			// is the only remaining way, and it may raise the window.
		}
	}

	raisedByPattern, err := focusGuardOn(elementHWND(elem), func() error {
		_, e := patternMethod(elem, patternID, method)
		return e
	})
	out.Raised = raisedByPattern || fgBefore != foregroundWindow()
	if err != nil {
		out.Verdict, out.Error = "error", err.Error()
		return
	}
	v, finding := confirmAction(root, walker, elem, patternID, stateBefore, want, windowsBefore, titleBefore)
	if v != deliveredVerified {
		if gone, msg := elementGone(root, walker, nd.name, nd.kind, depth, r.Window); gone {
			v, finding = deliveredVerified, msg
		}
	}
	if v == deliveredVerified {
		out.Verdict, out.Finding = "confirmed", finding
		return
	}
	out.Verdict, out.Finding = "refuted", finding
	return
}

// doClose closes a window through WindowPattern.Close, which is the one path
// measured never to raise it (2026-11-10).
func (a *actor) doClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	r actRequest, out actReply) actReply {
	// An empty name used to match the first window on the desktop, because
	// strings.Contains(name, "") is always true (chen-69d, review A2).
	if strings.TrimSpace(r.Window) == "" {
		out.Verdict, out.Finding = "refused", "close needs a window name; an empty name does not mean \"the first window\""
		return out
	}
	var target *wa.IUIAutomationElement
	var windowTitle string
	var windowPID int32
	needle := strings.ToLower(r.Window)
	var hits []*wa.IUIAutomationElement
	var titles []string
	var pids []int32
	scanWindows(root, walker, func(w winRef) bool {
		if strings.Contains(strings.ToLower(w.node.name), needle) {
			w.elem.AddRef()
			hits = append(hits, w.elem)
			titles = append(titles, w.node.name)
			pids = append(pids, w.node.pid)
		}
		return true
	})
	// More than one window is not a target. Closing the first match closed the
	// wrong window as soon as two windows shared a title part (chen-edx, A2).
	if len(hits) > 1 {
		for _, h := range hits {
			h.Release()
		}
		var b strings.Builder
		fmt.Fprintf(&b, "refused: %q matches %d windows, none was closed:", r.Window, len(hits))
		for i := range hits {
			fmt.Fprintf(&b, " %q (pid=%d)", titles[i], pids[i])
		}
		fmt.Fprint(&b, " - name a longer part of the title or use the window number")
		out.Verdict, out.Finding = "refused", b.String()
		return out
	}
	if len(hits) == 1 {
		target = hits[0]
		windowTitle, windowPID = titles[0], pids[0]
	}
	if target == nil {
		out.Verdict, out.Finding = "notfound", "no window "+r.Window
		return out
	}
	defer target.Release()
	out.Window = windowTitle

	fgBefore := foregroundWindow()
	_, titleBefore := windowSet()
	var windowHandle uintptr
	if h, err := target.Get_CurrentNativeWindowHandle(); err == nil {
		windowHandle = uintptr(h)
	}
	raisedByClose, err := focusGuardOn(elementHWND(target), func() error {
		_, e := patternMethod(target, UIA_WindowPatternId, 0)
		return e
	})
	if err != nil {
		out.Verdict, out.Error = "error", err.Error()
		return out
	}
	out.Raised = raisedByClose || fgBefore != foregroundWindow()
	confirmed, finding := waitWindowGone(windowHandle, windowTitle, root, walker, titleBefore)
	if confirmed {
		out.Verdict, out.Finding = "confirmed", finding
		return out
	}
	out.Verdict, out.Finding = "refuted", finding
	_ = windowPID
	return out
}
