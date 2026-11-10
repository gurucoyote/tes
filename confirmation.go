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
func windowSet(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (int, string) {
	title := []string{}
	scanWindows(root, walker, func(w winRef) bool {
		nd, _ := cachedNode(w.elem)
		title = append(title, nd.name)
		return true
	})
	return len(title), strings.Join(title, "|")
}

// confirmAction looks whether the action had an effect and describes it.
func confirmAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	elem *wa.IUIAutomationElement, patternID int32, stateBefore int, want int,
	windowsBefore int, titleBefore string) (bool, string) {

	deadline := time.Now().Add(confirmationWait)
	var last string
	for {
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
				return true, "already " + stateText(patternID, want)
			}
			now := patternState(elem, patternID)
			if now >= 0 && want >= 0 && now == want {
				return true, fmt.Sprintf("%s -> %s", stateText(patternID, stateBefore), stateText(patternID, now))
			}
			if now >= 0 && want < 0 && now != stateBefore {
				return true, fmt.Sprintf("%s -> %s", stateText(patternID, stateBefore), stateText(patternID, now))
			}
			last = "state stayed " + stateText(patternID, stateBefore)
			if time.Now().After(deadline) {
				return false, last
			}
			time.Sleep(confirmationStep)
			continue
		}
		// 2. Window situation: a dialog that closes or a window that opens
		//    changes count or titles. This is the only signal for patterns
		//    without a readable state (Invoke, Window.Close).
		count, title := windowSet(root, walker)
		if count != windowsBefore || title != titleBefore {
			added, via := difference(titleBefore, title)
			parts := []string{}
			if via != "" {
				parts = append(parts, "gone: "+via)
			}
			if added != "" {
				parts = append(parts, "new: "+added)
			}
			if len(parts) == 0 {
				return true, "window set changed"
			}
			return true, "window set changed: " + strings.Join(parts, ", ")
		}
		last = "window set unchanged"
		if time.Now().After(deadline) {
			return false, last
		}
		time.Sleep(confirmationStep)
	}
}

// difference names the newly added and the vanished titles.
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
	return strings.Join(h, ", "), strings.Join(w, ", ")
}
