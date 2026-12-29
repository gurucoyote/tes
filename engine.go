//go:build windows

package main

// One ladder for every action.
//
// Until 16.11.2026 there were three ladders: handleAction for the command
// line, actor.execute for tes act and tes gui, and dialogPress for macros.
// They disagreed about what a background action may do. The actor fell through
// to the raising pattern without asking (review F1), the macro pressed
// consequential buttons without consulting the policy, and each had its own
// idea of when a step counts as delivered. This file holds the ladder once:
// the callers resolve the target and read the outcome, nothing else.
//
// The order of the steps is still the order that was measured (see
// docs/messmatrix-2026-11-12.md): a step that changes the element without
// raising its window first, a step that raises only after --yes, and the
// after-check always.

import (
	"fmt"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

const wmClose = 0x0010

// actionSpec is what to do with an element, independent of who asked.
type actionSpec struct {
	Action    string // press, toggle, select, expand, collapse, default
	PatternID int32
	Method    int
	// Kind narrows the search ("Button"); "" accepts any control type.
	Kind string
	// Yes allows the step that raises the window, and a consequential name.
	Yes bool
	// Quiet accepts a delivery whose effect cannot be seen. A click in an
	// ordinary window changes neither a pattern state nor the window set, so
	// nothing can prove it; the caller says it does not need proof.
	Quiet bool
}

// actTarget is one resolved element plus everything the ladder needs.
type actTarget struct {
	root   *wa.IUIAutomationElement
	walker *wa.IUIAutomationTreeWalker

	elem *wa.IUIAutomationElement
	kind string
	name string
	path string

	window string
	pid    int32
	// inFront says the target window is the foreground window already. The
	// policy and the ladder both read it.
	inFront bool
	stage   stage

	spec          actionSpec
	depth         int
	onlyIn        string
	stateBefore   int
	want          int
	windowsBefore int
	titleBefore   string
	fgBefore      uintptr
	// pids are the processes a raised window can belong to: the one of the
	// element and the one of its top level window, which differ for store
	// apps. Read before the action, because a UIA call blocks while a modal
	// dialog holds it.
	pids [2]uint32
	// before is a shallow witness of the window content, taken only where an
	// effect would show inside the window instead of in the window set (A6).
	before string
	// raised records that the foreground moved to the target while a step ran.
	raised bool
	// ran records that at least one step reached the program. It separates
	// "nothing was delivered" from "steps ran, no effect showed".
	ran bool
}

// actionOutcome is the answer of the ladder.
type actionOutcome struct {
	Verdict verdict
	Result  string // confirmed, not confirmed, unverifiable, error
	Finding string
	Stage   stage
	Raised  bool
	// Code overrides the exit code when it differs from the verdict's own.
	Code int
	// Notes are short lines for a human. The actor and the macro ignore them.
	Notes []string
}

// actionRefusal is why no ladder ran at all.
type actionRefusal struct {
	Verdict   verdict
	Finding   string
	Code      int
	Ambiguous bool
	Hits      []string

	Similar []string
	Kind    string
	Name    string
	Window  string
	Path    string
	PID     int32
}

// ambiguity is the refusal text for a name that hits more than once. It
// repeats the place of every hit, because "ambiguous" alone leaves a reader
// with nothing to do.
func (r *actionRefusal) ambiguity(word string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "refused: %s %q is ambiguous, %d hits, nothing done.\n", word, r.Name, len(r.Hits))
	for _, h := range r.Hits {
		fmt.Fprintf(&b, "  at: %s\n", h)
	}
	return b.String()
}

// specForAction is the one place that maps a word to pattern, method and
// expected control type, for the command line and for tes act alike.
func specForAction(action string) (actionSpec, bool) {
	patternID, method, kind, ok := actionPattern(action)
	if !ok {
		return actionSpec{}, false
	}
	return actionSpec{Action: action, PatternID: patternID, Method: method, Kind: kind}, true
}

// resolveActionTarget finds the element and asks the policy whether the
// action may start. Everything that decides about a raise happens here, once.
func resolveActionTarget(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	spec actionSpec, name, onlyIn string, depth int, yes bool) (*actTarget, *actionRefusal) {

	name = strings.TrimSpace(name)
	if name == "" {
		return nil, &actionRefusal{Verdict: notDelivered, Code: 2,
			Finding: fmt.Sprintf("name required, for example: --%s OK", spec.Action)}
	}
	if depth <= 0 {
		depth = 14
	}
	spec.Yes = yes
	f := findElementByNameFull(root, walker, name, depth, onlyIn, spec.Kind)
	if f.ambiguous() {
		r := &actionRefusal{Verdict: notDelivered, Code: 3, Ambiguous: true,
			Hits: f.hits, Name: name, Window: f.window, PID: f.pid}
		f.discard()
		return nil, r
	}
	elem := f.elem
	if elem == nil {
		return nil, &actionRefusal{Verdict: notDelivered, Code: exitNotFound,
			Similar: f.similar, Name: name, Finding: "no element " + name}
	}
	nd, _ := cachedNode(elem)
	t := &actTarget{
		root: root, walker: walker, elem: elem,
		kind: nd.kind, name: nd.name, path: f.path,
		window: f.window, pid: f.pid,
		spec: spec, depth: depth, onlyIn: onlyIn,
	}
	t.inFront = sameAsForeground(root, walker, t.window, t.pid)
	allowed, st, reason := permission(spec.PatternID, nd.name, onlyIn,
		elementInDialog(elem), t.inFront, yes)
	if !allowed {
		elem.Release()
		return nil, &actionRefusal{Verdict: notDelivered, Code: 3, Finding: reason,
			Kind: nd.kind, Name: nd.name, Window: t.window, PID: t.pid, Path: t.path}
	}
	t.stage = st
	return t, nil
}

// release gives the element back. Every caller holds the result of a
// successful resolve and owes this call.
func (t *actTarget) release() {
	if t != nil && t.elem != nil {
		t.elem.Release()
		t.elem = nil
	}
}

func (t *actTarget) hwnd() uintptr { return elementHWND(t.elem) }

// topHWND is the handle of the window the element sits in. The foreground guard
// compares against this one, not against the control's own handle: a BUTTON
// never owns the foreground, so the guard could not tell "the target window is
// already in front" and fought the dialog it had just opened (tes-35x,
// measured 16.11.2026: a press on a button of the foreground window reported
// "focus restored." and took the foreground back from its own dialog).
func (t *actTarget) topHWND() uintptr {
	h := t.hwnd()
	if h == 0 {
		if t.inFront {
			// A control without a window of its own (WPF, XAML, web) sits in
			// the window that is known to be in front.
			return foregroundWindow()
		}
		return 0
	}
	if r, _, _ := procGetAncestor.Call(h, 2); r != 0 { // GA_ROOT
		return r
	}
	return h
}

// escalate marks that the next step is one that may raise the window.
func (t *actTarget) escalate() { t.stage = stageDisruptive }

// clickableWin32 reports whether BM_CLICK is worth a try: a classic button
// control with its own window handle. BM_CLICK on anything else is noise.
func (t *actTarget) clickableWin32() bool {
	if t.hwnd() == 0 {
		return false
	}
	switch t.kind {
	case "Button", "CheckBox", "RadioButton", "SplitButton":
		return true
	}
	return false
}

// needsWindowWitness reports whether the effect of this action would show
// inside the window rather than in the window set. Then the content is read
// before the action, so an in-app click can be confirmed afterwards (A6).
func (t *actTarget) needsWindowWitness() bool {
	if t.inFront {
		return false
	}
	return t.spec.PatternID == UIA_InvokePatternId || t.spec.PatternID == UIA_LegacyPatternId
}

// perform runs the ladder for a resolved target.
func (t *actTarget) perform() actionOutcome {
	t.stateBefore = patternState(t.elem, t.spec.PatternID)
	t.want = -1
	if t.spec.PatternID == UIA_ExpandCollapsePatternId {
		// Expand = 0, Collapse = 1; the state counts the other way round
		// (measured 10.11.2026).
		t.want = 1 - t.spec.Method
	}
	t.windowsBefore, t.titleBefore = windowSet()
	t.fgBefore = foregroundWindow()
	t.pids = [2]uint32{elementProcessID(t.elem), windowPID(t.topHWND())}
	if t.needsWindowWitness() {
		t.before = t.windowWitness()
	}

	end := runRungs(t.rungs())
	out := actionOutcome{
		Verdict: end.verdict, Result: end.result, Finding: end.finding,
		Stage: t.stage, Raised: t.raised, Code: end.code, Notes: end.notes,
	}
	if end.note != "" {
		out.Notes = append([]string{end.note}, out.Notes...)
	}
	if out.Result == "" {
		out.Result = "not delivered"
	}
	// A step reached the program but the next one refused: that is delivered
	// and unverified, never a refusal (the escalation rule).
	if out.Verdict == notDelivered && t.ran {
		out.Verdict = deliveredUnverified
		out.Result = "not confirmed"
		out.Code = 0
		if out.Finding == "" {
			out.Finding = "the free steps ran, no effect showed"
		}
	}
	// Raised answers "did tes bring the window forward". A target that was in
	// front can open a dialog that takes the foreground; that is the program's
	// own doing, not tes raising anything (tes-35x, measured 16.11.2026).
	// The pattern steps give the focus back themselves; the legacy layer and
	// BM_CLICK raise nothing by intent, but the program may.
	if !t.raised && !t.inFront && out.Verdict.delivered() && t.cameForwardSoon() {
		out.Raised = true
		if !restoreFocus(t.fgBefore) {
			out.Notes = append(out.Notes, "The window came to the front and the focus could not be given back.")
		}
	}
	return out
}

// cameForwardSoon waits as long as focusGuard does: a dialog the action opens
// takes the foreground a moment after the effect has shown.
func (t *actTarget) cameForwardSoon() bool {
	for deadline := time.Now().Add(400 * time.Millisecond); ; time.Sleep(20 * time.Millisecond) {
		now := foregroundWindow()
		if cameForward(t.fgBefore, now, windowPID(now), t.pids) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
	}
}

// rungs is the order of the steps for this action and this stage.
func (t *actTarget) rungs() []rung {
	pid32 := elementProcessID(t.elem)
	switch t.spec.PatternID {
	case UIA_ExpandCollapsePatternId:
		// Expand and collapse name a direction. The pattern is the step that
		// knows the direction; DoDefaultAction only toggles blindly (review
		// F5). The legacy step stays as the fallback when the pattern is
		// absent.
		return []rung{t.expandCollapseRung(), t.legacyRung(pid32), t.patternRung()}
	case UIA_WindowPatternId:
		return []rung{t.patternRung()}
	}
	return []rung{t.legacyRung(pid32), t.win32Rung(), t.patternRung()}
}

// confirm is the after-check every step shares: the window content, the
// pattern state, the window set, and the element itself.
func (t *actTarget) confirm() (verdict, string) {
	var witness func() string
	if t.before != "" {
		witness = t.windowWitness
	}
	v, finding := confirmAction(t.root, t.walker, t.elem, t.spec.PatternID,
		t.stateBefore, t.want, t.windowsBefore, t.titleBefore, witness, t.before)
	if v == deliveredVerified {
		return v, finding
	}
	if gone, msg := elementGone(t.root, t.walker, t.name, t.kind, t.depth, t.onlyIn); gone {
		return deliveredVerified, msg
	}
	return v, finding
}

// legacyRung is the layer that changes an element without raising its window.
func (t *actTarget) legacyRung(pid32 uint32) rung {
	return rung{
		label: "legacy",
		gate: func() bool {
			return t.stage == stageBackground || t.spec.PatternID == UIA_LegacyPatternId
		},
		run: func(delivered bool) rungResult {
			st := t.stage.String()
			titlesBefore := topLevelTitlesOfProcess(pid32)
			returned, err := legacyAction(t.elem, t.spec.PatternID)
			// An error is an answer without delivery; no answer at all means
			// the call is still running in the program.
			t.ran = t.ran || !returned || err == nil
			if !returned {
				// A modal dialog is holding the call: that dialog is the
				// effect, and the actor must stay free for other orders.
				if fresh := newTitlesWin32(titlesBefore, topLevelTitlesOfProcess(pid32)); len(fresh) > 0 {
					return rungResult{verdict: deliveredVerified, result: "confirmed", stage: st,
						finding: "dialog opened via legacy layer: " + strings.Join(fresh, ", "), stop: true}
				}
				return rungResult{verdict: deliveredUnverified, result: "unverifiable", stage: st,
					finding: "legacy call did not return within 1500 ms, a modal dialog is holding it",
					stop:    true, note: "The call was not waited for."}
			}
			if err != nil {
				// No legacy layer here (or it refused). Nothing was delivered,
				// so the free steps may still try; the raising step does not
				// follow without --yes (review F1).
				return rungResult{verdict: notDelivered, result: "legacy failed", stage: st,
					finding: "legacy layer: " + err.Error(), undelivered: true,
					note: "legacy layer failed: " + err.Error()}
			}
			v, finding := t.confirm()
			if v == deliveredVerified {
				return rungResult{verdict: v, result: "confirmed", stage: st,
					finding: "via legacy layer: " + finding, stop: true}
			}
			if t.stateBefore >= 0 {
				if t.spec.Yes {
					t.escalate()
					return rungResult{verdict: deliveredUnverified, result: "no effect", stage: st,
						finding: "no effect in the background window (legacy layer)"}
				}
				return rungResult{verdict: deliveredUnverified, result: "not confirmed", stage: st,
					finding: "no effect in the background window (legacy layer)", stop: true,
					note: "no effect in the background window; repeat with --yes to raise the window and use the pattern."}
			}
			// No readable state: the call may have worked without showing it.
			// Repeating it would act twice, so the ladder ends here.
			return rungResult{verdict: deliveredUnverified, result: "unverifiable", stage: st,
				finding: "via legacy layer: " + finding, stop: true,
				note: "The legacy layer ran, but this element has no state to read back. Read the window to see the result."}
		},
	}
}

// win32Rung clicks a classic control with BM_CLICK, the message its own
// window procedure expects. It moves no focus and needs no permission: the
// click happens inside the window wherever it is.
func (t *actTarget) win32Rung() rung {
	return rung{
		label: "win32",
		gate: func() bool {
			return t.stage == stageBackground && t.clickableWin32()
		},
		run: func(delivered bool) rungResult {
			st := t.stage.String()
			if delivered {
				// An earlier step already reached the program; a click now
				// would act twice.
				return rungResult{verdict: notDelivered, undelivered: true, stage: st}
			}
			hwnd := t.hwnd()
			if hwnd == 0 {
				return rungResult{verdict: notDelivered, undelivered: true, stage: st}
			}
			if sent, _, e := procPostMessageW.Call(hwnd, bmClick, 0, 0); sent == 0 {
				return rungResult{verdict: notDelivered, result: "not delivered", stage: st,
					finding: "BM_CLICK: " + e.Error(), undelivered: true}
			}
			t.ran = true
			v, finding := t.confirm()
			if v == deliveredVerified {
				return rungResult{verdict: v, result: "confirmed", stage: st,
					finding: "via BM_CLICK: " + finding, stop: true}
			}
			return t.clickUnseen(st, finding)
		},
	}
}

// clickUnseen answers for a click that was delivered without a visible effect.
// Only a readable state that stayed the same proves that nothing happened;
// without one the next step could press the button a second time.
func (t *actTarget) clickUnseen(st, finding string) rungResult {
	r := rungResult{verdict: notDelivered, result: "not confirmed", stage: st,
		finding: "BM_CLICK: " + finding, undelivered: true,
		note: "BM_CLICK showed no effect."}
	if t.stateBefore < 0 {
		r.verdict, r.result, r.undelivered, r.stop = deliveredUnverified, "unverifiable", false, true
		r.note = "BM_CLICK was sent, but this element has no state to read back. Read the window to see the result."
	}
	return r
}

// expandCollapseRung expands or collapses in the named direction. It runs
// under the focus guard, so a provider that pulls its window forward anyway is
// put back and reported.
func (t *actTarget) expandCollapseRung() rung {
	return rung{
		label: "expandcollapse",
		run: func(delivered bool) rungResult {
			st := t.stage.String()
			if delivered || t.inFront {
				return rungResult{verdict: notDelivered, undelivered: true, stage: st}
			}
			if t.stateBefore >= 0 && t.stateBefore == t.want {
				return rungResult{verdict: deliveredVerified, result: "confirmed", stage: st,
					finding: "already " + stateText(t.spec.PatternID, t.want), stop: true}
			}
			raised, err := focusGuardOn(t.topHWND(), func() error {
				_, e := patternMethod(t.elem, t.spec.PatternID, t.spec.Method)
				return e
			})
			if raised {
				t.raised = true
			}
			if err != nil {
				return rungResult{verdict: notDelivered, result: "not available", stage: st,
					finding: "ExpandCollapsePattern: " + err.Error(), undelivered: true}
			}
			t.ran = true
			v, finding := t.confirm()
			if v == deliveredVerified {
				return rungResult{verdict: v, result: "confirmed", stage: st,
					finding: "via ExpandCollapsePattern: " + finding, stop: true}
			}
			return rungResult{verdict: deliveredUnverified, result: "not confirmed", stage: st,
				finding: "via ExpandCollapsePattern: " + finding, stop: true}
		},
	}
}

// patternRung is the UIA pattern. Outside a foreground window it may raise,
// and that needs --yes unless the measurement matrix released the pattern.
func (t *actTarget) patternRung() rung {
	return rung{
		label: "pattern",
		run: func(delivered bool) rungResult {
			st := t.stage.String()
			if !t.inFront && !t.spec.Yes {
				if safe, _ := backgroundRelease(t.spec.PatternID); !safe {
					return rungResult{verdict: notDelivered, result: "refused", stage: st,
						finding: "the pattern path would raise the window; repeat with --yes",
						stop:    true, code: 3,
						note: "The background window showed no effect. Repeat with --yes to raise it and use the pattern."}
				}
			}
			if !t.inFront {
				t.escalate()
				st = t.stage.String()
			}
			raised, err := focusGuardOn(t.topHWND(), func() error {
				_, e := patternMethod(t.elem, t.spec.PatternID, t.spec.Method)
				return e
			})
			if raised {
				t.raised = true
			}
			if err != nil {
				if delivered {
					return rungResult{verdict: deliveredUnverified, result: "error", stage: st,
						finding: err.Error(), stop: true, code: 4}
				}
				return rungResult{verdict: notDelivered, result: "error", stage: st,
					finding: err.Error(), stop: true, code: 1}
			}
			t.ran = true
			v, finding := t.confirm()
			if v == deliveredVerified {
				return rungResult{verdict: v, result: "confirmed", stage: st, finding: finding, stop: true}
			}
			return rungResult{verdict: deliveredUnverified, result: "not confirmed", stage: st,
				finding: finding, stop: true}
		},
	}
}

// topWindowOf walks up to the window element that holds the target.
func topWindowOf(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) *wa.IUIAutomationElement {
	if e == nil {
		return nil
	}
	cur := e
	cur.AddRef()
	for range 16 {
		nd, err := cachedNode(cur)
		if err == nil && nd.kind == "Window" {
			return cur
		}
		parent, perr := walker.GetParentElement(cur)
		cur.Release()
		if perr != nil || parent == nil {
			return nil
		}
		cur = parent
	}
	cur.Release()
	return nil
}

// windowWitness is a compact reading of the window content: path, name and
// visibility to depth three, on a short budget. It is cheap enough to take
// before a background click, and a changed label or counter is enough to
// confirm the click. A reading that was cut short is none: two of them differ
// by how far they came, and that would confirm a click that did nothing.
func (t *actTarget) windowWitness() string {
	top := topWindowOf(t.elem, t.walker)
	if top == nil {
		return ""
	}
	defer top.Release()
	var b strings.Builder
	budget := newBudgetFor(150 * time.Millisecond)
	st := walkTree(top, t.walker, 3, budget, func(_ *wa.IUIAutomationElement, nd node, _ int, via string) bool {
		b.WriteString(via)
		b.WriteByte('|')
		b.WriteString(nd.name)
		if nd.offscreen {
			b.WriteString("|off")
		}
		b.WriteByte('\n')
		return true
	})
	if st.cut > 0 || st.unreadable > 0 {
		return ""
	}
	return b.String()
}

// closeOutcome is the answer of closeWindow.
type closeOutcome struct {
	Verdict verdict
	Result  string
	Finding string
	Header  string
	Window  string
	PID     int32

	Raised     bool
	Ambiguous  bool
	Candidates []string
	NotFound   bool
	DryRun     bool
	Notes      []string
}

// closeWindow closes one window: WindowPattern first (measured never to raise
// it), WM_CLOSE when the window offers no WindowPattern (review F5). The
// witness is the window handle, never the window count.
func closeWindow(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	title string, index int, dryRun bool) closeOutcome {

	var out closeOutcome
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
	// More than one window is not a target: closing the first match closed the
	// wrong window as soon as two windows shared a title part (tes-edx).
	if len(hits) > 1 {
		for _, w := range hits {
			out.Candidates = append(out.Candidates, w.header())
			w.elem.Release()
		}
		out.Ambiguous = true
		out.Verdict = notDelivered
		out.Finding = fmt.Sprintf("%q matches %d windows, none was closed", title, len(hits))
		return out
	}
	if len(hits) == 0 {
		out.NotFound = true
		out.Verdict = notDelivered
		out.Finding = "no matching window found"
		return out
	}
	target := hits[0].elem
	defer target.Release()
	out.Header = hits[0].header()
	out.Window, out.PID = hits[0].node.name, hits[0].node.pid
	if dryRun {
		// Resolved, nothing closed: the caller prints the window and stops.
		out.DryRun = true
		return out
	}

	fgBefore := foregroundWindow()
	_, titleBefore := windowSet()
	// The handle is the only reliable witness (measured 10.11.2026, tes-nny).
	windowHandle := elementHWND(target)
	raised, err := focusGuardOn(windowHandle, func() error {
		_, e := patternMethod(target, UIA_WindowPatternId, 0)
		return e
	})
	out.Raised = raised
	if err != nil {
		if windowHandle == 0 {
			out.Verdict = notDelivered
			out.Result = "error"
			out.Finding = err.Error()
			return out
		}
		// No WindowPattern: WM_CLOSE closes it without touching the focus.
		if sent, _, e := procPostMessageW.Call(windowHandle, wmClose, 0, 0); sent == 0 {
			out.Verdict, out.Result, out.Finding = notDelivered, "error", err.Error()+"; WM_CLOSE: "+e.Error()
			return out
		}
		out.Notes = append(out.Notes, "no WindowPattern, sent WM_CLOSE")
	}
	confirmed, finding := waitWindowGone(windowHandle, out.Window, root, walker, titleBefore)
	if confirmed {
		out.Verdict, out.Result, out.Finding = deliveredVerified, "confirmed", finding
		return out
	}
	out.Verdict, out.Result, out.Finding = deliveredUnverified, "not confirmed", finding
	if fgBefore != 0 && fgBefore != foregroundWindow() {
		out.Raised = true
	}
	return out
}
