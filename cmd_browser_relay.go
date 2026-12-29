//go:build windows

package main

// A local TCP relay in front of the engine pipe.
//
// The pipe lives inside the browser process, so `tes act`, `tes read` and
// `tes wk` in another process cannot reach it. This relay listens on 127.0.0.1,
// writes the port and a token into the profile directory as tes-webkit-port, and
// forwards a small command set to whichever engine is driving the window.
//
// Wire format: one NUL-terminated JSON request, one NUL-terminated JSON answer.
// Each request carries the token (serveRelay in pure_browser.go).

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const relayFile = "tes-webkit-port"

// startRelay opens the listener and writes the port file. The caller keeps the
// listener for the lifetime of the window.
func startRelay(drv pageDriver, profile string, focus func()) (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	path := filepath.Join(profile, relayFile)
	token := rand.Text()
	body := strconv.Itoa(port) + "\n" + strconv.Itoa(int(drv.pid())) + "\n" + token + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		ln.Close()
		return 0, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveRelay(conn, token, func(req wkRequest) wkAnswer {
				return handleRelayRequest(drv, focus, req)
			})
		}
	}()
	return port, nil
}

// relayInput keeps the keystrokes and clicks of two clients apart.
var relayInput sync.Mutex

func handleRelayRequest(drv pageDriver, focus func(), req wkRequest) wkAnswer {
	switch req.Op {
	case "type", "press", "click":
		relayInput.Lock()
		defer relayInput.Unlock()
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

func dialWebkitRelay(profile string) (*webkitRelayClient, error) {
	raw, err := os.ReadFile(filepath.Join(profile, relayFile))
	if err != nil {
		return nil, fmt.Errorf("no engine relay in %s", profile)
	}
	lines := strings.Fields(string(raw))
	if len(lines) < 3 {
		return nil, fmt.Errorf("no port and token in the relay file in %s", profile)
	}
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+lines[0], 3*time.Second)
	if err != nil {
		return nil, err
	}
	return &webkitRelayClient{conn: conn, token: lines[2]}, nil
}
