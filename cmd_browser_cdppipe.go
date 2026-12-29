//go:build windows

package main

// Chromium over the DevTools pipe (not over a port). Playwright uses this path
// by default: chromium.js pushes --remote-debugging-pipe whenever no cdpPort is
// given.
//
// The protocol behind it is plain CDP. Attached sessions are flattened, so a
// page command carries a sessionId next to id, method and params.
//
// Framing, measured 16.11.2026 against chromium-1254: NUL terminated JSON. The
// 4 byte length prefix that Playwright's own pipeTransport.js writes got no
// answer at all.

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type cdpPipeClient struct {
	conn      *pipeConn
	sessionID string
	targetID  string
}

func startChromiumPipe(exe, profile, url string) (*cdpPipeClient, error) {
	args := []string{
		"--remote-debugging-pipe",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		// The engine sits under the Windows temp directory, where the sandbox
		// cannot reach its own executable (measured: "Sandbox cannot access
		// executable", network service crashed on start).
		"--no-sandbox",
		// Chromium turns accessibility on only when a client asks for it, and
		// NVDA does not ask for a window it does not recognise as a browser.
		// This flag makes the engine announce itself from the start.
		"--force-renderer-accessibility",
	}
	if url != "" {
		args = append(args, url)
	}
	// Measured 16.11.2026: this Chrome reads NUL terminated JSON from the pipe.
	// With the 4 byte length prefix of Playwright's own pipeTransport it stays
	// silent, so the prefix is not what a hand-driven pipe needs.
	mode := frameNul
	if os.Getenv("TES_CDP_FRAME") == "len" {
		mode = frameLenLE
	}
	conn, err := spawnPipe(exe, args, mode, browserFlags.keep, nil)
	if err != nil {
		return nil, err
	}
	return &cdpPipeClient{conn: conn}, nil
}

func (c *cdpPipeClient) pid() int32 { return c.conn.pid }

// page sends one command inside the attached page session.
func (c *cdpPipeClient) page(method string, params map[string]any) (json.RawMessage, error) {
	return c.conn.call(method, params, map[string]any{"sessionId": c.sessionID})
}

// attachPage finds the first page target and attaches to it.
func (c *cdpPipeClient) attachPage() error {
	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			URL      string `json:"url"`
		} `json:"targetInfos"`
	}
	raw, err := c.conn.call("Target.getTargets", nil, nil)
	if err != nil {
		return err
	}
	json.Unmarshal(raw, &targets)
	// A freshly started browser may need a moment before it reports a page.
	deadline := time.Now().Add(20 * time.Second)
	for len(targets.TargetInfos) == 0 || c.targetID == "" {
		for _, t := range targets.TargetInfos {
			if t.Type == "page" {
				c.targetID = t.TargetID
				break
			}
		}
		if c.targetID != "" {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("no page target after 20 s")
		}
		time.Sleep(300 * time.Millisecond)
		raw, err = c.conn.call("Target.getTargets", nil, nil)
		if err != nil {
			return err
		}
		json.Unmarshal(raw, &targets)
	}

	raw, err = c.conn.call("Target.attachToTarget", map[string]any{
		"targetId": c.targetID,
		"flatten":  true,
	}, nil)
	if err != nil {
		return err
	}
	var att struct {
		SessionID string `json:"sessionId"`
	}
	json.Unmarshal(raw, &att)
	c.sessionID = att.SessionID
	if c.sessionID == "" {
		return fmt.Errorf("attachToTarget: no sessionId in %s", string(raw))
	}

	// Page.enable makes navigation events flow; Runtime.enable gives the
	// execution context.
	if _, err := c.page("Page.enable", nil); err != nil {
		return err
	}
	if _, err := c.page("Runtime.enable", nil); err != nil {
		return err
	}
	time.Sleep(400 * time.Millisecond)
	return nil
}

func (c *cdpPipeClient) navigate(url string) error {
	_, err := c.page("Page.navigate", map[string]any{"url": url})
	return err
}

func (c *cdpPipeClient) evalJS(script string) (string, error) {
	raw, err := c.page("Runtime.evaluate", map[string]any{
		"expression":    script,
		"returnByValue": true,
		"awaitPromise":  false,
	})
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

func (c *cdpPipeClient) href() (string, error) {
	return c.evalJS("location.href")
}

func (c *cdpPipeClient) pageTitle() (string, error) {
	return c.evalJS("document.title + ' | ' + document.body.innerText.slice(0,80)")
}

func (c *cdpPipeClient) insertText(text string) error {
	_, err := c.page("Input.insertText", map[string]any{"text": text})
	return err
}

// pressKey uses real key events, which CDP provides.
func (c *cdpPipeClient) pressKey(key string) error {
	r := '\x00'
	vk := 0
	switch key {
	case "enter":
		r, vk = '\r', 13
	case "tab":
		r, vk = '\t', 9
	case "escape":
		vk = 27
	case "space":
		r, vk = ' ', 32
	case "backspace":
		vk = 8
	default:
		if len(key) != 1 {
			return fmt.Errorf("press: unsupported key %q", key)
		}
		r = rune(key[0])
		vk = int(r)
		if r >= 'a' && r <= 'z' {
			vk -= 32
		}
	}
	send := func(kind string) error {
		p := map[string]any{"type": kind, "key": key, "windowsVirtualKeyCode": vk, "nativeVirtualKeyCode": vk}
		if kind == "char" && r != 0 {
			p["text"] = string(r)
		}
		_, err := c.page("Input.dispatchKeyEvent", p)
		return err
	}
	if err := send("keyDown"); err != nil {
		return err
	}
	if r != 0 {
		if err := send("char"); err != nil {
			return err
		}
	}
	return send("keyUp")
}

func (c *cdpPipeClient) clickAt(x, y float64) error {
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		if _, err := c.page("Input.dispatchMouseEvent", map[string]any{
			"type": kind, "x": x, "y": y, "button": "left", "clickCount": 1,
		}); err != nil {
			return err
		}
		time.Sleep(30 * time.Millisecond)
	}
	return nil
}

func (c *cdpPipeClient) close() { c.conn.close() }
