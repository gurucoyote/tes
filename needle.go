//go:build windows

package main

import "strings"

// needle is the parsed form of a name argument. "id:Body" asks for the
// AutomationId instead of the visible name, which is the only field that stays
// put when the name moves: Word's document body is called "1-Seiteninhalt" and
// counts the pages in that name (measured 10.11.2026).
//
// Actions and find both use this type. The difference between them stays: an
// action hits a name exactly, find looks for the needle inside the name.
type needle struct {
	text string
	byID bool
}

func parseNeedle(s string) needle {
	want := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(want, "id:") {
		return needle{text: strings.TrimPrefix(want, "id:"), byID: true}
	}
	return needle{text: want}
}

// exact is the action rule: the name equals the needle, the whole name.
func (n needle) exact(nd node) bool {
	if n.byID {
		return strings.ToLower(strings.TrimSpace(nd.autoID)) == n.text
	}
	return strings.ToLower(strings.TrimSpace(nd.name)) == n.text
}

// contains is the find rule: the needle appears inside the visible name. An id:
// needle is still matched exactly, because an AutomationId is a key and not a
// text to search in.
func (n needle) contains(nd node) bool {
	if n.byID {
		return n.exact(nd)
	}
	name := strings.ToLower(strings.TrimSpace(nd.name))
	return name != "" && strings.Contains(name, n.text)
}
