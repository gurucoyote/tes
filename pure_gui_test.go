package main

import (
	"strings"
	"testing"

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

func TestCRLF(t *testing.T) {
	if got := crlf("a\nb\r\nc"); got != "a\r\nb\r\nc" {
		t.Errorf("got %q", got)
	}
}
