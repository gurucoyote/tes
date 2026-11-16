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

	wa "github.com/hnakamur/w32uiautomation"
)

type stage int

const (
	stageFree stage = iota
	stageBound
	stageLocked
	stageDisruptive
	stageBackground
	stageType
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
	case stageType:
		return "type"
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

// secretWords mark fields whose content is a secret. Typing there is refused
// outright - not even --yes opens that door. The rule is a guard, not proof:
// a field can be a secret without carrying one of these words.
var secretWords = []string{
	"passwort", "password", "passphrase", "kennwort", "geheim",
	"pin", "token", "schlüssel", "schluessel", "api key", "apikey", "secret",
}

// maxTypeChars caps one typing call: a long dump belongs in the document, not
// in a command line that is repeated by hand.
const maxTypeChars = 2000

// isSecretName reports whether the element name points at a secret field.
func isSecretName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, w := range secretWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// permissionType is the policy for typing. It is the strictest stage:
//
//   - the field must be named and the window must be named
//   - the field must offer ValuePattern and must not be read only
//   - a password or secret field is refused, with or without --yes
//   - empty text and more than maxTypeChars are refused
//   - --yes is required, always
//
// The caller reads the value back afterwards; this function only decides
// whether typing may start.
func permissionType(name, targetWindow string, isPassword, hasValue, readOnly bool, chars int, yes bool) (bool, stage, string) {
	switch {
	case strings.TrimSpace(name) == "":
		return false, stageType, "refused: typing needs a named field"
	case strings.TrimSpace(targetWindow) == "":
		return false, stageType, "refused: typing needs a named window (--in TITLE), never a search over everything"
	case isPassword:
		return false, stageType, fmt.Sprintf("refused: %q is a password field. chen does not type into password fields, not even with --yes.", name)
	case isSecretName(name):
		return false, stageType, fmt.Sprintf("refused: %q looks like a secret field. chen does not type into it, not even with --yes.", name)
	case !hasValue:
		return false, stageType, fmt.Sprintf("refused: %q offers no ValuePattern, so the text could not be set and read back. Typing stays on fields that can be verified.", name)
	case readOnly:
		return false, stageType, fmt.Sprintf("refused: %q is read only.", name)
	case chars == 0:
		return false, stageType, "refused: empty text"
	case chars > maxTypeChars:
		return false, stageType, fmt.Sprintf("refused: %d characters is more than the limit of %d per call", chars, maxTypeChars)
	case !yes:
		return false, stageType, fmt.Sprintf("refused: typing is stage type and always needs --yes (%d characters into %q in %q)", chars, name, targetWindow)
	}
	return true, stageType, ""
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

// backgroundRelease names the patterns that may act on a window which is not
// in front without --yes, each with the measurement that released it
// (docs/messmatrix-2026-11-12.md). Everything else keeps the --yes gate: for
// those, only the legacy attempt runs in the background, and the pattern
// fallback needs a deliberate yes.
func backgroundRelease(patternID int32) (bool, string) {
	switch patternID {
	case UIA_TogglePatternId:
		return true, "toggle changed the element without raising the window (measured 12.11.2026, WinForms tick)"
	case UIA_WindowPatternId:
		return true, "close never raised the window (measured 12.11.2026, WinForms and Notepad)"
	case UIA_LegacyPatternId:
		return true, "the legacy layer changes the element without raising it; a raise is reported as raised (measured 12.11.2026)"
	}
	return false, ""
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
		// A background action without a binding is refused: nothing says which
		// window was meant, so the legacy layer may hit the wrong one and the
		// pattern fallback raises whatever it finds (chen-69d, review A3).
		if targetWindow == "" && !inDialog {
			return false, stageBound, fmt.Sprintf(
				"refused: %q targets a window that is not in front without a binding (stage bound). Name the window with --in \"title\", use --pick N, or use --dry-run to look first.", name)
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

// elementInDialog reports whether the element belongs to a dialog, decided from
// the element's own top-level window. It used to be answered by a desktop-wide
// scan that walked every open program window down to depth 4 before every
// single action, and permission then threw the answer away in almost every
// case (chen-35x, review G1).
func elementInDialog(e *wa.IUIAutomationElement) bool {
	if e == nil {
		return false
	}
	h, err := e.Get_CurrentNativeWindowHandle()
	if err != nil || h == 0 {
		return false
	}
	class := strings.ToLower(windowClass(uintptr(h)))
	return class == "#32770" || strings.Contains(class, "dialog")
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
	// Win32 answers this without a UIA walk over every window on the desktop:
	// same process, same title. The old scan cost tens of milliseconds before
	// every single action (chen-35x, review G1).
	if int32(windowPID(fg)) != pid {
		return false
	}
	return strings.EqualFold(windowText(fg), title)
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
