//go:build windows

//lint:file-ignore ST1001 the declarative DSL is imported dot-style on purpose

package main

// The walk side of tes gui: guiSpec values become declarative widgets.
// Everything here is Win32 underneath, so the UIA proxy exposes real controls
// and NVDA reads the same roles it reads in Office or Explorer.

import (
	"fmt"
	"os"
	"sync"

	"github.com/dop251/goja"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

// Keys on a button. Space presses the focused button, and NVDA's activate
// does too, but Enter does not: the message loop of walk runs
// IsDialogMessage, which asks the window for its default button, gets none
// from a main window and drops the keystroke. Answering that query from a
// window procedure did not change the behaviour in the probe window, so the
// button is documented as space/activate only. walkpoc/entercheck holds the
// measurements.

// guiState is what the script leaves behind: the window spec and the handle of
// the created window, so close() can work from a callback.
type guiState struct {
	root *guiSpec
	mw   *walk.MainWindow
	vm   *goja.Runtime

	// window is the way for other goroutines to the window thread.
	window windowQueue

	// getters read the current value of every named element. They are filled
	// while the window is built, because the widget pointers only exist then.
	getters map[string]func() any

	// elements are the named elements of the open window, for set and append.
	elements map[string]guiElement

	// focusNext gets the focus when the user comes back to the window.
	focusNext walk.Widget

	// result is what the script handed back with setResult(...). undefined
	// means the script left no answer, which is not an error.
	result goja.Value

	// actor is the remote control the script reaches through act({...}): a
	// helper process, so the window thread keeps its message loop.
	actor *actorClient

	// hidden builds the window without showing it, noActivate shows it without
	// taking the foreground.
	hidden, noActivate bool

	// resultPath is where the JSON goes at close; empty keeps it on stdout.
	resultPath string

	// ticks and eventFns are what the script asked for before the window
	// existed: callbacks that repeat, and callbacks for observer events
	// (tes-3lf). stopTicks ends the repeating ones.
	ticks     []tickSpec
	eventFns  []goja.Callable
	stopTicks func()
	stopPump  func()

	// eventQueue holds observer events until the window thread has time for
	// them. The observer never waits for the window: a slow tick would
	// otherwise stall the observer and lose events (found 13.11.2026).
	eventMu      sync.Mutex
	eventQueue   []observerEvent
	eventDropped int
	tickSkips    int
	// scriptErrors belongs to the window thread, like the callbacks it counts.
	scriptErrors int

	// snapshot holds the values taken while the window still existed. After
	// Close() the widgets are disposed and answer empty, so the values have to
	// be read in the closing handler (measured 12.11.2026: text "", checked
	// false, index 0 instead of what the user had entered).
	snapshot map[string]any
}

// valueOf returns the current value of a named element.
func (s *guiState) valueOf(name string) (any, bool) {
	if s.getters == nil {
		return nil, false
	}
	get, ok := s.getters[name]
	if !ok {
		return nil, false
	}
	return get(), true
}

// valueMap collects all named values for the result.
func (s *guiState) valueMap() map[string]any {
	out := map[string]any{}
	for name := range s.getters {
		if v, ok := s.valueOf(name); ok {
			out[name] = v
		}
	}
	return out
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

	// The event label sits under the script's own content: what happens in the
	// windows behind this one is shown here, so a screen reader user finds it
	// by reading the window from the bottom.
	var eventLabel *walk.Label
	children := b.widgets(state.root.children)
	if state.root.layout != "" && state.root.layout != "vbox" {
		children = []Widget{Composite{Layout: b.layout(state.root), Children: children}}
	}
	children = append(children, Label{
		AssignTo: &eventLabel,
		Text:     "",
	})

	var mw *walk.MainWindow
	ui := MainWindow{
		AssignTo: &mw,
		Title:    state.root.title,
		Size:     Size{Width: width, Height: height},
		MinSize:  Size{Width: 320, Height: 200},
		Layout:   VBox{},
		Children: children,
	}
	// Menu, toolbar, status bar sections (tes-2vo, tes-lo5). All of them
	// real Win32 elements, so NVDA finds them in the tree.
	ui.MenuItems = b.menuItems("menu", state.root.menu)
	if len(state.root.toolbar) > 0 {
		// The default style shows a button without an image empty. The text
		// only style would turn the buttons into menu items for UI Automation.
		ui.ToolBar = ToolBar{ButtonStyle: ToolBarButtonImageBeforeText, Items: b.menuItems("toolbar", state.root.toolbar)}
	}
	if sections := b.statusBarItems(state.root.statusItems); len(sections) > 0 {
		ui.StatusBarItems = sections
	}

	if state.hidden {
		ui.Visible = false
	}
	if state.hidden || state.noActivate {
		release, err := refuseActivation()
		if err != nil {
			return err
		}
		defer release()
	}

	if err := ui.Create(); err != nil {
		return fmt.Errorf("create window: %w", err)
	}
	state.mw = mw
	state.window.open(mw.Synchronize)

	// The tray icon belongs to the window and disappears with it.
	tray, trayErr := startTray(mw, state.root.tray, b.runAction)
	if trayErr != nil {
		fmt.Fprintf(os.Stderr, "gui: %v\n", trayErr)
	} else if tray != nil {
		defer tray.Dispose()
	}
	if state.getters == nil {
		state.getters = map[string]func() any{}
	}
	if _, taken := state.getters["ereignisse"]; !taken {
		state.getters["ereignisse"] = func() any { return eventLabel.Text() }
	}
	for _, f := range b.after {
		f()
	}

	state.stopTicks = state.startTicks()
	defer func() {
		if state.stopTicks != nil {
			state.stopTicks()
		}
	}()

	stopEvents, evErr := startEventDisplay(mw, eventLabel, state.enqueueEvent)
	state.stopPump = state.startEventPump()
	defer func() {
		if state.stopPump != nil {
			state.stopPump()
		}
	}()
	if evErr != nil {
		fmt.Fprintf(os.Stderr, "observer: %v\n", evErr)
	}
	defer stopEvents()

	// Take the values while the widgets are alive: Closing runs before the
	// handles are destroyed.
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if state.snapshot == nil {
			state.snapshot = state.valueMap()
		}
		// The tick has to end here, while the widgets still exist; a tick that
		// runs after them would read disposed handles.
		if state.stopTicks != nil {
			state.stopTicks()
		}
		if state.stopPump != nil {
			state.stopPump()
		}
	})

	mw.Activating().Attach(func() {
		if next := state.focusNext; next != nil {
			state.focusNext = nil
			next.SetFocus()
		}
	})

	// Enter presses the focused button (tes-84u). The hook must live on the
	// thread that runs the message loop, and that is this one.
	if err := installEnterKey(mw); err != nil {
		fmt.Fprintf(os.Stderr, "enter key: %v\n", err)
	}

	mw.Run()
	return state.finish()
}

// finish hands the values back: every named element with its current value and,
// if the script set one, its own result. One line for a shell script to cut,
// and a file when --result was given.
func (s *guiState) finish() error {
	values := s.snapshot
	if values == nil {
		values = s.valueMap()
	}
	// What was lost or left out is part of the answer, never only in a log:
	// a script or the person reading the result must see it.
	s.eventMu.Lock()
	counts := map[string]int{"droppedEvents": s.eventDropped, "skippedTicks": s.tickSkips, "scriptErrors": s.scriptErrors}
	s.eventMu.Unlock()
	enc, err := guiPayload(values, s.result, counts)
	if enc == nil {
		return fmt.Errorf("result: %w", err)
	}
	// First the line, then the file: when the file cannot be written, the
	// values are not lost with the window.
	fmt.Fprintf(os.Stdout, "tes-gui-result %s\n", enc)
	if s.resultPath != "" {
		if err := os.WriteFile(s.resultPath, append(enc, '\n'), 0o644); err != nil {
			return fmt.Errorf("write result: %w", err)
		}
	}
	return err
}

// selection is the answer of a combo box or a list box: which entry, and its
// text. The index alone is useless once the list is rebuilt.
type selection struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// tablePick is the answer of a table: the selected row and its cells.
type tablePick struct {
	Row   int      `json:"row"`
	Cells []string `json:"cells,omitempty"`
}

func itemAt(items []string, i int) string {
	if i < 0 || i >= len(items) {
		return ""
	}
	return items[i]
}

func rowOf(rows [][]string, i int) ([]string, bool) {
	if i < 0 || i >= len(rows) {
		return nil, false
	}
	return rows[i], true
}

// registerValue remembers how to read a named element. Elements without a name
// stay out: the map is the answer the caller gets, and unknown names in it
// would just be noise.
func (b *guiBinder) registerValue(s *guiSpec, get func() any) {
	if s.name == "" || get == nil {
		return
	}
	if b.state.getters == nil {
		b.state.getters = map[string]func() any{}
	}
	b.state.getters[s.name] = get
}

// guiElement is a named element of the open window. The spec is the one the
// value getters read, so it follows every change.
type guiElement struct {
	spec   *guiSpec
	widget walk.Widget
}

// remember files a named element once walk has created it.
func (b *guiBinder) remember(s *guiSpec, get func() walk.Widget) {
	if s.name == "" {
		return
	}
	b.after = append(b.after, func() {
		if b.state.elements == nil {
			b.state.elements = map[string]guiElement{}
		}
		b.state.elements[s.name] = guiElement{s, get()}
	})
}

// element finds a named element of the open window.
func (s *guiState) element(what, name string) (guiElement, error) {
	e, ok := s.elements[name]
	if !ok {
		return e, fmt.Errorf("%s: no element is named %q, or the window is not built yet", what, name)
	}
	return e, nil
}

// change does what set(name, {...}) asks for. Scripts run on the window
// thread, so the widgets can be changed right here.
func (s *guiState) change(name string, options goja.Value) error {
	e, err := s.element("set", name)
	if err != nil {
		return err
	}
	next, given, err := readChange(s.vm, e.spec, options)
	if err != nil {
		return err
	}
	if given["disabled"] {
		e.widget.SetEnabled(!next.disabled)
	}
	e.spec.items, e.spec.rows = next.items, next.rows
	switch w := e.widget.(type) {
	case *walk.TextEdit:
		if given["text"] {
			err = w.SetText(crlf(next.text))
		}
	case *walk.TableView:
		if given["rows"] {
			err = w.SetModel(&tableModel{rows: next.rows})
		}
	case interface {
		SetModel(any) error
		SetCurrentIndex(int) error
	}:
		if given["items"] {
			err = w.SetModel(next.items)
		}
		if err == nil && (given["items"] || given["selected"]) {
			if next.multiple {
				selectOnly(e.widget.(*walk.ListBox), next.selected)
			} else {
				err = w.SetCurrentIndex(next.selected)
			}
		}
	case interface{ SetText(string) error }:
		if given["text"] {
			err = w.SetText(next.text)
		}
	}
	if box, ok := e.widget.(*walk.CheckBox); ok && given["checked"] {
		box.SetChecked(next.checked)
	}
	return err
}

// selectOnly selects one entry of a list that allows several, or none for -1.
func selectOnly(lb *walk.ListBox, index int) {
	var picks []int
	if index >= 0 {
		picks = []int{index}
	}
	lb.SetSelectedIndexes(picks)
}

// appendText adds text at the end of a textEdit. The cursor and the selection
// stay, so somebody reading in the field is not moved.
func (s *guiState) appendText(name, text string) error {
	e, err := s.element("append", name)
	if err != nil {
		return err
	}
	te, ok := e.widget.(*walk.TextEdit)
	if !ok {
		return fmt.Errorf("append: %q is a %s, only a textEdit takes more text", name, e.spec.kind)
	}
	te.AppendText(crlf(winText(text)))
	return nil
}

// focus moves the focus to a named element. SetFocus activates the window
// around the element, so while the user is in another program it only sounds
// the notification, and the element gets the focus on their return.
func (s *guiState) focus(name string) error {
	e, err := s.element("focus", name)
	if err != nil {
		return err
	}
	if e.spec.kind == "label" {
		return fmt.Errorf("focus: %q is a label, it takes no focus", name)
	}
	if win.GetActiveWindow() != s.mw.Handle() {
		s.focusNext = e.widget
		win.MessageBeep(win.MB_ICONASTERISK)
		return nil
	}
	s.focusNext = nil
	return e.widget.SetFocus()
}

// guiBinder carries the pieces widgets need at build time: the script runtime
// for callbacks.
type guiBinder struct {
	state *guiState
	// after holds work that needs a created widget, e.g. the accessible name.
	// Runs once the window exists.
	after []func()
}

// handler turns a script callback into a walk event handler.
func (b *guiBinder) handler(s *guiSpec, event string) walk.EventHandler {
	cb, ok := s.events[event]
	if !ok {
		return nil
	}
	return func() {
		// The callback gets the current value of its own element, so a script
		// can react to the text without asking for it again. goja.Callable
		// takes this first and then the arguments - passing the value as the
		// first parameter made it this, and the script saw undefined.
		arg := goja.Undefined()
		if v, ok := b.state.valueOf(s.name); ok && b.state.vm != nil {
			arg = b.state.vm.ToValue(v)
		}
		b.state.call(s.kind+"."+event, cb, arg)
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
		var l *walk.Label
		b.remember(s, func() walk.Widget { return l })
		return Label{AssignTo: &l, Text: s.text, Enabled: !s.disabled}
	case "lineEdit":
		var le *walk.LineEdit
		b.remember(s, func() walk.Widget { return le })
		b.registerValue(s, func() any {
			if le == nil {
				return ""
			}
			return le.Text()
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				if le != nil {
					setAccessibleName(le.Handle(), s.name)
				}
			})
		}
		return LineEdit{
			Enabled:       !s.disabled,
			AssignTo:      &le,
			Text:          s.text,
			ReadOnly:      s.readOnly,
			PasswordMode:  s.password,
			OnTextChanged: b.handler(s, "textChanged"),
		}
	case "textEdit":
		var te *walk.TextEdit
		b.remember(s, func() walk.Widget { return te })
		b.registerValue(s, func() any {
			if te == nil {
				return ""
			}
			return te.Text()
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				if te != nil {
					setAccessibleName(te.Handle(), s.name)
				}
			})
		}
		// The window-wide Enter shortcut (enterkey.go) swallows the key before
		// the field sees it, so a line break has to be a shortcut of its own;
		// walk asks the focused control first.
		b.after = append(b.after, func() {
			newline := walk.NewAction()
			newline.SetShortcut(walk.Shortcut{Key: walk.KeyReturn})
			newline.Triggered().Attach(func() {
				if !te.ReadOnly() {
					te.ReplaceSelectedText("\r\n", true)
				}
			})
			if err := te.ShortcutActions().Add(newline); err != nil {
				fmt.Fprintf(os.Stderr, "gui: textEdit: %v\n", err)
			}
		})
		return TextEdit{
			Enabled:       !s.disabled,
			AssignTo:      &te,
			Text:          crlf(s.text),
			ReadOnly:      s.readOnly,
			VScroll:       true,
			MaxLength:     1 << 30, // Windows stops at 30000 characters otherwise, without a word
			OnTextChanged: b.handler(s, "textChanged"),
		}
	case "pushButton":
		var pb *walk.PushButton
		b.remember(s, func() walk.Widget { return pb })
		return PushButton{
			AssignTo:  &pb,
			Text:      s.text,
			Enabled:   !s.disabled,
			OnClicked: b.handler(s, "click"),
		}
	case "checkBox":
		var cb *walk.CheckBox
		b.remember(s, func() walk.Widget { return cb })
		b.registerValue(s, func() any {
			if cb == nil {
				return false
			}
			return cb.Checked()
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				if cb != nil {
					setAccessibleName(cb.Handle(), s.name)
				}
			})
		}
		return CheckBox{
			Enabled:          !s.disabled,
			AssignTo:         &cb,
			Text:             s.text,
			Checked:          s.checked,
			OnCheckedChanged: b.handler(s, "checked"),
		}
	case "radioButton":
		var rb *walk.RadioButton
		b.remember(s, func() walk.Widget { return rb })
		b.registerValue(s, func() any { return rb != nil && rb.Checked() })
		b.after = append(b.after, func() {
			if s.text == "" {
				setAccessibleName(rb.Handle(), s.name)
			}
			if !s.checked {
				return
			}
			// Through the property, because only that tells the group which
			// button to clear when the user picks another one.
			if err := rb.Property("CheckedValue").Set(rb.Value()); err != nil {
				fmt.Fprintf(os.Stderr, "gui: radioButton %q: %v\n", s.text, err)
			}
		})
		return RadioButton{
			AssignTo:  &rb,
			Text:      s.text,
			Value:     true,
			Enabled:   !s.disabled,
			OnClicked: b.handler(s, "click"),
		}
	case "comboBox":
		var cb *walk.ComboBox
		b.remember(s, func() walk.Widget { return cb })
		b.registerValue(s, func() any {
			if cb == nil {
				return nil
			}
			return selection{Index: cb.CurrentIndex(), Text: itemAt(s.items, cb.CurrentIndex())}
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				if cb != nil {
					setAccessibleName(cb.Handle(), s.name)
				}
			})
		}
		return ComboBox{
			Enabled:               !s.disabled,
			AssignTo:              &cb,
			Model:                 s.items,
			CurrentIndex:          s.selected,
			OnCurrentIndexChanged: b.handler(s, "selected"),
		}
	case "listBox":
		var lb *walk.ListBox
		b.remember(s, func() walk.Widget { return lb })
		b.registerValue(s, func() any {
			if lb == nil {
				return nil
			}
			if s.multiple {
				picks := []selection{}
				for _, i := range lb.SelectedIndexes() {
					picks = append(picks, selection{Index: i, Text: itemAt(s.items, i)})
				}
				return picks
			}
			return selection{Index: lb.CurrentIndex(), Text: itemAt(s.items, lb.CurrentIndex())}
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				if lb != nil {
					setAccessibleName(lb.Handle(), s.name)
				}
			})
		}
		// Selecting scrolls while the list has no height yet, and the selected
		// entry ends up above the visible part.
		b.after = append(b.after, func() {
			if s.selected >= 0 {
				lb.EnsureItemVisible(s.selected)
			}
		})
		box := ListBox{
			Enabled:         !s.disabled,
			AssignTo:        &lb,
			Model:           s.items,
			MultiSelection:  s.multiple,
			OnItemActivated: b.handler(s, "activated"),
		}
		if s.multiple {
			// A list with several selected entries has no current index: Windows
			// refuses it, and the window would not open.
			b.after = append(b.after, func() {
				selectOnly(lb, s.selected)
				if h := b.handler(s, "selected"); h != nil {
					lb.SelectedIndexesChanged().Attach(h)
				}
			})
		} else {
			box.CurrentIndex = s.selected
			box.OnCurrentIndexChanged = b.handler(s, "selected")
		}
		return box
	case "table":
		var tv *walk.TableView
		b.remember(s, func() walk.Widget { return tv })
		b.registerValue(s, func() any {
			if tv == nil {
				return nil
			}
			row := tv.CurrentIndex()
			cells, _ := rowOf(s.rows, row)
			return tablePick{Row: row, Cells: cells}
		})
		if s.name != "" {
			b.after = append(b.after, func() {
				// The table is a frame around two list views (walk keeps one
				// for frozen columns). The focus lands on the inner one, so a
				// name on the frame alone is never spoken.
				if tv != nil {
					setAccessibleName(tv.Handle(), s.name)
					for h := win.GetWindow(tv.Handle(), win.GW_CHILD); h != 0; h = win.GetWindow(h, win.GW_HWNDNEXT) {
						setAccessibleName(h, s.name)
					}
				}
			})
		}
		return TableView{
			Enabled:               !s.disabled,
			AssignTo:              &tv,
			Model:                 &tableModel{rows: s.rows},
			Columns:               tableColumns(s.columns),
			OnCurrentIndexChanged: b.handler(s, "selected"),
		}
	case "tree":
		var tv *walk.TreeView
		b.remember(s, func() walk.Widget { return tv })
		b.registerValue(s, func() any {
			if tv == nil || tv.CurrentItem() == nil {
				return nil
			}
			return map[string]any{"text": tv.CurrentItem().Text()}
		})
		b.after = append(b.after, func() { setAccessibleName(tv.Handle(), s.name) })
		return TreeView{
			AssignTo:             &tv,
			Model:                &treeModel{roots: treeNodes(s.nodes)},
			Enabled:              !s.disabled,
			OnCurrentItemChanged: b.handler(s, "selected"),
		}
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
			Enabled:  !s.disabled,
			Layout:   b.layout(s),
			Children: b.widgets(s.children),
		}
	case "splitter":
		if s.vertical {
			return VSplitter{Enabled: !s.disabled, Children: b.widgets(s.children)}
		}
		return HSplitter{Enabled: !s.disabled, Children: b.widgets(s.children)}
	case "groupBox":
		return GroupBox{
			Enabled:  !s.disabled,
			Title:    s.title,
			Layout:   b.layout(s),
			Children: b.widgets(s.children),
		}
	case "tabWidget":
		return TabWidget{Enabled: !s.disabled, Pages: b.pages(s.children)}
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
			Enabled:  !s.disabled,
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

// tableModel and treeModel are the two data shapes sqlite-free tes needs.
type tableModel struct {
	walk.TableModelBase
	rows [][]string
}

func (m *tableModel) RowCount() int { return len(m.rows) }

func (m *tableModel) Value(row, col int) any {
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
