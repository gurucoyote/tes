//go:build windows

package main

// Browser orders go over the DevTools protocol, not over the window: the page
// answers itself, no window has to come to the front, and the session survives.
// Measured 12.11.2026 (chen-bx4, docs/messmatrix-2026-11-12.md): a CDP
// navigation changed the page while the foreground stayed put; Firefox offers
// no such channel and no readable page at all.
//
// The orders reuse the fields of an element order: Element carries the URL for
// navigate, the visible text for click and the CSS selector for type; Value
// carries the text to type.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// browserProfileDir is the one profile chen's browser runs with. It has to be
// the same path in both processes, otherwise the debugging port cannot be found.
func browserProfileDir() string {
	return filepath.Join(os.TempDir(), "chen-browser-profile")
}

func isBrowserOrder(action string) bool {
	switch action {
	case "navigate", "click", "type", "text":
		return true
	}
	return false
}

// jsString quotes a value for a page script, with the escaping done by the JSON
// encoder instead of by hand.
func jsString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// browserOrder runs one order against the chen browser and reports the verdict
// from what the page answers, not from a screen state.
func browserOrder(r actRequest, started time.Time) (out actReply) {
	out = actReply{Num: r.Num, Action: r.Action, Element: r.Element, Window: r.Window}
	defer func() { out.Ms = time.Since(started).Milliseconds() }()

	c, err := cdpAttach(browserProfileDir(), 1500*time.Millisecond)
	if err != nil {
		out.Verdict, out.Finding = "refused", "no chen browser running: "+err.Error()
		return out
	}
	defer c.close()

	switch r.Action {
	case "navigate":
		if err := c.navigate(r.Element); err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		want := r.Element
		for i := 0; i < 20; i++ {
			time.Sleep(150 * time.Millisecond)
			got := c.href()
			if got != "" && (got == want || strings.HasPrefix(got, want)) {
				out.Verdict, out.Finding = "confirmed", "address is "+got
				return out
			}
		}
		out.Verdict, out.Finding = "unverifiable", "navigate sent, address stayed "+c.href()
		return out

	case "click":
		script := `(() => {const t=` + jsString(r.Element) + `;const low=t.toLowerCase();` +
			`const els=[...document.querySelectorAll('a,button,[role=button],input[type=submit]')];` +
			`const e=els.find(x=>((x.innerText||x.value||'').trim().toLowerCase()===low))||` +
			`els.find(x=>((x.innerText||x.value||'').toLowerCase().includes(low)));` +
			`if(!e) return 'notfound';e.click();` +
			`return 'clicked: '+(e.innerText||e.value||'').trim().slice(0,60);})()`
		answer, err := c.evalValue(script)
		if err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		switch {
		case answer == "notfound":
			out.Verdict, out.Finding = "notfound", "no link or button with this text on the page"
		case strings.HasPrefix(answer, "clicked"):
			out.Verdict, out.Finding = "confirmed", answer
		default:
			out.Verdict, out.Finding = "unverifiable", "page answered: "+answer
		}
		return out

	case "type":
		script := `(() => {const e=document.querySelector(` + jsString(r.Element) + `);` +
			`if(!e) return 'notfound';e.focus();e.value=` + jsString(r.Value) + `;` +
			`e.dispatchEvent(new Event('input',{bubbles:true}));` +
			`e.dispatchEvent(new Event('change',{bubbles:true}));return 'typed: '+e.value;})()`
		answer, err := c.evalValue(script)
		if err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		switch {
		case answer == "notfound":
			out.Verdict, out.Finding = "notfound", "no field for selector "+r.Element
		case strings.HasPrefix(answer, "typed: "):
			if got := strings.TrimPrefix(answer, "typed: "); got == r.Value {
				out.Verdict, out.Finding = "confirmed", "field holds "+got
			} else {
				out.Verdict, out.Finding = "unverifiable", "field holds "+got
			}
		default:
			out.Verdict, out.Finding = "unverifiable", "page answered: "+answer
		}
		return out

	case "text":
		selector := r.Element
		if selector == "" {
			selector = "body"
		}
		script := `(() => {const e=document.querySelector(` + jsString(selector) + `);` +
			`return e ? e.innerText.slice(0,4000) : 'notfound';})()`
		answer, err := c.evalValue(script)
		if err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		if answer == "notfound" {
			out.Verdict, out.Finding = "notfound", "no element for selector "+selector
			return out
		}
		out.Verdict, out.Finding = "confirmed", fmt.Sprintf("page text (%d characters): %s", len(answer), collapseSpace(answer, 400))
		return out
	}

	out.Verdict, out.Finding = "refused", "unknown browser order: "+r.Action
	return out
}

// collapseSpace makes page text readable in one log line.
func collapseSpace(s string, limit int) string {
	out := strings.Join(strings.Fields(s), " ")
	if len(out) > limit {
		out = out[:limit] + "..."
	}
	return out
}
