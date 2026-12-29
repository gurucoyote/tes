//go:build windows

package main

// Typing through the keyboard, for documents that offer no ValuePattern
// (Word being the case that matters).
//
// How NVDA does it (measured in its source, see PLAN.md): it sends keyboard
// events to whatever window has the focus and never raises a window. tes takes
// the same road, with three conditions of its own:
//
//   - the target window must ALREADY be in front; tes does not raise it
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

// focusIsPassword asks UI Automation. WPF, XAML and web pages draw their fields
// without a window of their own, so no window style tells about them. No answer
// is no proof of a password field: the window style has been asked already.
func focusIsPassword() bool {
	var e *wa.IUIAutomationElement
	hr, _, _ := syscall.SyscallN(uiaAuto.VTable().GetFocusedElement, uintptr(unsafe.Pointer(uiaAuto)), uintptr(unsafe.Pointer(&e)))
	if hr != 0 || e == nil {
		return false
	}
	defer e.Release()
	return isPasswordField(e)
}

// documentText reads the text the window exposes through TextPattern. That is
// the same route NVDA uses to read Word.
func documentText(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (string, bool) {
	kind := findTextKind(e, walker, 12)
	if kind == nil {
		return "", false
	}
	defer kind.Release()
	// The whole document: the selection is empty at the caret, and typing would
	// look as if it had changed nothing.
	r := textRangeSelection(kind, false)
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
		return false, fmt.Sprintf("refused: %q is not in front. tes does not raise windows to type into them; bring it to the front yourself.", scope)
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
	// Verdict and NotFound carry the exit code, as in typeResult.
	Verdict  verdict `json:"verdict"`
	NotFound bool    `json:"not_found,omitempty"`
}

// sendTextChecked types into the front window through the keyboard and verifies
// the result by reading the text back. It is shared by the command line and the
// macro, so both follow the same policy. talk is false where stdout belongs to
// a JSON result.
func sendTextChecked(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, scope string, yes, dryRun, talk bool) (sendResult, error) {
	say := func(format string, args ...any) {
		if talk {
			fmt.Printf(format, args...)
		}
	}
	if strings.TrimSpace(scope) == "" {
		return sendResult{}, fmt.Errorf("refused: the keyboard path needs a named window (--in TITLE or --pick N)")
	}

	// Find the window element behind the name. Two matches are a refusal, as
	// everywhere else: the first one is not necessarily the one meant.
	type candidate struct {
		elem  *wa.IUIAutomationElement
		hwnd  uintptr
		title string
	}
	var windows []candidate
	var titles []string
	scanWindows(root, walker, func(w winRef) bool {
		if h, err := w.elem.Get_CurrentNativeWindowHandle(); err == nil && uintptr(h) != 0 {
			w.elem.AddRef()
			windows = append(windows, candidate{w.elem, uintptr(h), w.node.name})
			titles = append(titles, w.node.name)
		}
		return true
	})
	defer func() {
		for _, w := range windows {
			w.elem.Release()
		}
	}()
	idx, hits := pickTitle(titles, scope)
	if len(hits) > 1 {
		return sendResult{Window: scope}, fmt.Errorf("refused: %q matches %d windows, nothing typed; name a longer part of the title", scope, len(hits))
	}
	if idx < 0 {
		return sendResult{Window: scope, NotFound: true}, fmt.Errorf("no window %q found", scope)
	}
	target, tvar := windows[idx].elem, windows[idx].hwnd
	scope = windows[idx].title

	fg := foregroundWindow()
	foreground := fg == tvar
	if !foreground && fg != 0 {
		// Word's document window and its foreground window are not always the
		// same handle. The process alone is no proof: every open document of
		// Word lives in one process, and the keys would land in the other one.
		rootAncestor, _, _ := procGetAncestor.Call(fg, 2) // GA_ROOT
		foreground = rootAncestor == tvar ||
			windowPID(fg) == windowPID(tvar) && strings.EqualFold(windowText(fg), windowText(tvar))
	}

	focus, password := focusInWindow(tvar)
	_, readable := documentText(target, walker)
	chars := len([]rune(text))

	ok, message := keyTypePolicy(scope, foreground, password || foreground && focusIsPassword(), readable, chars, yes)
	if !ok {
		actLogLine("send-text", "", scope, int32(windowPID(tvar)), "", "type", notDelivered, "refused", message)
		return sendResult{}, fmt.Errorf("%s", message)
	}
	for _, r := range text {
		if r < 0x20 && r != '\t' {
			return sendResult{}, fmt.Errorf("refused: control characters are not typed (found U+%04X); newlines need a command of their own", r)
		}
	}

	before, _ := documentText(target, walker)
	say("window: %q focus=0x%x text before: %d characters\n", scope, focus, len([]rune(before)))
	res := sendResult{Window: scope, Chars: chars}
	if dryRun {
		res.DryRun = true
		res.Finding = fmt.Sprintf("would type %d characters through the keyboard, not typed", chars)
		say("would type %d characters through the keyboard into %q, not typed\n", chars, scope)
		return res, nil
	}

	for i, unit := range encodeUnits(text) {
		// 2000 characters take seconds. When the person changes the window or
		// the field meanwhile, the rest must not land there.
		nowFocus, nowPassword := focusInWindow(tvar)
		if foregroundWindow() != fg || nowFocus != focus || nowPassword || focusIsPassword() {
			if i > 0 {
				res.Verdict = deliveredUnverified
			}
			res.Finding = fmt.Sprintf("stopped after %d of %d key events: the focus moved away", i, len(encodeUnits(text)))
			say("act: send-text %q chars=%d stage=type result=error\n", scope, chars)
			actLogLine("send-text", "", scope, int32(windowPID(tvar)), "", "type", res.Verdict, "error", res.Finding)
			return res, fmt.Errorf("typing %s", res.Finding)
		}
		if err := sendUnit(unit); err != nil {
			if i > 0 {
				res.Verdict = deliveredUnverified
			}
			res.Finding = err.Error()
			say("act: send-text %q chars=%d stage=type result=error\n", scope, chars)
			actLogLine("send-text", "", scope, int32(windowPID(tvar)), "", "type", res.Verdict, "error", res.Finding)
			return res, fmt.Errorf("typing failed: %w", err)
		}
		time.Sleep(3 * time.Millisecond)
	}

	// Word handles keyboard input asynchronously; the document text appears a
	// moment later, and not all at once. Poll until it is complete.
	res.Verdict = deliveredUnverified
	res.Finding = "text not readable after typing"
	for range 30 {
		if after, ok := documentText(target, walker); ok {
			res.Added = len([]rune(after)) - len([]rune(before))
			res.Confirmed, res.Finding = typedFinding(before, after, text)
		}
		if res.Confirmed {
			res.Verdict = deliveredVerified
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	result := "not confirmed"
	if res.Confirmed {
		result = "confirmed"
	}
	say("check: %s - %s\n", result, res.Finding)
	say("act: send-text %q chars=%d stage=type result=%s\n", scope, chars, result)
	actLogLine("send-text", "", scope, int32(windowPID(tvar)), "", "type", res.Verdict, result, res.Finding)
	if !res.Confirmed {
		return res, fmt.Errorf("typing not confirmed: %s", res.Finding)
	}
	return res, nil
}

// modeSendText is the command line around sendTextChecked.
func modeSendText(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, scope string, yes, dryRun bool) {
	res, err := sendTextChecked(root, walker, text, scope, yes, dryRun, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if res.NotFound {
		os.Exit(exitNotFound)
	}
	if res.DryRun {
		return
	}
	os.Exit(res.Verdict.exitCode())
}
