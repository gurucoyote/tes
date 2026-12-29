//go:build windows

package main

// Shared transport for the Playwright engines.
//
// All three engines are reachable over two inherited file descriptors, 3 and 4,
// packed into STARTUPINFO.lpReserved2: the child's MSVC runtime builds its fd
// table from that block. Go cannot pass those descriptors through os/exec
// (ExtraFiles is not supported on Windows), so this file calls CreateProcessW
// itself.
//
// Measured 16.11.2026 against the binaries in webtests-poc/browser:
//   - Chromium: --remote-debugging-pipe, JSON then one NUL byte
//   - Firefox:  -juggler-pipe, JSON then one NUL byte
//   - WebKit:   --inspector-pipe, JSON then one NUL byte
//
// Playwright's own utils/pipeTransport.js frames with a 4 byte length instead,
// and none of the three binaries answered that when the pipe is driven from Go
// with inherited handles. The length mode stays in this file for that
// comparison (TES_CDP_FRAME=len).

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type frameMode int

const (
	frameLenLE frameMode = iota
	frameNul
)

const (
	crtFopen = 0x01
	crtFpipe = 0x08
	crtFdev  = 0x40
)

var (
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	procCreateProcessW = kernel32DLL.NewProc("CreateProcessW")
	procInitAttrList   = kernel32DLL.NewProc("InitializeProcThreadAttributeList")
	procUpdateAttr     = kernel32DLL.NewProc("UpdateProcThreadAttribute")
	procDeleteAttrList = kernel32DLL.NewProc("DeleteProcThreadAttributeList")
)

// startupInfo mirrors STARTUPINFOW. The standard library type has neither
// cbReserved2 nor lpReserved2, and both are the whole point here.
type startupInfo struct {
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

// startupInfoEx is STARTUPINFOEXW: the attribute list names the handles that the
// child inherits.
type startupInfoEx struct {
	startupInfo
	Attributes *byte
}

// crtStdioBlock builds what the child's C runtime reads as its fd table: a 4
// byte count, one flag byte per fd, then one handle per fd.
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
		if ptr == 8 {
			*(*uint64)(unsafe.Pointer(&buf[off])) = uint64(h)
		} else {
			*(*uint32)(unsafe.Pointer(&buf[off])) = uint32(h)
		}
	}
	return buf
}

// openInheritable opens a file or device the child may use.
func openInheritable(path string, access, create uint32) (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), InheritHandle: 1}
	h, err := syscall.CreateFile(name, access,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, &sa, create, 0, 0)
	if err != nil {
		return 0, err
	}
	return h, nil
}

// startProcess starts exe with fds as its C descriptors 0 and up. The child
// inherits these handles and those in also, and no others.
func startProcess(exe string, args []string, fds, also []syscall.Handle) (syscall.ProcessInformation, error) {
	var pi syscall.ProcessInformation
	line := syscall.EscapeArg(exe)
	for _, a := range args {
		line += " " + syscall.EscapeArg(a)
	}
	path, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return pi, err
	}
	cmdline, err := syscall.UTF16PtrFromString(line)
	if err != nil {
		return pi, err
	}

	// Each handle once: the list does not allow repetitions.
	var inherit []syscall.Handle
	for _, h := range slices.Concat(fds, also) {
		if !slices.Contains(inherit, h) {
			inherit = append(inherit, h)
		}
	}
	var size uintptr
	procInitAttrList.Call(0, 1, 0, uintptr(unsafe.Pointer(&size)))
	if size == 0 {
		return pi, fmt.Errorf("no size for the attribute list")
	}
	list := make([]byte, size)
	if r, _, err := procInitAttrList.Call(uintptr(unsafe.Pointer(&list[0])), 1, 0, uintptr(unsafe.Pointer(&size))); r == 0 {
		return pi, fmt.Errorf("attribute list: %w", err)
	}
	defer procDeleteAttrList.Call(uintptr(unsafe.Pointer(&list[0])))
	const handleList = 0x00020002 // PROC_THREAD_ATTRIBUTE_HANDLE_LIST
	if r, _, err := procUpdateAttr.Call(uintptr(unsafe.Pointer(&list[0])), 0, handleList,
		uintptr(unsafe.Pointer(&inherit[0])), uintptr(len(inherit))*unsafe.Sizeof(inherit[0]), 0, 0); r == 0 {
		return pi, fmt.Errorf("handle list: %w", err)
	}

	block := crtStdioBlock(fds)
	si := startupInfoEx{Attributes: &list[0]}
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = syscall.STARTF_USESTDHANDLES
	si.StdInput, si.StdOutput, si.StdErr = fds[0], fds[1], fds[2]
	si.CbReserved2 = uint16(len(block))
	si.Reserved2 = &block[0]
	const extendedStartupInfo = 0x00080000 // EXTENDED_STARTUPINFO_PRESENT
	r, _, err := procCreateProcessW.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(cmdline)), 0, 0, 1,
		extendedStartupInfo, 0, 0, uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	runtime.KeepAlive(inherit) // the list only points to it
	if r == 0 {
		return pi, fmt.Errorf("create process: %w", err)
	}
	return pi, nil
}

type pipeReply struct {
	Result json.RawMessage
	Error  json.RawMessage
}

// pipeConn is one connection to a running engine.
type pipeConn struct {
	write   syscall.Handle
	read    syscall.Handle
	process syscall.Handle
	pid     int32
	frame   frameMode

	mu     sync.Mutex
	nextID int
	wait   map[int]chan pipeReply
	events chan []byte
}

// spawnPipe starts exe with args, hands it fds 3 and 4, and returns the parent
// side of both pipes. When tes ends, however it ends, the engine finds its pipe
// closed and quits; keep prevents that.
func spawnPipe(exe string, args []string, mode frameMode, keep bool) (*pipeConn, error) {
	var ours, theirs []syscall.Handle
	started := false
	defer func() {
		// Without this the read side never sees the end of the engine.
		for _, h := range theirs {
			syscall.CloseHandle(h)
		}
		if !started {
			for _, h := range ours {
				syscall.CloseHandle(h)
			}
		}
	}()
	pipe := func() (r, w syscall.Handle, err error) {
		sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), InheritHandle: 1}
		err = syscall.CreatePipe(&r, &w, &sa, 0)
		return r, w, err
	}
	childRead, parentWrite, err := pipe()
	if err != nil {
		return nil, fmt.Errorf("create pipe 3: %w", err)
	}
	theirs, ours = append(theirs, childRead), append(ours, parentWrite)
	parentRead, childWrite, err := pipe()
	if err != nil {
		return nil, fmt.Errorf("create pipe 4: %w", err)
	}
	theirs, ours = append(theirs, childWrite), append(ours, parentRead)
	nul, err := openInheritable("NUL", syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.OPEN_EXISTING)
	if err != nil {
		return nil, fmt.Errorf("open NUL: %w", err)
	}
	theirs = append(theirs, nul)
	out := nul
	// TES_PIPE_STDERR=<path> sends the engine's output to a file instead of
	// NUL. Only for diagnosis: the engines say useful things on stderr, Firefox
	// announces its readiness there.
	if p := os.Getenv("TES_PIPE_STDERR"); p != "" {
		if h, err := openInheritable(p, syscall.GENERIC_WRITE, syscall.CREATE_ALWAYS); err == nil {
			out = h
			theirs = append(theirs, h)
		}
	}
	var also []syscall.Handle
	if keep {
		// Holding our ends itself, the engine sees no end when tes leaves.
		also = ours
	}
	pi, err := startProcess(exe, args, []syscall.Handle{nul, out, out, childRead, childWrite}, also)
	if err != nil {
		return nil, err
	}
	started = true
	syscall.CloseHandle(pi.Thread)

	c := &pipeConn{
		write:   parentWrite,
		read:    parentRead,
		process: pi.Process,
		pid:     int32(pi.ProcessId),
		frame:   mode,
		wait:    map[int]chan pipeReply{},
		events:  make(chan []byte, 256),
	}
	go c.readLoop()
	return c, nil
}

func (c *pipeConn) readLoop() {
	buf := make([]byte, 0, 8192)
	chunk := make([]byte, 8192)
	for {
		var got uint32
		if err := syscall.ReadFile(c.read, chunk, &got, nil); err != nil || got == 0 {
			return
		}
		buf = append(buf, chunk[:got]...)
		for {
			msg, rest, ok := c.cutMessage(buf)
			if !ok {
				break
			}
			buf = rest
			c.dispatch(msg)
		}
	}
}

// cutMessage removes one complete frame from the buffer.
func (c *pipeConn) cutMessage(buf []byte) ([]byte, []byte, bool) {
	if c.frame == frameNul {
		for k, b := range buf {
			if b == 0 {
				return append([]byte(nil), buf[:k]...), buf[k+1:], true
			}
		}
		return nil, buf, false
	}
	if len(buf) < 4 {
		return nil, buf, false
	}
	n := int(binary.LittleEndian.Uint32(buf))
	if n <= 0 || len(buf) < 4+n {
		return nil, buf, false
	}
	return append([]byte(nil), buf[4:4+n]...), buf[4+n:], true
}

func (c *pipeConn) dispatch(msg []byte) {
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
	if head.Method != "" {
		select {
		case c.events <- append([]byte(nil), msg...):
		default:
		}
	}
}

// call sends one command and waits for the reply with the same id. extra fields
// go to the top level of the message, which is how the engines address pages.
func (c *pipeConn) call(method string, params map[string]any, extra map[string]any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan pipeReply, 1)
	c.wait[id] = ch
	c.mu.Unlock()

	msg := map[string]any{"id": id, "method": method, "params": params}
	maps.Copy(msg, extra)
	body, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	if err := c.send(body); err != nil {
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

func (c *pipeConn) send(body []byte) error {
	var frame []byte
	if c.frame == frameNul {
		frame = append(append([]byte(nil), body...), 0)
	} else {
		frame = make([]byte, 4+len(body))
		binary.LittleEndian.PutUint32(frame, uint32(len(body)))
		copy(frame[4:], body)
	}
	done := 0
	for done < len(frame) {
		var wrote uint32
		if err := syscall.WriteFile(c.write, frame[done:], &wrote, nil); err != nil {
			return err
		}
		done += int(wrote)
	}
	return nil
}

// nextEvent waits for one unsolicited event, or returns nil after d.
func (c *pipeConn) nextEvent(d time.Duration) []byte {
	select {
	case ev := <-c.events:
		return ev
	case <-time.After(d):
		return nil
	}
}

func (c *pipeConn) close() {
	if c.process != 0 {
		syscall.TerminateProcess(c.process, 1)
		syscall.CloseHandle(c.process)
		c.process = 0
	}
}
