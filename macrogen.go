//go:build windows

package main

// Stage B of the recording idea (PLAN, ticket chen-5go): the act log is the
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
	fmt.Fprintf(&b, "// generated from %s at %s\n", path, time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "// %d lines in the log\n", len(entries))

	steps, skipped := 0, 0
	var notes []string
	for _, e := range entries {
		if e.Result != "confirmed" {
			continue
		}
		switch e.Action {
		case "press", "click":
			// press is what chen does, click is what a person did - both end up
			// as pressing the named element in its window, so one case serves
			// both (chen-7ek).
			// dialogPress takes the button name and the window it lives in.
			// Each step carries its two assertions: the dialog must be there
			// before, and if the log saw it disappear, it must be gone after.
			// A step that runs without them would claim a result it cannot
			// check (chen-66z).
			win := strconv.Quote(e.Window)
			fmt.Fprintf(&b, "// step %d: %s %s\n", steps+1, e.Time, shortText(e.Finding))
			// A click can land in an ordinary window, a press comes from a
			// dialog. The check follows the source of the step (chen-7ek).
			if e.Action == "click" {
				fmt.Fprintf(&b, "assert(windowList().some(function(t){return t.indexOf(%s)>=0;}), %s);\n",
					win, strconv.Quote("step "+strconv.Itoa(steps+1)+": window "+e.Window+" missing before pressing "+e.Target))
			} else {
				fmt.Fprintf(&b, "assert(dialogList().some(function(d){return String(d.title||\"\").indexOf(%s)>=0;}), %s);\n",
					win, strconv.Quote("step "+strconv.Itoa(steps+1)+": dialog in "+e.Window+" missing before pressing "+e.Target))
			}
			// A click in an ordinary window does not change the window set, so
			// the effect check there would report a false suspicion; quiet
			// says "press, do not check the window set" (chen-5ik).
			if e.Action == "click" {
				fmt.Fprintf(&b, "dialogPress(%s, %s, {quiet: true});\n", strconv.Quote(e.Target), win)
			} else {
				fmt.Fprintf(&b, "dialogPress(%s, %s);\n", strconv.Quote(e.Target), win)
			}
			if strings.Contains(strings.ToLower(e.Finding), "gone") {
				fmt.Fprintf(&b, "assert(!windowList().some(function(t){return t.indexOf(%s)>=0;}), %s);\n",
					win, strconv.Quote("step "+strconv.Itoa(steps+1)+": dialog in "+e.Window+" still open after pressing "+e.Target))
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
			b.WriteString(n)
			b.WriteString("\n")
		}
	}
	if steps == 0 && skipped == 0 {
		b.WriteString("\n// no confirmed step in this log: nothing to replay\n")
	}

	summary := fmt.Sprintf("%d steps with assertions, %d skipped", steps, skipped)
	return b.String(), summary, nil
}

// shortText keeps a comment on one line.
func shortText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 90 {
		return s[:90] + "..."
	}
	return s
}

// modeMacroFromLog is the command line: --macro-from-log PFAD [--out DATEI].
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
