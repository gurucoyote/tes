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
)

func (s stage) String() string {
	switch s {
	case stageFree:
		return "free"
	case stageBound:
		return "bound"
	}
	return "locked"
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
// whether that window is a dialog.
func permission(patternID int32, name, targetWindow string, inDialog bool, yes bool) (bool, stage, string) {
	stufe := stageForPattern(patternID)
	if isDangerousName(name) {
		stufe = stageLocked
	}
	switch stufe {
	case stageFree:
		return true, stufe, ""
	case stageLocked:
		if yes {
			return true, stufe, ""
		}
		return false, stufe, fmt.Sprintf(
			"refused: %q is a consequential action (stage locked). Repeat with --yes if you really mean it.", name)
	}
	// stageBound
	if targetWindow != "" || inDialog {
		return true, stufe, ""
	}
	return false, stufe, fmt.Sprintf(
		"refused: %q needs a window binding (stage bound). Name the window with --in \"title\", or use --dry-run to look first.", name)
}

// targetInDialog reports whether the found element belongs to a dialog. The
// path text carries the window header, so a dialog title found in it is enough.
func targetInDialog(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, path string) bool {
	deadline := time.Now().Add(1500 * time.Millisecond)
	dialogs := sammleDialoge(root, walker, 2, func() bool { return time.Now().After(deadline) })
	for _, d := range dialogs {
		if d.Titel != "" && strings.Contains(path, d.Titel) {
			return true
		}
	}
	return false
}
