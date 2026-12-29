//go:build windows

package main

// Firefox over the Juggler pipe.
//
// Start, as in playwright-core/lib/server/firefox/firefox.js:
//
//	-no-remote [-headless] [-wait-for-browser -foreground] -profile <dir>
//	-juggler-pipe -silent
//
// Frame format measured 16.11.2026 against firefox-1572: JSON plus one NUL
// byte. The 4 byte length prefix that utils/pipeTransport.js writes was not
// answered by this binary.
//
// Protocol: Juggler. Browser.enable, Browser.createBrowserContext and
// Browser.newPage on the root session; page commands carry the sessionId that
// arrives in a Browser.attachedToTarget event.

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"
	"time"
)

type firefoxClient struct {
	conn      *pipeConn
	pages     jugglerPages
	sessionID string
	contextID string
	frameID   string
}

func startFirefox(exe, profile string, headless bool) (*firefoxClient, error) {
	args := []string{"-no-remote"}
	if headless {
		args = append(args, "-headless")
	} else {
		args = append(args, "-wait-for-browser", "-foreground")
	}
	args = append(args, "-profile", profile, "-juggler-pipe", "-silent")
	c := &firefoxClient{}
	conn, err := spawnPipe(exe, args, frameNul, firstShow(), browserFlags.keep, c.pages.event)
	if err != nil {
		return nil, err
	}
	c.conn = conn
	return c, nil
}

func (c *firefoxClient) pid() int32 { return c.conn.pid }

// page sends one command inside the page session.
func (c *firefoxClient) page(method string, params map[string]any) (json.RawMessage, error) {
	return c.conn.call(method, params, map[string]any{"sessionId": c.sessionID})
}

// attachPage enables the browser, opens a context and a page, and picks up the
// session and execution context the browser reports for that page.
func (c *firefoxClient) attachPage() error {
	if _, err := c.conn.call("Browser.enable", map[string]any{
		"attachToDefaultContext": false,
		"userPrefs":              []any{},
	}, nil); err != nil {
		return err
	}

	raw, err := c.conn.call("Browser.createBrowserContext", map[string]any{"removeOnDetach": true}, nil)
	if err != nil {
		return err
	}
	var ctx struct {
		BrowserContextID string `json:"browserContextId"`
	}
	json.Unmarshal(raw, &ctx)
	c.contextID = ctx.BrowserContextID

	raw, err = c.conn.call("Browser.newPage", map[string]any{"browserContextId": c.contextID}, nil)
	if err != nil {
		return err
	}
	var page struct {
		TargetID string `json:"targetId"`
	}
	json.Unmarshal(raw, &page)
	if page.TargetID == "" {
		return fmt.Errorf("newPage: no targetId in %s", string(raw))
	}

	// The session for that page arrives as an event.
	c.sessionID = waitFor(10*time.Second, func() string { return c.pages.session(page.TargetID) })
	if c.sessionID == "" {
		return fmt.Errorf("no session for target %s", page.TargetID)
	}

	// Juggler has no Page.enable (measured 16.11.2026: "method 'Page.enable' is
	// not supported"), but Runtime.enable is worth a try: it is what makes the
	// engine announce its execution contexts.
	if _, err := c.page("Runtime.enable", nil); err != nil {
		if debugBrowser() {
			fmt.Fprintln(os.Stderr, "debug firefox Runtime.enable:", err)
		}
	}

	// The frame arrives as an event as well. Page.navigate insists on its id.
	c.frameID = waitFor(15*time.Second, func() string {
		frame, _ := c.pages.mainFrame(c.sessionID)
		return frame
	})
	if c.frameID == "" {
		return fmt.Errorf("no frame id for the new page")
	}
	return nil
}

// waitExec waits until the main document has an execution context other than
// old. An iframe has contexts of its own, and a script would run in there.
func (c *firefoxClient) waitExec(old string, d time.Duration) string {
	return waitFor(d, func() string {
		if _, id := c.pages.mainFrame(c.sessionID); id != old {
			return id
		}
		return ""
	})
}

func (c *firefoxClient) navigate(url string) error {
	_, old := c.pages.mainFrame(c.sessionID)
	params := map[string]any{"url": url, "referer": "", "frameId": c.frameID}
	if _, err := c.page("Page.navigate", params); err != nil {
		return err
	}
	// The new document brings a new execution context. A step inside the same
	// document does not, so this does not wait for long.
	c.waitExec(old, 2*time.Second)
	return nil
}

func (c *firefoxClient) evalJS(script string) (string, error) {
	id := c.waitExec("", 5*time.Second)
	if id == "" {
		return "", fmt.Errorf("eval: the page has no document")
	}
	params := map[string]any{"expression": script, "returnByValue": true, "executionContextId": id}
	raw, err := c.page("Runtime.evaluate", params)
	// A navigation in between: "Failed to find execution context with id = id-1"
	// (measured), so the script has not run yet.
	if err != nil && strings.Contains(err.Error(), "execution context") {
		if id = c.waitExec(id, 1500*time.Millisecond); id != "" {
			params["executionContextId"] = id
			raw, err = c.page("Runtime.evaluate", params)
		}
	}
	if err != nil {
		return "", err
	}
	return evalResult(raw)
}

func (c *firefoxClient) href() (string, error) {
	return c.evalJS("location.href")
}

func (c *firefoxClient) pageTitle() (string, error) {
	return c.evalJS("document.title + ' | ' + document.body.innerText.slice(0,80)")
}

// insertText sends the text as real key events.
//
// Page.insertText exists in Juggler but did nothing here even with the field
// focused and document.hasFocus() true (measured 16.11.2026). A keydown that
// carries the text, followed by keyup, is what a real keystroke looks like and
// it lands.
func (c *firefoxClient) insertText(text string) error {
	for _, r := range text {
		if err := c.sendKey(charKey(r)); err != nil {
			return err
		}
	}
	return nil
}

func (c *firefoxClient) pressKey(key string) error {
	k, err := namedKey(key)
	if err != nil {
		return err
	}
	// Only printable characters carry text; a carriage return in the text field
	// makes nsITextInputProcessor throw NS_ERROR_ILLEGAL_VALUE.
	if k.text == "\r" || k.text == "\t" {
		k.text = ""
	}
	return c.sendKey(k)
}

// sendKey sends one real key stroke, down and up. The shape is the one
// ffInput.js builds: type keydown or keyup (lower case), keyCode, code, key,
// repeat, location and the text for a character. The key names are those of the
// DOM ("Enter", "ArrowLeft"); nsITextInputProcessor takes no lower case ones
// (NS_ERROR_ILLEGAL_VALUE for "enter", measured 16.11.2026). The keydown of a
// character types it, with or without the text, so there is one per character.
func (c *firefoxClient) sendKey(k pageKey) error {
	for _, kind := range []string{"keydown", "keyup"} {
		text := k.text
		if kind == "keyup" {
			text = ""
		}
		if _, err := c.page("Page.dispatchKeyEvent", map[string]any{
			"type":     kind,
			"keyCode":  k.vk,
			"code":     k.code,
			"key":      k.name,
			"repeat":   false,
			"location": 0,
			"text":     text,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (c *firefoxClient) clickAt(x, y float64) error {
	steps := []map[string]any{
		{"type": "mousemove", "button": 0, "buttons": 0},
		{"type": "mousedown", "button": 0, "buttons": 1, "clickCount": 1},
		{"type": "mouseup", "button": 0, "buttons": 0, "clickCount": 1},
	}
	for _, st := range steps {
		p := map[string]any{"x": int(x), "y": int(y), "modifiers": 0}
		maps.Copy(p, st)
		if _, err := c.page("Page.dispatchMouseEvent", p); err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)
	}
	return nil
}

func (c *firefoxClient) close() { c.conn.close() }
