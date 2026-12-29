//go:build windows

package main

// Typing into a field, behind the strictest stage.
//
// Decided 2026-11-10 with Martin: tes may type, but never quietly. The text is
// set through ValuePattern, read back and compared - so a typing action is
// always a verified action. No keyboard emulation: that would raise the window
// and type wherever the focus happens to be, which is exactly the failure this
// policy exists to prevent.
//
// What is refused outright: unnamed fields, unnamed windows, password fields,
// fields that look like secrets, read-only fields, empty text, and more than
// maxTypeChars in one call.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// UIA_ValuePatternId methods after IUnknown: SetValue 0, get_CurrentValue 1,
// get_CurrentIsReadOnly 2 (mingw-w64 uiautomationclient.h).

// valuePatternOf returns the ValuePattern pointer and the function that gives
// the COM reference back. It used to return the bare address, and no caller
// released it: one leaked reference per call, and editableFieldBeside calls it
// once per candidate field (tes-69d).
func valuePatternOf(e *wa.IUIAutomationElement) (uintptr, func()) {
	p, _ := currentPattern(e, wa.PATTERNID(wa.UIA_ValuePatternId))
	if p == nil {
		return 0, func() {}
	}
	return uintptr(unsafe.Pointer(p)), func() { p.Release() }
}

// hasValuePattern answers whether the element offers ValuePattern, and holds
// no reference afterwards.
func hasValuePattern(e *wa.IUIAutomationElement) bool {
	p, release := valuePatternOf(e)
	release()
	return p != 0
}

func valueCall(p uintptr, method int, arg uintptr) (uintptr, error) {
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+method)*unsafe.Sizeof(uintptr(0))))
	hr, _, _ := syscall.SyscallN(fn, p, arg)
	if hr != 0 {
		return hr, fmt.Errorf("value call %d failed (HRESULT 0x%08x)", method, uint32(hr))
	}
	return 0, nil
}

// valueRead returns the current value of the field.
func valueRead(p uintptr) (string, error) {
	var b *uint16
	if _, err := valueCall(p, 1, uintptr(unsafe.Pointer(&b))); err != nil {
		return "", err
	}
	if b == nil {
		return "", nil
	}
	s := ole.BstrToString(b)
	ole.SysFreeString((*int16)(unsafe.Pointer(b)))
	return s, nil
}

// valueIsReadOnly asks the pattern whether the field accepts a value.
func valueIsReadOnly(p uintptr) bool {
	var ro int32
	if _, err := valueCall(p, 2, uintptr(unsafe.Pointer(&ro))); err != nil {
		return true // unknown counts as read only: do not write
	}
	return ro != 0
}

// valueSet writes the text through the pattern.
func valueSet(p uintptr, text string) error {
	b := ole.SysAllocString(text)
	defer ole.SysFreeString((*int16)(unsafe.Pointer(b)))
	_, err := valueCall(p, 0, uintptr(unsafe.Pointer(b)))
	return err
}

// isPasswordField asks the element itself whether it hides its content.
func isPasswordField(e *wa.IUIAutomationElement) bool {
	var out int32
	hr, _, _ := syscall.SyscallN(e.VTable().Get_CurrentIsPassword, uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&out)))
	if hr != 0 {
		// Unknown is treated as a password field: refusing is the safe side.
		return true
	}
	return out != 0
}

// editableFieldBeside looks for the editable field next to a label: same window,
// vertically overlapping, standing to the right. It returns nil and a note when
// there is none or more than one candidate.
func editableFieldBeside(label *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (*wa.IUIAutomationElement, string) {
	lr, err := label.Get_CurrentBoundingRectangle()
	if err != nil {
		return nil, ""
	}
	// Walk from the window, not from the label: the label has no children.
	top := label
	top.AddRef()
	for range 12 {
		parent, perr := walker.GetParentElement(top)
		if perr != nil || parent == nil {
			break
		}
		nd, _ := cachedNode(parent)
		if nd.class == "#32769" {
			// The desktop: a field of another window behind this one can sit
			// at the same height.
			parent.Release()
			break
		}
		top.Release()
		top = parent
		if nd.kind == "Window" {
			break
		}
	}
	defer top.Release()

	var found *wa.IUIAutomationElement
	ambiguous := false
	var walk func(e *wa.IUIAutomationElement, depth int)
	walk = func(e *wa.IUIAutomationElement, depth int) {
		if depth > 10 || ambiguous {
			return
		}
		for c, cerr := walker.GetFirstChildElement(e); cerr == nil && c != nil; {
			nd, _ := cachedNode(c)
			cr, rerr := c.Get_CurrentBoundingRectangle()
			overlaps := rerr == nil && besideLabel(
				screenRect{int32(lr.Left), int32(lr.Top), int32(lr.Right), int32(lr.Bottom)},
				screenRect{int32(cr.Left), int32(cr.Top), int32(cr.Right), int32(cr.Bottom)})
			if nd.kind == "Edit" && overlaps && hasValuePattern(c) {
				if found != nil {
					ambiguous = true
				} else {
					c.AddRef()
					found = c
				}
			}
			walk(c, depth+1)
			next, nerr := walker.GetNextSiblingElement(c)
			c.Release()
			if nerr != nil {
				break
			}
			c = next
		}
	}
	walk(top, 0)
	if ambiguous {
		if found != nil {
			found.Release()
		}
		return nil, "more than one field next to it, name the field itself"
	}
	return found, ""
}

// modeType sets a field to the given text. The text is never printed; the
// output names the field, the window and the number of characters.
func modeType(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, name, onlyIn string, yes, dryRun bool) {
	res, err := typeChecked(root, walker, text, name, onlyIn, yes, dryRun, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if res.NotFound {
		os.Exit(exitNotFound)
	}
	// The exit code follows the verdict, not the presence of an error text:
	// a refusal delivered nothing (3), text that arrived without a readable
	// confirmation was delivered (4), only a verified write is 0. A dry run
	// stays 0 - it was supposed to do nothing.
	if res.DryRun {
		return
	}
	os.Exit(res.Verdict.exitCode())
}

// typeResult is what a typing call reports; the typed text itself never appears.
type typeResult struct {
	Field     string  `json:"field"`
	Window    string  `json:"window"`
	Chars     int     `json:"chars"`
	Confirmed bool    `json:"confirmed"`
	Finding   string  `json:"finding"`
	DryRun    bool    `json:"dryRun,omitempty"`
	Verdict   verdict `json:"verdict"`
	// Raised says the write pulled the window to the front anyway, and that
	// the focus was put back. The background paths are meant to avoid this.
	Raised bool `json:"raised,omitempty"`
	// NotFound separates "there is no such field here" (exit 5) from a policy
	// refusal (exit 3): the two need different next steps (tes-hdh).
	NotFound bool `json:"not_found,omitempty"`
}

// typeChecked is the core the command line and the macro share: policy, then
// set the value, then read it back. Every refusal is an error, never a shrug.
func typeChecked(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text, name, onlyIn string, yes, dryRun, talk bool) (typeResult, error) {
	// The actor answers in JSON lines and must not mix prose into them, so
	// everything a human would read goes through say.
	say := func(format string, args ...any) {
		if talk {
			fmt.Printf(format, args...)
		}
	}
	// Name and window are asked for before the search: the window a field was
	// found in is no binding, it only says where a search over everything ended.
	if ok, _, message := permissionType(name, onlyIn, false, true, false, 1, true); !ok {
		return typeResult{Field: name, Window: onlyIn, Verdict: notDelivered}, fmt.Errorf("%s", message)
	}
	if strings.ContainsRune(text, 0) {
		// A BSTR ends at the first zero, and the conversion panics on one.
		return typeResult{Field: name, Window: onlyIn, Verdict: notDelivered}, fmt.Errorf("refused: the text contains a zero character")
	}
	// A label and its field often share the name (the field is called after its
	// text). Look for an editable field first, then for anything, and when the
	// hit turns out to be a label, take the field to its right.
	f := findElementByNameFull(root, walker, name, 14, onlyIn, "Edit")
	if f.elem == nil {
		f = findElementByNameFull(root, walker, name, 14, onlyIn, "")
	}
	if f.ambiguous() {
		msg := f.ambiguity("field", name)
		f.discard()
		return typeResult{Verdict: notDelivered}, fmt.Errorf("%s", msg)
	}
	elem, header, similar, windowTitle := f.elem, f.path, f.similar, f.window
	if elem != nil && !hasValuePattern(elem) {
		if field, why := editableFieldBeside(elem, walker); field != nil {
			elem.Release()
			elem = field
			header = "field next to " + name
		} else if why != "" {
			similar = append(similar, why)
		}
	}
	if elem == nil {
		var msg strings.Builder
		msg.WriteString(fmt.Sprintf("no field %q found", name))
		for _, s := range similar {
			msg.WriteString("\n  similar: " + s)
		}
		return typeResult{Verdict: notDelivered, NotFound: true}, fmt.Errorf("%s", msg.String())
	}
	defer elem.Release()

	// The window the field was found in: for the policy and for the act line.
	scope := windowTitle
	if scope == "" {
		scope = onlyIn
	}

	chars := len([]rune(text))
	pattern, releasePattern := valuePatternOf(elem)
	defer releasePattern()
	hasValue := pattern != 0
	readOnly := hasValue && valueIsReadOnly(pattern)
	password := isPasswordField(elem)

	// The field may have been named by its id or by the label beside it; what
	// it calls itself counts as well.
	nd, _ := cachedNode(elem)
	secret := name
	if isSecretName(nd.name) || isSecretName(nd.autoID) {
		secret = nd.name + " " + nd.autoID
	}
	ok, st, message := permissionType(secret, scope, password, hasValue, readOnly, chars, yes)
	if !ok {
		actLogLine("type", name, scope, nd.pid, header, st.String(), notDelivered, "refused", message)
		return typeResult{Field: name, Window: scope, Chars: chars, Verdict: notDelivered},
			fmt.Errorf("%s\nat: %s", message, header)
	}

	say("at: %s\n", header)
	res := typeResult{Field: name, Window: scope, Chars: chars}
	if dryRun {
		res.DryRun = true
		res.Confirmed = false
		res.Verdict = notDelivered
		res.Finding = fmt.Sprintf("would type %d characters (stage %s), not typed", chars, st)
		say("would type %d characters (stage %s), not typed\n", chars, st)
		return res, nil
	}

	before, _ := valueRead(pattern)
	inFront := sameAsForeground(root, walker, windowTitle, int32(elementProcessID(elem)))
	// A window in the background first gets the paths that change the field
	// without raising it: the legacy layer's SetValue, then WM_SETTEXT for a
	// classic Edit (review F4). The ValuePattern is the fallback, and when it
	// raises the window the focus is put back and the result says so.
	wrote := ""
	write := func() error {
		if !inFront {
			if path, werr := backgroundWrite(elem, elementHWND(elem), text); werr == nil {
				wrote = path
				return nil
			}
		}
		wrote = "ValuePattern"
		return valueSet(pattern, text)
	}
	var werr error
	if inFront {
		// Whatever comes to the front now was opened by the person's own
		// window; there is nothing to give back.
		werr = write()
	} else {
		res.Raised, werr = focusGuard(uint32(nd.pid), write)
	}
	if werr != nil {
		res.Verdict = notDelivered
		say("act: type %q window=%q chars=%d stage=%s result=error\n", name, scope, chars, st)
		actLogLine("type", name, scope, nd.pid, header, st.String(), notDelivered, "error", werr.Error())
		return res, fmt.Errorf("typing failed: %w", werr)
	}
	after, err := valueRead(pattern)
	switch {
	case err != nil:
		// The text was set; whether it arrived cannot be read. That is
		// delivered and unobserved, not a failure.
		res.Verdict = deliveredUnverified
		res.Finding = "value not readable after typing: " + err.Error()
	case after == text:
		res.Verdict = deliveredVerified
		res.Confirmed = true
		res.Finding = fmt.Sprintf("value now holds the %d characters (via %s)", chars, wrote)
	case before == after:
		res.Verdict = deliveredUnverified
		res.Finding = "value unchanged"
	default:
		// The field took something that cannot be compared with what was
		// typed - the case of a field that masks its content. The characters
		// are in, the value stays unread, and the log keeps the count only.
		res.Verdict = deliveredUnobserved
		res.Finding = fmt.Sprintf("value changed but does not match what was typed (%d characters in the field)", len([]rune(after)))
	}
	result := "not confirmed"
	if res.Confirmed {
		result = "confirmed"
	}
	say("check: %s - %s\n", result, res.Finding)
	if res.Raised {
		say("raised: true - the write pulled the window forward, the focus was put back\n")
	}
	say("act: type %q window=%q chars=%d stage=%s result=%s verdict=%q\n", name, scope, chars, st, result, res.Verdict.String())
	actLogLine("type", name, scope, nd.pid, header, st.String(), res.Verdict, result, res.Finding)
	if !res.Confirmed {
		return res, fmt.Errorf("typing not confirmed: %s", res.Finding)
	}
	return res, nil
}

// wmSetText is WM_SETTEXT, the message a classic Edit control takes.
const wmSetText = 0x000C

var procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")

// backgroundWrite changes a field without raising its window: the legacy
// layer's SetValue first, then WM_SETTEXT for a classic Edit with its own
// handle (review F4). It returns the name of the path that ran.
func backgroundWrite(elem *wa.IUIAutomationElement, hwnd uintptr, text string) (string, error) {
	b := ole.SysAllocString(text)
	_, legacyErr := patternMethodArg(elem, UIA_LegacyPatternId, 2, uintptr(unsafe.Pointer(b)))
	ole.SysFreeString((*int16)(unsafe.Pointer(b)))
	if legacyErr == nil {
		return "legacy SetValue", nil
	}
	// Any other window takes WM_SETTEXT as its caption and answers TRUE.
	if hwnd == 0 || !isEditClass(windowClass(hwnd)) {
		return "", legacyErr
	}
	p, perr := syscall.UTF16PtrFromString(text)
	if perr != nil {
		return "", perr
	}
	// With a time limit: a program that hangs would hold the caller forever.
	var answer uintptr
	r, _, _ := procSendMessageTimeoutW.Call(hwnd, wmSetText, 0, uintptr(unsafe.Pointer(p)),
		2 /* SMTO_ABORTIFHUNG */, 2000, uintptr(unsafe.Pointer(&answer)))
	if r == 0 || answer == 0 {
		return "", fmt.Errorf("WM_SETTEXT refused")
	}
	return "WM_SETTEXT", nil
}
