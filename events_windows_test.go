package main

import (
	"reflect"
	"testing"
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
