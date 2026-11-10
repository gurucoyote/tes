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
	kind string // "text", "button", "field"
	text string
	k    button
	top  uint32
	left uint32
}

// afterReadingFlow sorts from top to bottom and within a line from left to
// right. Lines are grouped by the top edge, with tolerance, because texts of
// one line rarely start pixel exact.
func byReadingOrder(p []item) {
	sort.SliceStable(p, func(i, j int) bool {
		const tolerance = uint32(8)
		if p[i].top+tolerance < p[j].top {
			return true
		}
		if p[j].top+tolerance < p[i].top {
			return false
		}
		return p[i].left < p[j].left
	})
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
	}
	var list []item
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth {
			return false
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
					list = append(list, item{kind: "text", text: t, top: r.Top, left: r.Left})
				}
			case "Button":
				list = append(list, item{
					kind: "button",
					k: func() button {
						def, by := isDefaultByName(cnd.name)
						st, _ := legacyState(child)
						return button{
							Name:      strings.TrimSpace(cnd.name),
							Kind:      cnd.class,
							Default:   def,
							DefaultBy: by,
							State:     st,
							Pattern:   patternName(child),
						}
					}(),
					top: r.Top, left: r.Left,
				})
			case "Edit":
				f := strings.TrimSpace(cnd.name)
				if f == "" {
					f = "(field without a name)"
				}
				list = append(list, item{kind: "field", text: f, top: r.Top, left: r.Left})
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
	for _, p := range list {
		switch p.kind {
		case "text":
			d.Texts = append(d.Texts, p.text)
		case "button":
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
		if anyState {
			b.Default = b.State&stateSystemDefault != 0
			b.DefaultBy = ""
			if b.Default {
				b.DefaultBy = "state"
			}
			continue
		}
		b.Default, b.DefaultBy = isDefaultByName(b.Name)
	}
	return d
}

// collectDialogs finds own and embedded dialogs.
func collectDialogs(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool) []*dialog {
	var out []*dialog
	scanWindows(root, walker, func(w winRef) bool {
		if deadline() {
			return false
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
	return out
}

// modeReport prints the report. jsonOut true returns JSON for the agent.
func modeReport(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int, jsonOut bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	list := collectDialogs(root, walker, maxDepth, func() bool {
		return time.Now().After(deadline)
	})
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if list == nil {
			list = []*dialog{}
		}
		enc.Encode(list)
		return
	}
	if len(list) == 0 {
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
}

// modeReportPress reads the open dialogs and presses one button in the same
// call: the dialog number from the report or the button name. The press itself
// runs through modePress, so stage, foreground policy, the legacy layer and the
// confirmation are exactly the ones of a plain --press.
func modeReportPress(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	target string, maxDepth int, seconds int, yes bool, dryRun bool, jsonOut bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	list := collectDialogs(root, walker, maxDepth, func() bool {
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
