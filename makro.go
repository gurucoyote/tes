//go:build windows

package main

// Macros with goja - stage 5.
//
// Shape as in ebenezer and roderik: a register of actions, each action a
// function in JavaScript. The rules behind it (not thread safe,
// LockOSThread, time limit, sandbox without file system and shell) are in the
// skill roderik-goja-automation, references/extending-macro-engine.md.
//
// Chen is a reading tool; the macros therefore may read and operate dialogs,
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

// macroClock limits the runtime per step and in total. A macro runs in the
// same thread as the COM calls, a hanging step stops everything.
type macroClock struct {
	start time.Time
	step  time.Duration
	total time.Duration
}

func (u macroClock) check(was string) error {
	if time.Since(u.start) > u.total {
		return fmt.Errorf("%s: total time %s exceeded", was, u.total)
	}
	return nil
}

// macroContext holds what the actions need.
type macroContext struct {
	root   *wa.IUIAutomationElement
	walker *wa.IUIAutomationTreeWalker
	clock  macroClock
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
		return nil, fmt.Errorf("Excel not reachable: %s", via)
	}
	if workbook != "" {
		if err := activateWorkbook(app, workbook); err != nil {
			return nil, err
		}
	}
	return app, nil
}

// excelRangeData reads a range as data (without output).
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

// cellsForMacro collects the cells as simple objects for JavaScript.
func cellsForMacro(ws *ole.IDispatch, area string, maxCells int, collect []interface{}) []interface{} {
	v, err := oleutil.GetProperty(ws, "Range", area)
	if err != nil || v == nil {
		return collect
	}
	r := v.ToIDispatch()
	if r == nil {
		return collect
	}
	// Rows and Columns are ranges themselves, the count is in Count.
	rows, columns := 0, 0
	if rs := sub(r, "Rows"); rs != nil {
		rows = number(rs, "Count")
	}
	if cs := sub(r, "Columns"); cs != nil {
		columns = number(cs, "Count")
	}
	if rows*columns > maxCells {
		return collect
	}
	// Through Range.Cells with a running index: Item with two indices
	// finds nothing in late binding (proven 09.11.2026).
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
		dialogs, _ := collectDialogs(k.root, k.walker, 6, func() bool { return time.Now().After(deadline) })
		raw, _ := json.Marshal(dialogs)
		var list []interface{}
		_ = json.Unmarshal(raw, &list)
		return vm.ToValue(list)
	})

	// windowList lists the open windows the way the observer sees them: title,
	// class, process. Needed because dialogList only knows real dialogs
	// (#32770); a recorded click in an ordinary window has to be checked
	// against that ordinary window (chen-7ek).
	_ = vm.Set("windowList", func(call goja.FunctionCall) goja.Value {
		snap := windowsThroughWin32()
		titles := make([]string, 0, len(snap))
		for _, w := range snap {
			titles = append(titles, w.title)
		}
		sort.Strings(titles)
		list := make([]interface{}, 0, len(titles))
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
		// false suspicion (chen-5ik, measured 13.11.2026).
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
		f := findElementByNameFull(k.root, k.walker, name, 10, onlyIn, "Button")
		if f.ambiguous() {
			f.discard()
			panic(vm.NewGoError(fmt.Errorf("dialogPress: %q is ambiguous, %d hits, nothing pressed", name, len(f.hits))))
		}
		elem, path, similar, windowTitle, windowPID := f.elem, f.path, f.similar, f.window, f.pid
		if elem == nil {
			note := ""
			if len(similar) > 0 {
				note = " (similar: " + strings.Join(similar, ", ") + ")"
			}
			panic(vm.NewGoError(fmt.Errorf("dialogPress: no button %q%s", name, note)))
		}
		defer elem.Release()
		// Remember the state beforehand, so that afterwards it can be checked
		// whether the action had an effect - the same check as on the command
		// line.
		stateBefore := patternState(elem, UIA_InvokePatternId)
		windowsBefore, titleBefore := windowSet()

		// A window that is not in front is first tried through the legacy
		// layer, which presses without raising it (measured 10.11.2026).
		// Only when that shows no effect does the pattern run, and that one
		// raises the window - which needs {yes:true}.
		if !sameAsForeground(k.root, k.walker, windowTitle, windowPID) {
			k.log("act: dialogPress " + strconv.Quote(name) + " pattern=legacy at " + path)
			legacyErr := withFocusGuard(func() error {
				_, e := patternMethod(elem, UIA_LegacyPatternId, 1)
				return e
			})
			if legacyErr == nil {
				v, finding := confirmAction(k.root, k.walker, elem, UIA_InvokePatternId,
					stateBefore, -1, windowsBefore, titleBefore)
				if v == deliveredVerified {
					k.log("act: dialogPress " + strconv.Quote(name) + " result=confirmed via legacy layer finding=" + strconv.Quote(finding))
					return vm.ToValue(map[string]interface{}{
						"pressed":   true,
						"confirmed": true,
						"finding":   "via legacy layer: " + finding,
					})
				}
				if quiet {
					k.log("act: dialogPress " + strconv.Quote(name) + " pressed without effect check finding=" + strconv.Quote(finding))
					return vm.ToValue(map[string]interface{}{
						"pressed":   true,
						"confirmed": false,
						"finding":   finding,
					})
				}
				if !allowForeground {
					panic(vm.NewGoError(fmt.Errorf(
						"dialogPress: no effect in the background window for %q (%s); pass {yes:true} to raise it.", name, finding)))
				}
			} else if quiet {
				k.log("act: dialogPress " + strconv.Quote(name) + " legacy layer failed: " + legacyErr.Error())
			} else if !allowForeground {
				panic(vm.NewGoError(fmt.Errorf(
					"dialogPress: %q is not in the foreground and the legacy layer failed (%v); pass {yes:true} to raise it.", name, legacyErr)))
			}
		}
		k.log("act: dialogPress " + strconv.Quote(name) + " at " + path)
		if err := withFocusGuard(func() error {
			_, e := patternMethod(elem, UIA_InvokePatternId, 0)
			return e
		}); err != nil {
			panic(vm.NewGoError(fmt.Errorf("dialogPress: %w", err)))
		}
		v, finding := confirmAction(k.root, k.walker, elem, UIA_InvokePatternId,
			stateBefore, -1, windowsBefore, titleBefore)
		confirmed := v == deliveredVerified
		k.log("act: dialogPress " + strconv.Quote(name) + " result=confirmed finding=" + strconv.Quote(finding))
		// A macro should be able to check the success instead of assuming it:
		// var r = dialogPress("OK"); assert(r.confirmed, r.finding);
		return vm.ToValue(map[string]interface{}{
			"pressed":   true,
			"confirmed": confirmed,
			"finding":   finding,
		})
	})

	// retry and assert as helpers in the macro, as in roderik.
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

	// shot({in: "Word", out: "/pfad.png"}) photographs one window and returns
	// path, size, colour count and whether the picture looks plausible - the
	// same result the command line prints. A check picture, not a control path.
	// typeInto({field: "Name", text: "Meier", in: "Fenster", yes: true}) sets a
	// field through ValuePattern and reads it back. The strict policy of the
	// command line applies unchanged: named field, named window, no password or
	// secret field, and yes must be true.
	// typeKeys({text: "Hallo", in: "Dokument1 - Word", yes: true}) types through
	// the keyboard, for windows without ValuePattern. The window must already be
	// in front; chen does not raise it.
	_ = vm.Set("typeKeys", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("typeKeys: object with text and in missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		text := obj.Get("text").String()
		window := strings.TrimSpace(obj.Get("in").String())
		yes := false
		if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			yes = v.ToBoolean()
		}
		res, err := sendTextChecked(k.root, k.walker, text, window, yes, false)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]interface{}
		_ = json.Unmarshal(raw, &m)
		return vm.ToValue(m)
	})

	_ = vm.Set("typeInto", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("typeInto: object with field, text and in missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		field := strings.TrimSpace(obj.Get("field").String())
		text := obj.Get("text").String()
		window := strings.TrimSpace(obj.Get("in").String())
		yes := false
		if v := obj.Get("yes"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			yes = v.ToBoolean()
		}
		res, err := typeChecked(k.root, k.walker, text, field, window, yes, false)
		// A refusal stops the macro. Text that arrived without a readable
		// confirmation is handed back instead, so the script can decide.
		if err != nil && !res.Verdict.delivered() {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]interface{}
		_ = json.Unmarshal(raw, &m)
		return vm.ToValue(m)
	})

	_ = vm.Set("shot", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewGoError(fmt.Errorf("shot: object with in or pick missing")))
		}
		obj := call.Argument(0).ToObject(vm)
		title := strings.TrimSpace(obj.Get("in").String())
		out := strings.TrimSpace(obj.Get("out").String())
		index := 0
		if v := obj.Get("pick"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			index = int(v.ToInteger())
		}
		res, err := takeShot(k.root, k.walker, title, index, out)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		raw, _ := json.Marshal(res)
		var m map[string]interface{}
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
		out := []interface{}{}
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
			out = append(out, map[string]interface{}{"name": prop(ws, "Name"), "used": used})
		}
		return vm.ToValue(out)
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
		clock:  macroClock{start: time.Now(), step: 10 * time.Second, total: 60 * time.Second},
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
