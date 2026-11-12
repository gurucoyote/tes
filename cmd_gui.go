//go:build windows

package main

// The gui command builds probe windows from a JavaScript file. It is the
// opposite side of the reader: chen creates real Win32 controls, another chen
// call reads them back. The two never share a process - a message loop and a
// UIA run in one process would fight over the thread.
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
	cmd := &cobra.Command{
		Use:         "gui FILE.js",
		Short:       "Build probe windows from a script",
		Annotations: map[string]string{"noUIA": "true"},
		Long: `Build a real Win32 window from a JavaScript file, so a probe can create its
own dialog instead of starting PowerShell.

The script calls window({...}) with children; every child is an element like
label({text: "Datei"}) or pushButton({text: "OK", onClick: ...}). Elements can
be nested with vbox, hbox, grid, splitter, groupBox and tabWidget.

Elements: window, label, lineEdit, textEdit, pushButton, checkBox, radioButton,
comboBox, listBox, table, tree, separator, spacer, vbox, hbox, grid, splitter,
groupBox, tabWidget, tabPage.

Helpers: log(...) writes to stdout, close() closes the window, messageBox(text)
shows a native message box.

The window stays open until it is closed, so the process blocks. Start it next
to a reader call, not inside one.`,
		Example: `  chen gui probe.js
  chen gui probe.js &   # then: chen read "Probe"`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runGUIScript(args[0], guiResultPath)
		},
	}
	cmd.Flags().StringVar(&guiResultPath, "result", "", "write the values as JSON to this file at close")
	return cmd
}

var guiResultPath string

func runGUIScript(path, resultPath string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read script: %w", err)
	}

	vm := goja.New()
	state := &guiState{vm: vm, resultPath: resultPath}
	registerGUIAPI(vm, state)

	vm.Set("close", func(goja.FunctionCall) goja.Value {
		if state.mw == nil {
			return goja.Undefined()
		}
		state.mw.Synchronize(func() { state.mw.Close() })
		return goja.Undefined()
	})

	vm.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]interface{}, 0, len(call.Arguments))
		for _, a := range call.Arguments {
			parts = append(parts, a.Export())
		}
		fmt.Fprintln(os.Stdout, parts...)
		return goja.Undefined()
	})

	vm.Set("value", func(call goja.FunctionCall) goja.Value {
		name := call.Argument(0).String()
		if v, ok := state.valueOf(name); ok {
			return vm.ToValue(v)
		}
		return goja.Undefined()
	})

	vm.Set("values", func(goja.FunctionCall) goja.Value {
		return vm.ToValue(state.valueMap())
	})

	vm.Set("setResult", func(call goja.FunctionCall) goja.Value {
		state.result = call.Argument(0)
		return goja.Undefined()
	})

	vm.Set("messageBox", func(call goja.FunctionCall) goja.Value {
		text := call.Argument(0).String()
		title := "chen gui"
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

	if _, err := vm.RunString(string(src)); err != nil {
		return fmt.Errorf("script: %w", err)
	}

	return buildAndRun(state)
}

// registerGUIAPI puts the element constructors into the script runtime. Each
// one reads its object argument into a guiSpec and hands it back as an opaque
// value, so scripts can nest them freely.
func registerGUIAPI(vm *goja.Runtime, state *guiState) {
	elements := []string{
		"label", "lineEdit", "textEdit", "pushButton", "checkBox", "radioButton",
		"comboBox", "listBox", "table", "tree", "separator", "spacer",
		"vbox", "hbox", "grid", "splitter", "groupBox", "tabWidget", "tabPage",
	}
	for _, kind := range elements {
		kind := kind
		vm.Set(kind, func(call goja.FunctionCall) goja.Value {
			spec, err := readSpec(vm, kind, call.Argument(0))
			if err != nil {
				panic(vm.NewGoError(err))
			}
			return vm.ToValue(spec)
		})
	}

	vm.Set("window", func(call goja.FunctionCall) goja.Value {
		spec, err := readSpec(vm, "window", call.Argument(0))
		if err != nil {
			panic(vm.NewGoError(err))
		}
		if state.root != nil {
			panic(vm.NewGoError(fmt.Errorf("window(...) may be called only once")))
		}
		state.root = spec
		return vm.ToValue(spec)
	})
}
