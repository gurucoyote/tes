//go:build windows

package main

import (
	"testing"

	"github.com/lxn/walk"
)

func TestParseShortcut(t *testing.T) {
	good := map[string]walk.Shortcut{
		"Ctrl+N":         {Modifiers: walk.ModControl, Key: walk.KeyN},
		"strg+shift+f12": {Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyF12},
		"Alt+7":          {Modifiers: walk.ModAlt, Key: walk.Key7},
		"Entf":           {Key: walk.KeyDelete},
	}
	for text, want := range good {
		mods, key, err := parseShortcut(text)
		if err != nil || mods != want.Modifiers || key != want.Key {
			t.Errorf("%q: got %v %v %v, want %v", text, mods, key, err, want)
		}
	}
	// "." has the code of Delete, "-" that of Insert.
	for _, text := range []string{"Ctrl+.", "Ctrl+-", "F12x", "F25", "Ctrl+", "Hyper+A", ""} {
		if _, key, err := parseShortcut(text); err == nil {
			t.Errorf("%q was taken as key %v", text, key)
		}
	}
}
