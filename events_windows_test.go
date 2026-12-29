package main

import (
	"reflect"
	"runtime"
	"testing"
	"weak"
)

// UIA passes the new value as a VARIANT by value: 16 bytes, four stack words on
// 386. A stdcall callback pops its own arguments, and syscall.NewCallback pops
// one word per Go parameter, so a missing word leaves the caller's stack
// pointer wrong after every property event.
func TestPropertyHandlerTakesTheWholeVariant(t *testing.T) {
	const words = 3 + 16/4 // this, sender, propertyId, VARIANT
	if got := reflect.TypeOf(handlePropertyChanged).NumIn(); got != words {
		t.Errorf("handlePropertyChanged takes %d stack words, UIA pushes %d", got, words)
	}
}

// After the registration only UIA knows the handler, through a pointer the
// garbage collector cannot see.
func TestHandlersSurviveTheGarbageCollector(t *testing.T) {
	prop, structure, focus := weak.Make(newPropHandler()), weak.Make(newStructHandler()), weak.Make(newFocusHandler())
	runtime.GC()
	runtime.GC()
	if prop.Value() == nil || structure.Value() == nil || focus.Value() == nil {
		t.Errorf("collected while registered: property %v, structure %v, focus %v",
			prop.Value() == nil, structure.Value() == nil, focus.Value() == nil)
	}
}
