// The parts of the macro engine that touch no window, tested with go test on
// any host (see pure_makro_test.go).

package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/dop251/goja"
)

// macroText reads a text option of a macro call. A missing one is an error
// the macro can catch: goja hands back a nil value for it, which took the
// whole process down, and an undefined variable would be typed as "undefined".
func macroText(vm *goja.Runtime, obj *goja.Object, call, key string) string {
	v := obj.Get(key)
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		panic(vm.NewGoError(fmt.Errorf("%s: option %q is missing", call, key)))
	}
	return v.String()
}

// macroRetry builds retry(fn, {attempts, pause}). until is the end of the
// macro's time: the interrupt that comes then stops only the innermost call,
// so it has to be handed on instead of being counted as one more failure.
func macroRetry(vm *goja.Runtime, until time.Time) func(goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		fn, ok := goja.AssertFunction(call.Argument(0))
		if !ok {
			panic(vm.NewGoError(fmt.Errorf("retry: first argument must be a function")))
		}
		attempts, pause := int64(3), int64(500)
		if arg := call.Argument(1); !goja.IsUndefined(arg) && !goja.IsNull(arg) {
			obj := arg.ToObject(vm)
			if v := obj.Get("attempts"); v != nil && !goja.IsUndefined(v) {
				attempts = v.ToInteger()
			}
			if v := obj.Get("pause"); v != nil && !goja.IsUndefined(v) {
				pause = min(max(v.ToInteger(), 0), time.Until(until).Milliseconds())
			}
		}
		var last error
		for i := int64(0); i < attempts; i++ {
			_, err := fn(goja.Undefined())
			if err == nil {
				return vm.ToValue(true)
			}
			var stopped *goja.InterruptedError
			if errors.As(err, &stopped) {
				vm.Interrupt(stopped.Value())
				return goja.Undefined()
			}
			last = err
			if i < attempts-1 {
				time.Sleep(min(time.Duration(pause)*time.Millisecond, max(time.Until(until), 0)))
			}
		}
		panic(vm.NewGoError(fmt.Errorf("retry: failed after %d attempts: %v", attempts, last)))
	}
}
