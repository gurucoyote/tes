package main

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func TestOrderIndices(t *testing.T) {
	at := func(left, top int32) positioned { return positioned{top: top, left: left, right: left + 100} }
	cases := []struct {
		name string
		p    []positioned
		want []int
	}{
		{"two staggered columns are read one after the other",
			[]positioned{at(300, 50), at(300, 94), at(0, 20), at(0, 64)}, []int{2, 3, 0, 1}},
		{"a lone button beside two columns is still read",
			[]positioned{at(0, 20), at(0, 64), at(300, 50), at(300, 94), at(600, 200)}, []int{0, 1, 2, 3, 4}},
		{"a row above the primary monitor comes before the one that crosses its edge",
			[]positioned{at(0, 30), at(0, -5), at(0, -40)}, []int{2, 1, 0}},
		{"a label left of the primary monitor comes before its field",
			[]positioned{at(20, 10), at(-120, 12)}, []int{1, 0}},
	}
	for _, c := range cases {
		if got := orderIndices(c.p); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// Whatever the layout, the order is a permutation: reading order must never
// lose or repeat an element.
func FuzzOrderIndicesPermutation(f *testing.F) {
	f.Add([]byte{0, 20, 0, 64, 30, 50, 30, 94, 60, 200})
	f.Fuzz(func(t *testing.T, b []byte) {
		var p []positioned
		for i := 0; i+1 < len(b); i += 2 {
			left := int32(b[i])*10 - 1000
			p = append(p, positioned{top: int32(b[i+1])*4 - 400, left: left, right: left + 80})
		}
		got := orderIndices(p)
		slices.Sort(got)
		if len(got) != len(p) {
			t.Fatalf("%d of %d elements left in %v", len(got), len(p), p)
		}
		for i, v := range got {
			if i != v {
				t.Fatalf("not a permutation: %v", got)
			}
		}
	})
}

func TestReadPositionals(t *testing.T) {
	cases := []struct {
		args           []string
		picked         bool
		title          string
		depth, seconds int
		fails          bool
	}{
		{args: []string{"Notepad"}, title: "Notepad", depth: 8, seconds: 20},
		{args: []string{"Notepad", "6", "25"}, title: "Notepad", depth: 6, seconds: 25},
		{args: []string{"6", "25"}, title: "6", depth: 25, seconds: 20},
		// README: "tes read --pick 4 6 30" is window 4, depth 6, 30 seconds.
		{args: []string{"6", "30"}, picked: true, depth: 6, seconds: 30},
		{args: []string{"6"}, picked: true, depth: 6, seconds: 20},
		{picked: true, depth: 8, seconds: 20},
		{args: []string{"Notepad"}, picked: true, fails: true},
		{args: []string{"Document", "one", "2"}, fails: true},
		{args: []string{"Notepad", "6", "25", "7"}, fails: true},
		{args: []string{" "}, fails: true},
		{fails: true},
	}
	for _, c := range cases {
		title, depth, seconds, err := readPositionals(c.args, c.picked, 8, 20)
		if c.fails {
			if exitCodeFor(err, true) != 2 {
				t.Errorf("%q picked=%v: err %v, want a usage error", c.args, c.picked, err)
			}
			continue
		}
		if err != nil || title != c.title || depth != c.depth || seconds != c.seconds {
			t.Errorf("%q picked=%v = %q %d %d %v, want %q %d %d", c.args, c.picked,
				title, depth, seconds, err, c.title, c.depth, c.seconds)
		}
	}
}

func TestExitCodeFor(t *testing.T) {
	missing := &exitError{errors.New("no window"), exitNotFound}
	cases := []struct {
		err     error
		started bool
		want    int
	}{
		{nil, true, 0},
		{errors.New("unknown flag: --x"), false, 2},
		{errors.New("COM failed"), true, 1},
		{missing, true, 5},
		{fmt.Errorf("read: %w", missing), true, 5},
	}
	for _, c := range cases {
		if got := exitCodeFor(c.err, c.started); got != c.want {
			t.Errorf("exitCodeFor(%v, %v) = %d, want %d", c.err, c.started, got, c.want)
		}
	}
}

// A scope that names nothing must not turn into "everywhere": an action behind
// it counts as bound to a window.
func TestWindowScopeNames(t *testing.T) {
	for _, in := range []string{"pid:-1", "pid:0", "pid:4294967295", "pid:99999999999"} {
		if s := parseWindowScope(in); s.pid != -1 || s.titlePart == "" {
			t.Errorf("parseWindowScope(%q) = %+v, puts every window in scope", in, s)
		}
	}
	w := node{name: "a.txt - Editor", class: "Notepad", pid: 1234}
	for in, want := range map[string]bool{
		"a.txt": true, "EDITOR": true, "notepad": true, "np.exe": true,
		"window": false, "pid=": false, "[3]": false, "1234": false, "b.txt": false,
	} {
		if got := parseWindowScope(in).names(w, "np.exe"); got != want {
			t.Errorf("--in %q names %+v: %v, want %v", in, w, got, want)
		}
	}
	if parseNeedle("id:").exact(node{name: "OK"}) {
		t.Error(`"id:" hit an element without an AutomationId`)
	}
}

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{
		"Grüße 👩‍💻\tx":       "Grüße 👩‍💻\tx",
		"a\r\nb":             "a  b",
		"\x1b]0;owned\x07ok": " ]0;owned ok",
		"\u009b2Jx":          " 2Jx",
		"a\u2028b\x00":       "a b ",
	} {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCameForward(t *testing.T) {
	target := [2]uint32{7, 8}
	for _, c := range []struct {
		name        string
		before, now uintptr
		pid         uint32
		want        bool
	}{
		{"target raised", 1, 2, 7, true},
		{"frame of a store app raised", 1, 2, 8, true},
		{"user switched to another program", 1, 3, 9, false},
		{"nothing changed", 1, 1, 7, false},
		{"between two windows", 1, 0, 0, false},
		{"unknown before", 0, 2, 7, false},
	} {
		if got := cameForward(c.before, c.now, c.pid, target); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if cameForward(1, 2, 0, [2]uint32{}) {
		t.Error("a window without a process counts as the target")
	}
}
