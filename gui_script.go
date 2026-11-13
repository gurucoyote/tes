//go:build windows

package main

// The script side of chen gui: a small object tree in JavaScript, read into
// guiSpec values. Nothing here knows about walk; gui_build.go turns the spec
// into widgets. Keeping the two apart means the script rules (what a key is
// called, what types it takes) can be read without the Win32 noise.

import (
	"strconv"
	"fmt"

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

	// layout is vbox (default), hbox or grid; gridColumns is used by grid.
	layout      string
	gridColumns int

	menu        []menuItemSpec
	toolbar     []menuItemSpec
	statusItems []statusItemSpec
	tray        *traySpec

	statusBar string

	// events holds the script callbacks by event name, e.g. "click".
	events map[string]goja.Callable
}

// treeSpec is a node of a tree primitive. It is deliberately not a guiSpec:
// tree nodes have text, children and nothing else.
type treeSpec struct {
	text     string
	children []*treeSpec
}

func newSpec(kind string) *guiSpec {
	return &guiSpec{kind: kind, events: map[string]goja.Callable{}}
}

// readSpec fills a spec from the object the script passed.
func readSpec(vm *goja.Runtime, kind string, v goja.Value) (*guiSpec, error) {
	s := newSpec(kind)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return s, nil
	}
	obj := v.ToObject(vm)
	if obj == nil {
		return nil, fmt.Errorf("%s: expected an object, got %s", kind, v.ExportType())
	}

	s.text = optString(obj, "text")
	s.title = optString(obj, "title")
	s.name = optString(obj, "name")
	s.statusBar = optString(obj, "statusBar")
	s.layout = optString(obj, "layout")
	s.checked = optBool(obj, "checked")
	s.selected = optInt(obj, "selected")
	s.width = optInt(obj, "width")
	s.height = optInt(obj, "height")
	s.vertical = optBool(obj, "vertical")
	s.readOnly = optBool(obj, "readOnly")
	s.password = optBool(obj, "password")
	s.disabled = optBool(obj, "disabled")
	s.gridColumns = optInt(obj, "gridColumns")

	s.menu = readMenuItems(vm, jsProp(obj, "menu"))
	s.toolbar = readMenuItems(vm, jsProp(obj, "toolbar"))
	s.statusItems = readStatusItems(vm, jsProp(obj, "statusBar"))
	s.tray = readTray(vm, jsProp(obj, "tray"))

	s.items = optStrings(obj, "items")
	s.columns = optStrings(obj, "columns")

	if rows, ok := jsProp(obj, "rows").Export().([]interface{}); ok {
		for _, raw := range rows {
			var cells []string
			for _, cell := range raw.([]interface{}) {
				cells = append(cells, fmt.Sprint(cell))
			}
			s.rows = append(s.rows, cells)
		}
	}

	if raw, ok := jsProp(obj, "nodes").Export().([]interface{}); ok {
		for _, n := range raw {
			if node, ok := readTreeNode(vm, n); ok {
				s.nodes = append(s.nodes, node)
			}
		}
	}

	// A single element is allowed where a list is expected. Without this the
	// window came up empty and said nothing, which cost a measurement
	// (13.11.2026).
	if ch := jsProp(obj, "children"); ch != nil && !goja.IsUndefined(ch) && !goja.IsNull(ch) {
		if single, ok := ch.Export().(*guiSpec); ok {
			s.children = append(s.children, single)
		}
	}

	if raw, ok := jsProp(obj, "children").Export().([]interface{}); ok {
		for _, child := range raw {
			if spec, ok := child.(*guiSpec); ok {
				s.children = append(s.children, spec)
				continue
			}
			return nil, fmt.Errorf("%s: children must be elements like label(...) or button(...), got %T", kind, child)
		}
	}

	for key, event := range map[string]string{
		"onClick":       "click",
		"onTextChanged": "textChanged",
		"onChecked":     "checked",
		"onSelected":    "selected",
		"onDblClick":    "dblClick",
	} {
		if v := jsProp(obj, key); v != nil && !goja.IsUndefined(v) {
			if fn, ok := goja.AssertFunction(v); ok {
				s.events[event] = fn
			}
		}
	}

	return s, nil
}

func readTreeNode(vm *goja.Runtime, v interface{}) (*treeSpec, bool) {
	raw, ok := v.(map[string]interface{})
	if !ok {
		return nil, false
	}
	node := &treeSpec{text: fmt.Sprint(raw["text"])}
	if kids, ok := raw["children"].([]interface{}); ok {
		for _, kid := range kids {
			if child, ok := readTreeNode(vm, kid); ok {
				node.children = append(node.children, child)
			}
		}
	}
	return node, true
}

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
	return v.String()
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
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	obj := v.ToObject(vm)
	if obj == nil {
		return nil
	}
	if length := jsProp(obj, "length"); !goja.IsUndefined(length) && length != nil {
		count := int(length.ToInteger())
		items := make([]menuItemSpec, 0, count)
		for i := 0; i < count; i++ {
			items = append(items, readMenuItem(vm, obj.Get(strconv.Itoa(i))))
		}
		return items
	}
	return []menuItemSpec{readMenuItem(vm, v)}
}

func readMenuItem(vm *goja.Runtime, v goja.Value) menuItemSpec {
	obj := v.ToObject(vm)
	item := menuItemSpec{
		text:      optString(obj, "text"),
		shortcut:  optString(obj, "shortcut"),
		separator: optBool(obj, "separator"),
		checkable: optBool(obj, "checkable"),
		checked:   optBool(obj, "checked"),
		disabled:  optBool(obj, "disabled"),
	}
	if fn, ok := goja.AssertFunction(jsProp(obj, "onClick")); ok {
		item.onClick = fn
	}
	item.items = readMenuItems(vm, jsProp(obj, "items"))
	return item
}

// readStatusItems takes "statusBar" as one text or as a list of sections.
func readStatusItems(vm *goja.Runtime, v goja.Value) []statusItemSpec {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	if _, isString := v.Export().(string); isString {
		return []statusItemSpec{{text: v.String()}}
	}
	obj := v.ToObject(vm)
	if obj == nil {
		return nil
	}
	length := jsProp(obj, "length")
	if goja.IsUndefined(length) || length == nil {
		return nil
	}
	count := int(length.ToInteger())
	items := make([]statusItemSpec, 0, count)
	for i := 0; i < count; i++ {
		section := obj.Get(strconv.Itoa(i)).ToObject(vm)
		item := statusItemSpec{
			text:    optString(section, "text"),
			tooltip: optString(section, "tooltip"),
			width:   optInt(section, "width"),
		}
		if fn, ok := goja.AssertFunction(jsProp(section, "onClick")); ok {
			item.onClick = fn
		}
		items = append(items, item)
	}
	return items
}

func readTray(vm *goja.Runtime, v goja.Value) *traySpec {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}
	obj := v.ToObject(vm)
	if obj == nil {
		return nil
	}
	tray := &traySpec{tooltip: optString(obj, "tooltip"), text: optString(obj, "text")}
	if fn, ok := goja.AssertFunction(jsProp(obj, "onClick")); ok {
		tray.onClick = fn
	}
	return tray
}

func optStrings(obj *goja.Object, key string) []string {
	raw, ok := jsProp(obj, key).Export().([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		out = append(out, fmt.Sprint(item))
	}
	return out
}
