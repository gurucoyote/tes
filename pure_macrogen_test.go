package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dop251/goja"
)

// replay writes the entries as a log, builds the macro and runs it with
// stand-ins that note what would have been pressed.
func replay(t *testing.T, windows []string, entries ...actEntry) (string, string, error) {
	t.Helper()
	var log []byte
	for _, e := range entries {
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		log = append(append(log, line...), '\n')
	}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	if err := os.WriteFile(path, log, 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, err := macroFromLog(path)
	if err != nil {
		t.Fatal(err)
	}
	vm := goja.New()
	var pressed []string
	_ = vm.Set("windowList", func() []string { return windows })
	_ = vm.Set("dialogList", func() []string { return nil })
	_ = vm.Set("assert", func(ok bool, msg string) {
		if !ok {
			panic(vm.NewGoError(os.ErrInvalid))
		}
	})
	_ = vm.Set("dialogPress", func(name, window string) {
		pressed = append(pressed, name+"@"+window)
		windows = windows[1:] // the first window closes with the press
	})
	_, err = vm.RunString(code)
	return strings.Join(pressed, ";"), code, err
}

func TestMacroFromLogRuns(t *testing.T) {
	const dialog = "[3] Dialog  Setup  pid=1 setup.exe  {#32770}/Button"
	press := actEntry{Action: "press", Target: "OK", Window: "Setup", Result: "confirmed", Path: dialog, Stage: "bound"}
	with := func(change func(*actEntry)) actEntry { e := press; change(&e); return e }
	cases := []struct {
		name    string
		windows []string
		entry   actEntry
		pressed string
		fails   bool
	}{
		{"dialog closes", []string{"Setup"}, with(func(e *actEntry) { e.Finding = "element gone" }), "OK@Setup", false},
		{"dialog stays open", []string{"x", "Setup"}, with(func(e *actEntry) { e.Finding = "window gone: Setup" }), "OK@Setup", true},
		{"window missing", []string{"Other"}, press, "", true},
		{"dialog inside a program window", []string{"x", "Bericht - Word"}, with(func(e *actEntry) {
			e.Window, e.Finding = "Bericht - Word", "element gone"
			e.Path = "Drucken ([1] Window  Bericht - Word  pid=1 winword.exe  {OpusApp})/Button"
		}), "OK@Bericht - Word", false},
		{"another window went", []string{"x", "Setup"}, with(func(e *actEntry) { e.Finding = "window gone: Hinweis" }), "OK@Setup", false},
		{"no name in the log", []string{"Setup"}, with(func(e *actEntry) { e.Target = "" }), "", false},
		{"names that Go and JavaScript quote differently", []string{"a\u0007\U000e0001\"'\\"}, with(func(e *actEntry) {
			e.Window = "a\u0007\U000e0001\"'\\"
		}), "OK@a\u0007\U000e0001\"'\\", false},
	}
	for _, c := range cases {
		pressed, code, err := replay(t, c.windows, c.entry)
		if pressed != c.pressed || (err != nil) != c.fails {
			t.Errorf("%s: pressed %q, %v; want %q, fails=%v\n%s", c.name, pressed, err, c.pressed, c.fails, code)
		}
	}
}

func TestMacroFromLogTakesNoCode(t *testing.T) {
	for _, br := range []string{"\n", "\r", "\u2028", "\u2029"} {
		evil := "x" + br + "dialogPress('evil','evil');//"
		_, code, err := replay(t, []string{evil},
			actEntry{Action: "press", Target: "OK", Window: evil, Result: "confirmed", Finding: evil, Time: evil},
			actEntry{Action: evil, Target: evil, Window: evil, Result: "confirmed", Time: evil})
		pressed, _, _ := replay(t, []string{evil},
			actEntry{Action: evil, Target: evil, Window: evil, Result: "confirmed", Finding: evil, Time: evil})
		if err != nil || pressed != "" {
			t.Errorf("%q: %v, pressed %q\n%s", br, err, pressed, code)
		}
		if p, _, _ := replay(t, []string{evil}, actEntry{Action: "press", Target: "OK", Window: evil, Result: "confirmed", Finding: evil}); p != "OK@"+evil {
			t.Errorf("%q: pressed %q", br, p)
		}
	}
}
