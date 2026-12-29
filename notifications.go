//go:build windows

package main

// Recognise and classify windows: process name, kind (dialog, tooltip, toast,
// terminal, browser) and targeted reading of a window.
//
// Background: dialogs, tooltips and toasts are partly not reachable for NVDA
// at all (toasts cannot be focused, see symptome.md). Through the UIA tree
// they are readable, because they are normal windows with normal elements.
// Hence this tool instead of an NVDA add-on.

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	wa "github.com/hnakamur/w32uiautomation"
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess                = kernel32.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32.NewProc("QueryFullProcessImageNameW")
	procCloseHandle                = kernel32.NewProc("CloseHandle")
)

// processNameCache holds one answer per PID. A window list asks for the same
// PID once per window, and every miss opens the process and queries its image
// name - on a desktop with many terminals that was the same process opened
// twenty times in one scan (tes-edx, review G5).
var processNameCache sync.Map

// processName returns the file name of the process for a PID.
func processName(pid int32) string {
	if pid == 0 {
		return "?"
	}
	if cached, ok := processNameCache.Load(pid); ok {
		return cached.(string)
	}
	name := processNameUncached(pid)
	processNameCache.Store(pid, name)
	return name
}

func processNameUncached(pid int32) string {
	const PROCESS_QUERY_LIMITED_INFORMATION = 0x1000
	h, _, _ := procOpenProcess.Call(PROCESS_QUERY_LIMITED_INFORMATION, 0, uintptr(pid))
	if h == 0 {
		return "?"
	}
	defer procCloseHandle.Call(h)
	buf := make([]uint16, 600)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(h, 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return "?"
	}
	full := syscall.UTF16ToString(buf[:size])
	if i := strings.LastIndexAny(full, "\\/"); i >= 0 {
		return full[i+1:]
	}
	return full
}

// kindLabel classifies a window class. The second value says whether the
// window is a candidate for "something that NVDA does not reach or reaches
// badly".
func kindLabel(class string) (string, bool) {
	switch class {
	case "#32770":
		return "Dialog", true
	case "tooltips_class32":
		return "tooltip window", true
	case "Windows.UI.Core.CoreWindow":
		return "Toast/notification", true
	case "Xaml_WindowedPopupClass", "Microsoft.UI.Content.PopupWindowSiteBridge":
		return "Popup/Flyout", true
	case "Windows.UI.Composition.DesktopWindowContentBridge":
		return "XAML-Overlay", false
	case "CASCADIA_HOSTING_WINDOW_CLASS":
		return "Terminal", false
	case "ConsoleWindowClass":
		return "Console", false
	case "Chrome_WidgetWin_1":
		return "Chromium window", false
	case "Notepad":
		return "Editor", false
	case "CabinetWClass":
		return "Explorer", false
	case "Shell_TrayWnd":
		return "Taskbar", false
	case "Progman":
		return "Desktop", false
	}
	return "", false
}

type winRef struct {
	index    int
	elem     *wa.IUIAutomationElement
	node     node
	process  string
	kind     string
	candidat bool
}

// scanWindows goes through the top-level windows. The callback gets a valid
// pointer; whoever wants to keep it calls AddRef itself. The result is false
// when the list broke off before the last window: then nobody may conclude that
// a window is not there.
func scanWindows(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	fn func(w winRef) bool) bool {
	i := 0
	e, err := walker.GetFirstChildElement(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "first child:", err)
		return false
	}
	for ; e != nil; i++ {
		nd, _ := cachedNode(e)
		kind, cand := kindLabel(nd.class)
		w := winRef{
			index:    i + 1,
			elem:     e,
			node:     nd,
			process:  processName(nd.pid),
			kind:     kind,
			candidat: cand,
		}
		more := fn(w)
		if !more {
			e.Release()
			return true
		}
		next, err := walker.GetNextSiblingElement(e)
		e.Release()
		if err != nil {
			fmt.Fprintf(os.Stderr, "window list incomplete after window %d: %v\n", i+1, err)
			return false
		}
		e = next
	}
	return true
}

func (w winRef) header() string {
	kind := w.kind
	if kind == "" {
		kind = "Window"
	}
	name := w.node.name
	if name == "" {
		name = "(no title)"
	}
	s := fmt.Sprintf("[%d] %s  %s  pid=%d %s", w.index, kind, name, w.node.pid, w.process)
	if w.node.class != "" {
		s += "  {" + w.node.class + "}"
	}
	if w.node.offscreen {
		s += "  (offscreen)"
	}
	return cleanText(s)
}

// findWindowByIndex returns the window with the number from the list.
func findWindowByIndex(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	index int) *wa.IUIAutomationElement {
	var keep *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		if w.index == index {
			w.elem.AddRef()
			keep = w.elem
			return false
		}
		return true
	})
	return keep
}

// dumpCompact prints the tree of a window compactly: one node per line with
// kind and name, and where a TextPattern yields something, its first lines.
func dumpCompact(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget, indent string) walkStats {
	return walkTree(e, walker, maxDepth, b, func(child *wa.IUIAutomationElement, nd node, depth int, _ string) bool {
		pad := indent + strings.Repeat("  ", depth-1)
		line := nd.kind
		if nd.name != "" {
			line += " " + strings.TrimSpace(cleanText(nd.name))
		}
		fmt.Printf("%s%s\n", pad, line)
		if txt, state, _ := textOfElement(child); state == textKnown && strings.TrimSpace(txt) != "" {
			for _, l := range splitLines(txt, 8) {
				l = strings.TrimRight(l, " \t")
				if l == "" {
					continue
				}
				fmt.Printf("%s      %s\n", pad, cleanText(l))
			}
		}
		return true
	})
}

// xamlDialogHost reports whether a class hosts a WinUI/XAML content dialog.
// Windows 11 Notepad and other current apps no longer open a #32770 window for
// their prompts: the prompt lives inside the app window as a Popup (measured
// 12.11.2026, save prompt of Notepad: Window "Popup" with three buttons and the
// question as Text). Before this, report and the event stream said "no dialog
// open" while the prompt was on screen.
func xamlDialogHost(class string) bool {
	switch class {
	case "Popup", "ContentDialog", "Microsoft.UI.Xaml.Controls.ContentDialog":
		return true
	}
	return false
}

// looksLikeContentDialog decides from the content whether a Popup is a prompt
// and not a menu, a tooltip or a flyout: a prompt carries at least two buttons
// and a text long enough to be a sentence. Menus hold menu items with short
// labels and stay out.
func looksLikeContentDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget) bool {
	buttons, texts := 0, 0
	walkTree(e, walker, maxDepth, b, func(_ *wa.IUIAutomationElement, nd node, _ int, _ string) bool {
		switch nd.kind {
		case "Button":
			if strings.TrimSpace(nd.name) != "" {
				buttons++
			}
		case "Text":
			if len(strings.TrimSpace(nd.name)) >= 8 {
				texts++
			}
		}
		return buttons < 2 || texts < 1
	})
	return buttons >= 2 && texts >= 1
}

// embeddedDialog searches for an embedded dialog window inside a window.
func embeddedDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, b *budget) *wa.IUIAutomationElement {
	var matches *wa.IUIAutomationElement
	walkTree(e, walker, maxDepth, b, func(child *wa.IUIAutomationElement, nd node, depth int, via string) bool {
		// Word and Excel draw their classic dialogs (Seite einrichten,
		// Schriftart, Zellen formatieren) as child windows of class
		// bosa_sdm_*, not as top-level dialogs and not as NUIDialog. Without
		// this, the report said "no dialog open" while Page Setup was there
		// (measured 10.11.2026).
		// #32770 is the classic dialog class. A MessageBox owned by a tool
		// window is drawn as a child of class #32770 and is neither a
		// top-level window nor a NUIDialog; without this the report said "no
		// dialog open" and a press reported "no dialog of this program"
		// (measured 16.11.2026, tes-35x).
		if nd.class == "#32770" || nd.class == "NUIDialog" || nd.class == "NetUINetUIDialog" ||
			strings.HasPrefix(nd.class, "bosa_sdm") {
			child.AddRef()
			matches = child
			return false
		}
		// WinUI content dialogs: the container class alone is not enough
		// (tooltips and flyouts use Popup too), so the content decides.
		if xamlDialogHost(nd.class) && looksLikeContentDialog(child, walker, 4, b) {
			child.AddRef()
			matches = child
			return false
		}
		return true
	})
	return matches
}

// modeNotifications lists all candidates (dialog, tooltip, toast, popup) with
// content. That is the part that NVDA does not reach, or only with focus.
func modeNotifications(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int) {
	b := newBudget(seconds)
	found := 0
	deep := false
	scanWindows(root, walker, func(w winRef) bool {
		if !w.candidat && w.node.name == "" && w.kind == "" {
			// Windows without a title and without a classification usually are
			// helper windows; they are skipped, otherwise the output is noise.
			return true
		}
		if !w.candidat {
			return true
		}
		found++
		fmt.Println(w.header())
		// One budget for the whole listing: the same value answers "may I
		// open the next window" and "may I descend into this one"
		// (Phase 8, tes-ebg).
		deep = dumpCompact(w.elem, walker, maxDepth, b, "    ").deep || deep
		fmt.Println()
		return true
	})
	// Second pass: Office and similar programs do not put their dialogs into
	// the list as a window of their own, but as a child window in the middle
	// of the program window. Class NUIDialog, proven on 09.11.2026 on Excel.
	scanWindows(root, walker, func(w winRef) bool {
		if b.over() {
			return false
		}
		e := embeddedDialog(w.elem, walker, 4, b)
		if e == nil {
			return true
		}
		found++
		nd, _ := cachedNode(e)
		fmt.Printf("[%d] embedded dialog  %s  {%s}\n", w.index, cleanText(nd.name), cleanText(nd.class))
		deep = dumpCompact(e, walker, maxDepth, b, "    ").deep || deep
		fmt.Println()
		e.Release()
		return true
	})
	if found == 0 {
		fmt.Println("no dialog, tooltip, toast or popup open.")
	} else {
		fmt.Printf("%d candidates.\n", found)
	}
	if b.over() {
		fmt.Printf("%s, list incomplete.\n", b.reason())
	}
	if deep {
		fmt.Printf("depth limit %d reached, deeper elements are not shown.\n", maxDepth)
	}
}

// modeFind is the command: nothing found is exit 5, like everywhere else.
func modeFind(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, seconds int, pick int, onlyIn string) {
	if findElements(root, walker, name, maxDepth, seconds, pick, onlyIn) == 0 {
		os.Exit(exitNotFound)
	}
}

// findElements searches all windows for elements whose name contains the text
// and returns how many it printed.
func findElements(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	name string, maxDepth int, seconds int, pick int, onlyIn string) int {
	n := parseNeedle(name)
	scope := parseWindowScope(onlyIn)
	// The budget carries both limits of a search: the time, and the step
	// limit. A step is a match, so "50 is enough" is a budget value now and
	// not a second condition inside the visitor (Phase 8, tes-ebg).
	b := newBudget(seconds).withSteps(50)
	matches := 0
	var st walkStats
	budgetEnded := false
	listed := scanWindows(root, walker, func(w winRef) bool {
		// The walker ticks on every match, so the next window must not be
		// opened once the budget is over.
		if b.over() {
			// The budget stopped the scan before the next window was even
			// opened: that is as incomplete as a cut inside a tree.
			budgetEnded = true
			return false
		}
		if pick > 0 && w.index != pick {
			return true
		}
		hit, ok := scope.resolveWithin(w, walker, true, b)
		if !ok {
			return true
		}
		run := walkTree(hit.elem, walker, maxDepth, b, func(child *wa.IUIAutomationElement, nd node, depth int, via string) bool {
			if n.contains(nd) {
				matches++
				fmt.Printf("%s\n    at: %s\n    element: %s\n", hit.header, via, nd.line())
				return !b.tick()
			}
			return true
		})
		st.nodes += run.nodes
		st.cut += run.cut
		st.unreadable += run.unreadable
		st.deep = st.deep || run.deep
		if hit.borrowed {
			hit.elem.Release()
		}
		return true
	})
	// A walk that did not see everything cannot say "not found" and cannot say
	// "these are all" (tes-aik).
	var why []string
	if st.cut > 0 || budgetEnded {
		why = append(why, b.reason())
	}
	if st.deep {
		why = append(why, fmt.Sprintf("depth limit %d reached", maxDepth))
	}
	if st.unreadable > 0 || !listed {
		why = append(why, "some elements could not be read")
	}
	limits := strings.Join(why, ", ")
	switch {
	case matches == 0 && limits != "":
		fmt.Printf("no element %q found so far, but the walk was incomplete: %d nodes seen, %s. Raise --seconds or --depth and look again.\n", name, st.nodes, limits)
	case matches == 0 && onlyIn != "":
		fmt.Printf("no element %q in windows containing %q.\n", name, onlyIn)
	case matches == 0:
		fmt.Printf("no element %q found.\n", name)
	default:
		fmt.Printf("\n%d matches.\n", matches)
		if limits != "" {
			fmt.Printf("there may be more: %s.\n", limits)
		}
	}
	return matches
}
