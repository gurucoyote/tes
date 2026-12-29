// This file holds the parts of tes that are pure data and arithmetic: no COM,
// no UIA, no window handle. They live here, without a build tag, so the same
// code that runs on Windows can be tested on any host
// (`go test` on Linux, see pure_test.go).

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// node is the cached answer about one element. It carries no interface
// pointer, so a node stays valid after the element was released.
type node struct {
	kind      string
	name      string
	autoID    string
	class     string
	pid       int32
	offscreen bool
}

func (n node) line() string {
	var b strings.Builder
	b.WriteString(n.kind)
	if n.name != "" {
		b.WriteString(" " + strconv.Quote(n.name))
	}
	if n.autoID != "" {
		b.WriteString(" [id=" + cleanText(n.autoID) + "]")
	}
	if n.class != "" {
		b.WriteString(" {" + cleanText(n.class) + "}")
	}
	if n.offscreen {
		b.WriteString(" (offscreen)")
	}
	return b.String()
}

// controlTypes is the UIA ControlType table from UIAutomationClient.h. The
// numbers run from 50000 to 50038 without a gap; the table is the only place
// that turns a cached number back into a word a reader can hear.
var controlTypes = map[int32]string{
	50000: "Button", 50001: "Calendar", 50002: "CheckBox", 50003: "ComboBox",
	50004: "Edit", 50005: "Hyperlink", 50006: "Image", 50007: "ListItem",
	50008: "List", 50009: "Menu", 50010: "MenuBar", 50011: "MenuItem",
	50012: "ProgressBar", 50013: "RadioButton", 50014: "ScrollBar", 50015: "Slider",
	50016: "Spinner", 50017: "StatusBar", 50018: "Tab", 50019: "TabItem",
	50020: "Text", 50021: "ToolBar", 50022: "ToolTip", 50023: "Tree",
	50024: "TreeItem", 50025: "Custom", 50026: "Group", 50027: "Thumb",
	50028: "DataGrid", 50029: "DataItem", 50030: "Document", 50031: "SplitButton",
	50032: "Window", 50033: "Pane", 50034: "Header", 50035: "HeaderItem",
	50036: "Table", 50037: "TitleBar", 50038: "Separator",
}

// needle is the parsed form of a name argument. "id:Body" asks for the
// AutomationId instead of the visible name, which is the only field that stays
// put when the name moves: Word's document body is called "1-Seiteninhalt" and
// counts the pages in that name (measured 10.11.2026).
//
// Actions and find both use this type. The difference between them stays: an
// action hits a name exactly, find looks for the needle inside the name.
type needle struct {
	text string
	byID bool
}

func parseNeedle(s string) needle {
	want := strings.ToLower(strings.TrimSpace(s))
	if after, ok := strings.CutPrefix(want, "id:"); ok {
		return needle{text: after, byID: true}
	}
	return needle{text: want}
}

// exact is the action rule: the name equals the needle, the whole name.
func (n needle) exact(nd node) bool {
	if n.text == "" {
		// "id:" with an empty variable behind it would name every element
		// that has no AutomationId.
		return false
	}
	if n.byID {
		return strings.ToLower(strings.TrimSpace(nd.autoID)) == n.text
	}
	return strings.ToLower(strings.TrimSpace(nd.name)) == n.text
}

// contains is the find rule: the needle appears inside the visible name. An id:
// needle is still matched exactly, because an AutomationId is a key and not a
// text to search in.
func (n needle) contains(nd node) bool {
	if n.byID {
		return n.exact(nd)
	}
	name := strings.ToLower(strings.TrimSpace(nd.name))
	return name != "" && strings.Contains(name, n.text)
}

// windowScope is the parsed --in value: part of a window title, or pid:<number>
// to stay inside one process. The pid form is what a dialog inside a program
// window needs, because such a dialog carries a title of its own while the
// program window carries the file name (measured 10.11.2026).
type windowScope struct {
	titlePart string
	pid       int32
}

func parseWindowScope(onlyIn string) windowScope {
	s := windowScope{titlePart: strings.ToLower(strings.TrimSpace(onlyIn)), pid: -1}
	if after, ok := strings.CutPrefix(s.titlePart, "pid:"); ok {
		// Only a real process number: -1 is the mark for "no pid given", and
		// would put every window in scope.
		if n, err := strconv.ParseInt(strings.TrimSpace(after), 10, 32); err == nil && n > 0 {
			s.pid = int32(n)
			s.titlePart = ""
		}
	}
	return s
}

// names reports whether the title part names a window: by its title, its class
// or its process. The line tes prints for a window is not searched: it also
// carries the list number and "pid=", so "1" or "pid" would name them all.
func (s windowScope) names(w node, process string) bool {
	for _, field := range []string{w.name, w.class, process} {
		if strings.Contains(strings.ToLower(field), s.titlePart) {
			return true
		}
	}
	return false
}

// The verdict answers two questions separately. tes used to answer both with
// one bool: "confirmed" or "not confirmed". That mixes up "the call never
// reached the target" with "the call ran but nothing showed", and it made a
// delivered-but-unprovable action look like an error in the exit code.
//
// A caller that reads the text can tell the cases apart; a macro or a script
// cannot. The verdict is for them, and the exit code follows it.

type verdict int

const (
	// notDelivered: refused by the policy, or the call failed. Nothing
	// reached the target, so repeating it is safe.
	notDelivered verdict = iota
	// deliveredUnverified: the call ran (legacy or pattern layer), but no
	// effect showed. It may have worked - the program may simply not
	// report it.
	deliveredUnverified
	// deliveredVerified: the call ran and something showed for it.
	deliveredVerified
	// deliveredUnobserved: the call ran and the effect can never be read
	// back, e.g. text in a field that masks its value.
	deliveredUnobserved
)

func (v verdict) String() string {
	switch v {
	case notDelivered:
		return "not delivered"
	case deliveredUnverified:
		return "delivered, unverified"
	case deliveredVerified:
		return "delivered, verified"
	case deliveredUnobserved:
		return "delivered, unobserved"
	}
	return "unknown"
}

// MarshalJSON writes the verdict as its readable name, so a JSON reader sees
// "delivered, unverified" and not the number.
func (v verdict) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.String())
}

// exitNotFound is the process code for "the target is not there at all". It is
// deliberately not 3: 3 means the target exists and the policy refused it. A
// script that reads 3 must not repeat, one that reads 5 may wait for the window
// or hand the name to a person. Decided 15.11.2026 (tes-hdh): the difference is
// worth its own code, because "absent" and "locked" lead to different next
// steps.
const exitNotFound = 5

// delivered reports whether the call reached the target. It is the question
// the old bool could not answer at all.
func (v verdict) delivered() bool {
	return v != notDelivered
}

// exitCode is the process exit status that belongs to the verdict. Error (1)
// and arguments (2) stay outside: those are not statements about the action.
func (v verdict) exitCode() int {
	switch v {
	case deliveredVerified:
		return 0
	case notDelivered:
		return 3
	case deliveredUnverified, deliveredUnobserved:
		return 4
	}
	return 1
}

// retrySafe tells a caller whether repeating the action is harmless. True
// while nothing provably happened; false once the effect was seen, because a
// second press would press twice.
func (v verdict) retrySafe() bool {
	return v != deliveredVerified
}

// latencySample is one round as it lands in the file.
type latencySample struct {
	Time   string `json:"time"`
	Window string `json:"window"`
	PID    int    `json:"pid"`
	Nodes  int    `json:"nodes"`
	MS     int64  `json:"ms"`
	Error  string `json:"error,omitempty"`
}

func latencySummary(samples []latencySample, out string) string {
	if len(samples) == 0 {
		return "latency: no rounds"
	}
	values := make([]int64, 0, len(samples))
	failed := 0
	var maxAt string
	var max int64
	for _, s := range samples {
		if s.Error != "" {
			failed++
		}
		values = append(values, s.MS)
		if s.MS > max {
			max = s.MS
			maxAt = s.Time
		}
	}
	slices.Sort(values)
	line := fmt.Sprintf("latency: rounds=%d p50=%dms p95=%dms max=%dms",
		len(values), percentile(values, 50), percentile(values, 95), max)
	if maxAt != "" {
		line += " max_at=" + maxAt
	}
	if failed > 0 {
		line += " rounds_without_window=" + strconv.Itoa(failed)
	}
	if out != "" {
		line += " out=" + out
	}
	return line
}

func percentile(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := min(max((p*len(sorted)+99)/100, 1), len(sorted))
	return sorted[idx-1]
}

// stateSystemDefault is STATE_SYSTEM_DEFAULT from oleacc.h: the button that
// Enter presses.
const stateSystemDefault = 0x00000100 // measured: 0x10000 is OFFSCREEN

// isDefault says whether this is the default button and how it was decided.
// The state bit is the truth where the provider sets it; the usual names are
// only the fallback, because "OK" is not always the default.
func isDefaultByName(name string) (bool, string) {
	n := strings.ToLower(strings.TrimSpace(name))
	if slices.Contains([]string{"ok", "ja", "yes", "übernehmen", "anwenden"}, n) {
		return true, "name"
	}
	return false, ""
}

// typedValue keeps a number a number: Excel would otherwise store "42" as
// text, and the next SUM would silently skip it. NaN and Inf stay text: Excel
// cannot hold them and would show #NUM! instead of the value the source had.
func typedValue(s string) any {
	t := strings.TrimSpace(s)
	if n, err := strconv.ParseFloat(t, 64); err == nil {
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return s
		}
		return n
	}
	return s
}

func indent(n int) string {
	var s strings.Builder
	for range n {
		s.WriteString("  ")
	}
	return s.String()
}

func splitLines(s string, max int) []string {
	// Line endings can be CRLF, LF or only CR. If one only splits on \n,
	// CR separated lines stick together (proven 2026-11-09 on RichEdit).
	var out []string
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			out = append(out, cur.String())
			cur.Reset()
		case '\n':
			out = append(out, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(s[i])
		}
	}
	out = append(out, cur.String())
	if len(out) > max {
		out = append(out[:max], fmt.Sprintf("... %d more lines", len(out)-max))
	}
	return out
}

// positioned is what the reading order needs to know about an element. The
// coordinates are signed: a monitor left of or above the primary one is
// negative.
type positioned struct {
	top, left, right int32
}

// rowsAligned says whether the columns share their rows, which means the layout
// is a table and reading row by row is right.
func rowsAligned(columns [][]int, p []positioned) bool {
	const tolerance = 8
	for a := 0; a+1 < len(columns); a++ {
		left, right := columns[a], columns[a+1]
		matches := 0
		for _, i := range left {
			for _, j := range right {
				d := int(p[i].top) - int(p[j].top)
				if d < 0 {
					d = -d
				}
				if d <= tolerance {
					matches++
					break
				}
			}
		}
		smaller := min(len(right), len(left))
		if matches*2 >= smaller {
			return true
		}
	}
	return false
}
