package main

// The script side of tes gui: a small object tree in JavaScript, read into
// guiSpec values. Nothing here knows about walk; gui_build.go turns the spec
// into widgets. Keeping the two apart means the script rules (what a key is
// called, what types it takes) can be read without the Win32 noise, and it lets
// them be tested on any host: this file carries no build tag.

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/dop251/goja"
)

// guiSpec is one element of the window tree the script describes.
type guiSpec struct {
	kind string

	text  string
	title string
	name  string

	items   []string
	columns []string
	rows    [][]string
	nodes   []*treeSpec

	children []*guiSpec

	checked  bool
	selected int
	width    int
	height   int
	vertical bool
	readOnly bool
	password bool
	disabled bool
	multiple bool

	// layout is vbox (default), hbox or grid; gridColumns is used by grid.
	layout      string
	gridColumns int

	menu        []menuItemSpec
	toolbar     []menuItemSpec
	statusItems []statusItemSpec
	tray        *traySpec

	// events holds the script callbacks by event name, e.g. "click".
	events map[string]goja.Callable
}

// menuItemSpec is one entry of a menu or the toolbar: a point, a submenu or a
// separator.
type menuItemSpec struct {
	text      string
	shortcut  string
	separator bool
	checkable bool
	checked   bool
	disabled  bool
	items     []menuItemSpec
	onClick   goja.Callable
}

// statusItemSpec is one section of the status bar.
type statusItemSpec struct {
	text    string
	tooltip string
	width   int
	onClick goja.Callable
}

// traySpec is the icon next to the clock.
type traySpec struct {
	tooltip string
	text    string
	onClick goja.Callable
}

// treeSpec is a node of a tree primitive. It is deliberately not a guiSpec:
// tree nodes have text, children and nothing else.
type treeSpec struct {
	text     string
	children []*treeSpec
}

// elementOptions names the options every element acts on. A name that no
// element knows is refused; a name that only other elements know is reported.
// Both used to be dropped without a word.
var elementOptions = map[string]string{
	"window":      "title width height layout gridColumns menu toolbar statusBar tray children",
	"label":       "text name disabled",
	"lineEdit":    "text name readOnly password disabled onTextChanged",
	"textEdit":    "text name readOnly disabled onTextChanged",
	"pushButton":  "text name disabled onClick",
	"checkBox":    "text name checked disabled onChecked",
	"radioButton": "text name checked disabled onClick",
	"comboBox":    "items name selected disabled onSelected",
	"listBox":     "items name selected multiple disabled onSelected onActivated",
	"table":       "columns rows name disabled onSelected",
	"tree":        "nodes name disabled onSelected",
	"separator":   "vertical",
	"spacer":      "vertical",
	"vbox":        "layout gridColumns disabled children",
	"hbox":        "layout gridColumns disabled children",
	"grid":        "layout gridColumns disabled children",
	"splitter":    "vertical disabled children",
	"groupBox":    "title layout gridColumns disabled children",
	"tabWidget":   "disabled children",
	"tabPage":     "title layout gridColumns disabled children",
}

// changeOptions names what set(name, {...}) can change once the window is open.
var changeOptions = map[string]string{
	"label":       "text disabled",
	"lineEdit":    "text disabled",
	"textEdit":    "text disabled",
	"pushButton":  "text disabled",
	"checkBox":    "text checked disabled",
	"radioButton": "text disabled",
	"comboBox":    "items selected disabled",
	"listBox":     "items selected disabled",
	"table":       "rows disabled",
	"tree":        "disabled",
}

func takesOption(kind, key string) bool {
	return slices.Contains(strings.Fields(elementOptions[kind]), key)
}

// optionFault says what is wrong with an option of an element: unknown means
// nobody knows it, unused that this kind of element does nothing with it.
func optionFault(kind, key string) (unknown, unused bool) {
	if takesOption(kind, key) {
		return false, false
	}
	for other := range elementOptions {
		if takesOption(other, key) {
			return false, true
		}
	}
	return true, false
}

// refuse ends the running script call with an error the script can catch.
func refuse(vm *goja.Runtime, format string, args ...any) {
	panic(vm.NewGoError(fmt.Errorf(format, args...)))
}

// optionsObject returns v as an object and refuses everything that is no
// options object, for example a plain text or a list.
func optionsObject(vm *goja.Runtime, what string, v goja.Value) *goja.Object {
	obj, ok := v.(*goja.Object)
	if ok {
		if _, isList := obj.Export().([]any); isList {
			ok = false
		}
	}
	if !ok {
		refuse(vm, "%s: expected an object like {text: \"...\"}, got %v", what, v)
	}
	return obj
}

// knownKeys refuses keys that are not in the list.
func knownKeys(vm *goja.Runtime, what string, obj *goja.Object, known string) {
	for _, key := range obj.Keys() {
		if !slices.Contains(strings.Fields(known), key) {
			refuse(vm, "%s: unknown option %q (known: %s)", what, key, known)
		}
	}
}

// scriptErrorText keeps the call stack of a script error. Error() alone names
// the Go function that refused a value, not the line of the script.
func scriptErrorText(err error) string {
	var ex *goja.Exception
	if errors.As(err, &ex) {
		return strings.TrimSpace(ex.String())
	}
	return err.Error()
}

// newSpec sets the layout the element is named after.
func newSpec(kind string) *guiSpec {
	s := &guiSpec{kind: kind, events: map[string]goja.Callable{}}
	switch kind {
	case "hbox", "grid":
		s.layout = kind
	case "comboBox", "listBox":
		s.selected = -1
	}
	return s
}

// readSpec fills a spec from the object the script passed.
func readSpec(vm *goja.Runtime, kind string, v goja.Value) (*guiSpec, error) {
	s := newSpec(kind)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return s, nil
	}
	obj := optionsObject(vm, kind, v)
	for _, key := range obj.Keys() {
		unknown, unused := optionFault(kind, key)
		if unknown {
			return nil, fmt.Errorf("%s: unknown option %q (known: %s)", kind, key, elementOptions[kind])
		}
		if unused {
			fmt.Fprintf(os.Stderr, "gui: %s: option %q has no effect here\n", kind, key)
		}
	}

	s.text = optString(obj, "text")
	s.title = optString(obj, "title")
	s.name = optString(obj, "name")
	if layout := optString(obj, "layout"); layout != "" {
		if layout != "vbox" && layout != "hbox" && layout != "grid" {
			return nil, fmt.Errorf("%s: unknown layout %q (known: vbox, hbox, grid)", kind, layout)
		}
		s.layout = layout
	}
	s.checked = optBool(obj, "checked")
	s.selected = optInt(obj, "selected")
	s.width = optInt(obj, "width")
	s.height = optInt(obj, "height")
	s.vertical = optBool(obj, "vertical")
	s.readOnly = optBool(obj, "readOnly")
	s.password = optBool(obj, "password")
	s.disabled = optBool(obj, "disabled")
	s.multiple = optBool(obj, "multiple")
	s.gridColumns = optInt(obj, "gridColumns")

	s.menu = readMenuItems(vm, jsProp(obj, "menu"))
	s.toolbar = readMenuItems(vm, jsProp(obj, "toolbar"))
	s.statusItems = readStatusItems(vm, jsProp(obj, "statusBar"))
	s.tray = readTray(vm, jsProp(obj, "tray"))

	s.items = optStrings(vm, obj, "items")
	s.columns = optStrings(vm, obj, "columns")
	if kind == "comboBox" || kind == "listBox" {
		if err := s.checkSelected(); err != nil {
			return nil, err
		}
	}

	var err error
	if s.rows, err = readRows(vm, kind, obj); err != nil {
		return nil, err
	}

	for _, raw := range optList(vm, obj, "nodes") {
		s.nodes = append(s.nodes, readTreeNode(vm, raw))
	}

	// A single element is allowed where a list is expected. Without this the
	// window came up empty and said nothing, which cost a measurement
	// (13.11.2026).
	if ch := jsProp(obj, "children"); ch != nil && !goja.IsUndefined(ch) && !goja.IsNull(ch) {
		if single, ok := ch.Export().(*guiSpec); ok {
			s.children = append(s.children, single)
		}
	}

	if len(s.children) == 0 {
		for _, child := range optList(vm, obj, "children") {
			if spec, ok := child.(*guiSpec); ok {
				s.children = append(s.children, spec)
				continue
			}
			return nil, fmt.Errorf("%s: children must be elements like label(...) or pushButton(...), got %T", kind, child)
		}
	}

	for key, event := range map[string]string{
		"onClick":       "click",
		"onTextChanged": "textChanged",
		"onChecked":     "checked",
		"onSelected":    "selected",
		"onActivated":   "activated",
	} {
		if fn := optFunc(vm, obj, key); fn != nil {
			s.events[event] = fn
		}
	}

	return s, nil
}

// checkSelected refuses a selection outside the items.
func (s *guiSpec) checkSelected() error {
	// Selecting entry 0 of an empty list fails in Windows and would keep the
	// whole window from opening.
	if len(s.items) == 0 && s.selected == 0 {
		s.selected = -1
	}
	if s.selected < -1 || s.selected >= len(s.items) {
		return fmt.Errorf("%s: selected is %d, but there are %d items (-1 selects none)", s.kind, s.selected, len(s.items))
	}
	return nil
}

func readRows(vm *goja.Runtime, kind string, obj *goja.Object) ([][]string, error) {
	var rows [][]string
	for i, raw := range optList(vm, obj, "rows") {
		row, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("%s: row %d is not a list of cells", kind, i)
		}
		rows = append(rows, cellTexts(vm, row))
	}
	return rows, nil
}

// readChange reads what set(name, {...}) asks for: a copy of the element's
// spec with the new values, and which options were given. Nothing is changed
// before everything has been read, so a refused call leaves the window alone.
func readChange(vm *goja.Runtime, s *guiSpec, v goja.Value) (next guiSpec, given map[string]bool, err error) {
	obj := optionsObject(vm, "set", v)
	next, given = *s, map[string]bool{}
	for _, key := range obj.Keys() {
		if !slices.Contains(strings.Fields(changeOptions[s.kind]), key) {
			return next, nil, fmt.Errorf("set: a %s cannot change %q (it can: %s)", s.kind, key, changeOptions[s.kind])
		}
		given[key] = true
	}
	next.text = optString(obj, "text")
	next.checked = optBool(obj, "checked")
	next.disabled = optBool(obj, "disabled")
	if given["items"] {
		next.items, next.selected = optStrings(vm, obj, "items"), -1
	}
	if given["selected"] {
		next.selected = optInt(obj, "selected")
		err = next.checkSelected()
	}
	if given["rows"] && err == nil {
		next.rows, err = readRows(vm, s.kind, obj)
	}
	return next, given, err
}

func readTreeNode(vm *goja.Runtime, v any) *treeSpec {
	raw, ok := v.(map[string]any)
	if !ok {
		refuse(vm, "tree: a node must be an object like {text: \"...\", children: [...]}, got %v", v)
	}
	for key := range raw {
		if key != "text" && key != "children" {
			refuse(vm, "tree: unknown option %q in a node (known: text children)", key)
		}
	}
	node := &treeSpec{text: cellText(vm, raw["text"])}
	if raw["children"] != nil {
		kids, ok := raw["children"].([]any)
		if !ok {
			refuse(vm, "tree: children of node %q must be a list", node.text)
		}
		for _, kid := range kids {
			node.children = append(node.children, readTreeNode(vm, kid))
		}
	}
	return node
}

// cellText is the text a script sees when it prints the value; an empty value
// is an empty cell. fmt would write <nil> and 1.5e+06.
func cellText(vm *goja.Runtime, v any) string {
	if v == nil {
		return ""
	}
	return winText(vm.ToValue(v).String())
}

func cellTexts(vm *goja.Runtime, raw []any) []string {
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		out = append(out, cellText(vm, v))
	}
	return out
}

// winText drops NUL characters. Windows texts end there, and the conversion in
// walk panics on them.
func winText(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// prop returns the property value or undefined. goja's Get returns nil for a
// missing property, which then panics on Export - the bug that killed the
// first run of this file.
func jsProp(obj *goja.Object, key string) goja.Value {
	if obj == nil {
		return goja.Undefined()
	}
	if v := obj.Get(key); v != nil {
		return v
	}
	return goja.Undefined()
}

func optString(obj *goja.Object, key string) string {
	v := jsProp(obj, key)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return ""
	}
	return winText(v.String())
}

// optFunc reads a callback. Something that is no function is an error: a call
// like onClick: save() would otherwise leave a dead button.
func optFunc(vm *goja.Runtime, obj *goja.Object, key string) goja.Callable {
	v := jsProp(obj, key)
	if goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	fn, ok := goja.AssertFunction(v)
	if !ok {
		refuse(vm, "%s must be a function, got %v", key, v)
	}
	return fn
}

func optBool(obj *goja.Object, key string) bool {
	v := jsProp(obj, key)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return false
	}
	return v.ToBoolean()
}

func optInt(obj *goja.Object, key string) int {
	v := jsProp(obj, key)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return 0
	}
	return int(v.ToInteger())
}

// readMenuItems reads an entry list from a script value: either a single
// object or a list of them.
func readMenuItems(vm *goja.Runtime, v goja.Value) []menuItemSpec {
	var items []menuItemSpec
	for _, entry := range oneOrMany(vm, v) {
		items = append(items, readMenuItem(vm, entry))
	}
	return items
}

// oneOrMany returns the entries of a list, or the single value itself.
func oneOrMany(vm *goja.Runtime, v goja.Value) []goja.Value {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	list, isList := v.Export().([]any)
	if !isList {
		return []goja.Value{v}
	}
	obj := v.ToObject(vm)
	entries := make([]goja.Value, 0, len(list))
	for i := range list {
		entries = append(entries, jsProp(obj, strconv.Itoa(i)))
	}
	return entries
}

func readMenuItem(vm *goja.Runtime, v goja.Value) menuItemSpec {
	obj := optionsObject(vm, "menu item", v)
	knownKeys(vm, "menu item", obj, "text shortcut separator checkable checked disabled onClick items")
	return menuItemSpec{
		text:      optString(obj, "text"),
		shortcut:  optString(obj, "shortcut"),
		separator: optBool(obj, "separator"),
		checkable: optBool(obj, "checkable"),
		checked:   optBool(obj, "checked"),
		disabled:  optBool(obj, "disabled"),
		onClick:   optFunc(vm, obj, "onClick"),
		items:     readMenuItems(vm, jsProp(obj, "items")),
	}
}

// readStatusItems takes "statusBar" as one text or as a list of sections.
func readStatusItems(vm *goja.Runtime, v goja.Value) []statusItemSpec {
	var items []statusItemSpec
	for _, section := range oneOrMany(vm, v) {
		if text, isString := section.Export().(string); isString {
			items = append(items, statusItemSpec{text: winText(text)})
			continue
		}
		obj := optionsObject(vm, "statusBar", section)
		knownKeys(vm, "statusBar", obj, "text tooltip width onClick")
		items = append(items, statusItemSpec{
			text:    optString(obj, "text"),
			tooltip: optString(obj, "tooltip"),
			width:   optInt(obj, "width"),
			onClick: optFunc(vm, obj, "onClick"),
		})
	}
	return items
}

func readTray(vm *goja.Runtime, v goja.Value) *traySpec {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	obj := optionsObject(vm, "tray", v)
	knownKeys(vm, "tray", obj, "tooltip text onClick")
	return &traySpec{
		tooltip: optString(obj, "tooltip"),
		text:    optString(obj, "text"),
		onClick: optFunc(vm, obj, "onClick"),
	}
}

// optList reads a list. Anything else is an error, because the element would
// come up empty and say nothing.
func optList(vm *goja.Runtime, obj *goja.Object, key string) []any {
	v := jsProp(obj, key)
	if goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	raw, ok := v.Export().([]any)
	if !ok {
		refuse(vm, "%s must be a list, got %v", key, v)
	}
	return raw
}

func optStrings(vm *goja.Runtime, obj *goja.Object, key string) []string {
	return cellTexts(vm, optList(vm, obj, key))
}

// registerGUIAPI puts the element constructors into the script runtime. Each
// one reads its object argument into a guiSpec and hands it back as an opaque
// value, so scripts can nest them freely.
func registerGUIAPI(vm *goja.Runtime, root **guiSpec) {
	// A script reads value("list").index, as the JSON result spells it; goja
	// would only offer the Go name Index.
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	for kind := range elementOptions {
		vm.Set(kind, func(call goja.FunctionCall) goja.Value {
			// The first argument is the options object - unless it is an
			// element already: vbox(a, b) lists children and has no options.
			// Until 13.11.2026 an element in that place was read as options and
			// dropped without a word, and the window came up empty.
			args := call.Arguments
			var spec *guiSpec
			if len(args) > 0 {
				if _, isElement := args[0].Export().(*guiSpec); !isElement {
					s, err := readSpec(vm, kind, args[0])
					if err != nil {
						panic(vm.NewGoError(err))
					}
					spec = s
					args = args[1:]
				}
			}
			if spec == nil {
				spec = newSpec(kind)
			}
			for _, arg := range args {
				child, ok := arg.Export().(*guiSpec)
				if !ok {
					panic(vm.NewGoError(fmt.Errorf("%s: arguments after the first must be elements, got %s", kind, arg.ExportType())))
				}
				spec.children = append(spec.children, child)
			}
			if len(spec.children) > 0 && !takesOption(kind, "children") {
				refuse(vm, "%s takes no children", kind)
			}
			if kind == "window" {
				if *root != nil {
					refuse(vm, "window(...) may be called only once")
				}
				if name := duplicateName(spec, map[string]bool{}); name != "" {
					refuse(vm, "two elements are named %q; value() could reach only one", name)
				}
				*root = spec
			}
			return vm.ToValue(spec)
		})
	}
}

// duplicateName returns the first element name used twice in the tree.
func duplicateName(s *guiSpec, seen map[string]bool) string {
	if s.name != "" && takesOption(s.kind, "name") {
		if seen[s.name] {
			return s.name
		}
		seen[s.name] = true
	}
	for _, child := range s.children {
		if name := duplicateName(child, seen); name != "" {
			return name
		}
	}
	return ""
}
