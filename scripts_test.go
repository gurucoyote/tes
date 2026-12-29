package main

import (
	"os"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

// dialog-confirm.js presses without asking, so what it calls harmless must be
// the whole name of a button and not only its start.
func TestDialogConfirmPressesWholeNamesOnly(t *testing.T) {
	src, err := os.ReadFile("scripts/dialog-confirm.js")
	if err != nil {
		t.Fatal(err)
	}
	vm := goja.New()
	var pressed []string
	vm.Set("log", func(goja.FunctionCall) goja.Value { return nil })
	vm.Set("dialogPress", func(call goja.FunctionCall) goja.Value {
		pressed = append(pressed, call.Argument(1).String()+":"+call.Argument(0).String())
		return vm.ToValue(map[string]any{"confirmed": true, "finding": ""})
	})
	_, err = vm.RunString(`function dialogList() { return [
		{title: "a", buttons: [{name: "Now restart"}, {name: "Close and discard"}]},
		{title: "b", buttons: [{name: "Delete"}, {name: "&No"}]}] }` + "\n" + string(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(pressed, ","); got != "b:&No" {
		t.Errorf("pressed %q, want only b:&No", got)
	}
}
