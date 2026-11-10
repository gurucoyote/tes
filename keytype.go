//go:build windows

package main

// Typing through the keyboard, for documents that offer no ValuePattern
// (Word being the case that matters).
//
// How NVDA does it (measured in its source, see PLAN.md): it sends keyboard
// events to whatever window has the focus and never raises a window. chen takes
// the same road, with three conditions of its own:
//
//   - the target window must ALREADY be in front; chen does not raise it
//   - the focus must not sit in a password field
//   - the text must be readable before and after, so the insertion is verified
//     by reading, not assumed
//
// The name is --send-text, not --type: the verified ValuePattern path stays the
// default, and this path says out loud that it goes through the keyboard.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

const (
	keyeventfKeyup   = 0x0002
	keyeventfUnicode = 0x0004
	inputKeyboard    = 1
	esPassword       = 0x0020
)

var (
	procSendInput      = user32.NewProc("SendInput")
	procGetWindowLongW = user32.NewProc("GetWindowLongW")
	procGetAncestor    = user32.NewProc("GetAncestor")
	procGetWindowTextW = user32.NewProc("GetWindowTextW")
)

// input is the Windows INPUT structure: 4 bytes type, then a union of 24 bytes
// on 32-bit builds.
type input struct {
	typ   uint32
	union [24]byte
}

type keybdInput struct {
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
}

// encodeUnits turns a string into the UTF-16 code units Windows sends with
// KEYEVENTF_UNICODE. Characters outside the basic plane come as two units, the
// same way NVDA splits them.
func encodeUnits(text string) []uint16 {
	var units []uint16
	for _, r := range text {
		if r <= 0xFFFF {
			units = append(units, uint16(r))
			continue
		}
		v := uint32(r) - 0x10000
		units = append(units, uint16(0xD800+(v>>10)), uint16(0xDC00+(v&0x3FF)))
	}
	return units
}

// sendUnit sends one UTF-16 code unit as a key down and a key up event.
func sendUnit(unit uint16) error {
	var down, up input
	down.typ, up.typ = inputKeyboard, inputKeyboard
	kd := (*keybdInput)(unsafe.Pointer(&down.union[0]))
	kd.scan = unit
	kd.flags = keyeventfUnicode
	ku := (*keybdInput)(unsafe.Pointer(&up.union[0]))
	ku.scan = unit
	ku.flags = keyeventfUnicode | keyeventfKeyup

	batch := []input{down, up}
	n, _, err := procSendInput.Call(uintptr(len(batch)), uintptr(unsafe.Pointer(&batch[0])),
		unsafe.Sizeof(batch[0]))
	if int(n) != len(batch) {
		return fmt.Errorf("SendInput inserted %d of %d events (%v)", n, len(batch), err)
	}
	return nil
}

// windowText reads the title of a window handle.
func windowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// windowPID returns the process id that owns a window handle.
func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThread.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// focusInWindow reports which control inside the window has the keyboard focus
// and whether that control hides its text (password field).
func focusInWindow(hwnd uintptr) (focus uintptr, password bool) {
	type guiThreadInfo struct {
		cbSize        uint32
		flags         uint32
		hwndActive    uintptr
		hwndFocus     uintptr
		hwndCapture   uintptr
		hwndMenuOwner uintptr
		hwndMoveSize  uintptr
		hwndCaret     uintptr
		rcCaret       struct{ left, top, right, bottom int32 }
	}
	var gti guiThreadInfo
	gti.cbSize = uint32(unsafe.Sizeof(gti))
	tid, _, _ := procGetWindowThread.Call(hwnd, 0)
	procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&gti)))
	if gti.hwndFocus == 0 {
		return 0, false
	}
	style, _, _ := procGetWindowLongW.Call(gti.hwndFocus, ^uintptr(15)) // GWL_STYLE = -16
	return gti.hwndFocus, style&esPassword != 0
}

// documentText reads the text the window exposes through TextPattern. That is
// the same route NVDA uses to read Word.
func documentText(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (string, bool) {
	kind := findTextKind(e, walker, 12)
	if kind == nil {
		return "", false
	}
	defer kind.Release()
	r := textRange(kind)
	if r == nil {
		return "", false
	}
	defer r.Release()
	return rangeText(r), true
}

// keyTypePolicy is the policy for the keyboard path, kept next to the check so
// the rules are visible in one place.
func keyTypePolicy(scope string, foreground, password, readable bool, chars int, yes bool) (bool, string) {
	switch {
	case strings.TrimSpace(scope) == "":
		return false, "refused: the keyboard path needs a named window (--in TITLE or --pick N)"
	case !foreground:
		return false, fmt.Sprintf("refused: %q is not in front. chen does not raise windows to type into them; bring it to the front yourself.", scope)
	case password:
		return false, "refused: the focus sits in a password field"
	case !readable:
		return false, "refused: the window offers no readable text, so the typing could not be verified"
	case chars == 0:
		return false, "refused: empty text"
	case chars > maxTypeChars:
		return false, fmt.Sprintf("refused: %d characters is more than the limit of %d per call", chars, maxTypeChars)
	case !yes:
		return false, fmt.Sprintf("refused: typing through the keyboard always needs --yes (%d characters into %q)", chars, scope)
	}
	return true, ""
}

// sendResult reports a keyboard typing call; the text itself never appears.
type sendResult struct {
	Window    string `json:"window"`
	Chars     int    `json:"chars"`
	Added     int    `json:"added"`
	Confirmed bool   `json:"confirmed"`
	Finding   string `json:"finding"`
	DryRun    bool   `json:"dryRun,omitempty"`
}

// sendTextChecked types into the front window through the keyboard and verifies
// the result by reading the text back. It is shared by the command line and the
// macro, so both follow the same policy.
func sendTextChecked(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, scope string, yes, dryRun bool) (sendResult, error) {
	if strings.TrimSpace(scope) == "" {
		return sendResult{}, fmt.Errorf("refused: the keyboard path needs a named window (--in TITLE or --pick N)")
	}

	// Find the window element behind the name.
	var target *wa.IUIAutomationElement
	tvar, ttitle := uintptr(0), ""
	scanWindows(root, walker, func(w winRef) bool {
		if strings.Contains(strings.ToLower(w.node.name), strings.ToLower(scope)) {
			if h, err := w.elem.Get_CurrentNativeWindowHandle(); err == nil && uintptr(h) != 0 {
				target, tvar, ttitle = w.elem, uintptr(h), w.node.name
				target.AddRef()
				return false
			}
		}
		return true
	})
	if target == nil {
		return sendResult{}, fmt.Errorf("no window %q found", scope)
	}
	defer target.Release()
	scope = ttitle

	fg := foregroundWindow()
	foreground := fg == tvar
	if !foreground && fg != 0 {
		// Word's document window and its foreground window are not always the
		// same handle; the same process and the same top-level window count.
		rootAncestor, _, _ := procGetAncestor.Call(fg, 2) // GA_ROOT
		foreground = rootAncestor == tvar || windowPID(fg) == windowPID(tvar)
	}

	focus, password := focusInWindow(tvar)
	_, readable := documentText(target, walker)
	chars := len([]rune(text))

	ok, message := keyTypePolicy(scope, foreground, password, readable, chars, yes)
	if !ok {
		return sendResult{}, fmt.Errorf("%s", message)
	}
	for _, r := range text {
		if r < 0x20 && r != '\t' {
			return sendResult{}, fmt.Errorf("refused: control characters are not typed (found U+%04X); newlines need a command of their own", r)
		}
	}

	before, _ := documentText(target, walker)
	fmt.Printf("window: %q focus=0x%x text before: %d characters\n", scope, focus, len([]rune(before)))
	res := sendResult{Window: scope, Chars: chars}
	if dryRun {
		res.DryRun = true
		res.Finding = fmt.Sprintf("would type %d characters through the keyboard, not typed", chars)
		fmt.Printf("would type %d characters through the keyboard into %q, not typed\n", chars, scope)
		return res, nil
	}

	for _, unit := range encodeUnits(text) {
		if err := sendUnit(unit); err != nil {
			fmt.Printf("act: send-text %q chars=%d stage=type result=error\n", scope, chars)
			return res, fmt.Errorf("typing failed: %w", err)
		}
		time.Sleep(3 * time.Millisecond)
	}

	// Word handles keyboard input asynchronously; the document text appears a
	// moment later. Poll instead of reading once.
	var after string
	for i := 0; i < 30; i++ {
		after, _ = documentText(target, walker)
		if len([]rune(after)) > len([]rune(before)) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	res.Added = len([]rune(after)) - len([]rune(before))
	switch {
	case strings.HasSuffix(after, text):
		res.Confirmed = true
		res.Finding = fmt.Sprintf("text grew by %d characters and ends with what was typed", res.Added)
	case res.Added == chars:
		res.Confirmed = true
		res.Finding = fmt.Sprintf("text grew by %d characters", res.Added)
	case res.Added == 0:
		res.Finding = "text unchanged"
	default:
		res.Finding = fmt.Sprintf("text grew by %d characters instead of %d", res.Added, chars)
	}
	result := "not confirmed"
	if res.Confirmed {
		result = "confirmed"
	}
	fmt.Printf("check: %s - %s\n", result, res.Finding)
	fmt.Printf("act: send-text %q chars=%d stage=type result=%s\n", scope, chars, result)
	if !res.Confirmed {
		return res, fmt.Errorf("typing not confirmed: %s", res.Finding)
	}
	return res, nil
}

// modeSendText is the command line around sendTextChecked.
func modeSendText(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, scope string, yes, dryRun bool) {
	if _, err := sendTextChecked(root, walker, text, scope, yes, dryRun); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
