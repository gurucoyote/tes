package main

// A small DevTools protocol client, enough to drive one page: navigate, go
// back, go forward, reload.
//
// No third party library on purpose. tes carries five dependencies and each
// one has to be defended; a WebSocket client for one endpoint is about the size
// of the import it would replace, and it stays under our eyes.
//
// The browser writes the port and the socket path into DevToolsActivePort in
// its profile folder. Everything after that is HTTP for the handshake and
// frames for the commands. Nothing here is Windows specific, so the file carries
// no build tag and its tests run on any host.

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// cdpMaxMessage bounds one message, so that a wrong length cannot ask for all
// the memory there is. Page texts and screenshots stay far below it.
const cdpMaxMessage = 256 << 20

type cdpConn struct {
	mu   sync.Mutex // one command at a time: toolbar and timers share the connection
	conn net.Conn
	rd   *bufio.Reader
	next int
}

// cdpTarget is the page target from /json/list.
type cdpTarget struct {
	Type              string `json:"type"`
	URL               string `json:"url"`
	WebSocketDebugger string `json:"webSocketDebuggerUrl"`
}

// cdpAttach waits for the browser's debugging port and connects to its page.
func cdpAttach(profile string, limit time.Duration) (*cdpConn, error) {
	deadline := time.Now().Add(limit)
	file := filepath.Join(profile, "DevToolsActivePort")
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(file)
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) >= 2 {
				port := strings.TrimSpace(lines[0])
				path := strings.TrimSpace(lines[1])
				if port != "" {
					// The path in DevToolsActivePort is the browser endpoint;
					// Page and Runtime only exist on the page target, so only
					// the page socket will do (learned the hard way: "Page
					// .navigate wasn't found"). A page that is not there yet
					// is waited for.
					if t, terr := pageSocket(port, path); terr == nil {
						if c, err := dialWS("127.0.0.1:"+port, t); err == nil {
							return c, nil
						}
					}
				}
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil, fmt.Errorf("browser: no debugging port appeared")
}

// devtoolsJSON reads one of the endpoints under /json.
func devtoolsJSON(port, name string, out any) error {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/json/" + name)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(io.LimitReader(resp.Body, cdpMaxMessage)).Decode(out)
}

// pageSocket returns the socket path of the first page target. browserPath is
// the browser endpoint from DevToolsActivePort.
func pageSocket(port, browserPath string) (string, error) {
	// The file outlives the browser, and Windows hands the port out again. The
	// browser endpoint carries a fresh id per start, so it tells whether the
	// one that answers is the browser of this profile.
	var version cdpTarget
	if err := devtoolsJSON(port, "version", &version); err != nil {
		return "", err
	}
	if browserPath != "" && pathOf(version.WebSocketDebugger) != browserPath {
		return "", errors.New("the port belongs to another browser")
	}
	var targets []cdpTarget
	if err := devtoolsJSON(port, "list", &targets); err != nil {
		return "", err
	}
	for _, t := range targets {
		if t.Type == "page" && t.WebSocketDebugger != "" {
			return pathOf(t.WebSocketDebugger), nil
		}
	}
	return "", errors.New("no page target")
}

func pathOf(wsURL string) string {
	// ws://127.0.0.1:PORT/devtools/page/XYZ
	if i := strings.Index(wsURL, "/devtools/"); i >= 0 {
		return wsURL[i:]
	}
	return "/"
}

// dialWS opens the WebSocket and completes the handshake.
func dialWS(addr, path string) (*cdpConn, error) {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	key := make([]byte, 16)
	rand.Read(key)
	req := "GET " + path + " HTTP/1.1\r\n" +
		"Host: " + addr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: " + base64.StdEncoding.EncodeToString(key) + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		conn.Close()
		return nil, err
	}
	rd := bufio.NewReader(conn)
	resp, err := http.ReadResponse(rd, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		conn.Close()
		return nil, fmt.Errorf("handshake failed: %s", resp.Status)
	}
	return &cdpConn{conn: conn, rd: rd}, nil
}

// call sends one protocol command and returns its result.
func (c *cdpConn) call(method string, params map[string]any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	msg := map[string]any{"id": c.next, "method": method}
	if params != nil {
		msg["params"] = params
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := c.writeFrame(wsText, body); err != nil {
		c.conn.Close()
		return nil, err
	}

	for {
		// Running out of time here has consumed nothing, so a slow page costs
		// this answer only. Inside a message the position in the stream is
		// lost, and the connection is of no more use.
		if _, err := c.rd.Peek(1); err != nil {
			return nil, err
		}
		payload, err := c.readMessage()
		if err != nil {
			c.conn.Close()
			return nil, err
		}
		var env struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(payload, &env); err != nil {
			continue
		}
		if env.ID != c.next {
			continue // an event, not our answer
		}
		if env.Error != nil {
			return nil, errors.New(env.Error.Message)
		}
		return env.Result, nil
	}
}

const (
	wsText  = 0x1
	wsClose = 0x8
	wsPing  = 0x9
	wsPong  = 0xA
)

func (c *cdpConn) writeFrame(opcode byte, payload []byte) error {
	header := []byte{0x80 | opcode} // FIN
	n := len(payload)
	switch {
	case n < 126:
		header = append(header, byte(n)|0x80)
	case n < 65536:
		header = append(header, 126|0x80, byte(n>>8), byte(n))
	default:
		header = append(header, 127|0x80)
		var buf [8]byte
		binary.BigEndian.PutUint64(buf[:], uint64(n))
		header = append(header, buf[:]...)
	}
	mask := make([]byte, 4)
	rand.Read(mask)
	header = append(header, mask...)
	masked := make([]byte, n)
	for i := range n {
		masked[i] = payload[i] ^ mask[i%4]
	}
	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

// readMessage returns the next data message. It puts fragments together and
// answers pings, which may arrive between two fragments.
func (c *cdpConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		head, payload, err := c.readFrame(cdpMaxMessage - len(msg))
		if err != nil {
			return nil, err
		}
		switch head & 0x0F {
		case wsClose:
			return nil, errors.New("connection closed")
		case wsPing:
			if err := c.writeFrame(wsPong, payload); err != nil {
				return nil, err
			}
			continue
		case wsPong:
			continue
		}
		msg = append(msg, payload...)
		if head&0x80 != 0 { // FIN
			return msg, nil
		}
	}
}

// readFrame returns the first byte of a frame, which holds FIN and the opcode,
// and its payload.
func (c *cdpConn) readFrame(limit int) (byte, []byte, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(c.rd, head); err != nil {
		return 0, nil, err
	}
	n := uint64(head[1] & 0x7F)
	switch n {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(c.rd, ext); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(c.rd, ext); err != nil {
			return 0, nil, err
		}
		n = binary.BigEndian.Uint64(ext)
	}
	if n > uint64(limit) {
		return 0, nil, fmt.Errorf("message of more than %d bytes", cdpMaxMessage)
	}
	var mask []byte
	if head[1]&0x80 != 0 {
		mask = make([]byte, 4)
		if _, err := io.ReadFull(c.rd, mask); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(c.rd, payload); err != nil {
		return 0, nil, err
	}
	for i := range payload {
		if mask != nil {
			payload[i] ^= mask[i%4]
		}
	}
	return head[0], payload, nil
}

// eval runs a small script in the page, which keeps the session intact: the
// browser goes back and forward in its own history instead of reloading.
func (c *cdpConn) eval(script string) error {
	_, err := c.call("Runtime.evaluate", map[string]any{
		"expression":   script,
		"awaitPromise": true,
	})
	return err
}

func (c *cdpConn) navigate(url string) error {
	_, err := c.call("Page.navigate", map[string]any{"url": url})
	return err
}

// evalValue runs a script and returns its result as text. Used for browser
// orders: the answer comes from the page, not from the accessibility tree.
func (c *cdpConn) evalValue(script string) (string, error) {
	raw, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    script,
		"returnByValue": true,
		"awaitPromise":  true,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.ExceptionDetails != nil {
		return "", fmt.Errorf("page script threw: %s", out.ExceptionDetails.Text)
	}
	switch v := out.Result.Value.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	default:
		return fmt.Sprintf("%v", v), nil
	}
}

// href returns the current page address, for keeping the bar in step.
func (c *cdpConn) href() string {
	raw, err := c.call("Runtime.evaluate", map[string]any{
		"expression":    "location.href",
		"returnByValue": true,
	})
	if err != nil {
		return ""
	}
	var out struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return ""
	}
	return out.Result.Value
}

func (c *cdpConn) close() {
	if c != nil && c.conn != nil {
		c.conn.Close()
	}
}
