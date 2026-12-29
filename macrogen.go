package main

// Stage B of the recording idea (PLAN, ticket tes-5go): the act log is the
// material, a macro is the result.
//
// The rule from the concept: the protocol is material, not a script. Only steps
// that really changed something go in (result "confirmed"), in their order, and
// each step names its target. What cannot be replayed is written down as a
// comment instead of being guessed at - a macro that silently drops a step would
// claim a result it never had.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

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

// readActLog reads the JSON lines of an act log.
func readActLog(path string) ([]actEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []actEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		var e actEntry
		if err := json.Unmarshal([]byte(text), &e); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return entries, nil
}

// macroFromLog turns the confirmed steps into a goja macro.
func macroFromLog(path string) (string, string, error) {
	entries, err := readActLog(path)
	if err != nil {
		return "", "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// generated from %s at %s\n", oneLine(path), time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "// %d lines in the log\n", len(entries))

	steps, skipped := 0, 0
	var notes []string
	for _, e := range entries {
		if e.Result != "confirmed" {
			continue
		}
		switch e.Action {
		case "press", "click":
			// press is what tes does, click is what a person did - both end up
			// as pressing the named element in its window, so one case serves
			// both (tes-7ek).
			// dialogPress takes the button name and the window it lives in.
			// Each step carries its two assertions: the window must be there
			// before, and if the log saw it disappear, it must be gone after.
			// A step that runs without them would claim a result it cannot
			// check (tes-66z). The window list is asked in every case: the log
			// names the top-level window, and dialogList knows neither an
			// ordinary window nor the program window around a dialog.
			if e.Target == "" || e.Window == "" {
				notes = append(notes, fmt.Sprintf("// not replayable, no name in the log: %s %q in %q (%s)",
					e.Action, e.Target, e.Window, e.Time))
				skipped++
				continue
			}
			win := jsString(e.Window)
			step := "step " + strconv.Itoa(steps+1)
			fmt.Fprintf(&b, "// %s: %s %s\n", step, oneLine(e.Time), shortText(e.Finding))
			fmt.Fprintf(&b, "assert(windowList().some(function(t){return t.indexOf(%s)>=0;}), %s);\n",
				win, jsString(step+": window "+e.Window+" missing before pressing "+e.Target))
			// What a person did in an ordinary window does not change the
			// window set, so the effect check there would report a false
			// suspicion; quiet says "press, do not check the window set"
			// (tes-5ik).
			if e.Stage == "recorded" {
				fmt.Fprintf(&b, "dialogPress(%s, %s, {quiet: true});\n", jsString(e.Target), win)
			} else {
				fmt.Fprintf(&b, "dialogPress(%s, %s);\n", jsString(e.Target), win)
			}
			if closedItsWindow(e) {
				fmt.Fprintf(&b, "assert(!windowList().some(function(t){return t.indexOf(%s)>=0;}), %s);\n",
					win, jsString(step+": window "+e.Window+" still open after pressing "+e.Target))
			}
			steps++
		case "toggle", "select", "expand", "collapse", "close":
			// These have no macro function yet; say so instead of inventing one.
			notes = append(notes, fmt.Sprintf("// not replayable yet: %s %q in %q (%s)",
				e.Action, e.Target, e.Window, e.Time))
			skipped++
		case "type":
			// The log knows the number of characters, never the text.
			notes = append(notes, fmt.Sprintf("// typing not recorded: %q in %q (%s)",
				e.Target, e.Window, e.Time))
			skipped++
		case "navigate", "key":
			// Moving with Tab or the arrows, or a modifier on its own: recorded,
			// but nothing a macro can replay.
			notes = append(notes, fmt.Sprintf("// keyboard step not replayed: %s %q in %q (%s)",
				e.Action, e.Target, e.Window, e.Time))
			skipped++
		case "send-text":
			notes = append(notes, fmt.Sprintf("// keyboard typing is not replayed: %q in %q (%s)",
				e.Target, e.Window, e.Time))
			skipped++
		default:
			notes = append(notes, fmt.Sprintf("// unknown step %q in %q (%s, %s)", e.Action, e.Target, e.Window, e.Time))
			skipped++
		}
	}
	if len(notes) > 0 {
		b.WriteString("\n")
		for _, n := range notes {
			b.WriteString(oneLine(n))
			b.WriteString("\n")
		}
	}
	if steps == 0 && skipped == 0 {
		b.WriteString("\n// no confirmed step in this log: nothing to replay\n")
	}

	summary := fmt.Sprintf("%d steps with assertions, %d skipped", steps, skipped)
	return b.String(), summary, nil
}

// closedItsWindow says whether the log saw the window of the step go. "element
// gone" is that only for a window that is a dialog itself: a dialog drawn
// inside a program window goes and leaves the window behind, and an assertion
// on the window would stop a macro that did everything right.
func closedItsWindow(e actEntry) bool {
	if strings.Contains(e.Finding, "window gone: "+e.Window) {
		return true
	}
	return strings.Contains(e.Finding, "element gone") &&
		strings.HasPrefix(e.Path, "[") && strings.Contains(e.Path, "{#32770}")
}

// shortText keeps a comment on one line.
func shortText(s string) string {
	return shorten(oneLine(s), 90)
}

// oneLine replaces everything JavaScript ends a line at. A window title is
// text of another program, and behind a line break it would be code.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\u2028', '\u2029':
			return ' '
		}
		return r
	}, s)
}

// modeMacroFromLog is the command line: --macro-from-log PATH [--out FILE].
func modeMacroFromLog(path, out string) {
	text, summary, err := macroFromLog(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if out != "" {
		if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("macro written: %s (%s)\n", out, summary)
		return
	}
	fmt.Print(text)
}
