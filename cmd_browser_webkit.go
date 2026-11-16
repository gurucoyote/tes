//go:build windows

package main

// chen browser --engine webkit: drive the Playwright WebKit build over its
// inspector pipe.
//
// Playwright hands the browser two inherited file descriptors, 3 and 4, packed
// into STARTUPINFO.lpReserved2 so the MSVC runtime of the child builds its fd
// table from them. Go cannot do that through os/exec (ExtraFiles is not
// supported on Windows), so this file calls CreateProcessW itself and writes
// the block.
//
// Wire format, measured 16.11.2026 against webkit-2388/Playwright.exe:
//   - JSON, terminated by a single NUL byte, no length prefix
//   - browser level domain is Playwright (enable, createContext, createPage,
//     navigate); Page, Target, Runtime and DOM do not exist there
//   - page commands go through Target.sendMessageToTarget with a targetId that
//     arrives in a Target.targetCreated event carrying the same pageProxyId
//   - navigation is a browser level call: Playwright.navigate with pageProxyId
//     and frameId, the latter from Page.getResourceTree

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	crtFopen = 0x01
	crtFpipe = 0x08
	crtFdev  = 0x40
)

var (
	kernel32DLL         = syscall.NewLazyDLL("kernel32.dll")
	procCreateProcessW  = kernel32DLL.NewProc("CreateProcessW")
	procGetStartupInfoW = kernel32DLL.NewProc("GetStartupInfoW")
)

// webkitStartupInfo mirrors STARTUPINFOW. The standard library type has no
// cbReserved2 and no lpReserved2, and both are needed here.
type webkitStartupInfo struct {
	Cb            uint32
	Reserved      *uint16
	Desktop       *uint16
	Title         *uint16
	X             uint32
	Y             uint32
	XSize         uint32
	YSize         uint32
	XCountChars   uint32
	YCountChars   uint32
	FillAttribute uint32
	Flags         uint32
	ShowWindow    uint16
	CbReserved2   uint16
	Reserved2     *byte
	StdInput      syscall.Handle
	StdOutput     syscall.Handle
	StdErr        syscall.Handle
}

// crtStdioBlock builds the block the child's C runtime reads as its fd table:
// a 4 byte count, one flag byte per fd, then one handle per fd.
func crtStdioBlock(handles []syscall.Handle) []byte {
	ptr := int(unsafe.Sizeof(uintptr(0)))
	n := len(handles)
	buf := make([]byte, 4+n+ptr*n)
	buf[0] = byte(n)
	buf[1] = byte(n >> 8)
	buf[2] = byte(n >> 16)
	buf[3] = byte(n >> 24)
	for i := range handles {
		if i < 3 {
			buf[4+i] = crtFopen | crtFdev
		} else {
			buf[4+i] = crtFopen | crtFpipe
		}
	}
	for i, h := range handles {
		off := 4 + n + ptr*i
		switch ptr {
		case 8:
			*(*uint64)(unsafe.Pointer(&buf[off])) = uint64(h)
		default:
			*(*uint32)(unsafe.Pointer(&buf[off])) = uint32(h)
		}
	}
	return buf
}

func webkitNullHandle() syscall.Handle {
	name, _ := syscall.UTF16PtrFromString("NUL")
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), InheritHandle: 1}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, &sa, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0
	}
	return h
}

type webkitReply struct {
	Result json.RawMessage
	Error  json.RawMessage
}

// webkitClient is one connection to a running Playwright WebKit.
type webkitClient struct {
	write   syscall.Handle
	read    syscall.Handle
	process syscall.Handle
	pid     int32

	mu     sync.Mutex
	nextID int
	wait   map[int]chan webkitReply
	events chan []byte

	pageProxyID string
	targetID    string
	frameID     string
}

// startWebkit starts the browser with fds 3 and 4 and returns a client that is
// connected but not yet attached to a page.
func startWebkit(exe, profile string) (*webkitClient, error) {
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), InheritHandle: 1}
	var childRead, parentWrite syscall.Handle
	if err := syscall.CreatePipe(&childRead, &parentWrite, &sa, 0); err != nil {
		return nil, fmt.Errorf("create pipe 3: %w", err)
	}
	var parentRead, childWrite syscall.Handle
	if err := syscall.CreatePipe(&parentRead, &childWrite, &sa, 0); err != nil {
		return nil, fmt.Errorf("create pipe 4: %w", err)
	}
	nul := webkitNullHandle()
	block := crtStdioBlock([]syscall.Handle{nul, nul, nul, childRead, childWrite})

	cmdline, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`"%s" --inspector-pipe --user-data-dir="%s"`, exe, profile))
	var si webkitStartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = 0x00000100 // STARTF_USESTDHANDLES
	si.StdInput = nul
	si.StdOutput = nul
	si.StdErr = nul
	si.CbReserved2 = uint16(len(block))
	si.Reserved2 = &block[0]

	var pi struct {
		Process   syscall.Handle
		Thread    syscall.Handle
		ProcessID uint32
		ThreadID  uint32
	}
	r, _, err := procCreateProcessW.Call(0, uintptr(unsafe.Pointer(cmdline)), 0, 0, 1, 0, 0, 0,
		uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	if r == 0 {
		return nil, fmt.Errorf("create process: %w", err)
	}
	syscall.CloseHandle(pi.Thread)

	c := &webkitClient{
		write:   parentWrite,
		read:    parentRead,
		process: pi.Process,
		pid:     int32(pi.ProcessID),
		wait:    map[int]chan webkitReply{},
		events:  make(chan []byte, 256),
	}
	go c.readLoop()
	return c, nil
}

func (c *webkitClient) readLoop() {
	buf := make([]byte, 0, 8192)
	chunk := make([]byte, 8192)
	for {
		var got uint32
		if err := syscall.ReadFile(c.read, chunk, &got, nil); err != nil || got == 0 {
			return
		}
		buf = append(buf, chunk[:got]...)
		for {
			i := -1
			for k, b := range buf {
				if b == 0 {
					i = k
					break
				}
			}
			if i < 0 {
				break
			}
			msg := append([]byte(nil), buf[:i]...)
			buf = buf[i+1:]
			c.dispatch(msg)
		}
	}
}

func (c *webkitClient) dispatch(msg []byte) {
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
			ch <- webkitReply{Result: head.Result, Error: head.Error}
		}
		return
	}
	if head.Method != "" {
		select {
		case c.events <- append([]byte(nil), msg...):
		default:
		}
	}
}

// call sends one command and waits for the reply with the same id. An empty
// pageProxyID addresses the browser itself.
func (c *webkitClient) call(method string, params map[string]any, pageProxyID string) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan webkitReply, 1)
	c.wait[id] = ch
	c.mu.Unlock()

	msg := map[string]any{"id": id, "method": method, "params": params}
	if pageProxyID != "" {
		msg["pageProxyId"] = pageProxyID
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if err := c.writeAll(append(body, 0)); err != nil {
		return nil, err
	}
	select {
	case res := <-ch:
		if len(res.Error) > 0 {
			return nil, fmt.Errorf("%s: %s", method, string(res.Error))
		}
		return res.Result, nil
	case <-time.After(20 * time.Second):
		return nil, fmt.Errorf("%s: no reply within 20 s", method)
	}
}

func (c *webkitClient) writeAll(data []byte) error {
	done := 0
	for done < len(data) {
		var wrote uint32
		if err := syscall.WriteFile(c.write, data[done:], &wrote, nil); err != nil {
			return err
		}
		done += int(wrote)
	}
	return nil
}

// waitTarget waits for the page target and remembers its id.
func (c *webkitClient) waitTarget(d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		select {
		case ev := <-c.events:
			var e struct {
				Method      string `json:"method"`
				PageProxyID string `json:"pageProxyId"`
				Params      struct {
					TargetInfo struct {
						TargetID string `json:"targetId"`
						Type     string `json:"type"`
					} `json:"targetInfo"`
				} `json:"params"`
			}
			if json.Unmarshal(ev, &e) != nil || e.Method != "Target.targetCreated" {
				continue
			}
			if e.Params.TargetInfo.TargetID == "" || e.PageProxyID != c.pageProxyID {
				continue
			}
			c.targetID = e.Params.TargetInfo.TargetID
			if debugBrowser() {
				fmt.Fprintf(os.Stderr, "debug webkit: target %s (%s)\n", c.targetID, e.Params.TargetInfo.Type)
			}
			return true
		case <-time.After(200 * time.Millisecond):
		}
	}
	return c.targetID != ""
}

// nested sends a page command through the page proxy and waits for the answer,
// which arrives as Target.dispatchMessageFromTarget.
func (c *webkitClient) nested(method string, params map[string]any) (json.RawMessage, error) {
	run := func() (json.RawMessage, error) {
		c.mu.Lock()
		c.nextID++
		id := c.nextID
		c.mu.Unlock()
		inner, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		if _, err := c.call("Target.sendMessageToTarget", map[string]any{
			"targetId": c.targetID,
			"message":  string(inner),
		}, c.pageProxyID); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case ev := <-c.events:
				var e struct {
					Method string `json:"method"`
					Params struct {
						Message string `json:"message"`
					} `json:"params"`
				}
				if json.Unmarshal(ev, &e) != nil || e.Method != "Target.dispatchMessageFromTarget" {
					continue
				}
				var in struct {
					ID     int             `json:"id"`
					Result json.RawMessage `json:"result"`
					Error  json.RawMessage `json:"error"`
				}
				if json.Unmarshal([]byte(e.Params.Message), &in) != nil || in.ID != id {
					continue
				}
				if len(in.Error) > 0 {
					return nil, fmt.Errorf("%s: %s", method, string(in.Error))
				}
				return in.Result, nil
			case <-time.After(300 * time.Millisecond):
			}
		}
		return nil, fmt.Errorf("%s: no reply within 20 s", method)
	}

	res, err := run()
	if err != nil && strings.Contains(err.Error(), "Missing target") {
		// The first target is provisional; a fresh one replaces it.
		c.targetID = ""
		if !c.waitTarget(4 * time.Second) {
			return nil, err
		}
		return run()
	}
	return res, err
}

// attachPage creates a context and a page and enables the page domains.
func (c *webkitClient) attachPage() error {
	if _, err := c.call("Playwright.enable", nil, ""); err != nil {
		return err
	}
	raw, err := c.call("Playwright.createContext", nil, "")
	if err != nil {
		return err
	}
	var ctx struct {
		BrowserContextID string `json:"browserContextId"`
	}
	json.Unmarshal(raw, &ctx)

	raw, err = c.call("Playwright.createPage", map[string]any{"browserContextId": ctx.BrowserContextID}, "")
	if err != nil {
		return err
	}
	var page struct {
		PageProxyID json.RawMessage `json:"pageProxyId"`
	}
	json.Unmarshal(raw, &page)
	c.pageProxyID = strings.Trim(string(page.PageProxyID), `"`)
	if c.pageProxyID == "" {
		return fmt.Errorf("createPage: no pageProxyId in %s", string(raw))
	}
	if !c.waitTarget(6 * time.Second) {
		return fmt.Errorf("no page target for proxy %s", c.pageProxyID)
	}
	if _, err := c.nested("Page.enable", nil); err != nil {
		return err
	}
	if _, err := c.nested("Runtime.enable", nil); err != nil {
		return err
	}
	tree, err := c.nested("Page.getResourceTree", nil)
	if err != nil {
		return err
	}
	var ft struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	json.Unmarshal(tree, &ft)
	c.frameID = ft.FrameTree.Frame.ID
	return nil
}

// navigate goes through the browser level, which is where this build keeps it.
func (c *webkitClient) navigate(url string) error {
	_, err := c.call("Playwright.navigate", map[string]any{
		"url":         url,
		"pageProxyId": c.pageProxyID,
		"frameId":     c.frameID,
		"referrer":    "",
	}, "")
	return err
}

// evalJS runs a script in the page and returns the value as text. History and
// reload go through it because this build offers no Page.goBack on the page
// target, and the page object itself is the browser's own session.
func (c *webkitClient) evalJS(script string) (string, error) {
	raw, err := c.nested("Runtime.evaluate", map[string]any{
		"expression":    script,
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"result"`
		WasThrown bool `json:"wasThrown"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", fmt.Errorf("eval: cannot read %s", string(raw))
	}
	if out.WasThrown {
		return "", fmt.Errorf("eval: %s threw", script)
	}
	return out.Result.Value, nil
}

// href is the address the page currently shows.
func (c *webkitClient) href() (string, error) {
	return c.evalJS("location.href")
}

// pageTitle asks the page for its title through the pipe. It exists so a run
// can prove that the page really loaded inside the embedding, not just that a
// window appeared.
func (c *webkitClient) pageTitle() (string, error) {
	raw, err := c.nested("Runtime.evaluate", map[string]any{
		"expression":    "document.title + ' | ' + document.body.innerText.slice(0,80)",
		"returnByValue": true,
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", fmt.Errorf("title: cannot read %s", string(raw))
	}
	return out.Result.Value, nil
}

func (c *webkitClient) close() {
	if c.process != 0 {
		syscall.TerminateProcess(c.process, 1)
		syscall.CloseHandle(c.process)
		c.process = 0
	}
}
