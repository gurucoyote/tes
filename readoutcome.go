//go:build windows

package main

import (
	"fmt"
	"strconv"
	"strings"
)

// readOutcome sorts a failed read into what it means for the caller, before
// anybody repeats it. Until Phase 6 everything that came back non-zero was
// "an error", so a program that retried a timeout also retried a pattern the
// element will never offer, and waited for both.
//
// The four cases are the four different next steps:
//
//	absent   the element does not offer this pattern - terminal, never repeat
//	retry    the call was busy or timed out - repeating is right
//	gone     the element is no longer in the tree - resolve it again
//	terminal any other failure - report it, do not repeat
type readOutcome int

const (
	outcomeAbsent readOutcome = iota
	outcomeRetry
	outcomeGone
	outcomeTerminal
	// outcomeNoReturn is not a failure: the call is still running, held by a
	// modal dialog, and waiting for it would stall the caller. The action was
	// delivered, its effect is just not observed (Phase 6).
	outcomeNoReturn
)

// String is what a reader sees in a log line.
func (o readOutcome) String() string {
	switch o {
	case outcomeAbsent:
		return "absent"
	case outcomeRetry:
		return "retry"
	case outcomeGone:
		return "gone"
	case outcomeNoReturn:
		return "no return"
	}
	return "terminal"
}

// retryable answers the only question a loop has to ask.
func (o readOutcome) retryable() bool {
	return o == outcomeRetry
}

// HRESULTs this program meets. The names come from uiautomationclient.idl and
// winerror.h; the two .NET values are in the list because the UIA wrapper turns
// some calls into those (measured 15.11.2026: Invoke on a button that does not
// take part in the pattern answers 0x80131505, not 0x80040204).
const (
	hrElementNotAvailable = 0x80040201
	hrElementNotEnabled   = 0x80040200
	hrNoClickablePoint    = 0x80040202
	hrNotSupported        = 0x80040204
	hrNoInterface         = 0x80004002
	hrCallRejected        = 0x80010001
	hrServerCallRetry     = 0x8001010A
	hrTimeout             = 0x80131505
)

// classifyHRESULT maps one HRESULT onto the outcome.
func classifyHRESULT(hr uintptr) readOutcome {
	switch uint32(hr) {
	case hrNotSupported, hrNoInterface:
		return outcomeAbsent
	case hrTimeout, hrCallRejected, hrServerCallRetry:
		return outcomeRetry
	case hrElementNotEnabled, hrNoClickablePoint:
		return outcomeRetry
	case hrElementNotAvailable:
		return outcomeGone
	}
	return outcomeTerminal
}

// outcomeError is an error that knows its outcome. Everything that reaches a
// caller through patternMethod carries one, so a loop does not have to parse
// the text.
type outcomeError struct {
	outcome readOutcome
	hr      uintptr
	msg     string
}

func (e *outcomeError) Error() string { return e.msg }

// outcomeOf reads the outcome of an error, terminal when it does not carry one.
func outcomeOf(err error) readOutcome {
	if oe, ok := err.(*outcomeError); ok {
		return oe.outcome
	}
	return outcomeTerminal
}

// hresultError builds the error of one failed pattern call. The text stays what
// it was; only the outcome is new.
func hresultError(hr uintptr, msg string) error {
	return &outcomeError{outcome: classifyHRESULT(hr), hr: hr, msg: msg}
}

// explain is the one sentence the caller adds for a reader, so the next step is
// not a guess.
func (o readOutcome) explain() string {
	switch o {
	case outcomeAbsent:
		return "the element does not offer this pattern, so it is final: no repeat"
	case outcomeRetry:
		return "the call was busy or timed out: repeating is right"
	case outcomeGone:
		return "the element is no longer in the tree: look for it again"
	case outcomeNoReturn:
		return "the call is held by a modal dialog and was not waited for: not a failure"
	}
	return "the failure is final: no repeat"
}

// classifyReadError sorts a library error, as cachedNode and the tree walks get
// them. The w32 binding answers with plain text, so the HRESULT is taken from
// the text when there is one; everything else is terminal, which is the honest
// default: repeat nothing one cannot classify.
func classifyReadError(err error) readOutcome {
	if err == nil {
		return outcomeTerminal
	}
	if oe, ok := err.(*outcomeError); ok {
		return oe.outcome
	}
	if hr, ok := hresultFromText(err.Error()); ok {
		return classifyHRESULT(hr)
	}
	return outcomeTerminal
}

// hresultFromText finds the first 0x value in a text and reads it as an HRESULT.
func hresultFromText(s string) (uintptr, bool) {
	lower := strings.ToLower(s)
	for i := strings.Index(lower, "0x"); i >= 0; {
		j := i + 2
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		if j > i+2 {
			if v, err := strconv.ParseUint(s[i+2:j], 16, 32); err == nil {
				return uintptr(v), true
			}
		}
		next := strings.Index(lower[j:], "0x")
		if next < 0 {
			break
		}
		i = j + next
	}
	return 0, false
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// outcomeLine is the log-friendly form: "absent (final, no repeat)".
func outcomeLine(err error) string {
	if err == nil {
		return ""
	}
	o := outcomeOf(err)
	if o == outcomeAbsent {
		return fmt.Sprintf("%s (final, no repeat)", o)
	}
	if o.retryable() {
		return fmt.Sprintf("%s (repeatable)", o)
	}
	return o.String()
}
