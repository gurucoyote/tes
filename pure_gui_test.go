package main

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dop251/goja"
)

// buildSpec runs a gui script up to the point where the window would be built.
func buildSpec(t *testing.T, src string) (*guiSpec, string) {
	t.Helper()
	vm := goja.New()
	var root *guiSpec
	registerGUIAPI(vm, &root)
	_, err := vm.RunScript("probe.js", src)
	if err != nil {
		return root, scriptErrorText(err)
	}
	return root, ""
}

func TestGUILayoutFollowsTheElement(t *testing.T) {
	root, msg := buildSpec(t, `window({children: [
		hbox(label({text: "a"})), hbox({children: []}), grid({gridColumns: 3}), vbox(),
		vbox({layout: "hbox"}), hbox({layout: "grid"})]})`)
	if msg != "" {
		t.Fatal(msg)
	}
	want := []string{"hbox", "hbox", "grid", "", "hbox", "grid"}
	for i, child := range root.children {
		if child.layout != want[i] {
			t.Errorf("child %d %s: layout %q, want %q", i, child.kind, child.layout, want[i])
		}
	}
}

func TestGUIScriptMistakesAreRefused(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"misspelt option", "window({\n children: [lineEdit({\nreadonly: true})]})", `unknown option "readonly"`},
		{"position", "window({\n children: [lineEdit({\nreadonly: true})]})", "probe.js:2"},
		{"text instead of options", `window({children: [label("Name")]})`, "expected an object"},
		{"list instead of options", `vbox([label()])`, "expected an object"},
		{"called instead of passed", `function save() { return 1 }; pushButton({onClick: save()})`, "onClick must be a function"},
		{"row without cells", `table({rows: ["a", "b"]})`, "row 0 is not a list"},
		{"items as text", `listBox({items: "a"})`, "items must be a list"},
		{"node as text", `tree({nodes: ["a"]})`, "a node must be an object"},
		{"node option", `tree({nodes: [{name: "a"}]})`, `unknown option "name"`},
		{"unknown layout", `vbox({layout: "row"})`, `unknown layout "row"`},
		{"selection behind the end", `comboBox({items: ["a"], selected: 1})`, "selected is 1"},
		{"menu option", `window({menu: [{txt: "Datei"}]})`, `unknown option "txt"`},
		{"menu as text", `window({menu: ["Datei"]})`, "expected an object"},
		{"status option", `window({statusBar: [{txt: "x"}]})`, `unknown option "txt"`},
		{"tray callback", `window({tray: {onClick: 1}})`, "onClick must be a function"},
		{"same name twice", `window(vbox(lineEdit({name: "a"})), textEdit({name: "a"}))`, `two elements are named "a"`},
		{"two windows", `window(); window()`, "only once"},
		{"children of a button", `pushButton({text: "a"}, label())`, "takes no children"},
	}
	for _, c := range cases {
		if _, msg := buildSpec(t, c.src); !strings.Contains(msg, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", c.name, msg, c.want)
		}
	}
}

func TestGUIListOptions(t *testing.T) {
	root, msg := buildSpec(t, `window(listBox({items: ["a", "b"], multiple: true, onActivated: () => 1}), listBox({items: ["a"]}))`)
	if msg != "" {
		t.Fatal(msg)
	}
	if box := root.children[0]; !box.multiple || box.events["activated"] == nil {
		t.Errorf("multiple and onActivated were not taken: %+v", box)
	}
	if root.children[1].multiple {
		t.Error("a list allows several entries without being asked")
	}
	if _, unused := optionFault("comboBox", "multiple"); !unused {
		t.Error("comboBox.multiple has no effect and is not reported")
	}
}

func TestGUIChange(t *testing.T) {
	vm := goja.New()
	list := &guiSpec{kind: "listBox", items: []string{"a", "b"}, selected: 1}
	table := &guiSpec{kind: "table", rows: [][]string{{"alt"}}}
	change := func(s *guiSpec, src string) (next guiSpec, msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = fmt.Sprint(r)
			}
		}()
		v, err := vm.RunString("(" + src + ")")
		if err != nil {
			t.Fatal(err)
		}
		next, _, err = readChange(vm, s, v)
		if err != nil {
			msg = err.Error()
		}
		return next, msg
	}
	if next, msg := change(list, `{items: ["x", 2]}`); msg != "" || strings.Join(next.items, ",") != "x,2" || next.selected != -1 {
		t.Errorf("new items: %+v %s", next, msg)
	}
	if next, msg := change(list, `{selected: 0}`); msg != "" || next.selected != 0 || len(next.items) != 2 {
		t.Errorf("new selection: %+v %s", next, msg)
	}
	if next, msg := change(table, `{rows: [[1, null]]}`); msg != "" || strings.Join(next.rows[0], "|") != "1|" {
		t.Errorf("new rows: %+v %s", next, msg)
	}
	for _, c := range []struct {
		spec      *guiSpec
		src, want string
	}{
		{list, `{selected: 2}`, "selected is 2"},
		{list, `{items: ["x"], selected: 1}`, "there are 1 items"},
		{list, `{text: "x"}`, `cannot change "text"`},
		{table, `{rows: ["x"]}`, "row 0 is not a list"},
		{table, `"x"`, "expected an object"},
	} {
		if _, msg := change(c.spec, c.src); !strings.Contains(msg, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", c.src, msg, c.want)
		}
	}
	if strings.Join(list.items, "") != "ab" || list.selected != 1 {
		t.Errorf("the spec of the open window changed: %+v", list)
	}
	for kind, options := range changeOptions {
		for _, key := range strings.Fields(options) {
			if !takesOption(kind, key) || !takesOption(kind, "name") {
				t.Errorf("%s.%s can be changed but not given", kind, key)
			}
		}
	}
}

func TestGUIUnusedOption(t *testing.T) {
	if unknown, unused := optionFault("label", "checked"); unknown || !unused {
		t.Errorf("label.checked: unknown=%v unused=%v, want only unused", unknown, unused)
	}
	if unknown, unused := optionFault("checkBox", "checked"); unknown || unused {
		t.Errorf("checkBox.checked: unknown=%v unused=%v, want neither", unknown, unused)
	}
}

func TestGUIValues(t *testing.T) {
	root, msg := buildSpec(t, `window({statusBar: {text: "einer"}, menu: {text: "Datei"}}, 
		table({rows: [[1500000.5, null, undefined, true, "a\0b"]]}),
		comboBox(), listBox({items: []}), comboBox({items: ["a"]}), comboBox({items: ["a"], selected: -1}),
		vbox({children: label({text: "allein"})}))`)
	if msg != "" {
		t.Fatal(msg)
	}
	if got := strings.Join(root.children[0].rows[0], "|"); got != "1500000.5|||true|ab" {
		t.Errorf("cells: %q", got)
	}
	for i, want := range []int{-1, -1, 0, -1} {
		if got := root.children[1+i].selected; got != want {
			t.Errorf("list %d: selected %d, want %d", i, got, want)
		}
	}
	if len(root.children[5].children) != 1 || len(root.statusItems) != 1 || len(root.menu) != 1 {
		t.Errorf("single values were not taken: %+v", root)
	}
}

func TestGUIValueFieldNames(t *testing.T) {
	vm := goja.New()
	var root *guiSpec
	registerGUIAPI(vm, &root)
	vm.Set("v", struct {
		Row   int      `json:"row"`
		Cells []string `json:"cells,omitempty"`
	}{2, []string{"a"}})
	got, err := vm.RunString(`v.row + "/" + v.cells[0]`)
	if err != nil || got.String() != "2/a" {
		t.Errorf("got %v %v, want 2/a", got, err)
	}
}

func TestWindowQueueKeepsEarlyWork(t *testing.T) {
	var q windowQueue
	var got []string
	q.do(func() { got = append(got, "early") })
	if len(got) != 0 {
		t.Fatal("ran before the window existed")
	}
	q.open(func(f func()) { f() })
	q.do(func() { got = append(got, "late") })
	if strings.Join(got, ",") != "early,late" {
		t.Errorf("got %v", got)
	}
}

func TestTickInterval(t *testing.T) {
	for _, ms := range []int64{0, 19, -5, math.MaxInt64, 1e15} {
		if d, err := tickInterval(ms); err == nil {
			t.Errorf("%d ms was taken as %s", ms, d)
		}
	}
	if d, err := tickInterval(500); err != nil || d != 500*time.Millisecond {
		t.Errorf("500 ms: %s %v", d, err)
	}
}

// Two ticks with the same interval fire together. Neither may take the turn of
// the other, and only a run that is still going counts as skipped.
func TestTicksDoNotStarveEachOther(t *testing.T) {
	ui := make(chan func(), 100)
	stop := make(chan struct{})
	var a, b, skips, slow atomic.Int32
	post := func(f func()) { ui <- f }
	count := func(n *atomic.Int32) func(time.Duration) { return func(time.Duration) { n.Add(1) } }
	go runTick(20*time.Millisecond, stop, post, func() { a.Add(1); time.Sleep(3 * time.Millisecond) }, count(&skips), count(&slow))
	go runTick(20*time.Millisecond, stop, post, func() { b.Add(1); time.Sleep(3 * time.Millisecond) }, count(&skips), count(&slow))
	end := time.After(600 * time.Millisecond)
	for done := false; !done; {
		select {
		case f := <-ui:
			f()
		case <-end:
			done = true
		}
	}
	close(stop)
	if a.Load() < 10 || b.Load() < 10 {
		t.Errorf("runs: %d and %d, want both near 30", a.Load(), b.Load())
	}
}

func TestSlowTickIsSkippedAndReported(t *testing.T) {
	stop := make(chan struct{})
	ui := make(chan func(), 100)
	var skips, slow, runs atomic.Int32
	go runTick(20*time.Millisecond, stop, func(f func()) { ui <- f },
		func() { runs.Add(1); time.Sleep(110 * time.Millisecond) },
		func(time.Duration) { skips.Add(1) }, func(time.Duration) { slow.Add(1) })
	(<-ui)()
	close(stop)
	if len(ui) > 1 || skips.Load() == 0 || slow.Load() != 1 {
		t.Errorf("waiting %d, skipped %d, slow %d; want at most 1, some, 1", len(ui), skips.Load(), slow.Load())
	}
}

func TestGUIPayloadKeepsValues(t *testing.T) {
	vm := goja.New()
	values := map[string]any{"pfad": "C:\\Temp"}
	bad, _ := vm.RunString(`({ok: 0/0})`)
	enc, err := guiPayload(values, bad, map[string]int{"scriptErrors": 2, "skippedTicks": 0})
	if err == nil || string(enc) != `{"scriptErrors":2,"values":{"pfad":"C:\\Temp"}}` {
		t.Errorf("got %s, error %v", enc, err)
	}
	good, _ := vm.RunString(`({knopf: "OK"})`)
	enc, err = guiPayload(values, good, nil)
	if err != nil || string(enc) != `{"result":{"knopf":"OK"},"values":{"pfad":"C:\\Temp"}}` {
		t.Errorf("got %s, error %v", enc, err)
	}
}

func TestCRLF(t *testing.T) {
	if got := crlf("a\nb\r\nc"); got != "a\r\nb\r\nc" {
		t.Errorf("got %q", got)
	}
}
