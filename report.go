//go:build windows

package main

// Dialog report: what an open window wants. That is the part where a
// screen reader fails when the dialog gets no focus or reads only fragments.
// chen walks the tree and orders: title, process, texts in tree order,
// buttons, default button.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

// The default button can be queried through a property whose ID is missing in
// the mirrored IDL. Nothing is guessed: on 09.11.2026 a guess (30099) came out
// silently wrong - 30099 in truth is the LegacyIAccessible selection.
// Therefore for now through the name, and that openly stated.

type button struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	AutoID    string `json:"autoId,omitempty"`
	Default   bool   `json:"default"`
	DefaultBy string `json:"defaultBy,omitempty"`
	State     uint32 `json:"state,omitempty"`
	Pattern   string `json:"pattern"`
}

type dialog struct {
	Title     string   `json:"title"`
	ClassName string   `json:"class"`
	Process   string   `json:"process"`
	PID       int32    `json:"pid"`
	Embedded  bool     `json:"embedded"`
	Texts     []string `json:"texts"`
	Buttons   []button `json:"buttons"`
	Fields    []string `json:"fields,omitempty"`

	// defaultID is the button id a standard dialog names as its default
	// (DM_GETDEFID). Zero means the dialog did not answer.
	defaultID int
}

// debugStates shows the MSAA state of every button; a switch, because an
// environment variable from WSL does not reach the Windows process.
var debugStates bool

// legacyState reads the MSAA state of an element through the old layer.
// Vtable order from mingw-w64 uiautomationclient.h: Select 0, DoDefaultAction 1,
// SetValue 2, get_CurrentChildId 3, get_CurrentName 4, get_CurrentValue 5,
// get_CurrentDescription 6, get_CurrentRole 7, get_CurrentState 8.
func legacyState(e *wa.IUIAutomationElement) (uint32, error) {
	p, hr := currentPattern(e, wa.PATTERNID(UIA_LegacyPatternId))
	if p == nil {
		return 0, fmt.Errorf("no legacy pattern (HRESULT 0x%08x)", uint32(hr))
	}
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+8)*unsafe.Sizeof(uintptr(0))))
	var state uint32
	hr, _, _ = syscall.Syscall(fn, 2, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&state)), 0)
	if hr != 0 {
		return 0, fmt.Errorf("state call failed (HRESULT 0x%08x)", uint32(hr))
	}
	return state, nil
}

var (
	user32Report    = syscall.NewLazyDLL("user32.dll")
	procSendMessage = user32Report.NewProc("SendMessageW")
)

// dmGetDefID is DM_GETDEFID from winuser.h.
const dmGetDefID = 0x0400

// dialogDefaultID asks a standard dialog window which of its buttons is the
// default. The answer arrives in the low word, marked by 0x534B in the high
// word. Word's own dialog class (bosa_sdm_*) and the NUI dialogs do not answer
// (measured 13.11.2026), so the caller falls back to the state and then to the
// name.
func dialogDefaultID(e *wa.IUIAutomationElement) int {
	h, err := e.Get_CurrentNativeWindowHandle()
	if err != nil || h == 0 {
		return 0
	}
	res, _, _ := procSendMessage.Call(uintptr(h), dmGetDefID, 0, 0)
	if (res>>16)&0xFFFF != 0x534B {
		return 0
	}
	return int(res & 0xFFFF)
}

// stateSystemDefault is STATE_SYSTEM_DEFAULT from oleacc.h: the button that
// Enter presses.
const stateSystemDefault = 0x00000100 // measured: 0x10000 is OFFSCREEN

// isDefault says whether this is the default button and how it was decided.
// The state bit is the truth where the provider sets it; the usual names are
// only the fallback, because "OK" is not always the default.
func isDefaultByName(name string) (bool, string) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, k := range []string{"ok", "ja", "yes", "übernehmen", "anwenden"} {
		if n == k {
			return true, "name"
		}
	}
	return false, ""
}

// patternName says in one word how the element is operated.
func patternName(e *wa.IUIAutomationElement) string {
	for _, m := range []struct {
		id   int32
		name string
	}{
		{10000, "press"},
		{10015, "umschalten"},
		{10010, "select"},
		{10005, "expand"},
		{10018, "legacy layer"},
	} {
		if p, _ := currentPattern(e, wa.PATTERNID(m.id)); p != nil {
			return m.name
		}
	}
	return ""
}

// item is an element with its position on the screen. The position is
// needed because the tree order is not the reading order: forms often stand
// differently in the tree than they look.
type item struct {
	kind  string // "text", "button", "field"
	text  string
	k     button
	top   uint32
	left  uint32
	right uint32
}

// positioned is what the reading order needs to know about an element.
type positioned struct {
	top, left, right uint32
}

// orderIndices returns the order to read the elements in.
//
// Plain "top, then left" fails on two columns: it interleaves the lines of both
// columns (measured 10.11.2026 at the Spaltenprobe: left column tops 20/64/108/
// 152, right column 50/94/138/182). So the elements are grouped into columns by
// horizontal overlap; a column is read top to bottom, columns from left to
// right. When the columns share their rows (a table), the row is read across
// instead, which is what a person does at a table.
func orderIndices(p []positioned) []int {
	n := len(p)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	// Same line counts with a tolerance: a label sits a few pixels lower than
	// its field, and the label is still read first because it stands left.
	byTop := func(a, b int) bool {
		const tolerance = 8
		if p[a].top+tolerance < p[b].top {
			return true
		}
		if p[b].top+tolerance < p[a].top {
			return false
		}
		return p[a].left < p[b].left
	}
	sort.SliceStable(idx, func(i, j int) bool { return byTop(idx[i], idx[j]) })
	if n < 4 {
		// Too little material to tell a column from a line.
		return idx
	}

	minLeft, maxRight := p[0].left, p[0].right
	for _, q := range p {
		if q.left < minLeft {
			minLeft = q.left
		}
		if q.right > maxRight {
			maxRight = q.right
		}
	}
	span := maxRight - minLeft
	if span == 0 {
		return idx
	}

	// Wide elements (a footnote over both columns) belong to no column; they
	// are placed by their own position.
	var wide, narrow = []int{}, []int{}
	for _, i := range idx {
		if p[i].right-p[i].left > span*3/5 {
			wide = append(wide, i)
			continue
		}
		narrow = append(narrow, i)
	}
	if len(narrow) < 4 {
		return idx
	}

	// Columns by horizontal overlap.
	byLeft := append([]int{}, narrow...)
	sort.SliceStable(byLeft, func(i, j int) bool { return p[byLeft[i]].left < p[byLeft[j]].left })
	columns := [][]int{}
	for _, i := range byLeft {
		if len(columns) == 0 {
			columns = append(columns, []int{i})
			continue
		}
		last := columns[len(columns)-1]
		rightmost := uint32(0)
		for _, m := range last {
			if p[m].right > rightmost {
				rightmost = p[m].right
			}
		}
		if p[i].left <= rightmost {
			columns[len(columns)-1] = append(last, i)
			continue
		}
		columns = append(columns, []int{i})
	}
	columns = keepRealColumns(columns)

	// A single column keeps the simple order.
	if len(columns) < 2 {
		return idx
	}
	// Columns that share their rows are a table: read the rows across.
	if rowsAligned(columns, p) {
		return idx
	}

	// Column by column, each from top to bottom; wide elements by their own
	// position; the whole thing from top to bottom.
	type unit struct {
		top int
		idx []int
	}
	units := []unit{}
	for _, c := range columns {
		sorted := append([]int{}, c...)
		sort.SliceStable(sorted, func(i, j int) bool { return byTop(sorted[i], sorted[j]) })
		top := p[sorted[0]].top
		units = append(units, unit{top: int(top), idx: sorted})
	}
	for _, i := range wide {
		units = append(units, unit{top: int(p[i].top), idx: []int{i}})
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].top < units[j].top })
	out := make([]int, 0, n)
	for _, u := range units {
		out = append(out, u.idx...)
	}
	return out
}

// keepRealColumns drops groups that hold a single element; a lone element is
// not a column, it is an aside that the row order already places.
func keepRealColumns(columns [][]int) [][]int {
	kept := [][]int{}
	for _, c := range columns {
		if len(c) >= 2 {
			kept = append(kept, c)
		}
	}
	return kept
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
		smaller := len(left)
		if len(right) < smaller {
			smaller = len(right)
		}
		if matches*2 >= smaller {
			return true
		}
	}
	return false
}

// byReadingOrder sorts in place, see orderIndices.
func byReadingOrder(p []item) {
	pos := make([]positioned, len(p))
	for i, it := range p {
		pos[i] = positioned{top: it.top, left: it.left, right: it.right}
	}
	order := orderIndices(pos)
	sorted := make([]item, len(p))
	for i, k := range order {
		sorted[i] = p[k]
	}
	copy(p, sorted)
}

// describeDialog reads a dialog.
func describeDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, eingebettet bool) *dialog {
	nd, _ := cachedNode(e)
	d := &dialog{
		Title:     strings.TrimSpace(nd.name),
		ClassName: nd.class,
		Process:   processName(nd.pid),
		PID:       nd.pid,
		Embedded:  eingebettet,

		defaultID: dialogDefaultID(e),
	}
	var list []item
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		// A branch that is too deep must not end the whole level, or the report
		// loses everything that stands behind it (fixed 10.11.2026).
		if depth > maxDepth {
			return true
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			cnd, _ := cachedNode(child)
			r, _ := child.Get_CurrentBoundingRectangle()
			switch cnd.kind {
			case "Text":
				t := strings.TrimSpace(cnd.name)
				if t != "" && len(list) < 60 {
					list = append(list, item{kind: "text", text: t, top: r.Top, left: r.Left, right: r.Right})
				}
			case "Button":
				list = append(list, item{
					kind: "button",
					k: func() button {
						def, by := isDefaultByName(cnd.name)
						st, _ := legacyState(child)
						return button{
							Name:      strings.TrimSpace(cnd.name),
							AutoID:    strings.TrimSpace(cnd.autoID),
							Kind:      cnd.class,
							Default:   def,
							DefaultBy: by,
							State:     st,
							Pattern:   patternName(child),
						}
					}(),
					top: r.Top, left: r.Left, right: r.Right,
				})
			case "Edit":
				f := strings.TrimSpace(cnd.name)
				if f == "" {
					f = "(field without a name)"
				}
				list = append(list, item{kind: "field", text: f, top: r.Top, left: r.Left, right: r.Right})
			}
			if !walk(child, depth+1) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(e, 1)
	byReadingOrder(list)
	list = nameDialogFields(list)
	list = dedupeDialogList(list)
	for _, p := range list {
		switch p.kind {
		case "text":
			d.Texts = append(d.Texts, p.text)
		case "button":
			// Two nested dialog windows of Word carry the same button twice.
			if len(d.Buttons) > 0 && strings.TrimSpace(d.Buttons[len(d.Buttons)-1].Name) == strings.TrimSpace(p.k.Name) {
				continue
			}
			d.Buttons = append(d.Buttons, p.k)
		case "field":
			d.Fields = append(d.Fields, p.text)
		}
	}
	// One answer per dialog: when any button carries the state bit, the name
	// guessing is dropped entirely - otherwise "Ja" and the real default both
	// looked like defaults (measured 10.11.2026).
	anyState := false
	for _, b := range d.Buttons {
		if b.State&stateSystemDefault != 0 {
			anyState = true
			break
		}
	}
	for i := range d.Buttons {
		b := &d.Buttons[i]
		// Order of trust: the dialog's own answer (DM_GETDEFID) names the
		// button by its control id, the MSAA state names it by a bit, and the
		// name is only the last resort - "OK" is not always the default.
		if d.defaultID > 0 && b.AutoID == strconv.Itoa(d.defaultID) {
			b.Default, b.DefaultBy = true, "dialog id"
			continue
		}
		b.Default, b.DefaultBy = false, ""
		if anyState {
			if b.State&stateSystemDefault != 0 {
				b.Default, b.DefaultBy = true, "state"
			}
			continue
		}
		b.Default, b.DefaultBy = isDefaultByName(b.Name)
	}
	// A WinUI content dialog is a Popup and carries no title of its own: its
	// name is the container label ("Popup", "Editor", empty). The question is
	// the only thing that names it, so it becomes the title.
	if eingebettet && genericPopupName(d.Title, d.ClassName) && len(d.Texts) > 0 {
		d.Title = shortenTitle(longestOfFirst(d.Texts, 3))
	}
	return d
}

// genericPopupName reports whether a name says nothing about the dialog.
func genericPopupName(name, class string) bool {
	switch name {
	case "", "Popup", "Editor":
		return true
	}
	return name == class
}

// longestOfFirst returns the longest of the first n entries.
func longestOfFirst(list []string, n int) string {
	best := ""
	if n > len(list) {
		n = len(list)
	}
	for _, s := range list[:n] {
		if len(s) > len(best) {
			best = s
		}
	}
	return best
}

// shortenTitle cuts a text down to one readable line for a dialog title.
func shortenTitle(s string) string {
	s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	r := []rune(s)
	if len(r) > 80 {
		return strings.TrimSpace(string(r[:80])) + "..."
	}
	return s
}

// nameDialogFields names a field after the label standing to its left. Word's
// classic dialogs call every margin box "RichEdit Control"; the label is the only
// thing that says which margin it is (measured 10.11.2026). Only a label on the
// same row and close to the left counts; anything else stays unnamed.
func nameDialogFields(list []item) []item {
	for i := range list {
		if list[i].kind != "field" {
			continue
		}
		name := strings.TrimSpace(list[i].text)
		if name != "" && !strings.HasPrefix(name, "RichEdit") && !strings.HasPrefix(name, "RICHEDIT") {
			continue
		}
		best, bestGap := -1, int64(60)
		for j := range list {
			if list[j].kind != "text" {
				continue
			}
			if absInt(int64(list[j].top)-int64(list[i].top)) > 8 {
				continue
			}
			gap := int64(list[i].left) - int64(list[j].right)
			if gap < -10 || gap >= bestGap {
				continue
			}
			best, bestGap = j, gap
		}
		if best >= 0 {
			list[i].text = strings.TrimSpace(list[best].text)
		}
	}
	return list
}

// dedupeDialogList removes the double reading that Word's classic dialogs
// produce: the label is a Text element and the control next to it carries the
// same name, so "Oben:" appeared three times (text, spinner, field). A text
// element is dropped when a field or button with the same name stands on the
// same row; repeated texts on the same row collapse to one.
func dedupeDialogList(list []item) []item {
	out := make([]item, 0, len(list))
	for _, p := range list {
		name := strings.TrimSpace(p.text)
		if name == "" {
			out = append(out, p)
			continue
		}
		dup := false
		for _, q := range list {
			if q.kind == p.kind {
				continue
			}
			if strings.TrimSpace(q.text) != name {
				continue
			}
			if absInt(int64(q.top)-int64(p.top)) > 4 {
				continue
			}
			// Keep the richer element: a field or a button beats a bare text,
			// and a text beats nothing.
			if p.kind == "text" && (q.kind == "field" || q.kind == "button") {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		for _, q := range out {
			if q.kind == p.kind && strings.TrimSpace(q.text) == name && absInt(int64(q.top)-int64(p.top)) <= 4 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, p)
		}
	}
	return out
}

func absInt(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// collectDialogs finds own and embedded dialogs.
func collectDialogs(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool) ([]*dialog, bool) {
	return collectDialogsOwned(root, walker, maxDepth, deadline, 0)
}

// collectDialogsOwned does the same but only for windows of one process when pid
// is not zero. A watcher bound to one window passes its pid: scanning every
// top-level window with the embedded-dialog search costs seconds per round and
// stalls the event stream (measured 12.11.2026).
// The second return value says whether the scan saw every window before the
// deadline ended it. A report that stopped early looks the same as a window
// without dialogs, and that is the lie Phase 4 is about (chen-res).
func collectDialogsOwned(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool, pid int32) ([]*dialog, bool) {
	var out []*dialog
	complete := true
	scanWindows(root, walker, func(w winRef) bool {
		if deadline() {
			complete = false
			return false
		}
		if pid != 0 && w.node.pid != pid {
			return true
		}
		if w.candidat && (w.kind == "Dialog" || w.node.class == "#32770") {
			out = append(out, describeDialog(w.elem, walker, maxDepth, false))
			return true
		}
		if e := embeddedDialog(w.elem, walker, 4); e != nil {
			out = append(out, describeDialog(e, walker, maxDepth, true))
			e.Release()
		}
		return true
	})
	return out, complete
}

// reportOutput is the JSON form of a report. It used to be a bare list of
// dialogs. The observation fields say whether the scan saw every window, so a
// reader can tell "no dialog open" from "stopped before I could look", which is
// the difference Phase 4 is about (chen-res).
type reportOutput struct {
	Complete         bool      `json:"complete"`
	Truncated        bool      `json:"truncated"`
	TruncationReason string    `json:"truncation_reason,omitempty"`
	Elements         int       `json:"elements"`
	Dialogs          []*dialog `json:"dialogs"`
}

// reportElements counts what the report describes. It is not the tree node
// count of walkTree - the report describes dialog contents, not a raw tree - so
// it is called elements, not nodes.
func reportElements(list []*dialog) int {
	n := 0
	for _, d := range list {
		n += len(d.Texts) + len(d.Buttons) + len(d.Fields)
	}
	return n
}

// modeReport prints the report. jsonOut true returns JSON for the agent.
func modeReport(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int, jsonOut bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	list, complete := collectDialogs(root, walker, maxDepth, func() bool {
		return time.Now().After(deadline)
	})
	reason := ""
	if !complete {
		reason = fmt.Sprintf("time limit %ds reached", seconds)
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if list == nil {
			list = []*dialog{}
		}
		out := reportOutput{
			Complete:  complete,
			Truncated: !complete,
			Elements:  reportElements(list),
			Dialogs:   list,
		}
		if !complete {
			out.TruncationReason = reason
		}
		enc.Encode(out)
		return
	}
	if len(list) == 0 {
		// An empty report from a scan that stopped early says nothing about
		// the screen.
		if !complete {
			fmt.Printf("no dialog seen yet, but the scan was incomplete: %s. Raise --seconds and look again.\n", reason)
			return
		}
		fmt.Println("no dialog open.")
		return
	}
	for i, d := range list {
		kind := "own window"
		if d.Embedded {
			kind = "embedded in the program window"
		}
		fmt.Printf("dialog %d: %s\n", i+1, d.Title)
		if d.Title == "" {
			fmt.Printf("dialog %d: (no title)\n", i+1)
		}
		fmt.Printf("  process: %s (pid %d), %s, %s\n", d.Process, d.PID, d.ClassName, kind)
		if len(d.Texts) > 0 {
			fmt.Println("  text:")
			for _, t := range d.Texts {
				fmt.Printf("    %s\n", t)
			}
		}
		if len(d.Buttons) > 0 {
			fmt.Println("  buttons:")
			for _, k := range d.Buttons {
				extra := ""
				if k.Default {
					extra += " [default"
					if k.DefaultBy != "" {
						extra += " by " + k.DefaultBy
					}
					extra += "]"
				}
				if debugStates || os.Getenv("CHEN_BUTTON_STATES") != "" {
					extra += fmt.Sprintf(" state=0x%08x", k.State)
				}
				if k.Pattern != "" {
					extra += " (" + k.Pattern + ")"
				}
				fmt.Printf("    %s%s\n", k.Name, extra)
			}
		}
		if len(d.Fields) > 0 {
			fmt.Println("  input fields:")
			for _, f := range d.Fields {
				fmt.Printf("    %s\n", f)
			}
		}
		fmt.Println()
	}
	if !complete {
		// The list may be missing windows, and a reader must know that
		// before drawing conclusions from what is not in it (chen-res).
		fmt.Printf("incomplete: %s, windows after that point were not scanned\n", reason)
	}
}

// modeReportPress reads the open dialogs and presses one button in the same
// call: the dialog number from the report or the button name. The press itself
// runs through modePress, so stage, foreground policy, the legacy layer and the
// confirmation are exactly the ones of a plain --press.
func modeReportPress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	target string, maxDepth int, seconds int, yes bool, dryRun bool, jsonOut bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	list, _ := collectDialogs(root, walker, maxDepth, func() bool {
		return time.Now().After(deadline)
	})
	if len(list) == 0 {
		fmt.Println("no dialog open.")
		os.Exit(3)
	}
	if jsonOut {
		fmt.Fprintln(os.Stderr, "note: --report --press prints text; the JSON report belongs to --report alone")
	}

	var chosen *dialog
	buttonName := ""
	if n, err := strconv.Atoi(strings.TrimSpace(target)); err == nil {
		if n < 1 || n > len(list) {
			fmt.Fprintf(os.Stderr, "no dialog %d: %d open\n", n, len(list))
			os.Exit(2)
		}
		chosen = list[n-1]
		for _, b := range chosen.Buttons {
			if b.Default {
				buttonName = b.Name
				break
			}
		}
		if buttonName == "" && len(chosen.Buttons) > 0 {
			buttonName = chosen.Buttons[0].Name
		}
		if buttonName == "" {
			fmt.Fprintf(os.Stderr, "dialog %d (%s) has no button to press\n", n, chosen.Title)
			os.Exit(2)
		}
	} else {
		var hit *dialog
		titles := []string{}
		for _, d := range list {
			for _, b := range d.Buttons {
				if strings.EqualFold(strings.TrimSpace(b.Name), strings.TrimSpace(target)) {
					titles = append(titles, d.Title)
					if hit == nil {
						hit = d
					}
				}
			}
		}
		switch {
		case len(titles) == 0:
			fmt.Fprintf(os.Stderr, "no button %q in %d open dialog(s)\n", target, len(list))
			for i, d := range list {
				names := []string{}
				for _, b := range d.Buttons {
					names = append(names, b.Name)
				}
				fmt.Fprintf(os.Stderr, "  dialog %d: %s [%s]\n", i+1, d.Title, strings.Join(names, ", "))
			}
			os.Exit(2)
		case len(titles) > 1:
			fmt.Fprintf(os.Stderr, "%q appears in %d dialogs (%s); give the dialog number instead\n",
				target, len(titles), strings.Join(titles, ", "))
			os.Exit(2)
		}
		chosen, buttonName = hit, target
	}

	number := 0
	for i, d := range list {
		if d == chosen {
			number = i + 1
		}
	}
	fmt.Printf("dialog %d: %s\n", number, chosen.Title)
	fmt.Printf("pressing: %q\n", buttonName)
	if chosen.Title == "" {
		fmt.Println("note: the dialog has no title, so the button is searched everywhere")
	}
	// Scope by process, not by the dialog title: an embedded dialog carries a
	// name its program window does not, so a title search would miss it.
	modePress(root, walker, buttonName, dryRun, 14, "pid:"+strconv.Itoa(int(chosen.PID)), yes)
}
