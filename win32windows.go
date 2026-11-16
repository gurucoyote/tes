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
	"strings"
	"syscall"
	"unsafe"
)

var (
	procEnumWindows      = user32.NewProc("EnumWindows")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procGetWindowLongWEx = user32.NewProc("GetWindowLongW")
)

// windowClass returns the class name of a window, "" when the handle is invalid.
func windowClass(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

var (
	enumClassWant  string
	enumClassFound uintptr
)

// findWindowByClassWin32 finds the first top-level window of a class through
// user32 alone, so a command that only needs the handle does not have to build
// the whole UIA tree first (chen-edx, review G5).
var enumClassCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	if strings.EqualFold(windowClass(hwnd), enumClassWant) {
		enumClassFound = hwnd
		return 0
	}
	return 1
})

func findWindowByClassWin32(class string) uintptr {
	enumClassWant = class
	enumClassFound = 0
	procEnumWindows.Call(enumClassCallback, 0)
	return enumClassFound
}

var (
	enumTitlesPID    uint32
	enumTitlesResult []string
)

// The callback is made once per program run: syscall.NewCallback draws from a
// small pool, and allocating one per call leaks it (chen-69d, review A5). Same
// pattern as observer.go.
var enumTitlesCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	if windowPID(hwnd) != enumTitlesPID {
		return 1
	}
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	if t := windowText(hwnd); t != "" {
		enumTitlesResult = append(enumTitlesResult, t)
	}
	return 1
})

// topLevelTitlesOfProcess lists the visible top-level window titles of one
// process, using user32 only. An empty title is skipped: tooltips and shadow
// windows carry none, and they are exactly what must not count.
func topLevelTitlesOfProcess(pid uint32) []string {
	if pid == 0 {
		return nil
	}
	enumTitlesPID = pid
	enumTitlesResult = nil
	procEnumWindows.Call(enumTitlesCallback, 0)
	titles := enumTitlesResult
	enumTitlesResult = nil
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
