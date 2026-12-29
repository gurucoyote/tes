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
	sessionID string
	contextID string
	frameID   string
	execID    string
}

func startFirefox(exe, profile string, headless bool) (*firefoxClient, error) {
	args := []string{"-no-remote"}
	if headless {
		args = append(args, "-headless")
	} else {
		args = append(args, "-wait-for-browser", "-foreground")
	}
	args = append(args, "-profile", profile, "-juggler-pipe", "-silent")
	conn, err := spawnPipe(exe, args, frameNul, browserFlags.keep)
	if err != nil {
		return nil, err
	}
	return &firefoxClient{conn: conn}, nil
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
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && c.sessionID == "" {
		ev := c.conn.nextEvent(300 * time.Millisecond)
		if ev == nil {
			continue
		}
		var e struct {
			Method string `json:"method"`
			Params struct {
				SessionID  string `json:"sessionId"`
				TargetInfo struct {
					TargetID string `json:"targetId"`
				} `json:"targetInfo"`
			} `json:"params"`
		}
		if json.Unmarshal(ev, &e) != nil || e.Method != "Browser.attachedToTarget" {
			continue
		}
		if e.Params.TargetInfo.TargetID != page.TargetID {
			continue
		}
		c.sessionID = e.Params.SessionID
	}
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

	// Frame and execution context arrive as events. Either one carries the
	// frame id that Page.navigate insists on.
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && c.frameID == "" {
		ev := c.conn.nextEvent(300 * time.Millisecond)
		if ev == nil {
			continue
		}
		var head struct {
			Method string `json:"method"`
			Params struct {
				FrameID            string `json:"frameId"`
				ExecutionContextID any    `json:"executionContextId"`
				AuxData            struct {
					FrameID string `json:"frameId"`
				} `json:"auxData"`
			} `json:"params"`
		}
		if json.Unmarshal(ev, &head) != nil {
			continue
		}
		switch head.Method {
		case "Page.frameAttached":
			if c.frameID == "" {
				c.frameID = head.Params.FrameID
			}
		case "Runtime.executionContextCreated":
			if head.Params.ExecutionContextID != nil {
				c.execID = fmt.Sprint(head.Params.ExecutionContextID)
			}
			if c.frameID == "" && head.Params.AuxData.FrameID != "" {
				c.frameID = head.Params.AuxData.FrameID
			}
		}
	}
	if c.frameID == "" {
		return fmt.Errorf("no frame id for the new page")
	}
	return nil
}

func (c *firefoxClient) navigate(url string) error {
	params := map[string]any{"url": url, "referer": "", "frameId": c.frameID}
	if _, err := c.page("Page.navigate", params); err != nil {
		return err
	}
	// The new document brings a new execution context, and Juggler wants its
	// id as a string for Runtime.evaluate.
	c.awaitExecID(2 * time.Second)
	return nil
}

// awaitExecID collects the execution context of the page. It keeps the newest
// one for the whole window: navigation destroys the old contexts, and an old id
// answers "Failed to find execution context with id = id-1" (measured).
func (c *firefoxClient) awaitExecID(d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		ev := c.conn.nextEvent(150 * time.Millisecond)
		if ev == nil {
			continue
		}
		var head struct {
			Method string `json:"method"`
			Params struct {
				ExecutionContextID any `json:"executionContextId"`
			} `json:"params"`
		}
		if json.Unmarshal(ev, &head) != nil || head.Method != "Runtime.executionContextCreated" {
			continue
		}
		if head.Params.ExecutionContextID != nil {
			c.execID = fmt.Sprint(head.Params.ExecutionContextID)
		}
	}
}

func (c *firefoxClient) evalJS(script string) (string, error) {
	params := map[string]any{"expression": script, "returnByValue": true}
	if c.execID != "" {
		params["executionContextId"] = c.execID
	}
	raw, err := c.page("Runtime.evaluate", params)
	if err != nil && strings.Contains(err.Error(), "execution context") {
		c.awaitExecID(1500 * time.Millisecond)
		if c.execID != "" {
			params["executionContextId"] = c.execID
			raw, err = c.page("Runtime.evaluate", params)
		}
	}
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", fmt.Errorf("eval: cannot read %s", string(raw))
	}
	if len(out.ExceptionDetails) > 0 {
		return "", fmt.Errorf("eval: %s", string(out.ExceptionDetails))
	}
	if out.Result.Value == nil {
		return "", nil
	}
	if s, ok := out.Result.Value.(string); ok {
		return s, nil
	}
	return fmt.Sprint(out.Result.Value), nil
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
		vk := int(r)
		code := "Key" + strings.ToUpper(string(r))
		switch {
		case r >= 'a' && r <= 'z':
			vk -= 32
		case r >= '0' && r <= '9':
			code = "Digit" + string(r)
		case r == ' ':
			vk, code = 32, "Space"
		}
		down := map[string]any{
			"type":     "keydown",
			"keyCode":  vk,
			"code":     code,
			"key":      string(r),
			"repeat":   false,
			"location": 0,
			"text":     string(r),
		}
		if _, err := c.page("Page.dispatchKeyEvent", down); err != nil {
			return err
		}
		up := map[string]any{
			"type":     "keyup",
			"keyCode":  vk,
			"code":     code,
			"key":      string(r),
			"repeat":   false,
			"location": 0,
			"text":     "",
		}
		if _, err := c.page("Page.dispatchKeyEvent", up); err != nil {
			return err
		}
	}
	return nil
}

// pressKey sends a real key event. The shape is the one ffInput.js builds:
// type keydown or keyup (lower case), keyCode, code, key, repeat, location and
// the text for a character.
func (c *firefoxClient) pressKey(key string) error {
	r := rune(0)
	vk := 0
	// Juggler hands these to nsITextInputProcessor, which wants the DOM key
	// names ("Enter", "ArrowLeft"), not lower case ones (NS_ERROR_ILLEGAL_VALUE
	// for "enter", measured 16.11.2026).
	name := key
	code := "Key" + strings.ToUpper(key)
	switch strings.ToLower(key) {
	case "enter":
		r, vk, code, name = '\r', 13, "Enter", "Enter"
	case "tab":
		r, vk, code, name = '\t', 9, "Tab", "Tab"
	case "escape":
		vk, code, name = 27, "Escape", "Escape"
	case "space":
		r, vk, code, name = ' ', 32, "Space", " "
	case "backspace":
		vk, code, name = 8, "Backspace", "Backspace"
	case "arrowleft":
		vk, code, name = 37, "ArrowLeft", "ArrowLeft"
	case "arrowright":
		vk, code, name = 39, "ArrowRight", "ArrowRight"
	case "arrowup":
		vk, code, name = 38, "ArrowUp", "ArrowUp"
	case "arrowdown":
		vk, code, name = 40, "ArrowDown", "ArrowDown"
	default:
		if len(key) != 1 {
			return fmt.Errorf("press: unsupported key %q", key)
		}
		r = rune(key[0])
		vk = int(r)
		if r >= 'a' && r <= 'z' {
			vk -= 32
		}
		if r >= '0' && r <= '9' {
			code = "Digit" + key
		}
	}
	send := func(kind, text string) error {
		p := map[string]any{
			"type":     kind,
			"keyCode":  vk,
			"code":     code,
			"key":      name,
			"repeat":   false,
			"location": 0,
			"text":     text,
		}
		_, err := c.page("Page.dispatchKeyEvent", p)
		return err
	}
	if err := send("keydown", ""); err != nil {
		return err
	}
	// Only printable characters carry text; a carriage return in the text field
	// makes nsITextInputProcessor throw NS_ERROR_ILLEGAL_VALUE.
	if r != 0 && r != '\r' && r != '\t' {
		if err := c.insertText(string(r)); err != nil {
			return err
		}
	}
	return send("keyup", "")
}

// clickAt sends a real mouse click. The shape is the one ffInput.js builds:
// button is a number, buttons is a mask.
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
