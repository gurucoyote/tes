//go:build windows

package main

// Dialog report: what an open window wants. That is the part where a
// screen reader fails when the dialog gets no focus or reads only fragments.
// tes walks the tree and orders: title, process, texts in tree order,
// buttons, default button.

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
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
	defer p.Release()
	vtbl := *(*uintptr)(unsafe.Pointer(p))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(3+8)*unsafe.Sizeof(uintptr(0))))
	var state uint32
	hr, _, _ = syscall.SyscallN(fn, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return 0, fmt.Errorf("state call failed (HRESULT 0x%08x)", uint32(hr))
	}
	return state, nil
}

var (
	user32Report           = syscall.NewLazyDLL("user32.dll")
	procSendMessageTimeout = user32Report.NewProc("SendMessageTimeoutW")
)

// dmGetDefID is DM_GETDEFID from winuser.h.
const dmGetDefID = 0x0400

// dialogDefaultID asks a standard dialog window which of its buttons is the
// default. The answer arrives in the low word, marked by 0x534B in the high
// word. Word's own dialog class (bosa_sdm_*) and the NUI dialogs do not answer
// (measured 13.11.2026), so the caller falls back to the state and then to the
// name. DM_GETDEFID is WM_USER+0: only for a dialog window does it have this
// meaning, any other window would run a message of its own.
func dialogDefaultID(e *wa.IUIAutomationElement, class string) int {
	if class != "#32770" {
		return 0
	}
	h, err := e.Get_CurrentNativeWindowHandle()
	if err != nil || h == 0 {
		return 0
	}
	var res uintptr
	// SMTO_ABORTIFHUNG: a dialog that hangs must not hang the reader.
	ok, _, _ := procSendMessageTimeout.Call(uintptr(h), dmGetDefID, 0, 0, 2, 500, uintptr(unsafe.Pointer(&res)))
	if ok == 0 || (res>>16)&0xFFFF != 0x534B {
		return 0
	}
	return int(res & 0xFFFF)
}

// patternName says in one word how the element is operated.
func patternName(e *wa.IUIAutomationElement) string {
	for _, m := range []struct {
		id   int32
		name string
	}{
		{10000, "press"},
		{10015, "toggle"},
		{10010, "select"},
		{10005, "expand"},
		{10018, "legacy layer"},
	} {
		if p, _ := currentPattern(e, wa.PATTERNID(m.id)); p != nil {
			p.Release()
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
	top   int32
	left  int32
	right int32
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

// describeDialog reads a dialog until the budget is over.
func describeDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, eingebettet bool, b *budget) *dialog {
	nd, _ := cachedNode(e)
	d := &dialog{
		Title:     strings.TrimSpace(nd.name),
		ClassName: nd.class,
		Process:   processName(nd.pid),
		PID:       nd.pid,
		Embedded:  eingebettet,
		Texts:     []string{},
		Buttons:   []button{},

		defaultID: dialogDefaultID(e, nd.class),
	}
	var list []item
	more := 0
	walkTree(e, walker, maxDepth, b, func(child *wa.IUIAutomationElement, cnd node, _ int, _ string) bool {
		var it item
		switch cnd.kind {
		case "Text":
			t := strings.TrimSpace(cnd.name)
			if t == "" {
				return true
			}
			if len(list) >= 60 {
				more++
				return true
			}
			it.kind, it.text = "text", t
		case "Button":
			st, _ := legacyState(child)
			it.kind = "button"
			it.k = button{
				Name:    strings.TrimSpace(cnd.name),
				AutoID:  strings.TrimSpace(cnd.autoID),
				Kind:    cnd.class,
				State:   st,
				Pattern: patternName(child),
			}
		case "Edit":
			it.kind, it.text = "field", strings.TrimSpace(cnd.name)
			if it.text == "" {
				it.text = "(field without a name)"
			}
		default:
			return true
		}
		r, _ := child.Get_CurrentBoundingRectangle()
		it.top, it.left, it.right = int32(r.Top), int32(r.Left), int32(r.Right)
		list = append(list, it)
		return true
	})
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
	if more > 0 {
		d.Texts = append(d.Texts, fmt.Sprintf("... %d more texts", more))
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
	maxDepth int, b *budget) ([]*dialog, bool) {
	return collectDialogsOwned(root, walker, maxDepth, b, 0)
}

// collectDialogsOwned does the same but only for windows of one process when pid
// is not zero. A watcher bound to one window passes its pid: scanning every
// top-level window with the embedded-dialog search costs seconds per round and
// stalls the event stream (measured 12.11.2026).
// The second return value says whether the scan saw every window before the
// budget ended it. A report that stopped early looks the same as a window
// without dialogs, and that is the lie Phase 4 is about (tes-res).
func collectDialogsOwned(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget, pid int32) ([]*dialog, bool) {
	var out []*dialog
	complete := true
	listed := scanWindows(root, walker, func(w winRef) bool {
		if b.over() {
			complete = false
			return false
		}
		if pid != 0 && w.node.pid != pid {
			return true
		}
		if w.candidat && (w.kind == "Dialog" || w.node.class == "#32770") {
			out = append(out, describeDialog(w.elem, walker, maxDepth, false, b))
			return true
		}
		if e := embeddedDialog(w.elem, walker, 4, b); e != nil {
			out = append(out, describeDialog(e, walker, maxDepth, true, b))
			e.Release()
		}
		return true
	})
	// The budget may also have ended the walk inside the last window.
	return out, complete && listed && !b.over()
}

// reportOutput is the JSON form of a report. It used to be a bare list of
// dialogs. The observation fields say whether the scan saw every window, so a
// reader can tell "no dialog open" from "stopped before I could look", which is
// the difference Phase 4 is about (tes-res).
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
	b := newBudget(seconds)
	list, complete := collectDialogs(root, walker, maxDepth, b)
	reason := ""
	if !complete {
		reason = "the window list broke off"
		if b.over() {
			reason = fmt.Sprintf("time limit %ds reached", seconds)
		}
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
		fmt.Printf("dialog %d: %s\n", i+1, cleanText(d.Title))
		if d.Title == "" {
			fmt.Printf("dialog %d: (no title)\n", i+1)
		}
		fmt.Printf("  process: %s (pid %d), %s, %s\n", d.Process, d.PID, cleanText(d.ClassName), kind)
		if len(d.Texts) > 0 {
			fmt.Println("  text:")
			for _, t := range d.Texts {
				fmt.Printf("    %s\n", cleanText(t))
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
				if debugStates || os.Getenv("TES_BUTTON_STATES") != "" {
					extra += fmt.Sprintf(" state=0x%08x", k.State)
				}
				if k.Pattern != "" {
					extra += " (" + k.Pattern + ")"
				}
				fmt.Printf("    %s%s\n", cleanText(k.Name), extra)
			}
		}
		if len(d.Fields) > 0 {
			fmt.Println("  input fields:")
			for _, f := range d.Fields {
				fmt.Printf("    %s\n", cleanText(f))
			}
		}
		fmt.Println()
	}
	if !complete {
		// The list may be missing windows, and a reader must know that
		// before drawing conclusions from what is not in it (tes-res).
		fmt.Printf("incomplete: %s, windows after that point were not scanned\n", reason)
	}
}

// defaultButton is the button a dialog number stands for, "" when the dialog
// names none. Taking the first one instead pressed whatever stands on top,
// which in a window with a title bar is its close button.
func defaultButton(d *dialog) string {
	for _, b := range d.Buttons {
		if b.Default {
			return b.Name
		}
	}
	return ""
}

// modeReportPress reads the open dialogs and presses one button in the same
// call: the dialog number from the report or the button name. The press itself
// runs through modePress, so stage, foreground policy, the legacy layer and the
// confirmation are exactly the ones of a plain --press.
func modeReportPress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	target string, maxDepth int, seconds int, yes bool, dryRun bool, jsonOut bool) {
	b := newBudget(seconds)
	list, complete := collectDialogs(root, walker, maxDepth, b)
	if !complete {
		fmt.Fprintln(os.Stderr, "note: the scan was incomplete, there may be more dialogs. Raise --seconds to see them.")
	}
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
		buttonName = defaultButton(chosen)
		if buttonName == "" {
			names := []string{}
			for _, b := range chosen.Buttons {
				names = append(names, b.Name)
			}
			fmt.Fprintf(os.Stderr, "refused: dialog %d (%s) names no default button, give the button name instead [%s]\n",
				n, cleanText(chosen.Title), cleanText(strings.Join(names, ", ")))
			os.Exit(3)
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
				fmt.Fprintf(os.Stderr, "  dialog %d: %s [%s]\n", i+1, cleanText(d.Title), cleanText(strings.Join(names, ", ")))
			}
			os.Exit(2)
		case len(titles) > 1:
			fmt.Fprintf(os.Stderr, "%q appears in %d dialogs (%s); give the dialog number instead\n",
				target, len(titles), cleanText(strings.Join(titles, ", ")))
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
	fmt.Printf("dialog %d: %s\n", number, cleanText(chosen.Title))
	fmt.Printf("pressing: %q\n", buttonName)
	if chosen.Title == "" {
		fmt.Println("note: the dialog has no title, so the button is searched everywhere")
	}
	// Scope by process, not by the dialog title: an embedded dialog carries a
	// name its program window does not, so a title search would miss it.
	modePress(root, walker, buttonName, dryRun, 14, "pid:"+strconv.Itoa(int(chosen.PID)), yes)
}
