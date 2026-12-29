package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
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

// A dialog that --filter kept out of the stream must not turn up in it when it
// closes.
func TestFilteredDialogStaysOutOfTheStream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	if err := openEventSink(path); err != nil {
		t.Fatal(err)
	}
	eventFilter = "setup"
	defer func() { eventFilter = "" }()

	seen := map[string]*dialog{}
	reportDialogs([]*dialog{{Title: "Setup", PID: 1}, {Title: "Other", PID: 2}}, seen)
	reportDialogs(nil, seen)
	closeEventSink()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if out := string(raw); strings.Contains(out, "Other") || strings.Count(out, "Setup") != 2 {
		t.Errorf("want one appeared and one gone line for Setup only, got:\n%s", out)
	}
}
