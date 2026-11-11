//go:build windows

// chen reads the UIA tree of Windows windows and prints it as text.
//
// Usage:
//
//	chen32.exe                          -> list windows (kind, process, PID)
//	chen32.exe --pick 3                 -> tree of window number 3
//	chen32.exe --text --pick 3          -> text of window number 3
//	chen32.exe "Notepad" 6 25           -> tree by title part, depth 6, 25 s
//	chen32.exe --text "hermes" 8 40     -> text by title part
//	chen32.exe --notifications          -> dialogs, tooltips, toasts, popups
//	chen32.exe --find "error"           -> find an element with this name
//
// Read only by default: nothing is clicked, typed or focused. Properties come
// from a cache request, so not every property costs a cross-process call.
package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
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
	cache    *wa.IUIAutomationCacheRequest
	nodes    int
	kAbsent  int
	kUnknown int
)

// cachedNode fetches a node with all properties in one call.
func cachedNode(e *wa.IUIAutomationElement) (node, error) {
	c, err := buildUpdatedCache(e, cache)
	if err != nil {
		return node{}, err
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

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  chen32.exe                        list windows
  chen32.exe --focused              element with the keyboard focus and its window
  chen32.exe --excel [--json]       read the active cell from the running Excel
  chen32.exe --excel --sheets       sheets of the workbook with the used range
  chen32.exe --excel --names        named ranges of the workbook
  chen32.exe --word                 Word: document, paragraph at the cursor, font
  chen32.exe --makro script.js      run a macro (goja, read and dialogs only)
  chen32.exe --excel --range A1:D4  read a range: display, number format, bold
  chen32.exe --press OK [--in TITLE] press a button; --in limits the search to a window
  chen32.exe --press OK --dry-run   show what would be hit
  chen32.exe --check OK [--in TITLE] which stage applies and whether it is allowed
  chen32.exe --toggle NAME          flip a checkbox or switch
  chen32.exe --select NAME          select an item
  chen32.exe --expand|--collapse NAME   expand or collapse
  chen32.exe --close TITLE [--pick N]   close a window
  chen32.exe --attrs [--pick N | TITLE] [--json]  font of the selection or of the text
  chen32.exe --report [--json]      open dialogs: text, buttons, default button
  chen32.exe --patterns NAME        which patterns an element offers
  chen32.exe --default NAME         legacy default action
  chen32.exe --pick 3               tree of window number 3
  chen32.exe --text --pick 3        text of window number 3
  chen32.exe --watch --pick 3       tree changes, 2s interval, 10 rounds
  chen32.exe ... --sink FILE        write the output to FILE (append) instead of the screen
  chen32.exe --events --pick 3 60   events of a window, 60 seconds
  chen32.exe --watch "title" 1 20   interval and round count adjustable
  chen32.exe "title part" [depth] [seconds]
  chen32.exe --text "title part" [depth] [seconds]
  chen32.exe --version              print the version
  chen32.exe --notifications [depth] [seconds]
  chen32.exe --find "text" [depth] [seconds]`)
}

// buildVersion is set at build time (go build -ldflags "-X main.buildVersion=...")
var buildVersion = "dev"

// extractSink takes --sink PATH or --sink=PATH out of the arguments. The
// output of every mode can then go to a file that an agent reads when it is
// working anyway, instead of searching for dialogs in a loop.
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

// extractFilter takes --filter TEXT or --filter=TEXT out of the arguments.
func extractFilter(args []string) []string {
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--reading-order":
			readingOrder = true
		case args[i] == "--filter" && i+1 < len(args):
			filterText = args[i+1]
			i++
		case args[i] == "--filter":
			fmt.Fprintln(os.Stderr, "option --filter needs a text")
			os.Exit(2)
		case strings.HasPrefix(args[i], "--filter="):
			filterText = strings.TrimPrefix(args[i], "--filter=")
		default:
			rest = append(rest, args[i])
		}
	}
	return rest
}

func extractSink(args []string) (string, []string) {
	path := ""
	rest := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--sink" && i+1 < len(args):
			path = args[i+1]
			i++
		case args[i] == "--sink":
			fmt.Fprintln(os.Stderr, "option --sink needs a file path")
			os.Exit(2)
		case strings.HasPrefix(args[i], "--sink="):
			path = strings.TrimPrefix(args[i], "--sink=")
		default:
			rest = append(rest, args[i])
		}
	}
	return path, rest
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

func main() {
	// COM in an STA requires that all calls stay on the thread that
	// initialised. Without that Go hands the goroutine over to another thread
	// between the calls, and events crash.
	runtime.LockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		fmt.Fprintln(os.Stderr, "CoInitializeEx:", err)
		os.Exit(1)
	}
	defer ole.CoUninitialize()

	auto, err := wa.NewUIAutomation()
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewUIAutomation:", err)
		os.Exit(1)
	}
	defer auto.Release()

	walker, err := wa.NewTreeWalker(auto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NewTreeWalker:", err)
		os.Exit(1)
	}
	defer walker.Release()

	root, err := auto.GetRootElement()
	if err != nil {
		fmt.Fprintln(os.Stderr, "GetRootElement:", err)
		os.Exit(1)
	}
	defer root.Release()

	if cache, err = createCacheRequest(auto); err != nil {
		fmt.Fprintln(os.Stderr, "CreateCacheRequest:", err)
		os.Exit(1)
	}
	defer cache.Release()
	for _, id := range []wa.PROPERTYID{
		wa.UIA_NamePropertyId,
		wa.UIA_AutomationIdPropertyId,
		wa.UIA_ClassNamePropertyId,
		wa.UIA_ControlTypePropertyId,
		wa.UIA_ProcessIdPropertyId,
		wa.UIA_IsOffscreenPropertyId,
	} {
		if err := addCachedProperty(cache, id); err != nil {
			fmt.Fprintln(os.Stderr, "AddProperty:", err)
		}
	}

	args := extractFilter(os.Args[1:])
	// --coords may stand anywhere: pull it out before the modes see the rest.
	for i := 0; i < len(args); i++ {
		if args[i] == "--coords" {
			coordsMode = true
			args = append(append([]string{}, args[:i]...), args[i+1:]...)
			i--
		}
	}
	// --act-log may stand anywhere: pull it out before the modes see the rest.
	for i := 0; i < len(args); i++ {
		if args[i] == "--act-log" && i+1 < len(args) {
			if err := openActLog(args[i+1]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			defer closeActLog()
			args = append(append([]string{}, args[:i]...), args[i+2:]...)
			i--
		}
	}
	eventSink := ""
	if sink, rest := extractSink(args); sink != "" {
		args = rest
		// The event stream writes JSON lines into the sink; every other mode
		// sends its human output there.
		isEvents := false
		for _, a := range args {
			if a == "--events" {
				isEvents = true
			}
		}
		if isEvents {
			eventSink = sink
			eventFilter = filterText
		} else {
			openSink(sink)
		}
	}
	if len(args) == 0 || args[0] == "--windows" {
		listWindows(root, walker)
		return
	}

	switch args[0] {
	case "--help", "-h":
		usage()
		return
	case "--version":
		fmt.Printf("chen32 %s\n", buildVersion)
		return
	case "--focused":
		modeFocused(auto, root, walker)
		return
	case "--excel":
		area, sheets, names, jsonOut, workbookChoice := "", false, false, false, ""
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--sheets":
				sheets = true
			case args[i] == "--names":
				names = true
			case args[i] == "--json":
				jsonOut = true
			case args[i] == "--range" && i+1 < len(args):
				area = args[i+1]
				i++
			case (args[i] == "--workbook" || args[i] == "--in") && i+1 < len(args):
				workbookChoice = args[i+1]
				i++
			}
		}
		modeExcel(root, walker, area, sheets, names, jsonOut, workbookChoice)
		return
	case "--notifications":
		depth, seconds := intArg(args, 1, 10), intArg(args, 2, 20)
		modeNotifications(root, walker, depth, seconds)
		return
	case "--press":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		dry, onlyIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				onlyIn = args[i+1]
				i++
			}
		}
		modePress(root, walker, args[1], dry, 14, onlyIn, yes)
		return
	case "--macro-from-log":
		// --macro-from-log PFAD [--out DATEI]: build a macro from an act log.
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		out := ""
		if len(args) > 3 && args[2] == "--out" {
			out = args[3]
		}
		modeMacroFromLog(args[1], out)
		return
	case "--send-text":
		// chen32.exe --send-text "Text" --in "Fenster" [--pick N] [--yes] [--dry-run]
		// Keyboard path: the window must already be in front.
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		text := args[1]
		scope := ""
		dry, yes := false, false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				scope = args[i+1]
				i++
			case args[i] == "--pick" && i+1 < len(args):
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					if title := windowTitleByIndex(root, walker, n); title != "" {
						scope = title
					}
				}
				i++
			default:
				fmt.Fprintf(os.Stderr, "--send-text does not take %s\n", args[i])
				os.Exit(2)
			}
		}
		modeSendText(root, walker, text, scope, yes, dry)
		return
	case "--type":
		// chen32.exe --type "Text" --in "Fenster" [--pick N] [--yes] [--dry-run]
		// The field is named with --field, or it is the field in the window.
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		text := args[1]
		field, onlyIn := "", ""
		dry, yes := false, false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				onlyIn = args[i+1]
				i++
			case args[i] == "--field" && i+1 < len(args):
				field = args[i+1]
				i++
			case args[i] == "--pick" && i+1 < len(args):
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					if title := windowTitleByIndex(root, walker, n); title != "" {
						onlyIn = title
					}
				}
				i++
			default:
				fmt.Fprintf(os.Stderr, "--type does not take %s\n", args[i])
				os.Exit(2)
			}
		}
		modeType(root, walker, text, field, onlyIn, yes, dry)
		return
	case "--toggle", "--select", "--expand", "--collapse":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		dry, onlyIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				onlyIn = args[i+1]
				i++
			}
		}
		modeAction(root, walker, strings.TrimPrefix(args[0], "--"), args[1], dry, 14, onlyIn, yes)
		return
	case "--close":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		title, index, dry := "", 0, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--pick" && i+1 < len(args):
				index = intArg(args, i+1, 0)
				i++
			case !strings.HasPrefix(args[i], "--"):
				title = args[i]
			}
		}
		modeClose(root, walker, title, index, dry)
		return
	case "--check":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		onlyIn, yes := "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				onlyIn = args[i+1]
				i++
			}
		}
		modeCheck(root, walker, args[1], 14, onlyIn, yes)
		return
	case "--patterns":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		onlyIn := ""
		if len(args) >= 4 && args[2] == "--in" {
			onlyIn = args[3]
		}
		modePatterns(root, walker, args[1], 14, onlyIn)
		return
	case "--default":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		dry, onlyIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				onlyIn = args[i+1]
				i++
			}
		}
		modeDefault(root, walker, args[1], dry, 14, onlyIn, yes)
		return
	case "--word":
		jsonOut := false
		for _, a := range args[1:] {
			if a == "--json" {
				jsonOut = true
			}
		}
		modeWord(root, walker, jsonOut)
		return
	case "--attrs":
		title, index, jsonOut := "", 0, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--json":
				jsonOut = true
			case args[i] == "--pick" && i+1 < len(args):
				index = intArg(args, i+1, 0)
				i++
			case strings.HasPrefix(args[i], "--"):
				fmt.Fprintf(os.Stderr, "unknown option: %s\n", args[i])
				os.Exit(2)
			default:
				title = args[i]
			}
		}
		modeAttrs(root, walker, title, index, jsonOut)
		return
	case "--formats", "--dump-attributes":
		// Same argument shape as --attrs: a window title, --pick N, --json.
		formats := args[0] == "--formats"
		title, index, jsonOut, paragraph := "", 0, false, 1
		savePath, againstPath := "", ""
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--json":
				jsonOut = true
			case args[i] == "--save" && i+1 < len(args):
				savePath = args[i+1]
				i++
			case args[i] == "--against" && i+1 < len(args):
				againstPath = args[i+1]
				i++
			case args[i] == "--para" && i+1 < len(args):
				paragraph = intArg(args, i+1, 1)
				i++
			case args[i] == "--pick" && i+1 < len(args):
				index = intArg(args, i+1, 0)
				i++
			case strings.HasPrefix(args[i], "--"):
				fmt.Fprintf(os.Stderr, "unknown option: %s\n", args[i])
				os.Exit(2)
			default:
				title = args[i]
			}
		}
		if formats {
			modeFormats(root, walker, title, index, jsonOut, savePath, againstPath)
		} else {
			modeDumpAttributes(root, walker, title, index, paragraph)
		}
		return
	case "--macro", "--makro":
		if len(args) < 2 {
			fmt.Println("usage: chen32.exe --macro script.js")
			os.Exit(1)
		}
		jsonOut := false
		for _, a := range args[2:] {
			if a == "--json" {
				jsonOut = true
			}
		}
		modeMacro(root, walker, args[1], jsonOut)
		return
	case "--shot":
		modeShot(root, walker, args[1:])
		return
	case "--report":
		depth, seconds := 8, 20
		jsonOut := false
		pressTarget := ""
		pressYes, pressDry := false, false
		numbers := 0
		rest := args[1:]
		for i := 0; i < len(rest); i++ {
			a := rest[i]
			switch {
			case a == "--json":
				jsonOut = true
			case a == "--yes":
				pressYes = true
			case a == "--states":
				debugStates = true
			case a == "--dry-run":
				pressDry = true
			case a == "--press":
				// Report and act in one call: the number from the report or
				// the button name. Without a value the next argument is the
				// target, so both --press 1 and --press "Ja" work.
				if i+1 >= len(rest) {
					fmt.Fprintln(os.Stderr, "--press needs a dialog number or a button name")
					os.Exit(2)
				}
				i++
				pressTarget = rest[i]
			case strings.HasPrefix(a, "--"):
				// Reported instead of silently dropped: unknown options next
				// to --report used to be ignored without a word.
				fmt.Fprintf(os.Stderr, "--report does not take %s\n", a)
				fmt.Fprintln(os.Stderr, "to act on a dialog use: --report --press NUMBER|NAME [--yes]")
				os.Exit(2)
			default:
				n, err := strconv.Atoi(a)
				if err != nil {
					fmt.Fprintf(os.Stderr, "--report takes numbers for depth and seconds, not %q\n", a)
					os.Exit(2)
				}
				numbers++
				if numbers == 1 {
					depth = n
				} else {
					seconds = n
				}
			}
		}
		if pressTarget != "" {
			modeReportPress(root, walker, pressTarget, depth, seconds, pressYes, pressDry, jsonOut)
			return
		}
		modeReport(root, walker, depth, seconds, jsonOut)
		return
	case "--find":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		needle := args[1]
		depth, seconds := intArg(args, 2, 12), intArg(args, 3, 30)
		modeFind(root, walker, needle, depth, seconds)
		return
	}

	// From here it is about exactly one window: by number or by title part.
	textMode := false
	watchMode := false
	if args[0] == "--text" {
		textMode = true
		args = args[1:]
	}
	if len(args) > 0 && args[0] == "--watch" {
		watchMode = true
		args = args[1:]
	}
	eventMode := false
	if len(args) > 0 && args[0] == "--events" {
		eventMode = true
		args = args[1:]
	}

	// Anything that still looks like an option here is a typo: it would
	// otherwise be searched for as a window title and reported as missing.
	if strings.HasPrefix(args[0], "-") && args[0] != "--pick" {
		fmt.Fprintf(os.Stderr, "unknown option: %s\n", args[0])
		usage()
		os.Exit(2)
	}

	// The event stream works without a window: it watches the desktop and
	// reports dialogs as they come and go. A window is optional (--pick N).
	// Without this, the number of seconds was taken for a window title.
	if eventMode {
		tgt := root
		rest := args
		if len(rest) >= 2 && rest[0] == "--pick" {
			if n, err := strconv.Atoi(rest[1]); err == nil {
				if e := findWindowByIndex(root, walker, n); e != nil {
					tgt = e
				}
			}
			rest = rest[2:]
		}
		modeEvents(auto, root, walker, tgt, intArg(rest, 0, 60), eventSink)
		return
	}

	var target *wa.IUIAutomationElement
	if len(args) > 0 && args[0] == "--pick" {
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		index, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "no window number:", args[1])
			os.Exit(2)
		}
		target = findWindowByIndex(root, walker, index)
		if target == nil {
			fmt.Fprintf(os.Stderr, "no window with number %d\n", index)
			os.Exit(2)
		}
		args = append(args[:1], args[2:]...)
		args = args[1:]
	} else {
		if len(args) == 0 {
			usage()
			os.Exit(2)
		}
		needle := strings.ToLower(args[0])
		for e, err := walker.GetFirstChildElement(root); err == nil && e != nil; {
			if target == nil {
				name, _ := e.Get_CurrentName()
				class, _ := e.Get_CurrentCurrentClassName()
				if strings.Contains(strings.ToLower(name), needle) || strings.Contains(strings.ToLower(class), needle) {
					e.AddRef()
					target = e
				}
			}
			e = nextSibling(walker, e)
		}
		if target == nil {
			fmt.Fprintf(os.Stderr, "no window %q found\n", args[0])
			os.Exit(2)
		}
		args = args[1:]
	}
	defer target.Release()

	maxDepth := intArg(args, 0, 8)
	seconds := intArg(args, 1, 20)
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)

	if watchMode {
		interval := intArg(args, 0, 2)
		rounds := intArg(args, 1, 10)
		depth := intArg(args, 2, 10)
		modeWatch(target, walker, depth, interval, rounds)
		return
	}

	if tn, err := cachedNode(target); err == nil {
		fmt.Printf("window: %s\n\n", tn.line())
	}

	if textMode {
		dumpText(target, walker, maxDepth, func() bool { return time.Now().After(deadline) })
		if time.Now().After(deadline) {
			fmt.Printf("\ntime limit %ds reached, tree incomplete\n", seconds)
		}
		fmt.Printf("\n%d nodes, max depth %d\n", nodes, maxDepth)
		return
	}

	truncated := ""
	var walk func(e *wa.IUIAutomationElement, depth int)
	walk = func(e *wa.IUIAutomationElement, depth int) {
		if depth > maxDepth || truncated != "" {
			return
		}
		// Collect first, release later: nextSibling releases the element it is
		// given, so a released child must not be used afterwards.
		children := []*wa.IUIAutomationElement{}
		for c, err := walker.GetFirstChildElement(e); err == nil && c != nil; {
			children = append(children, c)
			if len(children) > 5000 {
				break
			}
			next, nerr := walker.GetNextSiblingElement(c)
			if nerr != nil {
				break
			}
			c = next
		}
		if len(children) == 0 {
			return
		}
		if readingOrder {
			children = inReadingOrder(children)
		}
		for sib := 0; sib < len(children); sib++ {
			child := children[sib]
			if time.Now().After(deadline) {
				truncated = fmt.Sprintf("Zeitgrenze %ds erreicht, Baum unvollstaendig", seconds)
				child.Release()
				return
			}
			if sib > 5000 {
				truncated = "Geschwistergrenze 5000 erreicht, Teilbaum unvollstaendig"
				child.Release()
				return
			}
			nodes++
			if nd, err := cachedNode(child); err == nil {
				line := nd.line()
				if coordsMode {
					// --coords appends the geometry: the reading order can then be
					// checked against where things really stand.
					if r, rerr := child.Get_CurrentBoundingRectangle(); rerr == nil {
						line += fmt.Sprintf("  [%d,%d %dx%d]", r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top)
					}
				}
				fmt.Printf("%s%s\n", strings.Repeat("  ", depth), line)
			} else {
				fmt.Printf("%s<unreadable: %v>\n", strings.Repeat("  ", depth), err)
			}
			walk(child, depth+1)
		}
		for _, c := range children {
			c.Release()
		}
	}
	walk(target, 1)
	if truncated != "" {
		fmt.Println("\n" + truncated)
	}
	fmt.Printf("\n%d nodes, max depth %d\n", nodes, maxDepth)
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
