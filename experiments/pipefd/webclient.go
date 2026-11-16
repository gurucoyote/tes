// webclient.go: WebKit ueber die Inspector-Pipe ansprechen.
// Rahmen: JSON, mit einem Nullbyte abgeschlossen. Seitenbefehle tragen
// zusaetzlich pageProxyId.
package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

type rpcResult struct {
	Result json.RawMessage
	Error  json.RawMessage
}

type conn struct {
	w      windows.Handle
	r      windows.Handle
	mu     sync.Mutex
	nextID int
	wait   map[int]chan rpcResult
	events chan json.RawMessage
}

func newConn(w, r windows.Handle) *conn {
	c := &conn{w: w, r: r, wait: map[int]chan rpcResult{}, events: make(chan json.RawMessage, 64)}
	go c.readLoop()
	return c
}

func (c *conn) readLoop() {
	buf := make([]byte, 0, 8192)
	chunk := make([]byte, 8192)
	for {
		var got uint32
		err := windows.ReadFile(c.r, chunk, &got, nil)
		if err != nil || got == 0 {
			logf("verbindung: Ende (%v)", err)
			return
		}
		buf = append(buf, chunk[:got]...)
		for {
			i := -1
			for k, b := range buf {
				if b == 0 {
					i = k
					break
				}
			}
			if i < 0 {
				break
			}
			msg := append([]byte(nil), buf[:i]...)
			buf = buf[i+1:]
			c.dispatch(msg)
		}
	}
}

func (c *conn) dispatch(msg []byte) {
	var head struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
		Method string          `json:"method"`
	}
	if err := json.Unmarshal(msg, &head); err != nil {
		logf("verbindung: keine JSON-Antwort %q", string(msg))
		return
	}
	if head.ID != 0 {
		c.mu.Lock()
		ch, ok := c.wait[head.ID]
		delete(c.wait, head.ID)
		c.mu.Unlock()
		if ok {
			ch <- rpcResult{Result: head.Result, Error: head.Error}
		}
		return
	}
	if head.Method != "" {
		select {
		case c.events <- json.RawMessage(msg):
		default:
		}
	}
}

// call schickt einen Befehl und wartet auf die Antwort mit derselben id.
// pageProxyID leer heisst: Browser-Ebene.
func (c *conn) call(method string, params map[string]any, pageProxyID json.RawMessage) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan rpcResult, 1)
	c.wait[id] = ch
	c.mu.Unlock()

	msg := map[string]any{"id": id, "method": method, "params": params}
	if len(pageProxyID) > 0 {
		// Rohwert uebernehmen: die Engine erwartet pageProxyId genau so, wie
		// sie es geschickt hat (Zahl, nicht Zeichenkette).
		msg["pageProxyId"] = pageProxyID
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if err := writeAll(c.w, append(body, 0)); err != nil {
		return nil, err
	}
	select {
	case res := <-ch:
		if len(res.Error) > 0 {
			return nil, fmt.Errorf("%s: %s", method, string(res.Error))
		}
		return res.Result, nil
	case <-time.After(15 * time.Second):
		return nil, fmt.Errorf("%s: keine Antwort in 15 s", method)
	}
}

// web faehrt den Weg bis zur Seite: enable, Kontext, Seite, Navigation, Titel.
func web(cmdline, url string) {
	w, r := spawnWithPipes(cmdline)
	if w == 0 {
		return
	}
	c := newConn(w, r)

	if _, err := c.call("Playwright.enable", nil, nil); err != nil {
		logf("enable: %v", err)
		return
	}
	logf("enable: ok")

	raw, err := c.call("Playwright.createContext", nil, nil)
	if err != nil {
		logf("createContext: %v", err)
		return
	}
	pageID := ""
	_ = pageID
	var ctx struct {
		BrowserContextID string `json:"browserContextId"`
	}
	json.Unmarshal(raw, &ctx)
	logf("createContext: %s", ctx.BrowserContextID)

	raw, err = c.call("Playwright.createPage", map[string]any{"browserContextId": ctx.BrowserContextID}, nil)
	if err != nil {
		logf("createPage: %v", err)
		return
	}
	logf("createPage roh: %s", string(raw))
	var page struct {
		PageProxyID json.RawMessage `json:"pageProxyId"`
	}
	json.Unmarshal(raw, &page)
	pageID = strings.Trim(string(page.PageProxyID), `"`)
	logf("createPage: %s", pageID)

	// Die Seite haengt hinter einem Ziel (target). Der Proxy kennt nur
	// Target.sendMessageToTarget; die Kennung kommt per Ereignis und traegt
	// dieselbe pageProxyId wie die Seite.
	var targetID string
	waitTarget := func(d time.Duration) string {
		deadline := time.Now().Add(d)
		id := ""
		for time.Now().Before(deadline) {
			select {
			case ev := <-c.events:
				var e struct {
					Method        string `json:"method"`
					PageProxyID   string `json:"pageProxyId"`
					Params        struct {
						TargetInfo struct {
							TargetID string `json:"targetId"`
							Type     string `json:"type"`
						} `json:"targetInfo"`
					} `json:"params"`
				}
				if json.Unmarshal(ev, &e) != nil || e.Method != "Target.targetCreated" {
					continue
				}
				if e.Params.TargetInfo.TargetID == "" || e.PageProxyID != pageID {
					logf("verworfen: %s proxy=%s", e.Params.TargetInfo.TargetID, e.PageProxyID)
					continue
				}
				id = e.Params.TargetInfo.TargetID
				logf("ziel: %s typ=%s", id, e.Params.TargetInfo.Type)
			case <-time.After(200 * time.Millisecond):
			}
		}
		return id
	}

	// Verschachtelte Befehle: die Antwort kommt als Ereignis
	// Target.dispatchMessageFromTarget zurueck.
	nextNested := 900
	nestedTry := func(method string, params map[string]any) (json.RawMessage, error) {
		nextNested++
		id := nextNested
		inner, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		if _, err := c.call("Target.sendMessageToTarget", map[string]any{
			"targetId": targetID,
			"message":  string(inner),
		}, page.PageProxyID); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case ev := <-c.events:
				var e struct {
					Method string `json:"method"`
					Params struct {
						Message string `json:"message"`
					} `json:"params"`
				}
				if json.Unmarshal(ev, &e) != nil || e.Method != "Target.dispatchMessageFromTarget" {
					continue
				}
				var inner struct {
					ID     int             `json:"id"`
					Result json.RawMessage `json:"result"`
					Error  json.RawMessage `json:"error"`
				}
				if json.Unmarshal([]byte(e.Params.Message), &inner) != nil || inner.ID != id {
					continue
				}
				if len(inner.Error) > 0 {
					return nil, fmt.Errorf("%s: %s", method, string(inner.Error))
				}
				return inner.Result, nil
			case <-time.After(300 * time.Millisecond):
			}
		}
		return nil, fmt.Errorf("%s: keine Antwort in 15 s", method)
	}
	nested := func(method string, params map[string]any) (json.RawMessage, error) {
		res, err := nestedTry(method, params)
		if err != nil && strings.Contains(err.Error(), "Missing target") {
			logf("%s: Ziel weg, suche neu", method)
			if fresh := waitTarget(3 * time.Second); fresh != "" {
				targetID = fresh
			}
			res, err = nestedTry(method, params)
		}
		return res, err
	}

	targetID = waitTarget(4 * time.Second)
	if targetID == "" {
		logf("kein Ziel gefunden")
		return
	}

	if _, err := nested("Page.enable", nil); err != nil {
		logf("Page.enable: %v", err)
	} else {
		logf("Page.enable: ok")
	}
	if _, err := nested("Runtime.enable", nil); err != nil {
		logf("Runtime.enable: %v", err)
	} else {
		logf("Runtime.enable: ok")
	}
	tree, err := nested("Page.getResourceTree", nil)
	if err != nil {
		logf("getResourceTree: %v", err)
		return
	}
	var ft struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	json.Unmarshal(tree, &ft)
	frameID := ft.FrameTree.Frame.ID
	logf("frame: %s", frameID)

	// Navigation laeuft auf der Browser-Ebene: Playwright.navigate.
	if _, err := c.call("Playwright.navigate", map[string]any{
		"url":         url,
		"pageProxyId": pageID,
		"frameId":     frameID,
		"referrer":    "",
	}, nil); err != nil {
		logf("Playwright.navigate: %v", err)
	} else {
		logf("Playwright.navigate: ok -> %s", url)
	}
	time.Sleep(3 * time.Second)

	out, err := nested("Runtime.evaluate", map[string]any{
		"expression":    "document.title + ' | ' + document.body.innerText.slice(0,120)",
		"returnByValue": true,
	})
	if err != nil {
		logf("evaluate: %v", err)
	} else {
		logf("evaluate: %s", string(out))
	}
	logf("WEBKIT_SEITE_OK")
}
