//go:build windows

package main

// The walk side of chen gui: guiSpec values become declarative widgets.
// Everything here is Win32 underneath, so the UIA proxy exposes real controls
// and NVDA reads the same roles it reads in Office or Explorer.

import (
	"fmt"
	"os"
	"sync"
	"syscall"

	"github.com/dop251/goja"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

// Enter on the focused button.
//
// Windows itself sends Enter to the default button of a dialog, and a main
// window has no such button - that is why Enter did nothing in the probe
// window while Space and NVDA's activate worked. A probe should react to the
// key that has focus, so every push button gets a window procedure that turns
// VK_RETURN into BM_CLICK and passes everything else on.
//
// The callbacks run on the message loop thread, so no cross-thread work.
var (
	buttonOrigProc = map[win.HWND]uintptr{}
	enterProcPtr   uintptr
	buttonProcOnce sync.Once
)

func installEnterOnButtons(buttons []**walk.PushButton) {
	buttonProcOnce.Do(func() {
		enterProcPtr = syscall.NewCallback(func(h win.HWND, msg uint32, wparam, lparam uintptr) uintptr {
			if msg == win.WM_KEYDOWN && wparam == win.VK_RETURN {
				win.SendMessage(h, win.BM_CLICK, 0, 0)
				return 0
			}
			if old, ok := buttonOrigProc[h]; ok && old != 0 {
				return win.CallWindowProc(old, h, msg, wparam, lparam)
			}
			return win.DefWindowProc(h, msg, wparam, lparam)
		})
	})
	for _, bp := range buttons {
		if bp == nil || *bp == nil {
			continue
		}
		h := (*bp).Handle()
		buttonOrigProc[h] = win.SetWindowLongPtr(h, win.GWLP_WNDPROC, enterProcPtr)
	}
}

// guiState is what the script leaves behind: the window spec and the handle of
// the created window, so close() can work from a callback.
type guiState struct {
	root *guiSpec
	mw   *walk.MainWindow
	vm   *goja.Runtime
}

// buildAndRun creates the window the script described and enters the message
// loop. It returns when the window is closed.
func buildAndRun(state *guiState) error {
	if state.root == nil {
		return fmt.Errorf("script did not describe a window: call window({...}) at the end")
	}
	if state.root.kind != "window" {
		return fmt.Errorf("top level element must be window(...), got %s(...)", state.root.kind)
	}

	width, height := state.root.width, state.root.height
	if width <= 0 {
		width = 640
	}
	if height <= 0 {
		height = 400
	}

	b := &guiBinder{state: state}

	var mw *walk.MainWindow
	ui := MainWindow{
		AssignTo: &mw,
		Title:    state.root.title,
		Size:     Size{Width: width, Height: height},
		MinSize:  Size{Width: 320, Height: 200},
		Layout:   VBox{},
		Children: b.widgets(state.root.children),
	}
	if state.root.statusBar != "" {
		ui.StatusBarItems = []StatusBarItem{{Text: state.root.statusBar}}
	}

	if err := ui.Create(); err != nil {
		return fmt.Errorf("create window: %w", err)
	}
	state.mw = mw

	// Enter on the focused button, see installEnterOnButtons.
	installEnterOnButtons(b.buttons)

	// Closing from a callback, or from a script that runs while the window is
	// up, has to happen on the UI thread.
	b.onClose = func() {
		mw.Synchronize(func() { mw.Close() })
	}

	mw.Run()
	return nil
}

// guiBinder carries the pieces widgets need at build time: the script runtime
// for callbacks and the window handle for close().
type guiBinder struct {
	state   *guiState
	onClose func()
	buttons []**walk.PushButton
}

// handler turns a script callback into a walk event handler. The recover is
// not optional: a script error must print and not take the process down.
func (b *guiBinder) handler(s *guiSpec, event string) walk.EventHandler {
	cb, ok := s.events[event]
	if !ok {
		return nil
	}
	return func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "gui: script error in %s.%s: %v\n", s.kind, event, r)
			}
		}()
		if _, err := cb(goja.Undefined()); err != nil {
			fmt.Fprintf(os.Stderr, "gui: script error in %s.%s: %v\n", s.kind, event, err)
		}
	}
}

func (b *guiBinder) widgets(specs []*guiSpec) []Widget {
	out := make([]Widget, 0, len(specs))
	for _, s := range specs {
		if w := b.widget(s); w != nil {
			out = append(out, w)
		}
	}
	return out
}

func (b *guiBinder) layout(s *guiSpec) Layout {
	switch s.layout {
	case "hbox":
		return HBox{}
	case "grid":
		cols := s.gridColumns
		if cols <= 0 {
			cols = 2
		}
		return Grid{Columns: cols}
	default:
		return VBox{}
	}
}

func (b *guiBinder) widget(s *guiSpec) Widget {
	switch s.kind {
	case "label":
		return Label{Text: s.text}
	case "lineEdit":
		return LineEdit{
			Text:          s.text,
			ReadOnly:      s.readOnly,
			PasswordMode:  s.password,
			OnTextChanged: b.handler(s, "textChanged"),
		}
	case "textEdit":
		return TextEdit{
			Text:          s.text,
			ReadOnly:      s.readOnly,
			OnTextChanged: b.handler(s, "textChanged"),
		}
	case "pushButton":
		var pb *walk.PushButton
		b.buttons = append(b.buttons, &pb)
		return PushButton{
			AssignTo:  &pb,
			Text:      s.text,
			OnClicked: b.handler(s, "click"),
		}
	case "checkBox":
		return CheckBox{
			Text:             s.text,
			Checked:          s.checked,
			OnCheckedChanged: b.handler(s, "checked"),
		}
	case "radioButton":
		return RadioButton{
			Text:      s.text,
			OnClicked: b.handler(s, "click"),
		}
	case "comboBox":
		return ComboBox{
			Model:                 s.items,
			CurrentIndex:          s.selected,
			OnCurrentIndexChanged: b.handler(s, "selected"),
		}
	case "listBox":
		return ListBox{
			Model:                 s.items,
			CurrentIndex:          s.selected,
			OnCurrentIndexChanged: b.handler(s, "selected"),
		}
	case "table":
		return TableView{
			Model:                 &tableModel{rows: s.rows},
			Columns:               tableColumns(s.columns),
			OnCurrentIndexChanged: b.handler(s, "selected"),
		}
	case "tree":
		return TreeView{Model: &treeModel{roots: treeNodes(s.nodes)}}
	case "separator":
		if s.vertical {
			return VSeparator{}
		}
		return HSeparator{}
	case "spacer":
		if s.vertical {
			return VSpacer{}
		}
		return HSpacer{}
	case "vbox", "hbox", "grid":
		return Composite{
			Layout:   b.layout(s),
			Children: b.widgets(s.children),
		}
	case "splitter":
		if s.vertical {
			return VSplitter{Children: b.widgets(s.children)}
		}
		return HSplitter{Children: b.widgets(s.children)}
	case "groupBox":
		return GroupBox{
			Title:    s.title,
			Layout:   b.layout(s),
			Children: b.widgets(s.children),
		}
	case "tabWidget":
		return TabWidget{Pages: b.pages(s.children)}
	}
	fmt.Fprintf(os.Stderr, "gui: unknown element %q, ignored\n", s.kind)
	return nil
}

func (b *guiBinder) pages(specs []*guiSpec) []TabPage {
	out := make([]TabPage, 0, len(specs))
	for _, s := range specs {
		if s.kind != "tabPage" {
			fmt.Fprintf(os.Stderr, "gui: tabWidget takes tabPage children, got %q\n", s.kind)
			continue
		}
		out = append(out, TabPage{
			Title:    s.title,
			Layout:   b.layout(s),
			Children: b.widgets(s.children),
		})
	}
	return out
}

func tableColumns(titles []string) []TableViewColumn {
	if len(titles) == 0 {
		return nil
	}
	cols := make([]TableViewColumn, 0, len(titles))
	for _, t := range titles {
		cols = append(cols, TableViewColumn{Title: t, Width: 160})
	}
	return cols
}

// tableModel and treeModel are the two data shapes sqlite-free chen needs.
type tableModel struct {
	walk.TableModelBase
	rows [][]string
}

func (m *tableModel) RowCount() int { return len(m.rows) }

func (m *tableModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) || col < 0 || col >= len(m.rows[row]) {
		return ""
	}
	return m.rows[row][col]
}

type treeNode struct {
	text     string
	parent   *treeNode
	children []*treeNode
}

func (n *treeNode) Text() string { return n.text }

func (n *treeNode) Parent() walk.TreeItem {
	if n.parent == nil {
		return nil
	}
	return n.parent
}

func (n *treeNode) ChildCount() int { return len(n.children) }

func (n *treeNode) ChildAt(index int) walk.TreeItem {
	if index < 0 || index >= len(n.children) {
		return nil
	}
	return n.children[index]
}

func treeNodes(specs []*treeSpec) []*treeNode {
	out := make([]*treeNode, 0, len(specs))
	for _, s := range specs {
		out = append(out, convertNode(s, nil))
	}
	return out
}

func convertNode(s *treeSpec, parent *treeNode) *treeNode {
	n := &treeNode{text: s.text, parent: parent}
	for _, child := range s.children {
		n.children = append(n.children, convertNode(child, n))
	}
	return n
}

type treeModel struct {
	walk.TreeModelBase
	roots []*treeNode
}

func (m *treeModel) RootCount() int { return len(m.roots) }

func (m *treeModel) RootAt(index int) walk.TreeItem {
	if index < 0 || index >= len(m.roots) {
		return nil
	}
	return m.roots[index]
}
