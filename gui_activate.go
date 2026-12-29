//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"

	"github.com/lxn/win"
)

// refuseActivation keeps the windows of this thread from activating themselves.
//
// Showing a walk window does not activate it (SW_SHOWNA), but every layout does:
// as long as the thread has no focus, walk sets it to the first control, and
// SetFocus activates the window around it, shown or not. A CBT hook is asked
// first and refuses the focus while no window of this thread is active. When the
// user comes in, by mouse or keyboard, Windows activates the window before the
// focus moves, so that passes. Asking for the foreground window at the
// activation is too late: SetFocus has taken it from the old window by then
// (measured 29.12.2026).
//
// Only the main window is held back. A message box is activated before it is
// shown; refused, it would leave the desktop without any foreground window.
func refuseActivation() (release func(), err error) {
	hook := syscall.NewCallback(func(code int32, wParam, lParam uintptr) uintptr {
		const hcbtSetFocus = 9
		if code == hcbtSetFocus && win.GetActiveWindow() == 0 &&
			strings.Contains(windowClass(uintptr(win.GetAncestor(win.HWND(wParam), win.GA_ROOT))), "Walk_MainWindow") {
			return 1
		}
		next, _, _ := procCallNextHookExRec.Call(0, uintptr(code), wParam, lParam)
		return next
	})
	runtime.LockOSThread() // the hook belongs to the thread of the window
	const whCBT = 5
	h, _, err := procSetWindowsHookEx.Call(whCBT, hook, 0, uintptr(win.GetCurrentThreadId()))
	if h == 0 {
		return nil, fmt.Errorf("activation hook: %w", err)
	}
	return func() { procUnhookWindowsHook.Call(h) }, nil
}
