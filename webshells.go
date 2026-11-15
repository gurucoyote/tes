//go:build windows

package main

import (
	"strings"

	wa "github.com/hnakamur/w32uiautomation"
)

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

// pageNotExposed names the case a reader otherwise reads as "empty page": a
// Document without a single child in a Chromium window whose document range
// answers UIA_E_ELEMENTNOTAVAILABLE. Measured 15.11.2026 on Edge: a window that
// has never been in the foreground keeps its page tree to itself, the document
// is there but holds nothing and its text is not available (chen-n75).
//
// The same HRESULT comes from a page that is really empty, so the wording has
// to carry both readings. What tells them apart in practice is the name: a
// built document carries the page title, an unbuilt one has none. Named and
// childless means empty page; unnamed raises the question instead of claiming
// an answer.
func pageNotExposed(e *wa.IUIAutomationElement, nd node, web bool) string {
	if !web || nd.kind != "Document" {
		return ""
	}
	if child, err := uiaWalker.GetFirstChildElement(e); err == nil && child != nil {
		child.Release()
		return ""
	}
	// The pattern itself is usually there; the document range is what fails.
	// textOfElement goes that far and hands the HRESULT back.
	_, _, code := textOfElement(e)
	if code != -2147220991 {
		return ""
	}
	if strings.TrimSpace(nd.name) != "" {
		return "the page is empty: this document has no content"
	}
	return "no page content: either the page is empty or this window has not been in front yet, bring it up once and read again"
}
