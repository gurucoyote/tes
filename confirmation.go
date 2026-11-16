//go:build windows

package main

// Success check after an action.
//
// So far chen reported "executed" as soon as the call returned. That is a
// statement about the call, not about the effect: a button can be pressed
// without anything changing, and a closed window can leave a follow-up dialog
// behind.
//
// Therefore after every action a quick look is taken at what changed in the
// state: pattern state (tick, open/closed, selected) or the set of windows.
// What is reported is confirmed or not confirmed, with what changed.

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	UIA_ToggleStatePropertyId         = 30086
	UIA_ExpandCollapseStatePropertyId = 30070
	UIA_SelectionItemIsSelectedPropID = 30079
	confirmationWait                  = 1200 * time.Millisecond
	confirmationStep                  = 80 * time.Millisecond
)

// patternState reads the state that the action would have to change.
// -1 means: for this pattern there is no readable state here.
func patternState(e *wa.IUIAutomationElement, patternID int32) int {
	if e == nil {
		return -1
	}
	var id wa.PROPERTYID
	switch patternID {
	case UIA_TogglePatternId:
		id = UIA_ToggleStatePropertyId
	case UIA_ExpandCollapsePatternId:
		id = UIA_ExpandCollapseStatePropertyId
	case UIA_SelectionItemPatternId:
		id = UIA_SelectionItemIsSelectedPropID
	default:
		return -1
	}
	v, err := e.Get_CurrentPropertyValue(id)
	if err != nil {
		return -1
	}
	return stateValue(v)
}

// stateValue turns the property value into a number. The library hands out a
// VARIANT, and the raw Val field lies for booleans: VT_BOOL true arrives as
// 0xffff, which reads as 65535 instead of 1 and made every selection look
// unselected (measured 10.11.2026, ticket chen-e6q). Hence the typed switch.
func stateValue(v ole.VARIANT) int {
	switch value := v.Value().(type) {
	case bool:
		if value {
			return 1
		}
		return 0
	case int8:
		return int(value)
	case uint8:
		return int(value)
	case int16:
		return int(value)
	case uint16:
		return int(value)
	case int32:
		return int(value)
	case uint32:
		return int(value)
	case int64:
		return int(value)
	case uint64:
		return int(value)
	case int:
		return value
	}
	return -1
}

// stateText turns the numeric value into readable text.
func stateText(patternID int32, value int) string {
	if value < 0 {
		return "unreadable"
	}
	switch patternID {
	case UIA_TogglePatternId:
		switch value {
		case 0:
			return "off"
		case 1:
			return "on"
		case 2:
			return "indeterminate"
		}
	case UIA_ExpandCollapsePatternId:
		switch value {
		case 0:
			return "collapsed"
		case 1:
			return "expanded"
		case 2:
			return "partly expanded"
		case 3:
			return "no expand"
		}
	case UIA_SelectionItemPatternId:
		if value == 1 {
			return "selected"
		}
		return "not selected"
	}
	return fmt.Sprintf("%d", value)
}

// windowSet collects a cheap signature of the open windows: count and
// titles. If that changes, the action moved something.
// windowSet lists the visible top-level windows through user32 and returns how
// many there are plus their titles joined with "|".
//
// It used to walk the UIA tree. That is what made it lie on 12.11.2026: a UIA
// walk aborts at the first element whose provider does not answer, and what is
// left is a short list - every window that is missing then counts as gone
// (chen-uqz). EnumWindows asks the window manager, cannot hang on a program and
// always answers for the whole desktop.
//
// An empty list is reported as -1 and no titles at all: one action can never
// make every window vanish, so the caller must treat that as "no reading", not
// as a change.
func windowSet() (int, string) {
	seen := windowsThroughWin32()
	if len(seen) == 0 {
		return -1, ""
	}
	titles := make([]string, 0, len(seen))
	for _, w := range seen {
		titles = append(titles, w.title)
	}
	sort.Strings(titles)
	return len(titles), strings.Join(titles, "|")
}

// elementVanished reads one property on an element we already hold. An element
// that answers with an error is gone, and that is the fastest honest answer
// after an action that closes its own dialog: tens of milliseconds instead of
// the full confirmationWait (chen-35x, review G2).
func elementVanished(e *wa.IUIAutomationElement) bool {
	if e == nil {
		return false
	}
	_, err := e.Get_CurrentName()
	return err != nil
}

// confirmAction looks whether the action had an effect and describes it.
// The verdict speaks for the effect only: the call has already gone through,
// so a missing effect is "delivered, unverified", never "not delivered".
//
// witness is the optional reading of the window content taken before the
// action. Without it a click inside an ordinary window cannot be confirmed at
// all: neither a pattern state nor the window set changes (A6). With it a
// changed label or counter is proof, and the check returns in one round
// instead of waiting out confirmationWait.
func confirmAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	elem *wa.IUIAutomationElement, patternID int32, stateBefore int, want int,
	windowsBefore int, titleBefore string, witness func() string, witnessBefore string) (verdict, string) {

	// The action loop runs on one budget, the same value the tree readers
	// get: the time limit is confirmationWait, and the step is
	// confirmationStep, the pause between two tries (Phase 8, chen-ebg).
	b := newBudgetFor(confirmationWait)
	var last string
	for {
		// 0. The content of the window: for a click that changes something
		//    inside the window, this is the only witness there is.
		if witness != nil && witnessBefore != "" {
			if now := witness(); now != "" && now != witnessBefore {
				return deliveredVerified, "the window content changed"
			}
		}
		// 1. Pattern state: for a tick, expand and selection that is the
		//    direct answer to the question. When a state is readable it is
		//    the only answer - a window title that changes meanwhile (a
		//    browser tab, a toast) must not count as success. Measured
		//    10.11.2026: a select that did nothing was reported as confirmed
		//    because a Chrome tab title changed.
		if stateBefore >= 0 {
			// expand and collapse name a goal, not a change: "collapse" on an
			// already collapsed menu is done, not failed. Without a goal (want
			// < 0) any change counts. Measured 10.11.2026: Word's split button
			// flipped twice and the old rule made the directions look swapped.
			if want >= 0 && stateBefore == want {
				return deliveredVerified, "already " + stateText(patternID, want)
			}
			now := patternState(elem, patternID)
			if now >= 0 && want >= 0 && now == want {
				return deliveredVerified, fmt.Sprintf("%s -> %s", stateText(patternID, stateBefore), stateText(patternID, now))
			}
			if now >= 0 && want < 0 && now != stateBefore {
				return deliveredVerified, fmt.Sprintf("%s -> %s", stateText(patternID, stateBefore), stateText(patternID, now))
			}
			last = "state stayed " + stateText(patternID, stateBefore)
			if b.over() {
				return deliveredUnverified, last
			}
			time.Sleep(confirmationStep)
			continue
		}
		// 2. Window situation: a window that vanishes is an effect (the
		//    action closed it). A window that appears counts only when the
		//    target program opened a dialog of its own - any other new window
		//    (tooltip, toast, another program) is not an effect. Without this
		//    rule a Word ribbon button that did nothing looked confirmed
		//    because a window appeared somewhere (measured 12.11.2026,
		//    chen-fif).
		if elementVanished(elem) {
			return deliveredVerified, "element gone"
		}
		count, title := windowSet()
		if count < 0 {
			// No reading at all: a single action cannot empty the desktop, so
			// this is the scan failing, never a result (chen-uqz).
			last = "no window list this time, that is no effect of one action"
			if b.over() {
				return deliveredUnverified, last
			}
			time.Sleep(confirmationStep)
			continue
		}
		if count != windowsBefore || title != titleBefore {
			added, gone := difference(titleBefore, title)
			switch {
			case gone != "":
				// One window vanishing is the effect of one action. Several at
				// once are a glitch of the scan, not a result: seen 12.11.2026,
				// when a doomed scan reported every window as gone.
				if n := len(strings.Split(gone, "|")); n > 1 {
					last = fmt.Sprintf("%d windows vanished at once, that is no effect of one action: %s", n, displayTitles(gone))
					if b.over() {
						return deliveredUnverified, last
					}
					time.Sleep(confirmationStep)
					continue
				}
				return deliveredVerified, "window gone: " + displayTitles(gone)
			case added != "":
				if d, ok := appearedDialog(root, walker, elem, added); ok {
					return deliveredVerified, fmt.Sprintf("dialog opened: %s (%s)", d.Title, d.ClassName)
				}
				last = "a window appeared, but no dialog of this program: " + displayTitles(added)
			default:
				last = "window set changed without a new or vanished title; not counted"
			}
			if b.over() {
				return deliveredUnverified, last
			}
			time.Sleep(confirmationStep)
			continue
		}
		last = "window set unchanged"
		if b.over() {
			return deliveredUnverified, last
		}
		time.Sleep(confirmationStep)
	}
}

// elementProcessID returns the process that owns an element, 0 when unknown.
func elementProcessID(elem *wa.IUIAutomationElement) uint32 {
	if v, err := elem.Get_CurrentPropertyValue(wa.UIA_ProcessIdPropertyId); err == nil {
		return uint32(stateValue(v))
	}
	return 0
}

// appearedDialog reports whether one of the newly appeared titles belongs to a
// dialog of the element's own process. A window of another program, a tooltip
// or a shadow window is not an effect of the action.
func appearedDialog(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	elem *wa.IUIAutomationElement, added string) (*dialog, bool) {
	pid := int32(elementProcessID(elem))
	wanted := map[string]bool{}
	for _, t := range strings.Split(added, "|") {
		if t != "" {
			wanted[t] = true
		}
	}
	b := newBudgetFor(1500 * time.Millisecond)
	dialogs, _ := collectDialogsOwned(root, walker, 2, b, pid)
	for _, d := range dialogs {
		if wanted[d.Title] {
			return d, true
		}
	}
	return nil, false
}

// difference names the newly added and the vanished titles, joined with "|"
// like every other title set in this file. It used to join with ", " while the
// callers split on "|", so both checks read the whole set as one title and
// never fired (chen-5am, seen 15.11.2026).
func difference(before, after string) (added, via string) {
	previous := map[string]bool{}
	for _, t := range strings.Split(before, "|") {
		previous[t] = true
	}
	current := map[string]bool{}
	for _, t := range strings.Split(after, "|") {
		current[t] = true
	}
	var h, w []string
	for t := range current {
		if !previous[t] {
			h = append(h, t)
		}
	}
	for t := range previous {
		if !current[t] {
			w = append(w, t)
		}
	}
	// Sorted, so the same screen gives the same sentence in the same order.
	sort.Strings(h)
	sort.Strings(w)
	return strings.Join(h, "|"), strings.Join(w, "|")
}

// displayTitles turns a title set back into something to read.
func displayTitles(set string) string {
	return strings.ReplaceAll(set, "|", ", ")
}
