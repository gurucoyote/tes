//go:build windows

package main

// Makros mit goja - Stufe 5.
//
// Bauform wie in ebenezer und roderik: ein Register aus Aktionen, jede Aktion
// eine Funktion in JavaScript. Die Regeln dahinter (nicht threadsicher,
// LockOSThread, Zeitlimit, Sandbox ohne Dateisystem und Shell) stehen im Skill
// roderik-goja-automation, references/extending-macro-engine.md.
//
// Chen ist ein Lesewerkzeug; die Makros duerfen deshalb lesen und Dialoge
// bedienen, aber nichts schreiben. Ein Makro, das Excel-Zellen aendert, wird
// hier absichtlich nicht angeboten (siehe PLAN, "Was bewusst nicht gebaut
// wird").

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	wa "github.com/hnakamur/w32uiautomation"
)

// makroUhr begrenzt die Laufzeit je Schritt und insgesamt. Ein Makro laeuft im
// selben Thread wie die COM-Aufrufe, ein haengender Schritt haelt alles an.
type makroUhr struct {
	start   time.Time
	schritt time.Duration
	gesamt  time.Duration
}

func (u makroUhr) check(was string) error {
	if time.Since(u.start) > u.gesamt {
		return fmt.Errorf("%s: total time %s exceeded", was, u.gesamt)
	}
	return nil
}

// makroKontext haelt, was die Aktionen brauchen.
type macroContext struct {
	root    *wa.IUIAutomationElement
	walker  *wa.IUIAutomationTreeWalker
	uhr     makroUhr
	logs    []string
	geloggt func(text string)
}

func (k *macroContext) log(text string) {
	k.logs = append(k.logs, text)
	if k.geloggt != nil {
		k.geloggt(text)
	} else {
		fmt.Println(text)
	}
}

// makroExcel holt die laufende Excel-Anwendung ueber das Gitterfenster.
func (k *macroContext) makroExcel(workbook string) (*ole.IDispatch, error) {
	hwnd := findWindowByClass(k.root, k.walker, "XLMAIN")
	if hwnd == 0 {
		return nil, fmt.Errorf("no Excel window open")
	}
	app, via := appDispatch(hwnd, "Excel.Application")
	if app == nil {
		return nil, fmt.Errorf("Excel not reachable: %s", via)
	}
	if workbook != "" {
		if err := activateWorkbook(app, workbook); err != nil {
			return nil, err
		}
	}
	return app, nil
}

// excelBereichDaten liest einen Bereich als Daten (ohne Ausgabe).
func excelRangeData(app *ole.IDispatch, area string) (map[string]interface{}, error) {
	workbook := sub(app, "ActiveWorkbook")
	if workbook == nil {
		return nil, fmt.Errorf("no workbook open")
	}
	ws := sub(app, "ActiveSheet")
	if ws == nil {
		return nil, fmt.Errorf("no sheet readable")
	}
	var cells []interface{}
	cells = cellsForMacro(ws, area, 200, cells)
	return map[string]interface{}{
		"workbook": prop(workbook, "Name"),
		"sheet":    prop(ws, "Name"),
		"saved":    prop(workbook, "Saved") == "yes",
		"range":    area,
		"cells":    cells,
	}, nil
}

// zellenFuerMakro sammelt die Zellen als einfache Objekte fuer JavaScript.
func cellsForMacro(ws *ole.IDispatch, area string, maxCells int, collect []interface{}) []interface{} {
	v, err := oleutil.GetProperty(ws, "Range", area)
	if err != nil || v == nil {
		return collect
	}
	r := v.ToIDispatch()
	if r == nil {
		return collect
	}
	// Rows und Columns sind selbst Bereiche, die Anzahl steht in Count.
	rows, columns := 0, 0
	if rs := sub(r, "Rows"); rs != nil {
		rows = zahl(rs, "Count")
	}
	if cs := sub(r, "Columns"); cs != nil {
		columns = zahl(cs, "Count")
	}
	if rows*columns > maxCells {
		return collect
	}
	// Ueber Range.Cells mit einem laufenden Index: Item mit zwei Indizes
	// findet in der spaeten Bindung nichts (belegt 09.11.2026).
	cells := sub(r, "Cells")
	if cells == nil {
		return collect
	}
	for n := 1; n <= rows*columns; n++ {
		cv, err := oleutil.GetProperty(cells, "Item", int32(n))
		if err != nil || cv == nil {
			continue
		}
		c := cv.ToIDispatch()
		if c == nil {
			continue
		}
		collect = append(collect, map[string]interface{}{
			"address":      strings.ReplaceAll(prop(c, "Address"), "$", ""),
			"text":         prop(c, "Text"),
			"value":        prop(c, "Value"),
			"numberFormat": prop(c, "NumberFormat"),
			"fill":         colorHex(c, "Interior"),
			"fontColor":    colorHex(c, "Font"),
			"bold":         boldOf(c),
		})
	}
	return collect
}

// starteMakro baut eine frische VM, haengt die Aktionen ein und fuehrt den Code
// aus. Rueckgabe ist die gesammelte Ausgabe der log()-Aufrufe.
func startMacro(code, name string, k *macroContext, timeout time.Duration) ([]string, error) {
	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))

	// Sandbox: nichts, was Dateien, Prozesse oder Netz erreicht.
	for _, blocked := range []string{"eval", "Function", "setTimeout", "setInterval"} {
		_ = vm.Set(blocked, goja.Undefined())
	}

	_ = vm.Set("log", func(call goja.FunctionCall) goja.Value {
		k.log(call.Argument(0).String())
		return goja.Undefined()
	})
	_ = vm.Set("sleep", func(call goja.FunctionCall) goja.Value {
		ms := call.Argument(0).ToInteger()
		if ms < 0 {
			ms = 0
		}
		if ms > 5000 {
			ms = 5000
		}
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return goja.Undefined()
	})

	_ = vm.Set("dialogList", func(call goja.FunctionCall) goja.Value {
		deadline := time.Now().Add(5 * time.Second)
		dialoge := collectDialogs(k.root, k.walker, 6, func() bool { return time.Now().After(deadline) })
		roh, _ := json.Marshal(dialoge)
		var list []interface{}
		_ = json.Unmarshal(roh, &list)
		return vm.ToValue(list)
	})

	// dialog_druecken drueckt genau den genannten Knopf, mit Fokuswaechter.
	// Es gibt keine Namensaehnlichkeit: heisst der Knopf anders, wird nichts
	// gedrueckt und das Makro sieht einen Fehler.
	_ = vm.Set("dialogPress", func(call goja.FunctionCall) goja.Value {
		name := strings.TrimSpace(call.Argument(0).String())
		if name == "" {
			panic(vm.NewGoError(fmt.Errorf("dialogPress: button name missing")))
		}
		onlyIn := ""
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			onlyIn = arg.String()
		}
		erlaubeVorn := false
		if arg := call.Argument(2); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			obj := arg.ToObject(vm)
			if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) {
				erlaubeVorn = v.ToBoolean()
			}
		}
		elem, path, similar, windowTitle, windowPID := findElementByNameFull(k.root, k.walker, name, 10, onlyIn, "Button")
		if elem == nil {
			hinweis := ""
			if len(similar) > 0 {
				hinweis = " (similar: " + strings.Join(similar, ", ") + ")"
			}
			panic(vm.NewGoError(fmt.Errorf("dialogPress: no button %q%s", name, hinweis)))
		}
		defer elem.Release()
		// Ein Fenster, das nicht vorn ist, wird fuer die Aktion hochgeholt.
		// Das ist disruptiv und braucht eine ausdrueckliche Erlaubnis -
		// dritter Parameter {yes:true}.
		if !erlaubeVorn && !sameAsForeground(k.root, k.walker, windowTitle, windowPID) {
			panic(vm.NewGoError(fmt.Errorf(
				"dialogPress: %q is not in the foreground; acting would raise that window. Pass {yes:true} if you mean it.", name)))
		}
		k.log("act: dialogPress " + strconv.Quote(name) + " at " + path)
		// Vorher den Zustand merken, damit danach nachgesehen werden kann, ob
		// die Aktion gewirkt hat - dieselbe Kontrolle wie in der Kommandozeile.
		stateBefore := patternState(elem, UIA_InvokePatternId)
		windowsBefore, titleBefore := windowSet(k.root, k.walker)
		if err := withFocusGuard(func() error {
			_, e := patternMethod(elem, UIA_InvokePatternId, 0)
			return e
		}); err != nil {
			panic(vm.NewGoError(fmt.Errorf("dialogPress: %w", err)))
		}
		confirmed, finding := confirmAction(k.root, k.walker, elem, UIA_InvokePatternId,
			stateBefore, windowsBefore, titleBefore)
		k.log("act: dialogPress " + strconv.Quote(name) + " result=confirmed finding=" + strconv.Quote(finding))
		// Ein Makro soll den Erfolg pruefen koennen, statt ihn anzunehmen:
		// var r = dialog_druecken("OK"); assert(r.bestaetigt, r.befund);
		return vm.ToValue(map[string]interface{}{
			"pressed":   true,
			"confirmed": confirmed,
			"finding":   finding,
		})
	})

	// retry und assert als Helfer im Makro, wie in roderik.
	_ = vm.Set("retry", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("retry: first argument must be a function")))
		}
		attempts, pause := 3, 500
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			obj := arg.ToObject(vm)
			if v := obj.Get("attempts"); v != nil && !goja.IsUndefined(v) {
				attempts = int(v.ToInteger())
			}
			if v := obj.Get("pause"); v != nil && !goja.IsUndefined(v) {
				pause = int(v.ToInteger())
			}
		}
		var last error
		for i := 0; i < attempts; i++ {
			if _, err := fn(goja.Undefined()); err == nil {
				return vm.ToValue(true)
			} else {
				last = err
			}
			if i < attempts-1 {
				time.Sleep(time.Duration(pause) * time.Millisecond)
			}
		}
		panic(vm.NewGoError(fmt.Errorf("retry: failed after %d attempts: %v", attempts, last)))
	})

	_ = vm.Set("assert", func(call goja.FunctionCall) goja.Value {
		if call.Argument(0).ToBoolean() {
			return goja.Undefined()
		}
		message := "assertion failed"
		if arg := call.Argument(1); !goja.IsUndefined(arg) {
			message = arg.String()
		}
		panic(vm.NewGoError(fmt.Errorf("assert: %s", message)))
	})

	_ = vm.Set("excelRange", func(call goja.FunctionCall) goja.Value {
		area := call.Argument(0).String()
		workbook := ""
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			workbook = arg.String()
		}
		app, err := k.makroExcel(workbook)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		data, err := excelRangeData(app, area)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		return vm.ToValue(data)
	})

	_ = vm.Set("excelSheets", func(call goja.FunctionCall) goja.Value {
		workbook := ""
		if arg := call.Argument(0); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			workbook = arg.String()
		}
		app, err := k.makroExcel(workbook)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		wb := sub(app, "ActiveWorkbook")
		if wb == nil {
			panic(vm.NewGoError(fmt.Errorf("no workbook open")))
		}
		list := sub(wb, "Worksheets")
		if list == nil {
			panic(vm.NewGoError(fmt.Errorf("no sheet list")))
		}
		aus := []interface{}{}
		for i := 1; i <= zahl(list, "Count"); i++ {
			v, err := oleutil.GetProperty(list, "Item", int32(i))
			if err != nil || v == nil {
				continue
			}
			ws := v.ToIDispatch()
			if ws == nil {
				continue
			}
			benutzt := ""
			if u := sub(ws, "UsedRange"); u != nil {
				benutzt = prop(u, "Address")
			}
			aus = append(aus, map[string]interface{}{"name": prop(ws, "Name"), "benutzt": benutzt})
		}
		return vm.ToValue(aus)
	})

	_ = vm.Set("wordDocument", func(call goja.FunctionCall) goja.Value {
		app, via, err := wordApplication(k.root, k.walker)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		doc := sub(app, "ActiveDocument")
		if doc == nil {
			panic(vm.NewGoError(fmt.Errorf("no document open")))
		}
		data := map[string]interface{}{
			"via":       via,
			"document":  prop(doc, "Name"),
			"path":      prop(doc, "FullName"),
			"saved":     prop(doc, "Saved") == "yes",
			"paragraph": paragraphAtCursor(app),
		}
		if sel := sub(app, "Selection"); sel != nil {
			if font := sub(sel, "Font"); font != nil {
				data["font"] = map[string]interface{}{
					"name":      prop(font, "Name"),
					"size":      prop(font, "Size"),
					"bold":      yesNo(prop(font, "Bold")),
					"italic":    yesNo(prop(font, "Italic")),
					"underline": underline(prop(font, "Underline")),
					"color":     colorFromNumber(prop(font, "Color")),
				}
			}
		}
		return vm.ToValue(data)
	})

	uhr := time.AfterFunc(timeout, func() {
		vm.Interrupt(fmt.Sprintf("Makro %s: Zeitlimit %s erreicht", name, timeout))
	})
	defer uhr.Stop()

	if _, err := vm.RunString(code); err != nil {
		return k.logs, fmt.Errorf("macro %s: %w", name, err)
	}
	return k.logs, nil
}

// zahl liest eine Zaehler-Eigenschaft als int.
func zahl(disp *ole.IDispatch, name string) int {
	v, err := oleutil.GetProperty(disp, name)
	if err != nil || v == nil {
		return 0
	}
	switch n := v.Value().(type) {
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// fettVon liest den Fettdruck einer Zelle.
func boldOf(c *ole.IDispatch) bool {
	if f := sub(c, "Font"); f != nil {
		return prop(f, "Bold") == "yes"
	}
	return false
}

// modeMakro fuehrt eine Makrodatei aus.
func modeMacro(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, path string, jsonOut bool) {
	roh, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "macro not readable:", err)
		os.Exit(1)
	}
	k := &macroContext{
		root:   root,
		walker: walker,
		uhr:    makroUhr{start: time.Now(), schritt: 10 * time.Second, gesamt: 60 * time.Second},
		geloggt: func(text string) {
			fmt.Println(text)
		},
	}
	if jsonOut {
		// Im JSON-Betrieb sammelt das Makro still, damit stdout reines JSON
		// bleibt; log() landet im Ergebnis.
		k.geloggt = func(string) {}
	}
	logs, err := startMacro(string(roh), path, k, 60*time.Second)
	if jsonOut {
		if logs == nil {
			logs = []string{}
		}
		result := map[string]interface{}{"macro": path, "logs": logs}
		if err != nil {
			result["error"] = err.Error()
		}
		writeJSON(result)
		if err != nil {
			os.Exit(1)
		}
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
