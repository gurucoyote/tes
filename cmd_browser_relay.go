//go:build windows

package main

// A local TCP relay in front of the WebKit inspector pipe.
//
// The pipe lives inside the browser process, so `chen act` and `chen read` in a
// separate process cannot reach it. This relay listens on 127.0.0.1, writes the
// chosen port into the profile directory as chen-webkit-port, and forwards a
// small command set to the page: navigate, back, forward, reload, eval, text,
// type, press, click.
//
// Wire format: one NUL-terminated JSON request, one NUL-terminated JSON answer.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type wkRequest struct {
	Op     string  `json:"op"`
	URL    string  `json:"url,omitempty"`
	Script string  `json:"script,omitempty"`
	Text   string  `json:"text,omitempty"`
	Key    string  `json:"key,omitempty"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
}

type wkAnswer struct {
	OK    bool   `json:"ok"`
	Value string `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

// startRelay opens the listener and returns the port. The caller keeps it for
// the lifetime of the window.
func (c *webkitClient) startRelay(profile string) (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	path := filepath.Join(profile, "chen-webkit-port")
	if err := os.WriteFile(path, []byte(strconv.Itoa(port)+"\n"+strconv.Itoa(int(c.pid))+"\n"), 0o644); err != nil {
		ln.Close()
		return 0, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go c.serveRelay(conn)
		}
	}()
	return port, nil
}

func (c *webkitClient) serveRelay(conn net.Conn) {
	defer conn.Close()
	buf := make([]byte, 0, 4096)
	chunk := make([]byte, 4096)
	for {
		n, err := conn.Read(chunk)
		if err != nil || n == 0 {
			return
		}
		buf = append(buf, chunk[:n]...)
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
			req := append([]byte(nil), buf[:i]...)
			buf = buf[i+1:]
			ans := c.handleRelayRequest(req)
			out, _ := json.Marshal(ans)
			conn.Write(append(out, 0))
		}
	}
}

func (c *webkitClient) handleRelayRequest(raw []byte) wkAnswer {
	var req wkRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return wkAnswer{Error: "request is not JSON: " + err.Error()}
	}
	switch req.Op {
	case "navigate":
		return wrap(c.navigate(req.URL))
	case "eval":
		v, err := c.evalJS(req.Script)
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "text":
		v, err := c.evalJS("document.body ? document.body.innerText : ''")
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "title":
		v, err := c.evalJS("document.title")
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "href":
		v, err := c.href()
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "back":
		return wrap(c.evalJSVoid("history.back()"))
	case "forward":
		return wrap(c.evalJSVoid("history.forward()"))
	case "reload":
		return wrap(c.evalJSVoid("location.reload()"))
	case "type":
		return wrap(c.insertText(req.Text))
	case "press":
		return wrap(c.pressKey(req.Key))
	case "click":
		return wrap(c.clickAt(req.X, req.Y))
	default:
		return wkAnswer{Error: "unknown op " + req.Op}
	}
}

func wrap(err error) wkAnswer {
	if err != nil {
		return wkAnswer{Error: err.Error()}
	}
	return wkAnswer{OK: true}
}

func errText(err error) string {
	if err != nil {
		return err.Error()
	}
	return ""
}

func (c *webkitClient) evalJSVoid(script string) error {
	_, err := c.evalJS(script)
	return err
}

// insertText types into whatever holds the focus in the page.
func (c *webkitClient) insertText(text string) error {
	_, err := c.nested("Page.insertText", map[string]any{"text": text})
	return err
}

// pressKey sends one key.
//
// The page target of this build has no Input domain (measured 16.11.2026:
// Input.dispatchKeyEvent answers -32601), so typing goes through
// Page.insertText and the control keys are expressed as page scripts.
func (c *webkitClient) pressKey(key string) error {
	switch strings.ToLower(key) {
	case "enter":
		_, err := c.evalJS(`(function(){
			var e = document.activeElement;
			if (e && e.form && e.form.requestSubmit) { e.form.requestSubmit(); return "submit"; }
			if (e && e.form) { e.form.submit(); return "submit"; }
			var b = document.querySelector("button, input[type=submit]");
			if (b) { b.click(); return "click"; }
			return "nothing";
		})()`)
		return err
	case "tab":
		_, err := c.evalJS(`(function(){
			var all = Array.prototype.slice.call(document.querySelectorAll("a[href],button,input,select,textarea,[tabindex]")).filter(function(el){ return el.offsetParent !== null; });
			if (!all.length) return "none";
			var i = all.indexOf(document.activeElement);
			var next = all[(i + 1) % all.length];
			next.focus();
			return next.tagName;
		})()`)
		return err
	case "escape":
		_, err := c.evalJS(`document.activeElement && document.activeElement.blur(); "blur"`)
		return err
	}
	if len(key) != 1 {
		return fmt.Errorf("press: unsupported key %q", key)
	}
	return c.insertText(key)
}

// clickAt clicks at page coordinates through the page itself, because the Input
// domain is missing on this target as well.
func (c *webkitClient) clickAt(x, y float64) error {
	_, err := c.evalJS(fmt.Sprintf(`(function(){
		var el = document.elementFromPoint(%f, %f);
		if (!el) return "none";
		["mousedown","mouseup","click"].forEach(function(t){
			el.dispatchEvent(new MouseEvent(t, {bubbles: true, cancelable: true, clientX: %f, clientY: %f}));
		});
		el.click && el.click();
		return el.tagName;
	})()`, x, y, x, y))
	return err
}

var relayMu sync.Mutex

// webkitRelayClient is the other side: a chen process that wants to drive a
// running WebKit window through the relay.
type webkitRelayClient struct {
	conn net.Conn
}

func dialWebkitRelay(profile string) (*webkitRelayClient, error) {
	raw, err := os.ReadFile(filepath.Join(profile, "chen-webkit-port"))
	if err != nil {
		return nil, fmt.Errorf("no WebKit relay in %s", profile)
	}
	lines := strings.Fields(string(raw))
	if len(lines) == 0 {
		return nil, fmt.Errorf("empty relay file in %s", profile)
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+lines[0], 3*time.Second)
	if err != nil {
		return nil, err
	}
	return &webkitRelayClient{conn: conn}, nil
}

func (r *webkitRelayClient) call(req wkRequest, timeout time.Duration) (wkAnswer, error) {
	body, _ := json.Marshal(req)
	if _, err := r.conn.Write(append(body, 0)); err != nil {
		return wkAnswer{}, err
	}
	relayMu.Lock()
	defer relayMu.Unlock()
	r.conn.SetReadDeadline(time.Now().Add(timeout))
	buf := make([]byte, 0, 65536)
	chunk := make([]byte, 65536)
	for {
		n, err := r.conn.Read(chunk)
		if err != nil {
			return wkAnswer{}, err
		}
		buf = append(buf, chunk[:n]...)
		if i := strings.IndexByte(string(buf), 0); i >= 0 {
			var ans wkAnswer
			if err := json.Unmarshal(buf[:i], &ans); err != nil {
				return wkAnswer{}, err
			}
			return ans, nil
		}
	}
}
