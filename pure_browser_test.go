package main

import (
	"net"
	"strings"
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
