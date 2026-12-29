package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// relayPair is a running relay with the token "secret"; the returned function
// lists the requests that got through.
func relayPair(t *testing.T) (net.Conn, func() []wkRequest) {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { client.Close() })
	var got []wkRequest
	done := make(chan struct{})
	go func() {
		defer close(done)
		serveRelay(server, "secret", func(r wkRequest) wkAnswer {
			got = append(got, r)
			return wkAnswer{OK: true, Value: r.Script}
		})
	}()
	return client, func() []wkRequest { client.Close(); <-done; return got }
}

func TestRelayAnswersItsOwnClient(t *testing.T) {
	conn, got := relayPair(t)
	c := &webkitRelayClient{conn: conn, token: "secret"}
	long := strings.Repeat("ä", 100000)
	for range 2 {
		ans, err := c.call(wkRequest{Op: "eval", Script: long}, 5*time.Second)
		if err != nil || !ans.OK || ans.Value != long {
			t.Fatalf("ok=%v, %d bytes, %v", ans.OK, len(ans.Value), err)
		}
	}
	if n := len(got()); n != 2 {
		t.Errorf("%d requests arrived, want 2", n)
	}
}

func TestRelayRefusesOthers(t *testing.T) {
	eval := `{"op":"eval","script":"1"}` + "\x00"
	cases := map[string]string{
		"no token":    eval,
		"wrong token": `{"op":"eval","token":"secreT"}` + "\x00",
		// What fetch(..., {method:"POST", mode:"no-cors", body}) of any page sends.
		"web page": "POST / HTTP/1.1\r\nHost: 127.0.0.1:5000\r\nOrigin: https://example.org\r\n\r\n\x00" + eval,
		// The guess must not get a second try on the same connection.
		"second try": "\x00" + `{"op":"eval","token":"secret"}` + "\x00",
	}
	for name, in := range cases {
		conn, got := relayPair(t)
		go conn.Write([]byte(in))
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 200)
		n, _ := conn.Read(buf)
		if !strings.Contains(string(buf[:n]), "without the token") {
			t.Errorf("%s: answer %q", name, buf[:n])
		}
		if r := got(); len(r) != 0 {
			t.Errorf("%s: %v was carried out", name, r)
		}
	}
}

func TestRelayBoundsARequest(t *testing.T) {
	conn, got := relayPair(t)
	conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	chunk := []byte(strings.Repeat("x", 1<<20))
	sent := 0
	for sent < 4*relayMaxRequest {
		n, err := conn.Write(chunk)
		sent += n
		if err != nil {
			break
		}
	}
	if sent > relayMaxRequest+1<<20 {
		t.Errorf("the relay took %d bytes without an end", sent)
	}
	got()
}

// fakePipe is an engine that hands every command to serve; what serve sends
// goes to the client.
func fakePipe(t *testing.T, onEvent func([]byte), serve func(id int, msg map[string]any, send func(string))) *pipeMessages {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	t.Cleanup(func() { inW.Close(); outW.Close() })
	go func() {
		defer outW.Close()
		rd := bufio.NewReader(inR)
		for {
			raw, err := rd.ReadBytes(0)
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(raw[:len(raw)-1], &msg) != nil {
				return
			}
			serve(int(msg["id"].(float64)), msg, func(s string) { outW.Write([]byte(s + "\x00")) })
		}
	}()
	return newPipeMessages(outR, inW, frameNul, onEvent)
}

func TestPipeRepliesFindTheirCaller(t *testing.T) {
	var mu sync.Mutex
	var held []string
	c := fakePipe(t, nil, func(id int, msg map[string]any, send func(string)) {
		mu.Lock()
		defer mu.Unlock()
		// Answers come back in the reverse order.
		held = append(held, fmt.Sprintf(`{"id":%d,"result":%q}`, id, msg["method"]))
		if len(held) == 10 {
			for _, h := range slices.Backward(held) {
				send(h)
			}
		}
	})
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			want := fmt.Sprintf("M%d", i)
			if raw, err := c.call(want, nil, nil); err != nil || string(raw) != `"`+want+`"` {
				t.Errorf("%s: %s, %v", want, raw, err)
			}
		})
	}
	wg.Wait()
	if len(c.wait) != 0 {
		t.Errorf("%d commands still wait", len(c.wait))
	}
}

func TestPipeEndOfEngine(t *testing.T) {
	c := fakePipe(t, nil, func(id int, msg map[string]any, send func(string)) {
		if msg["method"] == "last" {
			send(fmt.Sprintf(`{"id":%d,"result":1}`, id))
		}
	})
	if _, err := c.call("last", nil, nil); err != nil {
		t.Errorf("the last answer was lost: %v", err)
	}
	c.r.Close()
	start := time.Now()
	if _, err := c.call("late", nil, nil); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("after %v: %v", time.Since(start), err)
	}
}

// A page sends any number of events between two commands. They must neither
// crowd out an answer nor the target that a navigation brought.
func TestWebkitAnswersBehindManyEvents(t *testing.T) {
	var targets webkitTargets
	c := fakePipe(t, targets.event, func(id int, msg map[string]any, send func(string)) {
		for range 1000 {
			send(`{"method":"Target.dispatchMessageFromTarget","pageProxyId":"7","params":{"message":"{\"method\":\"Network.dataReceived\"}"}}`)
		}
		if msg["method"] == "load" {
			send(`{"method":"Target.targetCreated","pageProxyId":"7","params":{"targetInfo":{"targetId":"page-1","type":"page"}}}`)
			send(`{"method":"Target.targetCreated","pageProxyId":"8","params":{"targetInfo":{"targetId":"popup","type":"page"}}}`)
			send(`{"method":"Target.targetCreated","pageProxyId":"7","params":{"targetInfo":{"targetId":"page-2","type":"page","isProvisional":true}}}`)
			send(fmt.Sprintf(`{"id":%d,"result":{}}`, id))
			return
		}
		if msg["method"] == "commit" {
			send(`{"method":"Target.didCommitProvisionalTarget","pageProxyId":"7","params":{"oldTargetId":"page-1","newTargetId":"page-2"}}`)
			send(`{"method":"Target.targetDestroyed","pageProxyId":"7","params":{"targetId":"page-1"}}`)
			send(fmt.Sprintf(`{"id":%d,"result":{}}`, id))
			return
		}
		params := msg["params"].(map[string]any)
		var inner struct{ ID int }
		json.Unmarshal([]byte(params["message"].(string)), &inner)
		answer, _ := json.Marshal(fmt.Sprintf(`{"id":%d,"result":%q}`, inner.ID, params["targetId"]))
		send(fmt.Sprintf(`{"id":%d,"result":{}}`, id))
		send(`{"method":"Target.dispatchMessageFromTarget","pageProxyId":"7","params":{"message":` + string(answer) + `}}`)
	})
	for _, step := range []struct{ method, target string }{{"load", "page-1"}, {"commit", "page-2"}} {
		if _, err := c.call(step.method, nil, nil); err != nil {
			t.Fatal(err)
		}
		target := targets.target("7")
		if target != step.target {
			t.Errorf("after %s the page is %q, want %q", step.method, target, step.target)
		}
		// Two page commands at once: neither may take the other's answer.
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				if raw, err := c.callTarget("7", target, "Runtime.evaluate", nil); err != nil || string(raw) != `"`+target+`"` {
					t.Errorf("answer %s, %v", raw, err)
				}
			})
		}
		wg.Wait()
	}
}

func TestJugglerMainFrame(t *testing.T) {
	var j jugglerPages
	step := func(msg, wantFrame, wantExec string) {
		t.Helper()
		j.event([]byte(msg))
		if frame, exec := j.mainFrame("s1"); frame != wantFrame || exec != wantExec {
			t.Errorf("after %s\nframe %q context %q, want %q %q", msg, frame, exec, wantFrame, wantExec)
		}
	}
	context := func(session, id, frame, world string) string {
		return fmt.Sprintf(`{"method":"Runtime.executionContextCreated","sessionId":%q,"params":{"executionContextId":%q,"auxData":{"frameId":%q,"name":%q}}}`, session, id, frame, world)
	}
	step(`{"method":"Browser.attachedToTarget","params":{"sessionId":"s1","targetInfo":{"targetId":"t1"}}}`, "", "")
	step(`{"method":"Page.frameAttached","sessionId":"s1","params":{"frameId":"main"}}`, "main", "")
	step(context("s1", "id-1", "main", ""), "main", "id-1")
	step(context("s1", "id-2", "main", "__utility"), "main", "id-1")
	// An advertisement in an iframe, and a popup.
	step(`{"method":"Page.frameAttached","sessionId":"s1","params":{"frameId":"ad","parentFrameId":"main"}}`, "main", "id-1")
	step(context("s1", "id-3", "ad", ""), "main", "id-1")
	step(`{"method":"Browser.attachedToTarget","params":{"sessionId":"s2","targetInfo":{"targetId":"t2"}}}`, "main", "id-1")
	step(context("s2", "id-4", "main", ""), "main", "id-1")
	// The next document.
	step(`{"method":"Runtime.executionContextDestroyed","sessionId":"s1","params":{"executionContextId":"id-1"}}`, "main", "")
	step(context("s1", "id-5", "main", ""), "main", "id-5")
	step(`{"method":"Runtime.executionContextsCleared","sessionId":"s1","params":{}}`, "main", "")
	if s := j.session("t2"); s != "s2" {
		t.Errorf("session of t2 is %q", s)
	}
}

func TestEvalResult(t *testing.T) {
	cases := []struct{ in, want, fails string }{
		{`{"result":{"type":"string","value":"a \"b\""}}`, `a "b"`, ""},
		{`{"result":{"type":"number","value":12345678}}`, "12345678", ""},
		{`{"result":{"type":"boolean","value":false}}`, "false", ""},
		{`{"result":{"type":"object","value":{"a":[1,"x"]}}}`, `{"a":[1,"x"]}`, ""},
		{`{"result":{"type":"undefined"}}`, "", ""},
		{`{"result":{"type":"object","subtype":"null","value":null}}`, "", ""},
		{`{"result":{"unserializableValue":"NaN"}}`, "NaN", ""},
		{`{"result":{},"exceptionDetails":{"text":"Uncaught","exception":{"description":"ReferenceError: x is not defined"}}}`, "", "Uncaught ReferenceError: x"},
		{`{"exceptionDetails":{"text":"x is not defined","stack":"@1"}}`, "", "x is not defined"},
		{`{"result":{"type":"object","description":"TypeError: null"},"wasThrown":true}`, "", "TypeError"},
		{`[]`, "", "cannot read"},
	}
	for _, c := range cases {
		got, err := evalResult(json.RawMessage(c.in))
		if got != c.want || (err == nil) != (c.fails == "") || (err != nil && !strings.Contains(err.Error(), c.fails)) {
			t.Errorf("%s: %q, %v", c.in, got, err)
		}
	}
}

func TestNavigateResult(t *testing.T) {
	if err := navigateResult(json.RawMessage(`{"frameId":"F","loaderId":"L"}`)); err != nil {
		t.Error(err)
	}
	if err := navigateResult(json.RawMessage(`{"frameId":"F","errorText":"net::ERR_NAME_NOT_RESOLVED"}`)); err == nil {
		t.Error("a page that did not load counts as loaded")
	}
}

func TestPageKeys(t *testing.T) {
	cases := map[string]pageKey{
		"enter": {"Enter", "Enter", "\r", 13},
		"Enter": {"Enter", "Enter", "\r", 13},
		"space": {" ", "Space", " ", 32},
		"a":     {"a", "KeyA", "a", 65},
		"A":     {"A", "KeyA", "A", 65},
		"7":     {"7", "Digit7", "7", 55},
		".":     {".", "", ".", 0}, // 46 is Delete
		"'":     {"'", "", "'", 0}, // 39 is the right arrow
	}
	for in, want := range cases {
		if got, err := namedKey(in); err != nil || got != want {
			t.Errorf("%q: %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "f13", "ä", "\x00"} {
		if got, err := namedKey(in); err == nil {
			t.Errorf("%q gives %+v", in, got)
		}
	}
}

func TestCheckEngine(t *testing.T) {
	for _, c := range []struct {
		engine, exe string
		ok          bool
	}{
		{"", "", true}, {"chromium", "", true}, {"chromium-pipe", "", true},
		{"firefox", "", false}, {"webkit", "", false}, {"firefox", `C:\ff\firefox.exe`, true},
		{"safari", `C:\x.exe`, false}, {"Firefox", `C:\x.exe`, false},
	} {
		if err := checkEngine(c.engine, c.exe); (err == nil) != c.ok {
			t.Errorf("engine %q, exe %q: %v", c.engine, c.exe, err)
		}
	}
}

func TestFindExeIn(t *testing.T) {
	dir := t.TempDir()
	if got := findExeIn(dir, "msedge.exe"); got != "" {
		t.Errorf("found %q in an empty folder", got)
	}
	add := func(parts ...string) string {
		path := filepath.Join(append([]string{dir}, parts...)...)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	add("99.0.1.2", "msedge.exe")
	want := add("131.0.2903.51", "msedge.exe")
	add("200.0.0.0", "other.exe")
	if got := findExeIn(dir, "msedge.exe"); got != want {
		t.Errorf("found %q, want %q", got, want)
	}
	want = add("msedge.exe")
	if got := findExeIn(dir, "msedge.exe"); got != want {
		t.Errorf("found %q, want %q", got, want)
	}
}

func TestEngineArgs(t *testing.T) {
	const profile = `C:\Users\Max Muster\p`
	for _, c := range []struct {
		engine   string
		headless bool
		with     []string
		without  []string
	}{
		{"chromium", true, []string{"--headless", "--remote-debugging-pipe", "--remote-debugging-port=0", "--user-data-dir=" + profile}, []string{"--no-sandbox"}},
		{"chromium-pipe", true, []string{"--headless", "--remote-debugging-pipe", "--no-sandbox"}, []string{"--remote-debugging-port=0"}},
		{"chromium-pipe", false, []string{"--remote-debugging-pipe"}, []string{"--headless", "about:blank"}},
		{"firefox", true, []string{"-headless", "-juggler-pipe", profile}, []string{"-foreground", "-wait-for-browser"}},
		{"firefox", false, []string{"-foreground", "-juggler-pipe"}, []string{"-headless"}},
		{"webkit", true, []string{"--headless", "--inspector-pipe", "--no-startup-window"}, nil},
		{"webkit", false, []string{"--inspector-pipe", "--no-startup-window"}, []string{"--headless"}},
	} {
		args := engineArgs(c.engine, profile, c.headless)
		for _, a := range c.with {
			if !slices.Contains(args, a) {
				t.Errorf("%s, headless %v: %s is missing in %q", c.engine, c.headless, a, args)
			}
		}
		for _, a := range c.without {
			if slices.Contains(args, a) {
				t.Errorf("%s, headless %v: %s does not belong into %q", c.engine, c.headless, a, args)
			}
		}
	}
}
