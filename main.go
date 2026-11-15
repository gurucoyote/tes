//go:build windows

// chen reads the UIA tree of Windows windows and prints it as text.
//
// The command tree lives in root.go, one file per subcommand in cmd_*.go.
// This file keeps what all modes share: the cached node form, the window
// list, the sink and small helpers.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

var coordsMode bool

var controlTypes = map[int32]string{
	50000: "Button", 50001: "Calendar", 50002: "CheckBox", 50003: "ComboBox",
	50004: "Edit", 50005: "Hyperlink", 50006: "Image", 50007: "ListItem",
	50008: "List", 50009: "Menu", 50010: "MenuBar", 50011: "MenuItem",
	50012: "ProgressBar", 50013: "RadioButton", 50014: "ScrollBar", 50015: "Slider",
	50016: "Spinner", 50017: "StatusBar", 50018: "Tab", 50019: "TabItem",
	50020: "Text", 50021: "ToolBar", 50022: "ToolTip", 50023: "Tree",
	50024: "TreeItem", 50025: "Custom", 50026: "Group", 50027: "Thumb",
	50028: "DataGrid", 50029: "DataItem", 50030: "Document", 50031: "SplitButton",
	50032: "Window", 50033: "Pane", 50034: "Header", 50035: "HeaderItem",
	50036: "Table", 50037: "TitleBar", 50038: "Separator",
}

type node struct {
	kind      string
	name      string
	autoID    string
	class     string
	pid       int32
	offscreen bool
}

func (n node) line() string {
	var b strings.Builder
	b.WriteString(n.kind)
	if n.name != "" {
		b.WriteString(" " + strconv.Quote(n.name))
	}
	if n.autoID != "" {
		b.WriteString(" [id=" + n.autoID + "]")
	}
	if n.class != "" {
		b.WriteString(" {" + n.class + "}")
	}
	if n.offscreen {
		b.WriteString(" (offscreen)")
	}
	return b.String()
}

var (
	cache *wa.IUIAutomationCacheRequest
)

// cachedNode fetches a node with all properties in one call.
func cachedNode(e *wa.IUIAutomationElement) (node, error) {
	c, err := buildUpdatedCache(e, cache)
	if err != nil {
		// The outcome travels with the error, so a walk can tell "gone" from
		// "did not answer" without reading the text (Phase 6, chen-p3x).
		return node{}, &outcomeError{outcome: classifyReadError(err), msg: err.Error()}
	}
	defer c.Release()
	name, _ := cachedString(c, c.VTable().Get_CachedName)
	id, _ := cachedString(c, c.VTable().Get_CachedAutomationId)
	class, _ := cachedString(c, c.VTable().Get_CachedClassName)
	ct, _ := cachedInt(c, c.VTable().Get_CachedControlType)
	pid, _ := cachedInt(c, c.VTable().Get_CachedProcessId)
	kind, ok := controlTypes[ct]
	if !ok {
		kind = "CT-" + strconv.Itoa(int(ct))
	}
	return node{
		kind:      kind,
		name:      strings.ReplaceAll(name, "\n", " "),
		autoID:    id,
		class:     class,
		pid:       pid,
		offscreen: cachedBool(c, c.VTable().Get_CachedIsOffscreen),
	}, nil
}

func nextSibling(walker *wa.IUIAutomationTreeWalker, e *wa.IUIAutomationElement) *wa.IUIAutomationElement {
	next, err := walker.GetNextSiblingElement(e)
	e.Release()
	if err != nil {
		return nil
	}
	return next
}

// listWindows shows all top-level windows with kind, PID and process name.
// A ">" marks the window with the keyboard focus, "*" the candidates for
// --notifications.
func listWindows(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) {
	n := 0
	fg := foregroundWindow()
	scanWindows(root, walker, func(w winRef) bool {
		n++
		kind := w.kind
		if kind == "" {
			kind = "-"
		}
		name := w.node.name
		if len([]rune(name)) > 40 {
			name = string([]rune(name)[:39]) + "…"
		}
		if name == "" {
			name = "(no title)"
		}
		mark := "  "
		hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
		if fg != 0 && uintptr(hwnd) == fg {
			mark = "> "
		} else if w.candidat {
			mark = "* "
		}
		fmt.Printf("%s%3d  %-22s %-42s pid=%-6d %s\n", mark, w.index, kind, name, w.node.pid, w.process)
		return true
	})
	fmt.Printf("\n%d top-level windows, > = foreground, * = dialog/tooltip/toast/popup\n", n)
}

// buildVersion is set at build time (go build -ldflags "-X main.buildVersion=...")
var buildVersion = "dev"

// filterText narrows the event stream to a title or process part.
var filterText string

// readingOrder makes the tree print in reading order instead of the order the
// provider hands out its children.
var readingOrder bool

// windowTitleByIndex returns the title of the window with that number from the
// window list, so --pick can be used wherever a window name is wanted.
func windowTitleByIndex(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, index int) string {
	title := ""
	scanWindows(root, walker, func(w winRef) bool {
		if w.index == index {
			title = w.node.name
			return false
		}
		return true
	})
	return title
}

// inReadingOrder sorts siblings by position; see orderIndices for the rule.
func inReadingOrder(in []*wa.IUIAutomationElement) []*wa.IUIAutomationElement {
	pos := make([]positioned, len(in))
	for i, e := range in {
		if r, err := e.Get_CurrentBoundingRectangle(); err == nil {
			pos[i] = positioned{top: r.Top, left: r.Left, right: r.Right}
		}
	}
	order := orderIndices(pos)
	out := make([]*wa.IUIAutomationElement, 0, len(in))
	for _, k := range order {
		out = append(out, in[k])
	}
	return out
}

// openSink appends to the file instead of overwriting it and writes one header
// line per run, so the file tells later which run produced which lines.
func openSink(path string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sink not writable:", err)
		os.Exit(2)
	}
	header := fmt.Sprintf("--- %s  %s\n", time.Now().Format(time.RFC3339), strings.Join(os.Args[1:], " "))
	if _, err := f.WriteString(header); err != nil {
		fmt.Fprintln(os.Stderr, "sink not writable:", err)
		os.Exit(2)
	}
	os.Stdout = f
	fmt.Fprintf(os.Stderr, "writing to %s (append)\n", path)
}

// intArg reads a number from the arguments, otherwise the default value.
func intArg(args []string, i int, fallback int) int {
	if i < len(args) {
		if v, err := strconv.Atoi(args[i]); err == nil {
			return v
		}
	}
	return fallback
}
