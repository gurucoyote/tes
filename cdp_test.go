package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// wsFrame builds an unmasked frame, as a server sends it.
func wsFrame(first byte, payload string) []byte {
	out := []byte{first}
	switch n := len(payload); {
	case n < 126:
		out = append(out, byte(n))
	case n < 65536:
		out = append(out, 126, byte(n>>8), byte(n))
	default:
		out = binary.BigEndian.AppendUint64(append(out, 127), uint64(n))
	}
	return append(out, payload...)
}

// fakePage answers every command with what reply returns for it. Whatever is
// not a text frame goes to other.
func fakePage(t *testing.T, reply func(id int, method string) []byte, other func(opcode byte, payload string)) *cdpConn {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() { client.Close(); server.Close() })
	go func() {
		c := &cdpConn{conn: server, rd: bufio.NewReader(server)}
		for {
			head, payload, err := c.readFrame(cdpMaxMessage)
			if err != nil {
				return
			}
			var msg struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			if head&0x0F != wsText || json.Unmarshal(payload, &msg) != nil {
				if other != nil {
					other(head&0x0F, string(payload))
				}
				continue
			}
			if out := reply(msg.ID, msg.Method); out != nil {
				go server.Write(out) // the pipe has no buffer, and a pong may come in between
			}
		}
	}()
	return &cdpConn{conn: client, rd: bufio.NewReader(client)}
}

func TestCDPFragmentsAndPing(t *testing.T) {
	pong := make(chan string, 1)
	c := fakePage(t, func(id int, _ string) []byte {
		whole := fmt.Sprintf(`{"id":%d,"result":{"value":"%s"}}`, id, strings.Repeat("x", 70000))
		out := wsFrame(0x80|wsText, `{"method":"Page.loadEventFired"}`)
		out = append(out, wsFrame(wsText, whole[:20])...)
		out = append(out, wsFrame(0x80|wsPing, "are you there")...)
		return append(out, wsFrame(0x80, whole[20:])...)
	}, func(opcode byte, payload string) { pong <- fmt.Sprintf("%x %s", opcode, payload) })

	raw, err := c.call("Runtime.evaluate", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 70000 {
		t.Errorf("result has %d bytes", len(raw))
	}
	if got := <-pong; got != "a are you there" {
		t.Errorf("ping was answered with %q, want a pong with the same payload", got)
	}
}

// A length beyond an int used to end in a panic on 386.
func TestCDPHugeLength(t *testing.T) {
	for _, n := range []uint64{1 << 63, 1 << 31, 1 << 40} {
		c := fakePage(t, func(int, string) []byte {
			return binary.BigEndian.AppendUint64([]byte{0x80 | wsText, 127}, n)
		}, nil)
		if _, err := c.call("Page.enable", nil); err == nil {
			t.Errorf("length %d was accepted", n)
		}
	}
}

func TestCDPConcurrentCalls(t *testing.T) {
	c := fakePage(t, func(id int, method string) []byte {
		return wsFrame(0x80|wsText, fmt.Sprintf(`{"id":%d,"result":%q}`, id, method))
	}, nil)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			want := fmt.Sprintf("M%d", i)
			raw, err := c.call(want, nil)
			if err != nil || string(raw) != `"`+want+`"` {
				t.Errorf("%s: got %s, %v", want, raw, err)
			}
		})
	}
	wg.Wait()
}

// devtoolsServer is the HTTP side of a browser with the given endpoint id.
// pages says how often /json/list is still empty.
func devtoolsServer(t *testing.T, id string, empty int) (port string, sockets func() []string) {
	t.Helper()
	var mu sync.Mutex
	var opened []string
	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws://%s/devtools/browser/%s"}`, r.Host, id)
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if empty > 0 {
			empty--
			io.WriteString(w, "[]")
			return
		}
		fmt.Fprintf(w, `[{"type":"iframe"},{"type":"page","webSocketDebuggerUrl":"ws://%s/devtools/page/P"}]`, r.Host)
	})
	mux.HandleFunc("/devtools/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		opened = append(opened, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Upgrade", "websocket")
		w.Header().Set("Connection", "Upgrade")
		w.WriteHeader(http.StatusSwitchingProtocols)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL[strings.LastIndex(srv.URL, ":")+1:], func() []string {
		mu.Lock()
		defer mu.Unlock()
		return opened
	}
}

func writePort(t *testing.T, port, id string) string {
	t.Helper()
	dir := t.TempDir()
	body := port + "\n/devtools/browser/" + id
	if err := os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCDPAttachWaitsForThePage(t *testing.T) {
	port, sockets := devtoolsServer(t, "ours", 1)
	c, err := cdpAttach(writePort(t, port, "ours"), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.close()
	if got := sockets(); len(got) != 1 || got[0] != "/devtools/page/P" {
		t.Errorf("connected to %v, want the page only", got)
	}
}

func TestCDPAttachRefusesAnotherBrowser(t *testing.T) {
	port, sockets := devtoolsServer(t, "theirs", 0)
	if c, err := cdpAttach(writePort(t, port, "ours"), 400*time.Millisecond); err == nil {
		c.close()
		t.Error("attached to the browser that took over the port")
	}
	if got := sockets(); len(got) != 0 {
		t.Errorf("opened %v on the other browser", got)
	}
}
