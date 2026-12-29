//go:build windows

package main

// Browser orders go over the DevTools protocol, not over the window: the page
// answers itself, no window has to come to the front, and the session survives.
// Measured 12.11.2026 (tes-bx4, docs/messmatrix-2026-11-12.md): a CDP
// navigation changed the page while the foreground stayed put; Firefox offers
// no such channel and no readable page at all.
//
// The orders reuse the fields of an element order: Element carries the URL for
// navigate, the visible text for click and the CSS selector for type; Value
// carries the text to type.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// browserProfileDir is the one profile tes's browser runs with. It has to be
// the same path in both processes, otherwise the debugging port cannot be found.
func browserProfileDir() string {
	return filepath.Join(os.TempDir(), "tes-browser-profile")
}

func isBrowserOrder(action string) bool {
	switch action {
	case "navigate", "click", "type", "text":
		return true
	}
	return false
}

// browserOrder runs one order against the tes browser and reports the verdict
// from what the page answers, not from a screen state.
func browserOrder(r actRequest, started time.Time) (out actReply) {
	out = actReply{Num: r.Num, Action: r.Action, Element: r.Element, Window: r.Window}
	defer func() { out.Ms = time.Since(started).Milliseconds() }()

	c, err := cdpAttach(browserProfileDir(), 1500*time.Millisecond)
	if err != nil {
		out.Verdict, out.Finding = "refused", "no tes browser running: "+err.Error()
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
		for range 20 {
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
		if strings.TrimSpace(r.Element) == "" {
			out.Verdict, out.Finding = "refused", "click needs the text of a link or button"
			return out
		}
		if isDangerousName(r.Element) && !r.Yes {
			out.Verdict, out.Finding = "refused", fmt.Sprintf("%q is a consequential action (stage locked), it needs yes", r.Element)
			return out
		}
		before, _ := c.evalValue(pageStateScript)
		answer, err := c.evalValue(clickScript(r.Element))
		if err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		word, detail, _ := strings.Cut(answer, ": ")
		switch word {
		case "notfound":
			out.Verdict, out.Finding = "notfound", "no link or button with this text on the page"
			if detail != "" {
				out.Finding += " (similar: " + detail + ")"
			}
			return out
		case "ambiguous":
			out.Verdict, out.Finding = "ambiguous", fmt.Sprintf("%q: %s hits, nothing done", r.Element, detail)
			return out
		case "disabled":
			out.Verdict, out.Finding = "refused", "the button is disabled: "+detail
			return out
		case "clicked":
		default:
			out.Verdict, out.Finding = "unverifiable", "page answered: "+answer
			return out
		}
		// The click was sent; whether it did anything shows on the page. While
		// it loads the next one it may not answer, so an error is no answer.
		b := newBudgetFor(confirmationWait)
		for !b.over() {
			time.Sleep(confirmationStep)
			if now, err := c.evalValue(pageStateScript); err == nil && before != "" && now != "" && now != before {
				out.Verdict, out.Finding = "confirmed", answer+", the page changed"
				return out
			}
		}
		out.Verdict, out.Finding = "unverifiable", answer+", no change on the page"
		return out

	case "type":
		answer, err := c.evalValue(typeScript(r.Element, r.Value, r.Yes))
		if err != nil {
			out.Verdict, out.Error = "error", err.Error()
			return out
		}
		// The text itself stays out of the answer, as with a window field.
		switch answer {
		case "notfound":
			out.Verdict, out.Finding = "notfound", "no field for selector "+r.Element
		case "password":
			out.Verdict, out.Finding = "refused", "a password field, it needs yes"
		case "locked":
			out.Verdict, out.Finding = "refused", "the element takes no text (no field, read only or disabled)"
		case "typed password":
			// Not even its length: the finding goes into the act log.
			out.Verdict, out.Finding = "confirmed", "the password field holds what was typed"
		case "typed":
			out.Verdict, out.Finding = "confirmed", fmt.Sprintf("field holds the %d characters", len([]rune(r.Value)))
		default:
			out.Verdict, out.Finding = "unverifiable", "the field holds something else than was typed"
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
		out.Verdict, out.Finding = "confirmed", fmt.Sprintf("page text (%d characters): %s", len([]rune(answer)), collapseSpace(answer, 400))
		return out
	}

	out.Verdict, out.Finding = "refused", "unknown browser order: "+r.Action
	return out
}

// collapseSpace makes page text readable in one log line.
func collapseSpace(s string, limit int) string {
	out := strings.Join(strings.Fields(s), " ")
	return shorten(out, limit)
}
