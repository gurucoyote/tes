package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
)

// The engine in these tests is the test program itself, started once more with
// this variable set. It opens no window. They need Windows, so go test on
// another host leaves them out:
//
//	GOOS=windows GOARCH=386 go test -c -o x.exe . && ./x.exe -test.run Pipe
const engineEnv = "TES_TEST_ENGINE"

func TestMain(m *testing.M) {
	if os.Getenv(engineEnv) != "" {
		fakeEngine()
		return
	}
	os.Exit(m.Run())
}

// inheritedFD finds a descriptor the way the C runtime does.
func inheritedFD(fd int) syscall.Handle {
	var si startupInfo
	kernel32DLL.NewProc("GetStartupInfoW").Call(uintptr(unsafe.Pointer(&si)))
	if si.CbReserved2 == 0 {
		return 0
	}
	table := unsafe.Slice(si.Reserved2, si.CbReserved2)
	n := int(binary.LittleEndian.Uint32(table))
	size := int(unsafe.Sizeof(si.StdInput))
	if at := 4 + n + fd*size; fd < n && at+size <= len(table) {
		return syscall.Handle(*(*uintptr)(unsafe.Pointer(&table[at])))
	}
	return 0
}

// fakeEngine reports its arguments, and whether the handle in the variable
// reached it, then reads until the end of its input.
func fakeEngine() {
	in, out := inheritedFD(3), inheritedFD(4)
	var stray syscall.Handle
	fmt.Sscan(os.Getenv(engineEnv), &stray)
	kind, _ := syscall.GetFileType(stray)
	var n uint32
	var si startupInfo
	kernel32DLL.NewProc("GetStartupInfoW").Call(uintptr(unsafe.Pointer(&si)))
	console, _, _ := kernel32DLL.NewProc("GetConsoleWindow").Call()
	msg := fmt.Sprintf(`{"method":"up","args":%q,"stray":%d,"show":%d,"console":%d}`+"\x00",
		strings.Join(os.Args[1:], "|"), kind, si.ShowWindow, console)
	if syscall.WriteFile(out, []byte(msg), &n, nil) != nil {
		os.Exit(3)
	}
	buf := make([]byte, 4096)
	for syscall.ReadFile(in, buf, &n, nil) == nil && n > 0 {
		if slices.Contains(buf[:n], 'q') {
			os.Exit(0)
		}
	}
	os.Exit(7)
}

func startTestEngine(t *testing.T, args []string, keep bool) (*pipeConn, string) {
	t.Helper()
	sa := syscall.SecurityAttributes{Length: uint32(unsafe.Sizeof(syscall.SecurityAttributes{})), InheritHandle: 1}
	var r, w syscall.Handle
	if err := syscall.CreatePipe(&r, &w, &sa, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.CloseHandle(r); syscall.CloseHandle(w) })
	t.Setenv(engineEnv, fmt.Sprint(uintptr(w)))
	exe := os.Getenv("TES_TEST_ENGINE_EXE") // a 64 bit build, as the real engines are
	if exe == "" {
		exe, _ = os.Executable()
	}
	up := make(chan string, 1)
	c, err := spawnPipe(exe, args, frameNul, win.SW_SHOWNOACTIVATE, keep, func(msg []byte) { up <- string(msg) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.close)
	select {
	case msg := <-up:
		return c, msg
	case <-time.After(10 * time.Second):
		t.Fatal("the engine says nothing")
		return nil, ""
	}
}

func TestPipeEngineGetsArgsAndOnlyItsHandles(t *testing.T) {
	args := []string{`--user-data-dir=C:\Users\Max Muster\tes profile`, `-profile`, `C:\a b\`, `say "hi"`, ``}
	_, ev := startTestEngine(t, args, false)
	want := fmt.Sprintf(`"args":%q,"stray":0,"show":4,"console":0`, strings.Join(args, "|"))
	if !strings.Contains(ev, want) {
		t.Errorf("engine reports %s\nwant %s", ev, want)
	}
}

func exitCode(c *pipeConn, limit uint32) (code uint32, ended bool) {
	if ev, _ := syscall.WaitForSingleObject(c.process, limit); ev != syscall.WAIT_OBJECT_0 {
		return 0, false
	}
	syscall.GetExitCodeProcess(c.process, &code)
	return code, true
}

// When tes is gone its ends of the pipes are closed; that has to reach the
// engine, or it stays behind.
func TestPipeEngineSeesTheEndOfTes(t *testing.T) {
	for _, keep := range []bool{false, true} {
		c, _ := startTestEngine(t, nil, keep)
		c.w.Close()
		code, ended := exitCode(c, 1500)
		if ended == keep || (ended && code != 7) {
			t.Errorf("keep=%v: ended=%v, code %d", keep, ended, code)
		}
	}
}

func TestPipeEngineThatDiesEndsTheWait(t *testing.T) {
	c, _ := startTestEngine(t, nil, false)
	start := time.Now()
	if _, err := c.call("quit", nil, nil); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("after %v: %v", time.Since(start), err)
	}
}

func TestPipeCloseEndsTheReader(t *testing.T) {
	c, _ := startTestEngine(t, nil, false)
	c.close()
	select {
	case <-c.gone:
	case <-time.After(5 * time.Second):
		t.Error("the reader still waits")
	}
}

// The test program has no window of its own, whatever else is on the desktop.
func TestWaitForWindowOfAnotherProcess(t *testing.T) {
	if h, err := waitForWindow(int32(os.Getpid()), 300*time.Millisecond); err == nil {
		t.Errorf("took window %x of another process", h)
	}
}
