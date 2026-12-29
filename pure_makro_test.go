package main

import (
	"strings"
	"testing"
	"time"

	"github.com/dop251/goja"
)

func TestMacroTextMissing(t *testing.T) {
	vm := goja.New()
	_ = vm.Set("typeInto", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(macroText(vm, call.Argument(0).ToObject(vm), "typeInto", "text"))
	})
	for _, arg := range []string{"{}", "{text: undefined}", "{text: null}"} {
		v, err := vm.RunString(`(function(){try{return "typed "+typeInto(` + arg + `)}catch(e){return "caught "+e.message}})()`)
		if err != nil || !strings.Contains(v.String(), `caught typeInto: option "text" is missing`) {
			t.Errorf("typeInto(%s): %v, %v", arg, v, err)
		}
	}
	if v, err := vm.RunString(`typeInto({text: ""})`); err != nil || v.String() != "" {
		t.Errorf("an empty text is an answer: %v, %v", v, err)
	}
}

func TestMacroRetry(t *testing.T) {
	run := func(code string) (goja.Value, error, time.Duration) {
		vm := goja.New()
		limit := 200 * time.Millisecond
		start := time.Now()
		_ = vm.Set("retry", macroRetry(vm, start.Add(limit)))
		clock := time.AfterFunc(limit, func() { vm.Interrupt("time limit") })
		defer clock.Stop()
		v, err := vm.RunString(code)
		return v, err, time.Since(start)
	}
	if v, err, _ := run(`var n=0; retry(function(){ if(++n<3) throw 1; }, {attempts: 5, pause: 1}); n`); err != nil || v.ToInteger() != 3 {
		t.Errorf("third attempt: %v, %v", v, err)
	}
	if _, err, _ := run(`retry(function(){ throw new Error("no") }, {attempts: 2, pause: 1})`); err == nil || !strings.Contains(err.Error(), "after 2 attempts") {
		t.Errorf("all attempts used: %v", err)
	}
	for _, code := range []string{
		`retry(function(){ throw 1 }, {attempts: 1000, pause: 20})`,
		`retry(function(){ throw 1 }, {attempts: 2, pause: 60000})`,
		`retry(function(){ for(;;){} }, {attempts: 1000, pause: 0})`,
	} {
		if _, err, took := run(code); err == nil || took > 2*time.Second {
			t.Errorf("%s: ran %v past the limit, %v", code, took, err)
		}
	}
}
