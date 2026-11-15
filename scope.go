//go:build windows

package main

import (
	"strconv"
	"strings"

	wa "github.com/hnakamur/w32uiautomation"
)

// windowScope is the parsed --in value: part of a window title, or pid:<number>
// to stay inside one process. The pid form is what a dialog inside a program
// window needs, because such a dialog carries a title of its own while the
// program window carries the file name (measured 10.11.2026).
type windowScope struct {
	titlePart string
	pid       int32
}

func parseWindowScope(onlyIn string) windowScope {
	s := windowScope{titlePart: strings.ToLower(strings.TrimSpace(onlyIn)), pid: -1}
	if strings.HasPrefix(s.titlePart, "pid:") {
		if n, err := strconv.Atoi(strings.TrimPrefix(s.titlePart, "pid:")); err == nil {
			s.pid = int32(n)
			s.titlePart = ""
		}
	}
	return s
}

// scopeHit names the element to walk and where its path text starts. borrowed
// means the element is an embedded dialog and the caller has to release it; a
// window belongs to scanWindows and must not be released here.
type scopeHit struct {
	elem     *wa.IUIAutomationElement
	header   string
	borrowed bool
}

// titleMatches reports whether the --in text names this window directly. The
// scan takes matching windows first; everything else is opened up for embedded
// dialogs only as a fallback.
func (s windowScope) titleMatches(w winRef) bool {
	if s.pid >= 0 || s.titlePart == "" {
		return true
	}
	return strings.Contains(strings.ToLower(w.header()), s.titlePart)
}

// resolve answers whether this window is in scope, and which element inside it
// to walk. The embedded-dialog branch is not decoration: Word's "Drucken"
// carries a title of its own while the window carries the file name, so a
// button the report listed came back as "not found" from act (chen-gn3,
// measured 13.11.2026).
//
// deep skips that branch. It costs a four-level walk of every window, and it
// is a widening of what counts as this window: once a hit is already in hand,
// widening every remaining window buys nothing and made a press on a unique
// name twice as slow (measured 14.11.2026: 1.8 s to 3.6 s).
func (s windowScope) resolve(w winRef, walker *wa.IUIAutomationTreeWalker, deep bool) (scopeHit, bool) {
	if s.pid >= 0 {
		if w.node.pid != s.pid {
			return scopeHit{}, false
		}
		return scopeHit{elem: w.elem, header: w.header()}, true
	}
	if s.titlePart == "" {
		return scopeHit{elem: w.elem, header: w.header()}, true
	}
	if s.titleMatches(w) {
		return scopeHit{elem: w.elem, header: w.header()}, true
	}
	if !deep {
		return scopeHit{}, false
	}
	if emb := embeddedDialog(w.elem, walker, 4); emb != nil {
		nd, _ := cachedNode(emb)
		if nd.name != "" && strings.Contains(strings.ToLower(nd.name), s.titlePart) {
			return scopeHit{elem: emb, header: nd.name + " (" + w.header() + ")", borrowed: true}, true
		}
		emb.Release()
	}
	return scopeHit{}, false
}
