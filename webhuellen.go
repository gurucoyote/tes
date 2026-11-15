//go:build windows

package main

import "strings"

// Chromium windows (Chrome, Edge, Electron apps) wrap their content in layers
// of nameless Group, Custom and Pane elements. Depth is spent on wrappers
// before a page is reached at all: measured 15.11.2026, Chrome stopped at
// -d 20 inside a chain of ten empty Groups, with the document body still not
// in sight (Phase 5).
//
// The rule applies only when the ancestry says Chromium. Everywhere else an
// empty Group is real structure, and skipping it would silently change what
// -d means for Word, WinForms and native programs. The counter test lives in
// the plan: Notepad and WinForms must keep exactly their node count.

// classIsChromium reports whether a window class belongs to a Chromium-based
// program. Chrome_WidgetWin_0 and _1 are the top-level windows of Chrome, Edge
// and Electron; Chrome_RenderWidgetHostHWND is the render surface inside them.
func classIsChromium(class string) bool {
	if strings.HasPrefix(class, "Chrome_WidgetWin_") {
		return true
	}
	return class == "Chrome_RenderWidgetHostHWND"
}

// isEmptyWebShell reports whether nd carries nothing at all: a nameless Group,
// Custom or Pane without an automation id. Such an element holds no
// information, only depth.
func isEmptyWebShell(nd node) bool {
	if nd.name != "" || nd.autoID != "" {
		return false
	}
	switch nd.kind {
	case "Group", "Custom", "Pane":
		return true
	}
	return false
}
