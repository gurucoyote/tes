package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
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
