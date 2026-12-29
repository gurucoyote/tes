package main

// The parts of the browser commands that need no Windows, so that go test can
// run them on any host.

import (
	"bufio"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type wkRequest struct {
	Token  string  `json:"token"`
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

// relayMaxRequest bounds what a client can make the relay keep in memory.
const relayMaxRequest = 8 << 20

// serveRelay answers the requests of one connection. Every process and every
// web page on this machine can reach a loopback port, so a request counts only
// with the token from the relay file. The first one without it ends the
// connection: a page can put a request behind the header of an HTTP POST.
func serveRelay(conn net.Conn, token string, handle func(wkRequest) wkAnswer) {
	defer conn.Close()
	limit := &io.LimitedReader{R: conn}
	rd := bufio.NewReader(limit)
	for {
		limit.N = relayMaxRequest
		raw, err := rd.ReadBytes(0)
		if err != nil {
			return
		}
		var req wkRequest
		var ans wkAnswer
		bad := json.Unmarshal(raw[:len(raw)-1], &req) != nil ||
			subtle.ConstantTimeCompare([]byte(req.Token), []byte(token)) != 1
		if bad {
			ans.Error = "request without the token of this relay"
		} else {
			ans = handle(req)
		}
		out, _ := json.Marshal(ans)
		if _, err := conn.Write(append(out, 0)); err != nil || bad {
			return
		}
	}
}

// webkitRelayClient is the other side: a tes process that wants to drive a
// running browser window through the relay.
type webkitRelayClient struct {
	conn  net.Conn
	token string
}

func (r *webkitRelayClient) call(req wkRequest, timeout time.Duration) (wkAnswer, error) {
	var ans wkAnswer
	req.Token = r.token
	body, err := json.Marshal(req)
	if err != nil {
		return ans, err
	}
	r.conn.SetDeadline(time.Now().Add(timeout))
	if _, err := r.conn.Write(append(body, 0)); err != nil {
		return ans, err
	}
	raw, err := bufio.NewReader(r.conn).ReadBytes(0)
	if err != nil {
		return ans, err
	}
	return ans, json.Unmarshal(raw[:len(raw)-1], &ans)
}

type frameMode int

const (
	frameLenLE frameMode = iota
	frameNul
)

// pipeMaxMessage bounds a message in the length mode, where a stream that is
// not framed that way yields any number.
const pipeMaxMessage = 256 << 20

type pipeReply struct {
	Result json.RawMessage
	Error  json.RawMessage
}

// pipeMessages is the message side of an engine pipe: commands with their
// replies, and events.
type pipeMessages struct {
	r     io.ReadCloser
	w     io.WriteCloser
	frame frameMode
	// onEvent gets every event in order, on the reading goroutine. It must not
	// call the engine.
	onEvent func(msg []byte)

	sendMu sync.Mutex
	mu     sync.Mutex
	nextID int
	wait   map[int]chan pipeReply
	gone   chan struct{} // closed when the engine has closed its end
}

func newPipeMessages(r io.ReadCloser, w io.WriteCloser, frame frameMode, onEvent func([]byte)) *pipeMessages {
	c := &pipeMessages{r: r, w: w, frame: frame, onEvent: onEvent,
		wait: map[int]chan pipeReply{}, gone: make(chan struct{})}
	go c.readLoop()
	return c
}

func (c *pipeMessages) readLoop() {
	defer c.r.Close()
	defer close(c.gone)
	rd := bufio.NewReaderSize(c.r, 65536)
	for {
		msg, err := c.readMessage(rd)
		if err != nil {
			return
		}
		c.dispatch(msg)
	}
}

func (c *pipeMessages) readMessage(rd *bufio.Reader) ([]byte, error) {
	if c.frame == frameNul {
		msg, err := rd.ReadBytes(0)
		if err != nil {
			return nil, err
		}
		return msg[:len(msg)-1], nil
	}
	var n uint32
	if err := binary.Read(rd, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	if n > pipeMaxMessage {
		return nil, fmt.Errorf("message of %d bytes", n)
	}
	msg := make([]byte, n)
	_, err := io.ReadFull(rd, msg)
	return msg, err
}

func (c *pipeMessages) dispatch(msg []byte) {
	var head struct {
		ID     int             `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
		Method string          `json:"method"`
	}
	if json.Unmarshal(msg, &head) != nil {
		return
	}
	if head.ID != 0 {
		c.mu.Lock()
		ch, ok := c.wait[head.ID]
		delete(c.wait, head.ID)
		c.mu.Unlock()
		if ok {
			ch <- pipeReply{Result: head.Result, Error: head.Error}
		}
		return
	}
	if head.Method == "Target.dispatchMessageFromTarget" {
		// WebKit wraps what a page answers into an event. The ids of page
		// commands come from the same counter, so the reply finds its caller.
		var wrapped struct {
			Params struct {
				Message string `json:"message"`
			} `json:"params"`
		}
		var inner struct {
			ID int `json:"id"`
		}
		if json.Unmarshal(msg, &wrapped) == nil &&
			json.Unmarshal([]byte(wrapped.Params.Message), &inner) == nil && inner.ID != 0 {
			c.dispatch([]byte(wrapped.Params.Message))
			return
		}
	}
	if head.Method != "" && c.onEvent != nil {
		c.onEvent(msg)
	}
}

// expect reserves an id and the place where the reply with that id arrives.
func (c *pipeMessages) expect() (int, chan pipeReply) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	ch := make(chan pipeReply, 1)
	c.wait[c.nextID] = ch
	return c.nextID, ch
}

func (c *pipeMessages) forget(id int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.wait, id)
}

// call sends one command and waits for the reply with the same id. extra fields
// go to the top level of the message, which is how the engines address pages.
func (c *pipeMessages) call(method string, params map[string]any, extra map[string]any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	id, ch := c.expect()
	defer c.forget(id)
	msg := map[string]any{"id": id, "method": method, "params": params}
	maps.Copy(msg, extra)
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	// An engine that hangs stops reading, and a full pipe blocks the write; so
	// the write runs beside the wait and the limit covers both.
	sent := make(chan error, 1)
	go func() { sent <- c.send(body) }()
	return c.await(method, ch, sent)
}

// callTarget sends a command to a WebKit page behind its proxy.
func (c *pipeMessages) callTarget(proxyID, targetID, method string, params map[string]any) (json.RawMessage, error) {
	id, ch := c.expect()
	defer c.forget(id)
	inner, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if _, err := c.call("Target.sendMessageToTarget", map[string]any{
		"targetId": targetID,
		"message":  string(inner),
	}, map[string]any{"pageProxyId": proxyID}); err != nil {
		return nil, err
	}
	return c.await(method, ch, nil)
}

func (c *pipeMessages) await(method string, ch chan pipeReply, sent chan error) (json.RawMessage, error) {
	limit := time.After(20 * time.Second)
	for {
		select {
		case res := <-ch:
			return res.unpack(method)
		case err := <-sent:
			if err != nil {
				return nil, fmt.Errorf("%s: %w", method, err)
			}
			sent = nil
		case <-c.gone:
			// The last reply may have come just before the end.
			select {
			case res := <-ch:
				return res.unpack(method)
			default:
				return nil, fmt.Errorf("%s: the browser has closed the connection", method)
			}
		case <-limit:
			return nil, fmt.Errorf("%s: no reply within 20 s", method)
		}
	}
}

func (r pipeReply) unpack(method string) (json.RawMessage, error) {
	if len(r.Error) > 0 {
		return nil, fmt.Errorf("%s: %s", method, string(r.Error))
	}
	return r.Result, nil
}

func (c *pipeMessages) send(body []byte) error {
	var frame []byte
	if c.frame == frameNul {
		frame = append(append([]byte(nil), body...), 0)
	} else {
		frame = append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...)
	}
	c.sendMu.Lock()
	defer c.sendMu.Unlock()
	_, err := c.w.Write(frame)
	return err
}

// waitFor asks until get returns something or the time is up.
func waitFor(d time.Duration, get func() string) string {
	for deadline := time.Now().Add(d); ; time.Sleep(20 * time.Millisecond) {
		if v := get(); v != "" || time.Now().After(deadline) {
			return v
		}
	}
}

// webkitTargets follows which target stands for a page. A navigation to another
// site gives the page a new one: it is created as provisional and becomes the
// page when it is committed.
type webkitTargets struct {
	mu      sync.Mutex
	current map[string]string // by pageProxyId
}

func (w *webkitTargets) event(msg []byte) {
	var e struct {
		Method      string `json:"method"`
		PageProxyID string `json:"pageProxyId"`
		Params      struct {
			TargetInfo struct {
				TargetID      string `json:"targetId"`
				Type          string `json:"type"`
				IsProvisional bool   `json:"isProvisional"`
			} `json:"targetInfo"`
			NewTargetID string `json:"newTargetId"`
			TargetID    string `json:"targetId"`
		} `json:"params"`
	}
	if json.Unmarshal(msg, &e) != nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch info := e.Params.TargetInfo; e.Method {
	case "Target.targetCreated":
		if info.Type != "frame" && !info.IsProvisional {
			w.set(e.PageProxyID, info.TargetID)
		}
	case "Target.didCommitProvisionalTarget":
		w.set(e.PageProxyID, e.Params.NewTargetID)
	case "Target.targetDestroyed":
		if w.current[e.PageProxyID] == e.Params.TargetID {
			delete(w.current, e.PageProxyID)
		}
	}
}

func (w *webkitTargets) set(proxyID, targetID string) {
	if w.current == nil {
		w.current = map[string]string{}
	}
	w.current[proxyID] = targetID
}

func (w *webkitTargets) target(proxyID string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.current[proxyID]
}

// jugglerPages follows the pages of a Firefox: the session of each, its main
// frame, and the execution context a script has to name.
type jugglerPages struct {
	mu       sync.Mutex
	sessions map[string]*jugglerPage
}

type jugglerPage struct {
	targetID string
	frameID  string
	contexts map[string]string // by frame id; the page's own world only
}

func (j *jugglerPages) event(msg []byte) {
	var e struct {
		Method    string `json:"method"`
		SessionID string `json:"sessionId"`
		Params    struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				TargetID string `json:"targetId"`
			} `json:"targetInfo"`
			FrameID            string `json:"frameId"`
			ParentFrameID      string `json:"parentFrameId"`
			ExecutionContextID string `json:"executionContextId"`
			AuxData            struct {
				FrameID string `json:"frameId"`
				Name    string `json:"name"`
			} `json:"auxData"`
		} `json:"params"`
	}
	if json.Unmarshal(msg, &e) != nil {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if e.Method == "Browser.attachedToTarget" {
		if j.sessions == nil {
			j.sessions = map[string]*jugglerPage{}
		}
		j.sessions[e.Params.SessionID] = &jugglerPage{
			targetID: e.Params.TargetInfo.TargetID, contexts: map[string]string{}}
		return
	}
	p := j.sessions[e.SessionID]
	if p == nil {
		return
	}
	switch e.Method {
	case "Page.frameAttached":
		if e.Params.ParentFrameID == "" {
			p.frameID = e.Params.FrameID
		}
	case "Runtime.executionContextCreated":
		if e.Params.AuxData.Name == "" {
			p.contexts[e.Params.AuxData.FrameID] = e.Params.ExecutionContextID
		}
	case "Runtime.executionContextDestroyed":
		maps.DeleteFunc(p.contexts, func(_, id string) bool { return id == e.Params.ExecutionContextID })
	case "Runtime.executionContextsCleared":
		clear(p.contexts)
	}
}

// session returns the session of a target.
func (j *jugglerPages) session(targetID string) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	for id, p := range j.sessions {
		if p.targetID == targetID {
			return id
		}
	}
	return ""
}

// mainFrame returns the main frame of a page and the context of its document,
// which is empty between two documents.
func (j *jugglerPages) mainFrame(sessionID string) (frameID, execID string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if p := j.sessions[sessionID]; p != nil {
		return p.frameID, p.contexts[p.frameID]
	}
	return "", ""
}

// evalResult reads the answer to Runtime.evaluate, which the three protocols
// shape alike. A string comes back bare, nothing as "", any other value as JSON.
func evalResult(raw json.RawMessage) (string, error) {
	var out struct {
		Result struct {
			Value          json.RawMessage `json:"value"`
			Unserializable string          `json:"unserializableValue"` // NaN, Infinity, 1n
			Description    string          `json:"description"`
		} `json:"result"`
		WasThrown        bool `json:"wasThrown"` // WebKit
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("eval: cannot read %s", string(raw))
	}
	if d := out.ExceptionDetails; d != nil {
		return "", fmt.Errorf("page script threw: %s", strings.TrimSpace(d.Text+" "+d.Exception.Description))
	}
	if out.WasThrown {
		return "", fmt.Errorf("page script threw: %s", out.Result.Description)
	}
	value := out.Result.Value
	if len(value) == 0 || string(value) == "null" {
		return out.Result.Unserializable, nil
	}
	var s string
	if json.Unmarshal(value, &s) == nil {
		return s, nil
	}
	return string(value), nil
}

// navigateResult finds the failure in an answer to Page.navigate, which counts
// as answered even when the page could not be loaded.
func navigateResult(raw json.RawMessage) error {
	var out struct {
		ErrorText string `json:"errorText"`
	}
	json.Unmarshal(raw, &out)
	if out.ErrorText != "" {
		return fmt.Errorf("navigate: %s", out.ErrorText)
	}
	return nil
}

// pageKey is a key in the terms of a page: the DOM names, the virtual key code
// and the text it types, if any.
type pageKey struct {
	name, code, text string
	vk               int
}

func namedKey(key string) (pageKey, error) {
	switch strings.ToLower(key) {
	case "enter":
		return pageKey{"Enter", "Enter", "\r", 13}, nil
	case "tab":
		return pageKey{"Tab", "Tab", "\t", 9}, nil
	case "escape":
		return pageKey{"Escape", "Escape", "", 27}, nil
	case "space":
		return pageKey{" ", "Space", " ", 32}, nil
	case "backspace":
		return pageKey{"Backspace", "Backspace", "", 8}, nil
	case "arrowleft":
		return pageKey{"ArrowLeft", "ArrowLeft", "", 37}, nil
	case "arrowup":
		return pageKey{"ArrowUp", "ArrowUp", "", 38}, nil
	case "arrowright":
		return pageKey{"ArrowRight", "ArrowRight", "", 39}, nil
	case "arrowdown":
		return pageKey{"ArrowDown", "ArrowDown", "", 40}, nil
	}
	if len(key) != 1 || key[0] < ' ' || key[0] > '~' {
		return pageKey{}, fmt.Errorf("press: unsupported key %q", key)
	}
	return charKey(rune(key[0])), nil
}

// charKey is the key that types r. Only for letters and digits is the virtual
// key code the character itself; "." as a code would be Delete, "'" the right
// arrow. Those get none, the text is what counts.
func charKey(r rune) pageKey {
	k := pageKey{name: string(r), text: string(r)}
	switch {
	case r >= 'a' && r <= 'z':
		k.vk = int(r) - 32
		k.code = "Key" + strings.ToUpper(k.text)
	case r >= 'A' && r <= 'Z':
		k.vk = int(r)
		k.code = "Key" + k.text
	case r >= '0' && r <= '9':
		k.vk = int(r)
		k.code = "Digit" + k.text
	case r == ' ':
		k.vk, k.code = 32, "Space"
	}
	return k
}

// checkEngine refuses an unknown engine, and the two whose builds nobody but
// the caller can name: started with their switches, the Chrome that tes finds
// by itself takes no profile from them and opens in the user's own one.
func checkEngine(engine, exe string) error {
	switch engine {
	case "", "chromium", "chromium-pipe":
		return nil
	case "firefox", "webkit":
		if exe == "" {
			return fmt.Errorf("browser: --engine %s needs --exe with the Playwright build", engine)
		}
		return nil
	}
	return fmt.Errorf("browser: unknown engine %q", engine)
}

// findExeIn looks for a browser beside its version folders and, as some builds
// have it, inside them, newest version first.
func findExeIn(dir, exe string) string {
	if path := filepath.Join(dir, exe); fileExists(path) {
		return path
	}
	entries, _ := os.ReadDir(dir)
	newest := ""
	for _, e := range entries {
		if e.IsDir() && fileExists(filepath.Join(dir, e.Name(), exe)) &&
			(newest == "" || versionLess(newest, e.Name())) {
			newest = e.Name()
		}
	}
	if newest == "" {
		return ""
	}
	return filepath.Join(dir, newest, exe)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na < nb
		}
	}
	return len(pa) < len(pb)
}

// engineArgs is the command line of an engine that is driven over its pipe.
// Without a window (headless) the switches are those of Playwright.
func engineArgs(engine, profile string, headless bool) []string {
	switch engine {
	case "webkit":
		// Without --no-startup-window the build opens a window of its own next
		// to the one of createPage (WinMain.cpp), and that empty one was
		// embedded.
		args := []string{"--inspector-pipe", "--user-data-dir=" + profile, "--no-startup-window"}
		if headless {
			args = append(args, "--headless")
		}
		return args
	case "firefox":
		args := []string{"-no-remote"}
		if headless {
			args = append(args, "-headless")
		} else {
			args = append(args, "-wait-for-browser", "-foreground")
		}
		return append(args, "-profile", profile, "-juggler-pipe", "-silent")
	}
	args := []string{
		"--remote-debugging-pipe",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		// Chromium turns accessibility on only when a client asks for it, and
		// NVDA does not ask for a window it does not recognise as a browser.
		// This flag makes the engine announce itself from the start.
		"--force-renderer-accessibility",
		// Before it is embedded the window is outside the screen, and it has
		// to do its layout there.
		"--disable-features=CalculateNativeWinOcclusion",
	}
	if engine == "chromium-pipe" {
		// The engine sits under the Windows temp directory, where the sandbox
		// cannot reach its own executable (measured: "Sandbox cannot access
		// executable", network service crashed on start).
		args = append(args, "--no-sandbox")
	} else {
		// tes act looks for the port in the profile.
		args = append(args, "--remote-debugging-port=0")
	}
	if headless {
		args = append(args, "--headless", "--hide-scrollbars", "--mute-audio", "about:blank")
	}
	return args
}
