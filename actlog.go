//go:build windows

package main

// The act log: every action, also as one JSON line.
//
// The human line (see logAction) stays what the user reads. The JSON line is
// what a later run reads: --macro-from-log turns it back into a macro (stage B
// of the recording idea, ticket tes-5go).
//
// What the log carries and what it does not:
//   - carries: action, target element, window, process id, element path, stage,
//     result, finding, and the time
//   - does not carry: typed text (only the number of characters), mouse
//     positions, or the content of any field. The log is evidence, not a copy of
//     the screen.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

var actLogHandle *os.File

// openActLog opens the file for appending. The file grows, it is never
// overwritten: a protocol that silently starts over would lose the steps.
func openActLog(path string) error {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("act log %s: %w", path, err)
	}
	actLogHandle = f
	return nil
}

// closeActLog closes the file if it is open.
func closeActLog() {
	if actLogHandle != nil {
		_ = actLogHandle.Close()
		actLogHandle = nil
	}
}

// actEntry is one line of the act log. Result and Finding are the words a
// person reads; Delivered, Verified and RetrySafe are the same statement in a
// form a script can branch on, so that "worked" is not confused with "do not
// know" and with "did not happen".
type actEntry struct {
	Time      string `json:"time"`
	Action    string `json:"action"`
	Target    string `json:"target"`
	Window    string `json:"window"`
	PID       int32  `json:"pid"`
	Path      string `json:"path"`
	Stage     string `json:"stage"`
	Result    string `json:"result"`
	Finding   string `json:"finding"`
	Delivered bool   `json:"delivered"`
	Verified  bool   `json:"verified"`
	RetrySafe bool   `json:"retry_safe"`
}

// actLogLine appends one JSON line. A write error is reported once and then
// swallowed: an action must not fail because the protocol could not be written.
func actLogLine(action, target, window string, pid int32, path, stage string,
	v verdict, result, finding string) {
	if actLogHandle == nil {
		return
	}
	line, err := json.Marshal(actEntry{
		Time:      time.Now().Format(time.RFC3339),
		Action:    action,
		Target:    target,
		Window:    window,
		PID:       pid,
		Path:      path,
		Stage:     stage,
		Result:    result,
		Finding:   finding,
		Delivered: v.delivered(),
		Verified:  v == deliveredVerified,
		RetrySafe: v.retrySafe(),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "act log: %v\n", err)
		actLogHandle = nil
		return
	}
	if _, err := actLogHandle.Write(append(line, '\n')); err != nil {
		fmt.Fprintf(os.Stderr, "act log: %v\n", err)
		actLogHandle = nil
	}
}

// actLogOutcome and actLogRefusal are the act log for the callers that print
// no line for a person: the actor and a macro.
func actLogOutcome(t *actTarget, out actionOutcome) {
	actLogLine(t.spec.Action, t.name, t.window, t.pid, t.path, out.Stage.String(), out.Verdict, out.Result, out.Finding)
}

func actLogRefusal(action, name string, r *actionRefusal) {
	result, finding := "refused", r.Finding
	switch {
	case r.Ambiguous:
		finding = fmt.Sprintf("ambiguous: %d hits", len(r.Hits))
	case r.Code == exitNotFound:
		result, finding = "not found", ""
	}
	actLogLine(action, name, r.Window, r.PID, r.Path, "-", notDelivered, result, finding)
}

// actLogContent logs an order that went to the browser page or to an Office
// document. The prefix keeps a page click apart from a recorded click, which
// macro-from-log would replay. Written content stays out: of a Word paragraph
// nothing is named, of an Excel order only the cell.
func actLogContent(r actRequest, out actReply) {
	prefix, target, finding := "browser-", r.Element, out.Finding
	switch r.Action {
	case "text":
		return // reading is no action, and the finding is the page itself
	case "word-append":
		prefix, target, finding = "", out.Path, ""
	case "excel-set":
		cell, _, ok := strings.Cut(r.Element, "=")
		if !ok {
			cell = ""
		}
		prefix, target, finding = "", strings.TrimSpace(cell), ""
	}
	v := notDelivered
	switch out.Verdict {
	case "confirmed":
		v = deliveredVerified
	case "unverifiable":
		v = deliveredUnverified
	default:
		finding = strings.TrimSpace(out.Finding + " " + out.Error)
	}
	actLogLine(prefix+r.Action, target, out.Window, 0, out.Path, "-", v, out.Verdict, finding)
}
