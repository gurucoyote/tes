//go:build windows

package main

// The gui command builds probe windows from a JavaScript file. It is the
// opposite side of the reader: tes creates real Win32 controls, another tes
// call reads them back.
//
// Since tes-p64 one process may hold both: the window thread keeps the message
// loop, and the actor runs on its own apartment thread, so a script can work on
// another program behind its own window through act({...}). Two loops on one
// thread would still fight, which is why the actor has a thread of its own.
//
// The Win32 side lives in gui_build.go, the script rules in gui_script.go.
// Only real controls are worth probing: they are what the UIA proxy and NVDA
// can see.

import (
	"fmt"
	"os"

	"github.com/dop251/goja"
	"github.com/lxn/walk"
	"github.com/spf13/cobra"
)

func newGuiCmd() *cobra.Command {
	var state guiState
	cmd := &cobra.Command{
		Use:         "gui FILE.js",
		Short:       "Build a usable window from a script",
		Annotations: map[string]string{"noUIA": "true"},
		Long: `Build a real Win32 window from a JavaScript file: a window that stays usable
while tes works on programs behind it. It started as a way to make probe
windows without PowerShell; it is now meant to be a program one can work with.

The script calls window({...}) with children; every child is an element like
label({text: "Datei"}) or pushButton({text: "OK", onClick: ...}). Elements can
be nested with vbox, hbox, grid, splitter, groupBox and tabWidget.

Elements: window, label, lineEdit, textEdit, pushButton, checkBox, radioButton,
comboBox, listBox, table, tree, separator, spacer, vbox, hbox, grid, splitter,
groupBox, tabWidget, tabPage.

Helpers: log(...) writes to stdout, close() closes the window, messageBox(text)
shows a native message box.

act({action, element, window, value, yes}) hands one order to the actor, which
works on its own apartment thread; it returns {verdict, finding, raised, ms}.
So a window can stay in front while tes presses a button in a program behind it.

The window stays open until it is closed, so the process blocks. Start it next
to a reader call, not inside one.

By default the window comes to the front, as a program does. --no-activate
shows it and leaves the focus where it is. --hidden never shows it: for a
script that only works with tick, onEvent, act or a tray icon and calls close()
itself.`,
		Example: `  tes gui probe.js
  tes gui probe.js &   # then: tes read "Probe"`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runGUIScript(args[0], &state)
		},
	}
	cmd.Flags().StringVar(&state.resultPath, "result", "", "write the values as JSON to this file at close")
	cmd.Flags().BoolVar(&state.noActivate, "no-activate", false, "show the window but leave the focus where it is")
	cmd.Flags().BoolVar(&state.hidden, "hidden", false, "never show the window; the script has to call close()")
	return cmd
}

// postClose asks the window to close with a posted message. Safe from any
// thread, including the window thread itself, where Synchronize would wait for
// the call it is already in (tes-3lf).
func postClose(mw *walk.MainWindow) {
	procPostMessageW.Call(uintptr(mw.Handle()), 0x0010, 0, 0) // WM_CLOSE
}

// replyMap turns an actor answer into the object a script can read.
func replyMap(reply actReply) map[string]any {
	return map[string]any{
		"verdict": reply.Verdict,
		"finding": reply.Finding,
		"path":    reply.Path,
		"raised":  reply.Raised,
		"ms":      reply.Ms,
		"error":   reply.Error,
	}
}

func runGUIScript(path string, state *guiState) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read script: %w", err)
	}

	vm := goja.New()
	state.vm = vm
	registerGUIAPI(vm, &state.root)

	// The window keeps the message loop on this thread; every order goes to a
	// helper process, because a UIA client next to a message loop in one
	// process found nothing (tes-p64, measured). The window stays in front
	// while the helper works on another program behind it.
	client, err := startActorClient()
	if err != nil {
		return fmt.Errorf("actor: %w", err)
	}
	defer client.close()
	state.actor = client

	vm.Set("act", func(call goja.FunctionCall) goja.Value {
		obj, ok := call.Argument(0).(*goja.Object)
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("act expects an object like {action: \"press\", element: \"OK\", window: \"Setup\"}")))
		}
		// Unknown keys are refused here too: a misspelled switch would
		// otherwise act for real (tes-ykb, 13.11.2026).
		// then belongs to the script side only: it keeps the order from
		// blocking the window thread. It never reaches the actor.
		known := map[string]bool{"action": true, "element": true, "window": true, "value": true, "yes": true, "depth": true, "then": true}
		for _, key := range obj.Keys() {
			if !known[key] {
				panic(vm.NewGoError(fmt.Errorf("act: unknown key %q (known: action, element, window, value, yes, depth, then)", key)))
			}
		}
		r := actRequest{
			Action:  optString(obj, "action"),
			Element: optString(obj, "element"),
			Window:  optString(obj, "window"),
			Value:   optString(obj, "value"),
			Yes:     optBool(obj, "yes"),
			Depth:   optInt(obj, "depth"),
		}
		if r.Action == "" {
			panic(vm.NewGoError(fmt.Errorf("act needs an action")))
		}
		// With then the order runs beside the message loop and the window stays
		// responsive; without it the call waits here, as a script may wish.
		// Waiting on the window thread makes the window look dead to every
		// other reader - measured 12.11.2026, where a 10 s order let tes
		// report the window as gone.
		var then goja.Callable
		if v := jsProp(obj, "then"); v != nil && !goja.IsUndefined(v) && !goja.IsNull(v) {
			fn, ok := goja.AssertFunction(v)
			if !ok {
				refuse(vm, "act: then must be a function, got %v", v)
			}
			then = fn
		}
		if then == nil {
			reply, err := client.submit(r)
			if err != nil {
				return vm.ToValue(map[string]any{"verdict": "error", "error": err.Error()})
			}
			return vm.ToValue(replyMap(reply))
		}
		go func() {
			reply, err := client.submit(r)
			if err != nil {
				reply = actReply{Num: r.Num, Action: r.Action, Verdict: "error", Error: err.Error()}
			}
			state.window.do(func() {
				state.call("act then", then, vm.ToValue(replyMap(reply)))
			})
		}()
		return vm.ToValue(map[string]any{"pending": true})
	})

	// close() posts WM_CLOSE instead of synchronizing: a tick runs on the
	// window thread already, and Synchronize from there would wait for itself.
	vm.Set("close", func(goja.FunctionCall) goja.Value {
		if state.mw == nil {
			return goja.Undefined()
		}
		postClose(state.mw)
		return goja.Undefined()
	})

	// tick(ms, fn) repeats fn in the window thread; onEvent(fn) receives the
	// observer's events as {time, kind, window, detail}. Both are what makes
	// the window work like a program instead of a form (tes-3lf).
	vm.Set("tick", func(call goja.FunctionCall) goja.Value {
		every, err := tickInterval(call.Argument(0).ToInteger())
		if err != nil {
			panic(vm.NewGoError(err))
		}
		fn, ok := goja.AssertFunction(call.Argument(1))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("tick expects a function as second argument")))
		}
		if state.mw != nil {
			panic(vm.NewGoError(fmt.Errorf("tick has to be called before the window is built")))
		}
		state.ticks = append(state.ticks, tickSpec{every: every, fn: fn})
		return goja.Undefined()
	})

	vm.Set("stopTick", func(goja.FunctionCall) goja.Value {
		if state.stopTicks != nil {
			state.stopTicks()
			state.stopTicks = nil
		}
		return goja.Undefined()
	})

	vm.Set("onEvent", func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("onEvent expects a function")))
		}
		state.eventFns = append(state.eventFns, fn)
		return goja.Undefined()
	})

	vm.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]any, 0, len(call.Arguments))
		for _, a := range call.Arguments {
			parts = append(parts, a.Export())
		}
		fmt.Fprintln(os.Stdout, parts...)
		return goja.Undefined()
	})

	vm.Set("value", func(call goja.FunctionCall) goja.Value {
		name := call.Argument(0).String()
		v, ok := state.valueOf(name)
		if !ok {
			refuse(vm, "value: no element is named %q, or the window is not built yet", name)
		}
		return vm.ToValue(v)
	})

	vm.Set("values", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(state.valueMap())
	})

	// set, append and title change the open window; without them a tick could
	// watch something but not show it.
	vm.Set("set", state.change)
	vm.Set("append", state.appendText)
	vm.Set("focus", state.focus)
	vm.Set("title", func(text string) error {
		if state.mw == nil {
			return fmt.Errorf("title: the window is not built yet")
		}
		return state.mw.SetTitle(winText(text))
	})

	vm.Set("setResult", func(call goja.FunctionCall) goja.Value {
		state.result = call.Argument(0)
		return goja.Undefined()
	})

	vm.Set("messageBox", func(call goja.FunctionCall) goja.Value {
		text := call.Argument(0).String()
		title := "tes gui"
		if len(call.Arguments) > 1 && !goja.IsUndefined(call.Argument(1)) {
			title = call.Argument(1).String()
		}
		var owner walk.Form
		if state.mw != nil {
			owner = state.mw
		}
		walk.MsgBox(owner, title, text, walk.MsgBoxIconInformation)
		return goja.Undefined()
	})

	if _, err := vm.RunScript(path, string(src)); err != nil {
		return fmt.Errorf("script: %s", scriptErrorText(err))
	}

	return buildAndRun(state)
}
