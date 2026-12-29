//go:build windows

package main

// Enter presses the focused button in a tes gui window (tes-84u).
//
// Space and NVDA's activate already worked; Enter did not. The reason sits in
// walk's message loop: it calls IsDialogMessage, and that call asks the window
// for its default button (DM_GETDEFID). A main window has none, answers 0, and
// the Enter keystroke is dropped before the button ever sees WM_KEYDOWN.
//
// Answering DM_GETDEFID from an own window procedure changed nothing (measured
// 12.11.2026, tools/go/walkpoc/entercheck). So the key is caught in front of
// the loop instead: a WH_GETMESSAGE hook on the loop's own thread looks at
// every message, and when Enter is on its way while a button has the focus, the
// hook clicks that button and swallows the key. IsDialogMessage never sees it,
// so nothing else reacts to the same Enter.

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/lxn/walk"
)

// installEnterKey makes Enter press the focused button in a tes gui window
// (tes-84u).
//
// Space and NVDA's activate already worked; Enter did not. walk's message loop
// hands every keydown to IsDialogMessage, which asks the window for its default
// button (DM_GETDEFID). A main window has none, answers 0, and Enter is dropped
// before any control sees WM_KEYDOWN. Answering DM_GETDEFID from an own window
// procedure changed nothing (measured 12.11.2026, tools/go/walkpoc/entercheck).
//
// walk checks its shortcut actions before that call, so Enter is registered as a
// shortcut here and the action clicks whatever button has the keyboard focus.
// That is the supported way through the loop and needs no hook.
func installEnterKey(mw *walk.MainWindow) error {
	action := walk.NewAction()
	if action == nil {
		return fmt.Errorf("no action")
	}
	if err := action.SetShortcut(walk.Shortcut{Key: walk.KeyReturn}); err != nil {
		return fmt.Errorf("shortcut: %w", err)
	}
	action.Triggered().Attach(func() {
		focus, _, _ := procGetFocus.Call()
		enterLog(fmt.Sprintf("triggered: focus=0x%x class=%q", focus, className(focus)))
		if focus == 0 {
			return
		}
		if className(focus) != "Button" {
			// The shortcut took the key away from every other control as well.
			// Sent, not posted: a posted key would come round the loop again.
			procSendMessageEnter.Call(focus, wmKeyDownEnter, vkReturn, 1)
			style, _, _ := procGetWindowLongW.Call(focus, ^uintptr(15)) // GWL_STYLE
			if isEditClass(className(focus)) && style&esMultiline != 0 {
				procSendMessageEnter.Call(focus, wmCharEnter, vkReturn, 1)
			}
			return
		}
		procPostMessageW.Call(focus, bmClick, 0, 0)
	})
	enterLog(fmt.Sprintf("installed: visible=%v enabled=%v", action.Visible(), action.Enabled()))
	if err := mw.ShortcutActions().Add(action); err != nil {
		return fmt.Errorf("shortcut action: %w", err)
	}
	return nil
}

var (
	user32Enter      = syscall.NewLazyDLL("user32.dll")
	procGetFocus     = user32Enter.NewProc("GetFocus")
	procPostMessageW = user32Enter.NewProc("PostMessageW")

	procSendMessageEnter = user32Enter.NewProc("SendMessageW")
)

const (
	bmClick        = 0x00F5
	wmKeyDownEnter = 0x0100
	wmCharEnter    = 0x0102
	vkReturn       = 0x0D
	esMultiline    = 0x0004
)

// enterLog writes what the Enter path does into a file in the temp directory.
// The GUI is a Windows program started from WSL: its stderr never reaches the
// shell, so a file is the only place to see this (tes-84u). Only on request:
// the file grew with every Enter in every window.
func enterLog(line string) {
	if os.Getenv("TES_DEBUG_ENTER") == "" {
		return
	}
	path := filepath.Join(os.TempDir(), "tes-enter.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\n", line)
}
