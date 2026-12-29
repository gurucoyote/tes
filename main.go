//go:build windows

// tes reads the UIA tree of Windows windows and prints it as text.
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

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

var coordsMode bool

var (
	cache *wa.IUIAutomationCacheRequest
)

// cachedNode fetches a node with all properties in one call.
func cachedNode(e *wa.IUIAutomationElement) (node, error) {
	c, err := buildUpdatedCache(e, cache)
	if err != nil {
		// The outcome travels with the error, so a walk can tell "gone" from
		// "did not answer" without reading the text (Phase 6, tes-p3x).
		var hr uintptr
		if oe, ok := err.(*ole.OleError); ok {
			hr = oe.Code()
		}
		return node{}, hresultError(hr, fmt.Sprintf("%v (HRESULT 0x%08x)", err, uint32(hr)))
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
			pos[i] = positioned{top: int32(r.Top), left: int32(r.Left), right: int32(r.Right)}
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
