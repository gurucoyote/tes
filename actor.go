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
	// Browser orders never name a window: they address the page. A "type"
	// order that names a window is a window order, and goes to the field
	// through the same paths as chen type (review G6).
	if isBrowserOrder(r.Action) && !(r.Action == "type" && strings.TrimSpace(r.Window) != "") {
		return browserOrder(r, started)
	}
	if isOfficeOrder(r.Action) {
		// COM writes content without touching the window (chen-mrp).
		return officeOrder(root, walker, r, started)
	}

	if r.Action == "close" {
		return a.doClose(root, walker, r, out)
	}

	// Typing is an order of its own: it goes through the same policy and the
	// same write paths as chen type, but answers in the reply instead of on
	// stdout (review G6).
	if r.Action == "type" {
		res, terr := typeChecked(root, walker, r.Value, r.Element, r.Window, r.Yes, false, false)
		out.Window = res.Window
		out.Raised = res.Raised
		out.Finding = res.Finding
		if terr != nil && out.Finding == "" {
			out.Finding = terr.Error()
		}
		switch {
		case res.NotFound:
			out.Verdict = "notfound"
		case res.Verdict == deliveredVerified:
			out.Verdict = "confirmed"
		case res.Verdict == deliveredUnverified || res.Verdict == deliveredUnobserved:
			out.Verdict = "unverifiable"
		default:
			out.Verdict = "refused"
		}
		return
	}

	spec, ok := specForAction(r.Action)
	if !ok {
		out.Verdict, out.Error = "error", "unknown action "+r.Action
		return
	}
	spec.Yes = r.Yes
	depth := r.Depth
	if depth <= 0 {
		depth = 12
	}
	// The ladder is the one in engine.go: the same order the command line
	// takes, so chen act cannot fall through to a raising pattern on its own
	// (chen-69d, review F1 / A4).
	t, refusal := resolveActionTarget(root, walker, spec, r.Element, r.Window, depth, r.Yes)
	if refusal != nil {
		out.Window, out.Path = refusal.Window, refusal.Path
		switch {
		case refusal.Ambiguous:
			out.Verdict = "ambiguous"
			out.Finding = fmt.Sprintf("%q: %d hits, nothing done", r.Element, len(refusal.Hits))
		case refusal.Code == exitNotFound:
			out.Verdict = "notfound"
			out.Finding = "no element " + r.Element
		default:
			out.Verdict, out.Finding = "refused", refusal.Finding
		}
		return
	}
	defer t.release()
	out.Window, out.Path = t.window, t.path
	res := t.perform()
	out.Raised = res.Raised
	out.Finding = res.Finding
	out.Verdict = replyVerdict(res.Verdict)
	return
}

// replyVerdict turns the ladder's verdict into the word an order reply
// carries. The command line has exit codes for the same difference; the actor
// has only words.
func replyVerdict(v verdict) string {
	switch v {
	case deliveredVerified:
		return "confirmed"
	case deliveredUnverified, deliveredUnobserved:
		return "unverifiable"
	}
	return "refused"
}

// doClose closes a window through the shared close ladder: WindowPattern
// first, WM_CLOSE when the window offers none.
func (a *actor) doClose(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	r actRequest, out actReply) actReply {
	// An empty name used to match the first window on the desktop, because
	// strings.Contains(name, "") is always true (chen-69d, review A2).
	if strings.TrimSpace(r.Window) == "" {
		out.Verdict, out.Finding = "refused", "close needs a window name; an empty name does not mean \"the first window\""
		return out
	}
	res := closeWindow(root, walker, r.Window, 0, false)
	out.Window, out.Path = res.Window, ""
	out.Raised = res.Raised
	out.Finding = res.Finding
	switch {
	case res.NotFound:
		out.Verdict = "notfound"
	case res.Ambiguous:
		out.Verdict = "refused"
	case res.Verdict == deliveredVerified:
		out.Verdict = "confirmed"
	default:
		out.Verdict = "refused"
	}
	return out
}
