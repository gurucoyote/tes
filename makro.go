//go:build windows

package main

// Macros with goja - stage 5.
//
// Shape as in ebenezer and roderik: a register of actions, each action a
// function in JavaScript. The rules behind it (not thread safe,
// LockOSThread, time limit, sandbox without file system and shell) are in the
// skill roderik-goja-automation, references/extending-macro-engine.md.
//
// tes is a reading tool; the macros therefore may read and operate dialogs,
// but write nothing. A macro that changes Excel cells is deliberately not
// offered here (see PLAN, "Was bewusst nicht gebaut wird").

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	wa "github.com/hnakamur/w32uiautomation"
)

// macroContext holds what the actions need.
type macroContext struct {
	root   *wa.IUIAutomationElement
	walker *wa.IUIAutomationTreeWalker
	logs   []string
	logger func(text string)
}

func (k *macroContext) log(text string) {
	k.logs = append(k.logs, text)
	if k.logger != nil {
		k.logger(text)
	} else {
		fmt.Println(text)
	}
}

// makroExcel fetches the running Excel application through the grid window.
func (k *macroContext) makroExcel(workbook string) (*ole.IDispatch, error) {
	hwnd := findWindowByClass(k.root, k.walker, "XLMAIN")
	if hwnd == 0 {
		return nil, fmt.Errorf("no Excel window open")
	}
	app, via := appDispatch(hwnd, "Excel.Application")
	if app == nil {
		return nil, fmt.Errorf("excel not reachable: %s", via)
	}
	if workbook != "" {
		if err := activateWorkbook(app, workbook); err != nil {
			return nil, err
		}
	}
	return app, nil
}

// excelRangeData reads a range as data (without output).
func excelRangeData(app *ole.IDispatch, area string) (map[string]any, error) {
	workbook := sub(app, "ActiveWorkbook")
	if workbook == nil {
		return nil, fmt.Errorf("no workbook open")
	}
	ws := sub(app, "ActiveSheet")
	if ws == nil {
		return nil, fmt.Errorf("no sheet readable")
	}
	cells, err := cellsForMacro(ws, area, 200)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"workbook": prop(workbook, "Name"),
		"sheet":    prop(ws, "Name"),
		"saved":    prop(workbook, "Saved") == "yes",
		"range":    area,
		"cells":    cells,
	}, nil
}

// cellsForMacro collects the cells as simple objects for JavaScript. A range
// that cannot be read is an error: an empty list would tell the macro that the
// cells are empty.
func cellsForMacro(ws *ole.IDispatch, area string, maxCells int) ([]any, error) {
	collect := []any{}
	v, err := oleutil.GetProperty(ws, "Range", area)
	if err != nil || v == nil {
		return nil, fmt.Errorf("range %q not reachable: %v", area, err)
	}
	r := v.ToIDispatch()
	if r == nil {
		return nil, fmt.Errorf("range %q not reachable", area)
	}
	// Rows and Columns are ranges themselves, the count is in Count.
	rows, columns := 0, 0
	if rs := sub(r, "Rows"); rs != nil {
		rows = number(rs, "Count")
	}
	if cs := sub(r, "Columns"); cs != nil {
		columns = number(cs, "Count")
	}
	// Whole columns overflow the 32-bit product, so it is a division.
	if columns == 0 || rows > maxCells/columns {
		return nil, fmt.Errorf("range %q: %d rows by %d columns is more than the limit of %d cells", area, rows, columns, maxCells)
	}
	// Through Range.Cells with a running index: Item with two indices
	// finds nothing in late binding (proven 09.11.2026).
	cells := sub(r, "Cells")
	if cells == nil {
		return nil, fmt.Errorf("range %q: cells not readable", area)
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
		collect = append(collect, map[string]any{
			"address":      strings.ReplaceAll(prop(c, "Address"), "$", ""),
			"text":         prop(c, "Text"),
			"value":        prop(c, "Value"),
			"numberFormat": prop(c, "NumberFormat"),
			"fill":         colorHex(c, "Interior"),
			"fontColor":    colorHex(c, "Font"),
			"bold":         boldOf(c),
		})
	}
	return collect, nil
}

// startMacro builds a fresh VM, plugs in the actions and runs the code.
// The return value is the collected output of the log() calls.
func startMacro(code, name string, k *macroContext, timeout time.Duration) ([]string, error) {
	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))

	// Sandbox: nothing that reaches files, processes or the network.
	for _, blocked := range []string{"eval", "Function", "setTimeout", "setInterval"} {
		_ = vm.Set(blocked, goja.Undefined())
	}

	_ = vm.Set("log", func(call goja.FunctionCall) goja.Value {
		k.log(call.Argument(0).String())
		return goja.Undefined()
	})
	_ = vm.Set("sleep", func(call goja.FunctionCall) goja.Value {
		ms := min(max(call.Argument(0).ToInteger(), 0), 5000)
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return goja.Undefined()
	})

	_ = vm.Set("dialogList", func(call goja.FunctionCall) goja.Value {
		b := newBudgetFor(5 * time.Second)
		dialogs, _ := collectDialogs(k.root, k.walker, 6, b)
		raw, _ := json.Marshal(dialogs)
		var list []any
		_ = json.Unmarshal(raw, &list)
		return vm.ToValue(list)
	})

	// windowList lists the open windows the way the observer sees them: title,
	// class, process. Needed because dialogList only knows real dialogs
	// (#32770); a recorded click in an ordinary window has to be checked
	// against that ordinary window (tes-7ek).
	_ = vm.Set("windowList", func(call goja.FunctionCall) goja.Value {
		snap := windowsThroughWin32()
		titles := make([]string, 0, len(snap))
		for _, w := range snap {
			titles = append(titles, w.title)
		}
		sort.Strings(titles)
		list := make([]any, 0, len(titles))
		for _, t := range titles {
			list = append(list, t)
		}
		return vm.ToValue(list)
	})

	// dialogPress presses exactly the named button, with the focus guard.
	// There is no name similarity: if the button is called differently,
	// nothing is pressed and the macro sees an error.
	_ = vm.Set("dialogPress", func(call goja.FunctionCall) goja.Value {
		name := strings.TrimSpace(call.Argument(0).String())
		if name == "" {
			panic(vm.NewGoError(fmt.Errorf("dialogPress: button name missing")))
		}
		onlyIn := ""
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			onlyIn = arg.String()
		}
		allowForeground := false
		// quiet is for clicks in ordinary windows: there the window set does not
		// change when a button is pressed, so the effect check would report a
		// false suspicion (tes-5ik, measured 13.11.2026).
		quiet := false
		if arg := call.Argument(2); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			obj := arg.ToObject(vm)
			if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) {
				allowForeground = v.ToBoolean()
			}
			if v := obj.Get("quiet"); v != nil && !goja.IsUndefined(v) {
				quiet = v.ToBoolean()
			}
		}
		// One ladder with the command line and the actor (engine.go). The
		// policy applies here too: a consequential name needs {yes:true}, and
		// the raising pattern is never reached without it (tes-69d, F1).
		spec := actionSpec{Action: "press", PatternID: UIA_InvokePatternId, Kind: "Button",
			Yes: allowForeground, Quiet: quiet}
		t, refusal := resolveActionTarget(k.root, k.walker, spec, name, onlyIn, 10, allowForeground)
		// A macro names the button, not the window. When the policy asks for a
		// binding, the window the button was found in is that binding: naming it
		// only sharpens the search, it does not widen it.
		if refusal != nil && !refusal.Ambiguous && refusal.Window != "" && onlyIn == "" {
			t, refusal = resolveActionTarget(k.root, k.walker, spec, name, refusal.Window, 10, allowForeground)
		}
		if refusal != nil {
			actLogRefusal(spec.Action, name, refusal)
			switch {
			case refusal.Ambiguous:
				panic(vm.NewGoError(fmt.Errorf("dialogPress: %q is ambiguous, %d hits, nothing pressed", name, len(refusal.Hits))))
			case refusal.Code == exitNotFound:
				note := ""
				if len(refusal.Similar) > 0 {
					note = " (similar: " + strings.Join(refusal.Similar, ", ") + ")"
				}
				panic(vm.NewGoError(fmt.Errorf("dialogPress: no button %q%s", name, note)))
			default:
				panic(vm.NewGoError(fmt.Errorf("dialogPress: %s", refusal.Finding)))
			}
		}
		defer t.release()
		k.log("act: dialogPress " + strconv.Quote(name) + " at " + t.path)
		out := t.perform()
		actLogOutcome(t, out)
		pressed := out.Verdict.delivered()
		confirmed := out.Verdict == deliveredVerified
		k.log("act: dialogPress " + strconv.Quote(name) + " result=" + out.Result +
			" finding=" + strconv.Quote(out.Finding))
		if !pressed {
			panic(vm.NewGoError(fmt.Errorf("dialogPress: %q was not pressed: %s", name, out.Finding)))
		}
		if !confirmed && !quiet && !allowForeground && out.Verdict == deliveredUnverified {
			panic(vm.NewGoError(fmt.Errorf(
				"dialogPress: no effect in the background window for %q (%s); pass {yes:true} to raise it", name, out.Finding)))
		}
		// A macro should be able to check the success instead of assuming it:
		// var r = dialogPress("OK"); assert(r.confirmed, r.finding);
		return vm.ToValue(map[string]any{
			"pressed":   true,
			"confirmed": confirmed,
			"finding":   out.Finding,
		})
	})

	// retry and assert as helpers in the macro, as in roderik.
	_ = vm.Set("retry", macroRetry(vm, time.Now().Add(timeout)))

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

	// shot({in: "Word", out: "/path.png"}) photographs one window and returns
	// path, size, colour count and whether the picture looks plausible - the
	// same result the command line prints. A check picture, not a control path.
	// typeInto({field: "Name", text: "Meier", in: "Window", yes: true}) sets a
	// field through ValuePattern and reads it back. The strict policy of the
	// command line applies unchanged: named field, named window, no password or
	// secret field, and yes must be true.
	// typeKeys({text: "Hallo", in: "Dokument1 - Word", yes: true}) types through
	// the keyboard, for windows without ValuePattern. The window must already be
	// in front; tes does not raise it.
	_ = vm.Set("typeKeys", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("typeKeys: object with text and in missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		text := macroText(vm, obj, "typeKeys", "text")
		window := strings.TrimSpace(macroText(vm, obj, "typeKeys", "in"))
		yes := false
		if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			yes = v.ToBoolean()
		}
		res, err := sendTextChecked(k.root, k.walker, text, window, yes, false, false)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return vm.ToValue(m)
	})

	_ = vm.Set("typeInto", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("typeInto: object with field, text and in missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		field := strings.TrimSpace(macroText(vm, obj, "typeInto", "field"))
		text := macroText(vm, obj, "typeInto", "text")
		window := strings.TrimSpace(macroText(vm, obj, "typeInto", "in"))
		yes := false
		if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			yes = v.ToBoolean()
		}
		res, err := typeChecked(k.root, k.walker, text, field, window, yes, false, false)
		// A refusal stops the macro. Text that arrived without a readable
		// confirmation is handed back instead, so the script can decide.
		if err != nil && !res.Verdict.delivered() {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return vm.ToValue(m)
	})

	_ = vm.Set("shot", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("shot: object with in or pick missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		title, out, index := "", "", 0
		if v := obj.Get("out"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			out = strings.TrimSpace(v.String()) // without it takeShot names the file
		}
		if v := obj.Get("pick"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			index = int(v.ToInteger())
		}
		if index == 0 {
			title = strings.TrimSpace(macroText(vm, obj, "shot", "in"))
		}
		res, err := takeShot(k.root, k.walker, title, index, out)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return vm.ToValue(m)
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
		out := []any{}
		for i := 1; i <= number(list, "Count"); i++ {
			v, err := oleutil.GetProperty(list, "Item", int32(i))
			if err != nil || v == nil {
				continue
			}
			ws := v.ToIDispatch()
			if ws == nil {
				continue
			}
			used := ""
			if u := sub(ws, "UsedRange"); u != nil {
				used = prop(u, "Address")
			}
			out = append(out, map[string]any{"name": prop(ws, "Name"), "used": used})
		}
		return vm.ToValue(out)
	})

	_ = vm.Set("wordDocument", func(call goja.FunctionCall) goja.Value {
		app, via, err := wordApplication()
		if err != nil {
			panic(vm.NewGoError(err))
		}
		// Without a document ActiveDocument hands back an invalid dispatch, and
		// the next call takes the process down (see modeWord).
		if docs := sub(app, "Documents"); docs == nil || number(docs, "Count") == 0 {
			panic(vm.NewGoError(fmt.Errorf("no document open")))
		}
		doc := sub(app, "ActiveDocument")
		if doc == nil {
			panic(vm.NewGoError(fmt.Errorf("no document open")))
		}
		data := map[string]any{
			"via":       via,
			"document":  prop(doc, "Name"),
			"path":      prop(doc, "FullName"),
			"saved":     prop(doc, "Saved") == "yes",
			"paragraph": paragraphAtCursor(app),
		}
		if sel := sub(app, "Selection"); sel != nil {
			if font := sub(sel, "Font"); font != nil {
				data["font"] = map[string]any{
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

	clock := time.AfterFunc(timeout, func() {
		vm.Interrupt(fmt.Sprintf("Makro %s: Zeitlimit %s erreicht", name, timeout))
	})
	defer clock.Stop()

	if _, err := vm.RunString(code); err != nil {
		return k.logs, fmt.Errorf("macro %s: %w", name, err)
	}
	return k.logs, nil
}

// zahl reads a counter property as int.
func number(disp *ole.IDispatch, name string) int {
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

// boldOf reads the bold of a cell.
func boldOf(c *ole.IDispatch) bool {
	if f := sub(c, "Font"); f != nil {
		return prop(f, "Bold") == "yes"
	}
	return false
}

// modeMacro runs a macro file.
func modeMacro(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, path string, jsonOut bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "macro not readable:", err)
		os.Exit(1)
	}
	k := &macroContext{
		root:   root,
		walker: walker,
		logger: func(text string) {
			fmt.Println(text)
		},
	}
	if jsonOut {
		// In JSON mode the macro collects quietly, so that stdout stays pure
		// JSON; log() ends up in the result.
		k.logger = func(string) {}
	}
	logs, err := startMacro(string(raw), path, k, 60*time.Second)
	if jsonOut {
		if logs == nil {
			logs = []string{}
		}
		result := map[string]any{"macro": path, "logs": logs}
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
