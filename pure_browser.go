package main

// The parts of the browser commands that need no Windows, so that go test can
// run them on any host.

import (
	"bufio"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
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
