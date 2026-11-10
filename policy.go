//go:build windows

package main

// Confirmation policy for actions.
//
// Decided 2026-11-09: three stages by effect, not by habit.
//
//	stageFree    toggle, select, expand, collapse - reversible, act at once
//	stageBound   press, close, legacy default - only inside a named window
//	             or inside a dialog
//	stageLocked  anything whose name carries a consequence (save, delete,
//	             send, exit, no, cancel) - needs --yes even when bound
//
// The stage never replaces the post-check: every action is verified afterwards
// (see bestaetigung.go). The policy only decides whether it may start.

import (
	"fmt"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

type stage int

const (
	stageFree stage = iota
	stageBound
	stageLocked
	stageDisruptive
	stageBackground
)

func (s stage) String() string {
	switch s {
	case stageFree:
		return "free"
	case stageBound:
		return "bound"
	case stageLocked:
		return "locked"
	case stageBackground:
		return "background"
	}
	return "disruptive"
}

// dangerousWords are matched against the element name, lower case, as a word
// at the start of the name. They are a rule of thumb, not a guarantee.
var dangerousWords = []string{
	"save", "speichern", "sichern",
	"delete", "löschen", "loeschen", "entfernen",
	"send", "senden", "absenden",
	"exit", "quit", "beenden", "schließen ohne", "verwerfen", "discard",
	"new", "neu", "reset", "zurücksetzen",
	"no", "nein", "cancel", "abbrechen",
}

// stageForPattern maps the UIA pattern to its base stage.
func stageForPattern(patternID int32) stage {
	switch patternID {
	case UIA_TogglePatternId, UIA_SelectionItemPatternId, UIA_ExpandCollapsePatternId:
		return stageFree
	}
	return stageBound
}

// isDangerousName reports whether the element name carries a consequence.
func isDangerousName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, word := range dangerousWords {
		if lower == word || strings.HasPrefix(lower, word+" ") || strings.HasPrefix(lower, word+"...") {
			return true
		}
	}
	return false
}

// permission decides whether an action may run. targetWindow is the title the
// element was found in ("" when the search was not limited), inDialog tells
// whether that window is a dialog, inFront whether its window is already the
// foreground window.
//
// A window that is not in front is a hard stop: UIA raises it for the action,
// which yanks the screen away from whatever the user is doing - even when the
// guard puts the focus back afterwards.
func permission(patternID int32, name, targetWindow string, inDialog bool, inFront bool, yes bool) (bool, stage, string) {
	// A window that is not in front is not refused any more: the action is
	// first tried through the legacy layer, which changes the element without
	// raising its window (measured 10.11.2026). Only when that leaves the
	// element unchanged does the pattern run, and that one raises the window -
	// which needs --yes. Consequential names need --yes either way.
	if !inFront {
		if isDangerousName(name) && !yes {
			return false, stageLocked, fmt.Sprintf(
				"refused: %q is a consequential action (stage locked) and its window is not in front. Repeat with --yes if you really mean it.", name)
		}
		return true, stageBackground, ""
	}
	stage := stageForPattern(patternID)
	if isDangerousName(name) {
		stage = stageLocked
	}
	switch stage {
	case stageFree:
		return true, stage, ""
	case stageLocked:
		if yes {
			return true, stage, ""
		}
		return false, stage, fmt.Sprintf(
			"refused: %q is a consequential action (stage locked). Repeat with --yes if you really mean it.", name)
	}
	// stageBound
	if targetWindow != "" || inDialog {
		return true, stage, ""
	}
	return false, stage, fmt.Sprintf(
		"refused: %q needs a window binding (stage bound). Name the window with --in \"title\", or use --dry-run to look first.", name)
}

// targetInDialog reports whether the found element belongs to a dialog. The
// path text carries the window header, so a dialog title found in it is enough.
func targetInDialog(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, path string) bool {
	deadline := time.Now().Add(1500 * time.Millisecond)
	dialogs := collectDialogs(root, walker, 2, func() bool { return time.Now().After(deadline) })
	for _, d := range dialogs {
		if d.Title != "" && strings.Contains(path, d.Title) {
			return true
		}
	}
	return false
}

// sameAsForeground compares the owning window with the foreground window by
// title and process, not by handle: a handle comparison lies for hosts such as
// Windows Terminal, where the element and the visible window carry different
// handles (seen 2026-11-09).
func foregroundIdentity(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (string, int32) {
	fg := foregroundWindow()
	title, pid := "", int32(0)
	if fg == 0 {
		return title, pid
	}
	scanWindows(root, walker, func(w winRef) bool {
		if h, err := w.elem.Get_CurrentNativeWindowHandle(); err == nil && uintptr(h) == fg {
			title, pid = w.node.name, w.node.pid
			return false
		}
		return true
	})
	return title, pid
}

func sameAsForeground(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, title string, pid int32) bool {
	if title == "" {
		return false
	}
	fg := foregroundWindow()
	if fg == 0 {
		return false
	}
	found := false
	scanWindows(root, walker, func(w winRef) bool {
		if h, err := w.elem.Get_CurrentNativeWindowHandle(); err == nil && uintptr(h) == fg {
			found = w.node.name == title && w.node.pid == pid
			return false
		}
		return true
	})
	return found
}

// guardForeground remembers the foreground window and puts it back if the work
// moved it. Reads from Excel and Word were measured as non-disruptive
// (2026-11-09: foreground unchanged for --excel, --mappe and --word), so they
// need no gate. The guard is the safety net for everything else that might pull
// a window forward without asking.
func guardForeground() func() {
	before := foregroundWindow()
	return func() {
		if before == 0 {
			return
		}
		if foregroundWindow() == before {
			return
		}
		if restoreFocus(before) {
			fmt.Println("foreground restored.")
			return
		}
		fmt.Println("warning: foreground changed and could not be restored.")
	}
}
