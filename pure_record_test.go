package main

import "testing"

func TestRecordedLine(t *testing.T) {
	cases := []struct {
		name           string
		e              recEvent
		action, result string
	}{
		{"click on a button", recEvent{Kind: "click", Element: "OK", Role: "Button"}, "click", "confirmed"},
		{"click whose window is gone", recEvent{Kind: "click", Element: "OK", Role: "Button", Note: "name from the control itself, its window has closed or moved"}, "click", "confirmed"},
		{"click nobody can name", recEvent{Kind: "click", Role: "Pane"}, "click", "unusable"},
		{"click not read", recEvent{Kind: "click", Element: "x", Role: "Button", Note: "coordinate only, element not readable: gone"}, "click", "unusable"},
		{"right click", recEvent{Kind: "right-click", Element: "Löschen", Role: "Button"}, "right-click", "unusable"},
		{"enter on a button", recEvent{Kind: "key", Key: "Enter", Element: "OK"}, "press", "confirmed"},
		{"space in a text field", recEvent{Kind: "key", Key: "Space"}, "press", "unusable"},
		{"modifier", recEvent{Kind: "key", Key: "Shift", Element: "OK"}, "key", "unusable"},
	}
	for _, c := range cases {
		if line := c.e.asLine(); line.Action != c.action || line.Result != c.result {
			t.Errorf("%s: %s, %s, want %s, %s", c.name, line.Action, line.Result, c.action, c.result)
		}
	}
}

func TestControlCaption(t *testing.T) {
	for in, want := range map[string]string{"&OK": "OK", "Ja && &Nein": "Ja & Nein", "Weiter": "Weiter", "": ""} {
		if got := controlCaption(in); got != want {
			t.Errorf("controlCaption(%q) = %q, want %q", in, got, want)
		}
	}
}
