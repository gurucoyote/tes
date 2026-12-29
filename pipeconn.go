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
	"fmt"
	"os"
	"runtime"
	"slices"
	"syscall"
	"unsafe"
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
// inherits these handles and those in also, and no others. show is the state
// the program is asked to give its first window, 0 for no wish.
func startProcess(exe string, args []string, show uint16, fds, also []syscall.Handle) (syscall.ProcessInformation, error) {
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
	if show != 0 {
		si.Flags |= syscall.STARTF_USESHOWWINDOW
		si.ShowWindow = show
	}
	si.CbReserved2 = uint16(len(block))
	si.Reserved2 = &block[0]
	const (
		extendedStartupInfo = 0x00080000 // EXTENDED_STARTUPINFO_PRESENT
		createNoWindow      = 0x08000000 // a console program gets no console window
	)
	r, _, err := procCreateProcessW.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(cmdline)), 0, 0, 1,
		extendedStartupInfo|createNoWindow, 0, 0, uintptr(unsafe.Pointer(&si)), uintptr(unsafe.Pointer(&pi)))
	runtime.KeepAlive(inherit) // the list only points to it
	if r == 0 {
		return pi, fmt.Errorf("create process: %w", err)
	}
	return pi, nil
}

// pipeConn is one connection to a running engine.
type pipeConn struct {
	*pipeMessages
	process syscall.Handle
	pid     int32
}

// spawnPipe starts exe with args, hands it fds 3 and 4, and returns the parent
// side of both pipes. When tes ends, however it ends, the engine finds its pipe
// closed and quits; keep prevents that. show is as in startProcess.
func spawnPipe(exe string, args []string, mode frameMode, show uint16, keep bool, onEvent func([]byte)) (*pipeConn, error) {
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
	pi, err := startProcess(exe, args, show, []syscall.Handle{nul, out, out, childRead, childWrite}, also)
	if err != nil {
		return nil, err
	}
	started = true
	syscall.CloseHandle(pi.Thread)

	return &pipeConn{
		pipeMessages: newPipeMessages(os.NewFile(uintptr(parentRead), "engine"),
			os.NewFile(uintptr(parentWrite), "engine"), mode, onEvent),
		process: pi.Process,
		pid:     int32(pi.ProcessId),
	}, nil
}

func (c *pipeConn) close() {
	if c.process != 0 {
		syscall.TerminateProcess(c.process, 1)
		syscall.CloseHandle(c.process)
		c.process = 0
		c.w.Close()
	}
}

// startWindowed starts a program that talks over something else than pipes.
func startWindowed(exe string, args []string, show uint16) (*os.Process, error) {
	nul, err := openInheritable("NUL", syscall.GENERIC_READ|syscall.GENERIC_WRITE, syscall.OPEN_EXISTING)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(nul)
	pi, err := startProcess(exe, args, show, []syscall.Handle{nul, nul, nul}, nil)
	if err != nil {
		return nil, err
	}
	syscall.CloseHandle(pi.Thread)
	defer syscall.CloseHandle(pi.Process) // the pid stays taken until FindProcess has its own
	return os.FindProcess(int(pi.ProcessId))
}
