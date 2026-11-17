//go:build windows

package main

// A local TCP relay in front of the engine pipe.
//
// The pipe lives inside the browser process, so `chen act`, `chen read` and
// `chen wk` in another process cannot reach it. This relay listens on 127.0.0.1,
// writes the port into the profile directory as chen-webkit-port, and forwards a
// small command set to whichever engine is driving the window.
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

// startRelay opens the listener and writes the port file. The caller keeps the
// listener for the lifetime of the window.
func startRelay(drv pageDriver, profile string, focus func()) (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	path := filepath.Join(profile, "chen-webkit-port")
	body := strconv.Itoa(port) + "\n" + strconv.Itoa(int(drv.pid())) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		ln.Close()
		return 0, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveRelay(drv, focus, conn)
		}
	}()
	return port, nil
}

func serveRelay(drv pageDriver, focus func(), conn net.Conn) {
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
			i := strings.IndexByte(string(buf), 0)
			if i < 0 {
				break
			}
			req := append([]byte(nil), buf[:i]...)
			buf = buf[i+1:]
			out, _ := json.Marshal(handleRelayRequest(drv, focus, req))
			conn.Write(append(out, 0))
		}
	}
}

func handleRelayRequest(drv pageDriver, focus func(), raw []byte) wkAnswer {
	var req wkRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return wkAnswer{Error: "request is not JSON: " + err.Error()}
	}
	switch req.Op {
	case "navigate":
		return wrap(drv.navigate(req.URL))
	case "eval":
		v, err := drv.evalJS(req.Script)
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "text":
		v, err := pageText(drv.evalJS)
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "title":
		v, err := drv.evalJS("document.title")
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "href":
		v, err := drv.href()
		return wkAnswer{OK: err == nil, Value: v, Error: errText(err)}
	case "back":
		return wrap(evalVoid(drv, "history.back()"))
	case "forward":
		return wrap(evalVoid(drv, "history.forward()"))
	case "reload":
		return wrap(evalVoid(drv, "location.reload()"))
	case "type":
		// Text only arrives in the page when the page window has the keyboard
		// focus (measured with Firefox 16.11.2026: insertText into an unfocused
		// page is accepted and does nothing).
		if focus != nil {
			focus()
			time.Sleep(120 * time.Millisecond)
		}
		return wrap(drv.insertText(req.Text))
	case "press":
		if focus != nil {
			focus()
			time.Sleep(120 * time.Millisecond)
		}
		return wrap(drv.pressKey(req.Key))
	case "click":
		if focus != nil {
			focus()
			time.Sleep(120 * time.Millisecond)
		}
		return wrap(drv.clickAt(req.X, req.Y))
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

func evalVoid(drv pageDriver, script string) error {
	_, err := drv.evalJS(script)
	return err
}

var relayMu sync.Mutex

// webkitRelayClient is the other side: a chen process that wants to drive a
// running browser window through the relay.
type webkitRelayClient struct {
	conn net.Conn
}

func dialWebkitRelay(profile string) (*webkitRelayClient, error) {
	raw, err := os.ReadFile(filepath.Join(profile, "chen-webkit-port"))
	if err != nil {
		return nil, fmt.Errorf("no engine relay in %s", profile)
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
