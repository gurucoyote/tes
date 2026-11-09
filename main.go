//go:build windows

// chen liest den UIA-Baum von Windows-Fenstern und gibt ihn als Text aus.
//
// Aufruf:
//
//	chen32.exe                          -> Fenster auflisten (Art, Prozess, PID)
//	chen32.exe --pick 3                 -> Baum des Fensters Nr. 3
//	chen32.exe --text --pick 3          -> Text des Fensters Nr. 3
//	chen32.exe "Notepad" 6 25           -> Baum per Titelteil, Tiefe 6, 25 s
//	chen32.exe --text "hermes" 8 40     -> Text per Titelteil
//	chen32.exe --notifications          -> Dialoge, Tooltips, Toasts, Popups
//	chen32.exe --find "Fehler"          -> Element mit diesem Namen suchen
//
// Reiner Lesevorgang: nichts wird geklickt, getippt oder fokussiert.
// Eigenschaften kommen aus einem Cache-Request, damit nicht jede Eigenschaft
// einen eigenen prozessübergreifenden Aufruf kostet.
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

// cachedNode holt einen Knoten mit allen Eigenschaften in einem Aufruf.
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

// listWindows zeigt alle Top-Level-Fenster mit Art, PID und Prozessnamen.
// Ein ">" markiert das Fenster mit dem Tastaturfokus, "*" die Kandidaten für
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
			name = "(ohne Titel)"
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
	fmt.Printf("\n%d Top-Level-Fenster, > = Vordergrund, * = Dialog/Tooltip/Toast/Popup\n", n)
}

func usage() {
	fmt.Fprintln(os.Stderr, `Aufruf:
  chen32.exe                        Fenster auflisten
  chen32.exe --focused              Element mit Tastaturfokus und sein Fenster
  chen32.exe --excel                aktive Zelle aus dem laufenden Excel lesen
  chen32.exe --excel --sheets       Blätter der Mappe mit benutztem Bereich
  chen32.exe --excel --names        benannte Bereiche der Mappe
  chen32.exe --word                 Word: Dokument, Absatz am Cursor, Schrift
  chen32.exe --makro skript.js      Makro ausfuehren (goja, nur Lesen + Dialoge)
  chen32.exe --excel --range A1:D4  Bereich lesen: Anzeige, Zahlenformat, fett
  chen32.exe --press OK [--in TITEL] Knopf drücken; --in beschränkt auf ein Fenster
  chen32.exe --press OK --dry-run   zeigt, was getroffen würde
  chen32.exe --check OK [--in TITEL] welche Stufe gilt und ob es erlaubt ist
  chen32.exe --toggle NAME          Haken oder Umschalter betätigen
  chen32.exe --select NAME          Eintrag auswählen
  chen32.exe --expand|--collapse NAME   auf- oder zuklappen
  chen32.exe --close TITEL [--pick N]  Fenster schließen
  chen32.exe --attrs [--pick N | TITEL]  Schriftformat der Auswahl oder des Textes
  chen32.exe --report [--json]     offene Dialoge: Text, Knöpfe, Vorgabeknopf
  chen32.exe --patterns NAME       welche Muster ein Element anbietet
  chen32.exe --default NAME        Vordergrundaktion der alten Schicht
  chen32.exe --pick 3               Baum des Fensters Nr. 3
  chen32.exe --text --pick 3        Text des Fensters Nr. 3
  chen32.exe --watch --pick 3       Änderungen am Baum, 2s Takt, 10 Runden
  chen32.exe --events --pick 3 60   Ereignisse eines Fensters, 60 Sekunden
  chen32.exe --watch "Titel" 1 20   Takt und Rundenzahl einstellbar
  chen32.exe "Titelteil" [tiefe] [sekunden]
  chen32.exe --text "Titelteil" [tiefe] [sekunden]
  chen32.exe --notifications [tiefe] [sekunden]
  chen32.exe --find "Text" [tiefe] [sekunden]`)
}

func main() {
	// COM im STA verlangt, dass alle Aufrufe auf dem Thread bleiben, der
	// initialisiert hat. Ohne das liefert Go den Goroutine zwischen den
	// Aufrufen an einen anderen Thread weiter, und Ereignisse stürzen ab.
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

	args := os.Args[1:]
	if len(args) == 0 || args[0] == "--windows" {
		listWindows(root, walker)
		return
	}

	switch args[0] {
	case "--help", "-h":
		usage()
		return
	case "--focused":
		modeFocused(auto, root, walker)
		return
	case "--excel":
		bereich, blaetter, namen, jsonAus, mappeWahl := "", false, false, false, ""
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--sheets":
				blaetter = true
			case args[i] == "--names":
				namen = true
			case args[i] == "--json":
				jsonAus = true
			case args[i] == "--range" && i+1 < len(args):
				bereich = args[i+1]
				i++
			case (args[i] == "--mappe" || args[i] == "--in") && i+1 < len(args):
				mappeWahl = args[i+1]
				i++
			}
		}
		modeExcel(root, walker, bereich, blaetter, namen, jsonAus, mappeWahl)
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
		dry, nurIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				nurIn = args[i+1]
				i++
			}
		}
		modePress(root, walker, args[1], dry, 14, nurIn, yes)
		return
	case "--toggle", "--select", "--expand", "--collapse":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		dry, nurIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				nurIn = args[i+1]
				i++
			}
		}
		modeAction(root, walker, strings.TrimPrefix(args[0], "--"), args[1], dry, 14, nurIn, yes)
		return
	case "--close":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		titel, index, dry := "", 0, false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--pick" && i+1 < len(args):
				index = intArg(args, i+1, 0)
				i++
			case !strings.HasPrefix(args[i], "--"):
				titel = args[i]
			}
		}
		modeClose(root, walker, titel, index, dry)
		return
	case "--check":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		nurIn, yes := "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				nurIn = args[i+1]
				i++
			}
		}
		modeCheck(root, walker, args[1], 14, nurIn, yes)
		return
	case "--patterns":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		nurIn := ""
		if len(args) >= 4 && args[2] == "--in" {
			nurIn = args[3]
		}
		modePatterns(root, walker, args[1], 14, nurIn)
		return
	case "--default":
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		dry, nurIn, yes := false, "", false
		for i := 2; i < len(args); i++ {
			switch {
			case args[i] == "--dry-run":
				dry = true
			case args[i] == "--yes":
				yes = true
			case args[i] == "--in" && i+1 < len(args):
				nurIn = args[i+1]
				i++
			}
		}
		modeDefault(root, walker, args[1], dry, 14, nurIn, yes)
		return
	case "--word":
		jsonAus := false
		for _, a := range args[1:] {
			if a == "--json" {
				jsonAus = true
			}
		}
		modeWord(root, walker, jsonAus)
		return
	case "--attrs":
		titel, index := "", 0
		for i := 1; i < len(args); i++ {
			if args[i] == "--pick" && i+1 < len(args) {
				index = intArg(args, i+1, 0)
				i++
			} else if !strings.HasPrefix(args[i], "--") {
				titel = args[i]
			}
		}
		modeAttrs(root, walker, titel, index)
		return
	case "--makro":
		if len(args) < 2 {
			fmt.Println("Nutzung: chen32.exe --makro skript.js")
			os.Exit(1)
		}
		jsonAus := false
		for _, a := range args[2:] {
			if a == "--json" {
				jsonAus = true
			}
		}
		modeMakro(root, walker, args[1], jsonAus)
		return
	case "--report":
		tiefe, sekunden := intArg(args, 1, 8), intArg(args, 2, 20)
		jsonAus := false
		for _, a := range args[1:] {
			if a == "--json" {
				jsonAus = true
			}
		}
		modeReport(root, walker, tiefe, sekunden, jsonAus)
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

	// Ab hier geht es um genau ein Fenster: per Nummer oder per Titelteil.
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

	var target *wa.IUIAutomationElement
	if len(args) > 0 && args[0] == "--pick" {
		if len(args) < 2 {
			usage()
			os.Exit(2)
		}
		index, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "keine Fensternummer:", args[1])
			os.Exit(2)
		}
		target = findWindowByIndex(root, walker, index)
		if target == nil {
			fmt.Fprintf(os.Stderr, "kein Fenster mit Nummer %d\n", index)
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
			fmt.Fprintf(os.Stderr, "kein Fenster mit %q gefunden\n", args[0])
			os.Exit(2)
		}
		args = args[1:]
	}
	defer target.Release()

	maxDepth := intArg(args, 0, 8)
	seconds := intArg(args, 1, 20)
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)

	if eventMode {
		secs := intArg(args, 0, 20)
		modeEvents(auto, target, secs)
		return
	}

	if watchMode {
		interval := intArg(args, 0, 2)
		runden := intArg(args, 1, 10)
		depth := intArg(args, 2, 10)
		modeWatch(target, walker, depth, interval, runden)
		return
	}

	if tn, err := cachedNode(target); err == nil {
		fmt.Printf("Fenster: %s\n\n", tn.line())
	}

	if textMode {
		dumpText(target, walker, maxDepth, func() bool { return time.Now().After(deadline) })
		if time.Now().After(deadline) {
			fmt.Printf("\nZeitgrenze %ds erreicht, Baum unvollstaendig\n", seconds)
		}
		fmt.Printf("\n%d Knoten, Tiefe max %d\n", nodes, maxDepth)
		return
	}

	truncated := ""
	var walk func(e *wa.IUIAutomationElement, depth int)
	walk = func(e *wa.IUIAutomationElement, depth int) {
		if depth > maxDepth || truncated != "" {
			return
		}
		child, err := walker.GetFirstChildElement(e)
		if err != nil || child == nil {
			return
		}
		for sib := 0; ; sib++ {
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
				fmt.Printf("%s%s\n", strings.Repeat("  ", depth), nd.line())
			} else {
				fmt.Printf("%s<unlesbar: %v>\n", strings.Repeat("  ", depth), err)
			}
			walk(child, depth+1)
			child = nextSibling(walker, child)
			if child == nil {
				return
			}
		}
	}
	walk(target, 1)
	if truncated != "" {
		fmt.Println("\n" + truncated)
	}
	fmt.Printf("\n%d Knoten, Tiefe max %d\n", nodes, maxDepth)
}

// intArg liest eine Zahl aus den Argumenten, sonst den Vorgabewert.
func intArg(args []string, i int, fallback int) int {
	if i < len(args) {
		if v, err := strconv.Atoi(args[i]); err == nil {
			return v
		}
	}
	return fallback
}
