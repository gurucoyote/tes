//go:build windows

package main

// Window enumeration through user32 alone.
//
// Why this exists: a legacy action on a control that opens a modal dialog does
// not return until the dialog closes, and while it runs the target's UIA
// provider does not answer either - every UIA call into that process blocks.
// Measured 12.11.2026 (chen-blk): after pressing such a button, chen's window
// scan hung for minutes. A plain EnumWindows still works, because it asks the
// window manager and not the program. So dialog detection after a stuck legacy
// call must not use UIA.

import (
	"syscall"
	"unsafe"
)

var (
	procEnumWindows      = user32.NewProc("EnumWindows")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procGetWindowLongWEx = user32.NewProc("GetWindowLongW")
)

// topLevelTitlesOfProcess lists the visible top-level window titles of one
// process, using user32 only. An empty title is skipped: tooltips and shadow
// windows carry none, and they are exactly what must not count.
func topLevelTitlesOfProcess(pid uint32) []string {
	if pid == 0 {
		return nil
	}
	titles := []string{}
	callback := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		if windowPID(hwnd) != pid {
			return 1
		}
		if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
			return 1
		}
		if t := windowText(hwnd); t != "" {
			titles = append(titles, t)
		}
		return 1
	})
	procEnumWindows.Call(callback, uintptr(unsafe.Pointer(nil)))
	return titles
}

// newTitlesWin32 names the titles that appear in after but not in before.
func newTitlesWin32(before, after []string) []string {
	seen := map[string]bool{}
	for _, t := range before {
		seen[t] = true
	}
	fresh := []string{}
	for _, t := range after {
		if !seen[t] {
			fresh = append(fresh, t)
		}
	}
	return fresh
}
