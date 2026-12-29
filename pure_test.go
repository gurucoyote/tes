package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// The claims here are the ones a reader depends on: which element an argument
// names, what a verdict means to a script, and how lines and columns are cut.
// They run on any host, because pure.go carries no Windows API.

func TestParseNeedle(t *testing.T) {
	cases := []struct {
		in   string
		text string
		byID bool
	}{
		{"Body", "body", false},
		{"  Body  ", "body", false},
		{"Speichern unter", "speichern unter", false},
		{"id:Body", "body", true},
		{"ID:Body", "body", true},
		{"id:Text1", "text1", true},
		{"id:", "", true},
		{"", "", false},
	}
	for _, c := range cases {
		got := parseNeedle(c.in)
		if got.text != c.text || got.byID != c.byID {
			t.Errorf("parseNeedle(%q) = {%q byID=%v}, want {%q byID=%v}",
				c.in, got.text, got.byID, c.text, c.byID)
		}
	}
}

func TestNeedleExact(t *testing.T) {
	nd := node{name: "  Speichern  ", autoID: "SaveButton"}
	cases := []struct {
		arg  string
		want bool
	}{
		{"speichern", true},
		{"Speichern", true},
		{"speich", false}, // exact, not a prefix
		{"id:SaveButton", true},
		{"id:savebutton", true},
		{"id:Speichern", false}, // the id form does not look at the name
		{"id:Sav", false},
	}
	for _, c := range cases {
		if got := parseNeedle(c.arg).exact(nd); got != c.want {
			t.Errorf("%q exact on %+v = %v, want %v", c.arg, nd, got, c.want)
		}
	}
}

func TestNeedleContains(t *testing.T) {
	nd := node{name: "1-Seiteninhalt", autoID: "DocumentBody"}
	cases := []struct {
		arg  string
		want bool
	}{
		{"seiten", true},
		{"SEITEN", true},
		{"1-", true},
		{"2-", false},
		{"id:DocumentBody", true},
		{"id:Document", false}, // an id is a key, not a text to search in
	}
	for _, c := range cases {
		if got := parseNeedle(c.arg).contains(nd); got != c.want {
			t.Errorf("%q contains on %+v = %v, want %v", c.arg, nd, got, c.want)
		}
	}
	if parseNeedle("").contains(node{name: ""}) {
		t.Error("an empty needle matched an element without a name")
	}
}

func TestParseWindowScope(t *testing.T) {
	cases := []struct {
		in    string
		title string
		pid   int32
	}{
		{"Outlook", "outlook", -1},
		{"  Notepad  ", "notepad", -1},
		{"pid:42", "", 42},
		{"PID:42", "", 42},
		{" pid: 42", "", 42}, // a space after the colon is forgiven
		{"pid:abc", "pid:abc", -1},
		{"", "", -1},
	}
	for _, c := range cases {
		got := parseWindowScope(c.in)
		if got.titlePart != c.title || got.pid != c.pid {
			t.Errorf("parseWindowScope(%q) = {%q pid=%d}, want {%q pid=%d}",
				c.in, got.titlePart, got.pid, c.title, c.pid)
		}
	}
}

func TestVerdictExitCodes(t *testing.T) {
	cases := []struct {
		v       verdict
		want    int
		deliver bool
		retry   bool
	}{
		{notDelivered, 3, false, true},
		{deliveredUnverified, 4, true, true},
		{deliveredVerified, 0, true, false},
		{deliveredUnobserved, 4, true, true},
		{verdict(99), 1, true, true}, // unknown is an error, never a pass
	}
	for _, c := range cases {
		if got := c.v.exitCode(); got != c.want {
			t.Errorf("%v.exitCode() = %d, want %d", c.v, got, c.want)
		}
		if got := c.v.delivered(); got != c.deliver {
			t.Errorf("%v.delivered() = %v, want %v", c.v, got, c.deliver)
		}
		if got := c.v.retrySafe(); got != c.retry {
			t.Errorf("%v.retrySafe() = %v, want %v", c.v, got, c.retry)
		}
	}
	if exitNotFound != 5 {
		t.Fatalf("exitNotFound = %d, want 5: 3 means refused, 5 means absent", exitNotFound)
	}
	for _, v := range []verdict{notDelivered, deliveredUnverified, deliveredVerified, deliveredUnobserved} {
		if v.delivered() != (v.exitCode() != 3) {
			t.Errorf("%v: delivered and exit 3 disagree", v)
		}
	}
}

func TestVerdictJSON(t *testing.T) {
	cases := map[verdict]string{
		notDelivered:        `"not delivered"`,
		deliveredUnverified: `"delivered, unverified"`,
		deliveredVerified:   `"delivered, verified"`,
		deliveredUnobserved: `"delivered, unobserved"`,
	}
	for v, want := range cases {
		got, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("Marshal(%v): %v", v, err)
		}
		if string(got) != want {
			t.Errorf("Marshal(%v) = %s, want %s", v, got, want)
		}
	}
	if s := verdict(99).String(); s != "unknown" {
		t.Errorf("verdict(99).String() = %q, want \"unknown\"", s)
	}
}

func TestPercentile(t *testing.T) {
	values := make([]int64, 100)
	for i := range values {
		values[i] = int64(i + 1)
	}
	cases := []struct {
		p    int
		want int64
	}{
		{1, 1}, {50, 50}, {95, 95}, {99, 99}, {100, 100},
	}
	for _, c := range cases {
		if got := percentile(values, c.p); got != c.want {
			t.Errorf("percentile(1..100, %d) = %d, want %d", c.p, got, c.want)
		}
	}
	if got := percentile(nil, 50); got != 0 {
		t.Errorf("percentile(nil, 50) = %d, want 0", got)
	}
	if got := percentile([]int64{7}, 95); got != 7 {
		t.Errorf("percentile([7], 95) = %d, want 7", got)
	}
	// Small slices are where the rounding rule shows; a plain p*n/100 would
	// answer the first element here.
	three := []int64{10, 20, 30}
	if got := percentile(three, 50); got != 20 {
		t.Errorf("percentile([10 20 30], 50) = %d, want 20", got)
	}
	if got := percentile(three, 95); got != 30 {
		t.Errorf("percentile([10 20 30], 95) = %d, want 30", got)
	}
	if got := percentile(three, 1); got != 10 {
		t.Errorf("percentile([10 20 30], 1) = %d, want 10", got)
	}
	// The result is always one of the samples, and p50 never exceeds p95.
	for n := 1; n <= 40; n++ {
		s := make([]int64, n)
		for i := range s {
			s[i] = int64(i * 3)
		}
		p50, p95 := percentile(s, 50), percentile(s, 95)
		if p50 > p95 {
			t.Errorf("n=%d: p50 %d > p95 %d", n, p50, p95)
		}
		if p50 < s[0] || p95 > s[n-1] {
			t.Errorf("n=%d: p50=%d p95=%d outside [%d,%d]", n, p50, p95, s[0], s[n-1])
		}
	}
}

func TestLatencySummary(t *testing.T) {
	if got := latencySummary(nil, ""); got != "latency: no rounds" {
		t.Errorf("empty summary = %q", got)
	}
	samples := []latencySample{
		{Time: "t1", MS: 10},
		{Time: "t2", MS: 30},
		{Time: "t3", MS: 20, Error: "no window"},
	}
	got := latencySummary(samples, "out.jsonl")
	for _, want := range []string{"rounds=3", "p50=20ms", "p95=30ms", "max=30ms", "max_at=t2",
		"rounds_without_window=1", "out=out.jsonl"} {
		if !strings.Contains(got, want) {
			t.Errorf("summary %q misses %q", got, want)
		}
	}
	// A round without a window still counts; its time goes into the percentiles.
	if strings.Contains(latencySummary([]latencySample{{MS: 5}}, ""), "max_at=") {
		t.Error("max_at printed although no sample carried a time")
	}
}

func TestIsDefaultByName(t *testing.T) {
	yes := []string{"OK", "ok", "  Ja  ", "yes", "YES", "Übernehmen", "anwenden"}
	for _, name := range yes {
		if ok, how := isDefaultByName(name); !ok || how != "name" {
			t.Errorf("%q: got %v/%q, want true/\"name\"", name, ok, how)
		}
	}
	no := []string{"Abbrechen", "okay", "nein", "no", "", "  "}
	for _, name := range no {
		if ok, how := isDefaultByName(name); ok || how != "" {
			t.Errorf("%q: got %v/%q, want false/\"\"", name, ok, how)
		}
	}
}

func TestTypedValue(t *testing.T) {
	cases := []struct {
		in   string
		want any
	}{
		{"42", 42.0},
		{" 42 ", 42.0},
		{"0042", 42.0},
		{"-1.5e3", -1500.0},
		{"1,5", "1,5"}, // German decimal comma stays text; Excel decides the locale
		{"abc", "abc"},
		{"", ""},
		{"NaN", "NaN"}, // Excel cannot hold NaN and would show #NUM!
		{"Inf", "Inf"}, // same for infinity
		{"-Inf", "-Inf"},
		{"1e999", "1e999"}, // out of range, not a number Excel can take
	}
	for _, c := range cases {
		got := typedValue(c.in)
		switch want := c.want.(type) {
		case float64:
			f, ok := got.(float64)
			if !ok || f != want {
				t.Errorf("typedValue(%q) = %#v, want %v", c.in, got, want)
			}
		case string:
			s, ok := got.(string)
			if !ok || s != want {
				t.Errorf("typedValue(%q) = %#v, want %q", c.in, got, want)
			}
		}
	}
	if f, ok := typedValue("42").(float64); ok && math.IsNaN(f) {
		t.Error("typedValue turned 42 into NaN")
	}
}

func TestSplitLines(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"a\r\nb\r\nc", []string{"a", "b", "c"}},
		{"a\nb", []string{"a", "b"}},
		{"a\rb", []string{"a", "b"}},
		{"a\r\n\r\nb", []string{"a", "", "b"}},
		{"a\n", []string{"a", ""}},
		{"", []string{""}},
		{"no break", []string{"no break"}},
	}
	for _, c := range cases {
		got := splitLines(c.in, 100)
		if len(got) != len(c.want) {
			t.Errorf("splitLines(%q) = %q, want %q", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("splitLines(%q)[%d] = %q, want %q", c.in, i, got[i], c.want[i])
			}
		}
	}
	got := splitLines("1\n2\n3\n4\n5", 2)
	want := []string{"1", "2", "... 3 more lines"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("splitLines truncation = %q, want %q", got, want)
	}
}

func TestIndent(t *testing.T) {
	if got := indent(0); got != "" {
		t.Errorf("indent(0) = %q", got)
	}
	if got := indent(3); got != "      " {
		t.Errorf("indent(3) = %q, want six spaces", got)
	}
}

func TestRowsAligned(t *testing.T) {
	// Two columns, rows 8 pixels apart: still one table row.
	aligned := []positioned{{top: 10, left: 0, right: 40}, {top: 18, left: 100, right: 140}}
	if !rowsAligned([][]int{{0}, {1}}, aligned) {
		t.Error("rows 8 pixels apart were not taken as one row")
	}
	// 9 pixels apart is the first distance that is no longer the same row.
	off := []positioned{{top: 10, left: 0, right: 40}, {top: 19, left: 100, right: 140}}
	if rowsAligned([][]int{{0}, {1}}, off) {
		t.Error("rows 9 pixels apart were still taken as one row")
	}
	// Majority rule: two matching rows of three are enough, one is not.
	mixed := []positioned{
		{top: 10, left: 0}, {top: 50, left: 0}, {top: 90, left: 0},
		{top: 10, left: 100}, {top: 50, left: 100}, {top: 200, left: 100}, {top: 300, left: 100},
	}
	if !rowsAligned([][]int{{0, 1, 2}, {3, 4, 5}}, mixed) {
		t.Error("two matching rows of three were not enough")
	}
	if rowsAligned([][]int{{0, 1, 2}, {3, 5, 6}}, mixed) {
		t.Error("one matching row of three was enough")
	}
	if rowsAligned([][]int{{0}}, mixed) {
		t.Error("one column alone cannot be a table")
	}
}

func TestControlTypes(t *testing.T) {
	if len(controlTypes) != 39 {
		t.Fatalf("controlTypes has %d entries, want 39", len(controlTypes))
	}
	seen := map[string]int32{}
	for code := int32(50000); code <= 50038; code++ {
		name, ok := controlTypes[code]
		if !ok {
			t.Errorf("control type %d is missing", code)
			continue
		}
		if prev, dup := seen[name]; dup {
			t.Errorf("%q is used for %d and %d", name, prev, code)
		}
		seen[name] = code
	}
	// The two names a reader meets most must say what they say in the tree.
	if controlTypes[50000] != "Button" || controlTypes[50030] != "Document" {
		t.Errorf("Button/Document names moved: %q %q", controlTypes[50000], controlTypes[50030])
	}
}

func TestNodeLine(t *testing.T) {
	cases := []struct {
		n    node
		want string
	}{
		{node{kind: "Button"}, "Button"},
		{node{kind: "Button", name: "OK"}, `Button "OK"`},
		{node{kind: "Edit", name: "a\nb"}, `Edit "a\nb"`},
		{node{kind: "Edit", autoID: "Body"}, "Edit [id=Body]"},
		{node{kind: "Pane", class: "Chrome_WidgetWin_1"}, "Pane {Chrome_WidgetWin_1}"},
		{node{kind: "Button", name: "X", autoID: "Y", class: "Z", offscreen: true},
			`Button "X" [id=Y] {Z} (offscreen)`},
	}
	for _, c := range cases {
		if got := c.n.line(); got != c.want {
			t.Errorf("line() = %q, want %q", got, c.want)
		}
	}
}

// FuzzParseNeedle holds the parser to its own definition: lower case, trimmed,
// and the id: prefix taken off exactly once.
func FuzzParseNeedle(f *testing.F) {
	for _, s := range []string{"", "Body", " id:Body ", "ID:x", "id:", "id:id:y", " äÖÜ "} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := parseNeedle(s)
		base := strings.ToLower(strings.TrimSpace(s))
		rest, hadPrefix := strings.CutPrefix(base, "id:")
		if n.byID != hadPrefix {
			t.Fatalf("parseNeedle(%q).byID = %v, want %v", s, n.byID, hadPrefix)
		}
		want := base
		if hadPrefix {
			want = rest
		}
		if n.text != want {
			t.Fatalf("parseNeedle(%q).text = %q, want %q", s, n.text, want)
		}
	})
}

// FuzzSplitLines: no piece carries a line break, and the pieces put back
// together are the input with every break normalised to \n.
func FuzzSplitLines(f *testing.F) {
	for _, s := range []string{"", "a", "a\nb", "a\r\nb", "a\rb", "\r\n", "a\n\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		parts := splitLines(s, 1<<20)
		for i, p := range parts {
			if strings.ContainsAny(p, "\r\n") {
				t.Fatalf("part %d of %q carries a line break: %q", i, s, p)
			}
		}
		norm := strings.ReplaceAll(s, "\r\n", "\n")
		norm = strings.ReplaceAll(norm, "\r", "\n")
		if got := strings.Join(parts, "\n"); got != norm {
			t.Fatalf("splitLines(%q) joined = %q, want %q", s, got, norm)
		}
	})
}
