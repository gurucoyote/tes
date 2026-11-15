//go:build windows

package main

// Recording what a person does (Stufe C, chen-udt).
//
// Two low level hooks, WH_KEYBOARD_LL and WH_MOUSE_LL, run only while a
// recording runs. They see every keystroke and every click on the desktop, so
// everything that is not allowed is dropped here, before it can reach the file:
//
//   - only windows whose process name or title matches the allow list
//   - only keys that are an action (Enter, Tab, Space, Escape, the modifiers);
//     typed text is content, not an action, and never lands in the log
//   - nothing while the focus sits in a password field
//   - no clipboard, no screenshots, no windows without a title
//
// The decision behind this list is written down in PLAN.md ("Aufzeichnung
// Stufe C: Umfang und Datenschutz"), decided 10.11.2026.
//
// What a click becomes is the next step (chen-05w maps the coordinate onto an
// element); this file records the coordinate and the window it fell into, and
// marks it as not yet usable as a steering path.

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32Rec               = syscall.NewLazyDLL("user32.dll")
	kernel32Rec             = syscall.NewLazyDLL("kernel32.dll")
	procSetWindowsHookEx    = user32Rec.NewProc("SetWindowsHookExW")
	procUnhookWindowsHook   = user32Rec.NewProc("UnhookWindowsHookEx")
	procCallNextHookExRec   = user32Rec.NewProc("CallNextHookEx")
	procWindowFromPoint     = user32Rec.NewProc("WindowFromPoint")
	procGetAncestorRec      = user32Rec.NewProc("GetAncestor")
	procGetWindowLongRec    = user32Rec.NewProc("GetWindowLongW")
	procGetMessageRec       = user32Rec.NewProc("GetMessageW")
	procPostThreadMessage   = user32Rec.NewProc("PostThreadMessageW")
	procGetCurrentThreadRec = kernel32Rec.NewProc("GetCurrentThreadId")
)

const (
	whKeyboardLL  = 13
	whMouseLL     = 14
	wmKeyDownRec  = 0x0100
	wmSysKeyDown  = 0x0104
	wmLDown       = 0x0201
	wmLUp         = 0x0202
	wmQuit        = 0x0012
	wmRDown       = 0x0204
	esPasswordRec = 0x0020
	gwlStyle      = uintptr(0xFFFFFFF0) // GWL_STYLE on the 32-bit build
	gaRoot        = 2
)

// recEvent is one line of the log. The shape follows Stufe B and adds source,
// so a macro built from chen's own actions and one from human steps can be told
// apart (chen-7ek).
type recEvent struct {
	Time    string `json:"time"`
	Ms      int64  `json:"ms"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	Key     string `json:"key,omitempty"`
	X       int32  `json:"x,omitempty"`
	Y       int32  `json:"y,omitempty"`
	Element string `json:"element,omitempty"`
	Role    string `json:"role,omitempty"`
	Path    string `json:"path,omitempty"`
	Window  string `json:"window,omitempty"`
	PID     uint32 `json:"pid,omitempty"`
	Note    string `json:"note,omitempty"`
}

// recorder is the state the hook callbacks need. One recorder at a time; the
// callbacks run on the thread that installed the hooks.
type recorder struct {
	allow       []string
	out         *os.File
	start       time.Time
	mu          sync.Mutex
	count       int
	events      []recEvent
	saw         int32
	dropKey     int32
	dropNoFocus int32
	dropPwd     int32
	dropTitle   int32
	dropAllow   int32
	closed      bool
}

var activeRecorder *recorder

// recCallbackPtr is built once: the callback pool is small, and a fresh
// callback per recording would leak it.
var recCallbackPtr = syscall.NewCallback(recCallback)

// recordFor runs a recording for the given duration and returns the number of
// written lines.
func recordFor(allow []string, outPath string, forDur time.Duration) (int, error) {
	if len(allow) == 0 {
		return 0, fmt.Errorf("no allow list: name at least one window or program, for example --allow %q", "Button probe")
	}
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	r := &recorder{allow: allow, out: f, start: time.Now()}
	activeRecorder = r

	// The hooks have to live on a thread with a message loop; a low level hook
	// is delivered by pumping when Windows calls back into it.
	done := make(chan struct{})
	var hookErr error
	go func() {
		runtimeLockThreadForRecord()
		defer close(done)
		kb, _, kerr := procSetWindowsHookEx.Call(whKeyboardLL, recCallbackPtr, 0, 0)
		ms, _, merr := procSetWindowsHookEx.Call(whMouseLL, recCallbackPtr, 0, 0)
		if kb == 0 && ms == 0 {
			hookErr = fmt.Errorf("no hook: keyboard %v, mouse %v", kerr, merr)
			return
		}
		defer procUnhookWindowsHook.Call(kb)
		defer procUnhookWindowsHook.Call(ms)

		// The quit has to land on THIS thread, so its id is taken here and not
		// inside the timer, which runs on another goroutine (measured: a timer
		// asking for its own thread id ended the wrong thread and the
		// recording waited forever).
		tid, _, _ := procGetCurrentThreadRec.Call()
		timer := time.AfterFunc(forDur, func() {
			procPostThreadMessage.Call(tid, wmQuit, 0, 0)
		})
		defer timer.Stop()
		pumpRecordMessages()
	}()

	<-done
	activeRecorder = nil
	r.resolveClicks()
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.flush()
	r.mu.Lock()
	n := r.count
	r.mu.Unlock()
	fmt.Fprintf(os.Stderr, "hook sees: %d, drops: nofocus=%d pwd=%d title=%d allow=%d\n",
		r.saw, r.dropNoFocus, r.dropPwd, r.dropTitle, r.dropAllow)
	return n, hookErr
}

// runtimeLockThreadForRecord keeps the hook thread on one OS thread: a low
// level hook is unhooked when the thread that set it ends, and Go moves
// goroutines between threads whenever it likes.
func runtimeLockThreadForRecord() {
	runtime.LockOSThread()
}

// pumpRecordMessages blocks until WM_QUIT arrives on this thread.
func pumpRecordMessages() {
	var m [32]byte
	for {
		ret, _, _ := procGetMessageRec.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
	}
}

// recCallback is called for every low level input event of the whole desktop.
// It must be fast: it runs inside the input path of every program.
func recCallback(code int32, wParam uintptr, lParam uintptr) uintptr {
	r := activeRecorder
	if r != nil {
		r.saw++
	}
	if code >= 0 && r != nil && lParam != 0 {
		switch int(wParam) {
		case wmKeyDownRec, wmSysKeyDown:
			k := (*kbdllHook)(unsafe.Pointer(lParam))
			r.key(k.vkCode)
		case wmLDown, wmRDown:
			m := (*msllHook)(unsafe.Pointer(lParam))
			r.click(m.pt.x, m.pt.y)
		}
	}
	next, _, _ := procCallNextHookExRec.Call(0, uintptr(code), wParam, lParam)
	return next
}

// kbdllHook is KBDLLHOOKSTRUCT on the 32-bit build.
type kbdllHook struct {
	vkCode    uint32
	scanCode  uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

// msllHook is MSLLHOOKSTRUCT on the 32-bit build.
type msllHook struct {
	pt        struct{ x, y int32 }
	mouseData uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

// keyName turns a virtual key code into the action it stands for. Anything not
// in this table is dropped: it would be text, and text is content.
func keyName(vk uint32) string {
	switch vk {
	case 0x0D:
		return "Enter"
	case 0x09:
		return "Tab"
	case 0x20:
		return "Space"
	case 0x1B:
		return "Escape"
	case 0x10, 0xA0, 0xA1:
		return "Shift"
	case 0x11, 0xA2, 0xA3:
		return "Control"
	case 0x12, 0xA4, 0xA5:
		return "Alt"
	case 0x25:
		return "Left"
	case 0x26:
		return "Up"
	case 0x27:
		return "Right"
	case 0x28:
		return "Down"
	}
	return ""
}

// key records one allowed keystroke, unless the focus sits in a password field.
func (r *recorder) key(vk uint32) {
	name := keyName(vk)
	if name == "" {
		return
	}
	hwnd := focusedWindow()
	if hwnd == 0 {
		atomicAdd(&r.dropNoFocus)
		return
	}
	if style, _, _ := procGetWindowLongRec.Call(hwnd, gwlStyle); uint32(style)&esPasswordRec != 0 {
		atomicAdd(&r.dropPwd)
		return // a recording pauses here, it does not note the field
	}
	w, ok := r.describe(hwnd)
	if !ok {
		return
	}
	w.Key = name
	w.Kind = "key"
	r.write(w)
}

// click records one allowed mouse press with its coordinate.
func (r *recorder) click(x, y int32) {
	hwnd, _, _ := procWindowFromPoint.Call(uintptr(int32(x)), uintptr(int32(y)))
	if hwnd == 0 {
		return
	}
	// The handle stays the control under the cursor: describe() takes window,
	// process and the allow list from its root, and the element name from the
	// control itself.
	w, ok := r.describe(hwnd)
	if !ok {
		return
	}
	w.Kind = "click"
	w.X, w.Y = x, y
	// chen-05w turns this coordinate into an element. Until then it is marked,
	// because a coordinate is never a steering path.
	w.Note = "coordinate only, no element yet"
	r.write(w)
}

// describe fills in window, element, pid and title and decides whether the
// window is allowed at all.
//
// The handle may be a control (a button with the focus, the control under a
// click). Its own text is the caption ("Zählen"), so the window title and the
// process come from the top level window of that handle - otherwise every
// control caption looks like an unknown window and the allow list rejects the
// probe's own buttons (measured 12.11.2026).
func (r *recorder) describe(hwnd uintptr) (recEvent, bool) {
	element := windowText(hwnd)
	root := hwnd
	if top, _, _ := procGetAncestorRec.Call(hwnd, gaRoot); top != 0 {
		root = top
	}
	title := windowText(root)
	if strings.TrimSpace(title) == "" {
		atomicAdd(&r.dropTitle)
		return recEvent{}, false // windows without a title are never recorded
	}
	pid := windowPID(root)
	proc := processName(int32(pid))
	if !r.allowed(proc, title) {
		atomicAdd(&r.dropAllow)
		fmt.Fprintf(os.Stderr, "drop: proc=%q title=%q\n", proc, title)
		return recEvent{}, false
	}
	now := time.Now()
	return recEvent{
		Time:    now.Format(time.RFC3339),
		Ms:      now.Sub(r.start).Milliseconds(),
		Source:  "human",
		Element: element,
		Window:  title,
		PID:     pid,
		Note:    proc,
	}, true
}

// allowed matches the allow list against the program name or a part of the
// title. Nothing matches nothing: an empty list never records.
func (r *recorder) allowed(proc, title string) bool {
	lowerProc := strings.ToLower(proc)
	lowerTitle := strings.ToLower(title)
	for _, a := range r.allow {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		if strings.Contains(lowerTitle, a) || lowerProc == a || strings.Contains(lowerProc, a) {
			return true
		}
	}
	return false
}

// focusedWindow returns the window that holds the keyboard focus of the
// foreground thread. GetFocus only answers for the calling thread, so the
// question goes through the foreground thread's GUI state.
func focusedWindow() uintptr {
	fg := foregroundWindow()
	if fg == 0 {
		return 0
	}
	var pid uint32
	tid, _, _ := procGetWindowThread.Call(fg, uintptr(unsafe.Pointer(&pid)))
	if tid == 0 {
		return fg
	}
	// GUITHREADINFO on 386: cbSize, flags, hwndActive, hwndFocus, hwndCapture,
	// hwndMenuOwner, hwndMoveSize, hwndCaret, rcCaret (16 bytes) = 48 bytes.
	info := make([]uint32, 12)
	info[0] = uint32(len(info) * 4)
	ok, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&info[0])))
	if ok == 0 {
		return fg
	}
	if focus := uintptr(info[3]); focus != 0 {
		return focus
	}
	return fg
}

// atomicAdd counts a drop; the callbacks run on the hook thread, the counters
// are read on the main one.
func atomicAdd(p *int32) {
	atomic.AddInt32(p, 1)
}

// write buffers one event. The log is written at the end, because a click still
// has to be turned into an element, and that happens after the hooks are gone.
func (r *recorder) write(e recEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.events = append(r.events, e)
}

// resolveClicks turns the coordinate of every click into the element under it.
// What cannot be read keeps its coordinate and says so - a click that was not
// understood must not look like one that was (chen-05w).
func (r *recorder) resolveClicks() {
	r.mu.Lock()
	events := r.events
	r.mu.Unlock()
	for i := range events {
		e := &events[i]
		if e.Kind != "click" {
			continue
		}
		pe, err := elementAtPoint(e.X, e.Y)
		if err != nil {
			e.Note = fmt.Sprintf("coordinate only, element not readable: %v", err)
			continue
		}
		e.Note = pe.Note
		e.Role = pe.Kind
		e.Path = pe.Path
		if pe.Name != "" {
			e.Element = pe.Name
		}
		if e.Note == "" && (e.Element == "" || pe.Kind == "") {
			e.Note = "coordinate only, element has no name"
		}
	}
}

// recLine is one line in the format of stage B (actEntry), plus the fields that
// only a recording can have. The same generator reads both (chen-7ek).
type recLine struct {
	Time    string `json:"time"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Window  string `json:"window"`
	PID     int32  `json:"pid"`
	Path    string `json:"path"`
	Stage   string `json:"stage"`
	Result  string `json:"result"`
	Finding string `json:"finding"`
	Source  string `json:"source"`
	Key     string `json:"key,omitempty"`
	Role    string `json:"role,omitempty"`
	X       int32  `json:"x,omitempty"`
	Y       int32  `json:"y,omitempty"`
	Ms      int64  `json:"ms,omitempty"`
}

// asLine turns an event into the line format. What a person did becomes the
// action that is closest to it: Enter and Space press the focused element, Tab
// and the arrows move between elements, Escape closes. A modifier alone has no
// playable equivalent and is marked unusable, so a generator never mistakes it
// for a step (chen-7ek).
func (e recEvent) asLine() recLine {
	line := recLine{
		Time:    e.Time,
		Window:  e.Window,
		PID:     int32(e.PID),
		Path:    e.Path,
		Stage:   "recorded",
		Result:  "confirmed",
		Finding: e.Note,
		Source:  e.Source,
		Key:     e.Key,
		Role:    e.Role,
		Ms:      e.Ms,
	}
	if line.Source == "" {
		line.Source = "human"
	}
	if e.Kind == "click" {
		line.Action = "click"
		line.Target = e.Element
		line.X, line.Y = e.X, e.Y
		if e.Element == "" || e.Role == "" || strings.Contains(e.Note, "not readable") {
			line.Result = "unusable"
		}
		return line
	}
	line.Target = e.Element
	switch e.Key {
	case "Enter", "Space":
		line.Action = "press"
	case "Tab", "Left", "Right", "Up", "Down":
		line.Action = "navigate"
	case "Escape":
		line.Action = "close"
	default:
		// A modifier on its own: recorded, but nothing a macro could replay.
		line.Action = "key"
		line.Result = "unusable"
	}
	return line
}

// flush writes the buffered events as one JSON line each.
func (r *recorder) flush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.events {
		line, err := json.Marshal(e.asLine())
		if err != nil {
			continue
		}
		fmt.Fprintf(r.out, "%s\n", line)
		r.count++
	}
}
