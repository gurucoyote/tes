//go:build windows

package main

// The GUI's remote control: a child process that runs tes act, spoken to over
// stdin/stdout with one JSON line per order.
//
// Why not an actor thread inside the GUI process: measured 12.11.2026 (tes-p64),
// the in-process actor found the very same order "notfound" while tes act from
// the command line answered "confirmed" - with a threaded apartment and, after
// the change, with a multithreaded one alike. A message loop plus a UIA client
// in one process is exactly the mix that cmd_gui.go used to warn about, so the
// orders go to a process that has no window to serve.

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// actorClient is one child tes act, used serially: an order goes in, its
// answer comes back, then the next one may start.
type actorClient struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
	mu  sync.Mutex
}

func startActorClient() (*actorClient, error) {
	// The same binary, so a tes that runs from any folder finds its helper.
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	args := []string{"act"}
	if actLogPath != "" {
		// The helper is the one that acts, so it writes the lines.
		args = append(args, "--act-log", actLogPath)
	}
	cmd := exec.Command(self, args...)
	// No console window for the helper: the desktop belongs to the user.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &actorClient{cmd: cmd, in: in, out: bufio.NewReader(out)}, nil
}

// submit sends one order and waits for its answer.
func (c *actorClient) submit(r actRequest) (actReply, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	line, err := json.Marshal(r)
	if err != nil {
		return actReply{}, err
	}
	if _, err := c.in.Write(append(line, '\n')); err != nil {
		return actReply{}, err
	}
	answer, err := c.out.ReadBytes('\n')
	if err != nil {
		return actReply{}, err
	}
	var reply actReply
	if err := json.Unmarshal(answer, &reply); err != nil {
		return actReply{}, err
	}
	return reply, nil
}

// close ends the helper.
func (c *actorClient) close() {
	if c == nil {
		return
	}
	c.in.Close()
	if c.cmd.Process != nil {
		c.cmd.Process.Kill()
	}
	c.cmd.Wait()
}
