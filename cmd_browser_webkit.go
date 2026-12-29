//go:build windows

package main

// WebKit over the inspector pipe.
//
// Measured 16.11.2026 against webkit-2388/Playwright.exe:
//   - the browser level has only the domain Playwright: enable, createContext,
//     createPage, navigate. Page, Target, Runtime and DOM do not exist there
//   - page commands travel through Target.sendMessageToTarget with a targetId
//     that arrives in a Target.targetCreated event carrying the same pageProxyId
//   - the first target is provisional and can be replaced
//   - navigation is Playwright.navigate with pageProxyId and frameId, the
//     latter from Page.getResourceTree
//   - the page target has no Input domain; typing is Page.insertText

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type webkitClient struct {
	conn        *pipeConn
	pageProxyID string
	targetID    string
	frameID     string
}

// startWebkit starts the browser and returns a client that is not yet attached
// to a page.
func startWebkit(exe, profile string) (*webkitClient, error) {
	conn, err := spawnPipe(exe, []string{"--inspector-pipe", "--user-data-dir=" + profile}, frameNul, browserFlags.keep)
	if err != nil {
		return nil, err
	}
	return &webkitClient{conn: conn}, nil
}

func (c *webkitClient) pid() int32 { return c.conn.pid }

// waitTarget waits for the page target and remembers its id.
func (c *webkitClient) waitTarget(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		ev := c.conn.nextEvent(200 * time.Millisecond)
		if ev == nil {
			continue
		}
		var e struct {
			Method      string `json:"method"`
			PageProxyID string `json:"pageProxyId"`
			Params      struct {
				TargetInfo struct {
					TargetID string `json:"targetId"`
					Type     string `json:"type"`
				} `json:"targetInfo"`
			} `json:"params"`
		}
		if json.Unmarshal(ev, &e) != nil || e.Method != "Target.targetCreated" {
			continue
		}
		if e.Params.TargetInfo.TargetID == "" || e.PageProxyID != c.pageProxyID {
			continue
		}
		c.targetID = e.Params.TargetInfo.TargetID
		return true
	}
	return c.targetID != ""
}

// nested sends a page command through the page proxy and waits for the answer,
// which arrives as Target.dispatchMessageFromTarget.
func (c *webkitClient) nested(method string, params map[string]any) (json.RawMessage, error) {
	run := func() (json.RawMessage, error) {
		c.conn.mu.Lock()
		c.conn.nextID++
		id := c.conn.nextID
		c.conn.mu.Unlock()
		inner, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		if _, err := c.conn.call("Target.sendMessageToTarget", map[string]any{
			"targetId": c.targetID,
			"message":  string(inner),
		}, map[string]any{"pageProxyId": c.pageProxyID}); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			ev := c.conn.nextEvent(300 * time.Millisecond)
			if ev == nil {
				continue
			}
			var e struct {
				Method string `json:"method"`
				Params struct {
					Message string `json:"message"`
				} `json:"params"`
			}
			if json.Unmarshal(ev, &e) != nil || e.Method != "Target.dispatchMessageFromTarget" {
				continue
			}
			var in struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			if json.Unmarshal([]byte(e.Params.Message), &in) != nil || in.ID != id {
				continue
			}
			if len(in.Error) > 0 {
				return nil, fmt.Errorf("%s: %s", method, string(in.Error))
			}
			return in.Result, nil
		}
		return nil, fmt.Errorf("%s: no reply within 20 s", method)
	}

	res, err := run()
	if err != nil && strings.Contains(err.Error(), "Missing target") {
		c.targetID = ""
		if !c.waitTarget(4 * time.Second) {
			return nil, err
		}
		return run()
	}
	return res, err
}

// attachPage creates a context and a page and enables the page domains.
func (c *webkitClient) attachPage() error {
	if _, err := c.conn.call("Playwright.enable", nil, nil); err != nil {
		return err
	}
	raw, err := c.conn.call("Playwright.createContext", nil, nil)
	if err != nil {
		return err
	}
	var ctx struct {
		BrowserContextID string `json:"browserContextId"`
	}
	json.Unmarshal(raw, &ctx)

	raw, err = c.conn.call("Playwright.createPage", map[string]any{"browserContextId": ctx.BrowserContextID}, nil)
	if err != nil {
		return err
	}
	var page struct {
		PageProxyID json.RawMessage `json:"pageProxyId"`
	}
	json.Unmarshal(raw, &page)
	c.pageProxyID = strings.Trim(string(page.PageProxyID), `"`)
	if c.pageProxyID == "" {
		return fmt.Errorf("createPage: no pageProxyId in %s", string(raw))
	}
	if !c.waitTarget(6 * time.Second) {
		return fmt.Errorf("no page target for proxy %s", c.pageProxyID)
	}
	if _, err := c.nested("Page.enable", nil); err != nil {
		return err
	}
	if _, err := c.nested("Runtime.enable", nil); err != nil {
		return err
	}
	tree, err := c.nested("Page.getResourceTree", nil)
	if err != nil {
		return err
	}
	var ft struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	json.Unmarshal(tree, &ft)
	c.frameID = ft.FrameTree.Frame.ID
	return nil
}

// navigate goes through the browser level, which is where this build keeps it.
func (c *webkitClient) navigate(url string) error {
	_, err := c.conn.call("Playwright.navigate", map[string]any{
		"url":         url,
		"pageProxyId": c.pageProxyID,
		"frameId":     c.frameID,
		"referrer":    "",
	}, nil)
	return err
}

// evalJS runs a script in the page and returns the value as text.
func (c *webkitClient) evalJS(script string) (string, error) {
	raw, err := c.nested("Runtime.evaluate", map[string]any{
		"expression":    script,
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"result"`
		WasThrown bool `json:"wasThrown"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", fmt.Errorf("eval: cannot read %s", string(raw))
	}
	if out.WasThrown {
		return "", fmt.Errorf("eval: %s threw", script)
	}
	return out.Result.Value, nil
}

// href is the address the page currently shows.
func (c *webkitClient) href() (string, error) {
	return c.evalJS("location.href")
}

// pageTitle is the title and the first characters of the body, which is enough
// to prove that a page really loaded.
func (c *webkitClient) pageTitle() (string, error) {
	return c.evalJS("document.title + ' | ' + document.body.innerText.slice(0,80)")
}

// insertText types into whatever holds the focus in the page.
func (c *webkitClient) insertText(text string) error {
	_, err := c.nested("Page.insertText", map[string]any{"text": text})
	return err
}

// pressKey presses a key by driving the page, because the page target has no
// Input domain.
func (c *webkitClient) pressKey(key string) error {
	return pressKeyJS(c.evalJS, c.insertText, strings.ToLower(key))
}

// clickAt clicks at page coordinates through the page itself.
func (c *webkitClient) clickAt(x, y float64) error {
	return clickAtJS(c.evalJS, x, y)
}

func (c *webkitClient) close() { c.conn.close() }
