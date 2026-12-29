package main

import (
	"strings"
	"testing"
)

// These run on Windows only, but touch no window: every case is refused before
// the first call into UI Automation (root and walker are nil).

func TestTypeNeedsBindingBeforeSearch(t *testing.T) {
	cases := []struct{ field, window, text, want string }{
		{"Name", "", "x", "needs a named window"},
		{"", "Adresse", "x", "needs a named field"},
		{"API-Key", "Adresse", "x", "secret field"},
		{"Name", "Adresse", "a\x00b", "zero character"},
	}
	for _, c := range cases {
		res, err := typeChecked(nil, nil, c.text, c.field, c.window, true, false, false)
		if err == nil || !strings.Contains(err.Error(), c.want) || res.Verdict != notDelivered {
			t.Errorf("type %q into %q in %q: %v, want %q", c.text, c.field, c.window, err, c.want)
		}
	}
}

func TestEmptyIDMatchesNothing(t *testing.T) {
	if f := findElementByNameFull(nil, nil, "id:", 14, "Setup", ""); f.elem != nil || len(f.hits) != 0 {
		t.Errorf("id: without a value found %v", f.hits)
	}
}

func TestPermissionBinding(t *testing.T) {
	cases := []struct {
		name               string
		in                 string
		dialog, front, yes bool
		want               bool
	}{
		{"OK", "", true, true, false, true},       // the dialog in front
		{"OK", "", false, true, false, false},     // an ordinary window in front
		{"OK", "", true, false, true, false},      // some dialog in the background
		{"OK", "Setup", true, false, false, true}, // named
		{"Nicht speichern", "Editor", true, true, false, false},
		{"Nicht speichern", "Editor", true, true, true, true},
	}
	for _, c := range cases {
		if got, _, why := permission(UIA_InvokePatternId, c.name, c.in, c.dialog, c.front, c.yes); got != c.want {
			t.Errorf("%+v: %v (%s)", c, got, why)
		}
	}
}

func TestWindowSetReadsBack(t *testing.T) {
	n, set := windowSet()
	added, gone, renamed := windowChanges("", set, 0)
	if len(added) != n || gone != nil || renamed != nil {
		t.Errorf("%d windows, %d read back", n, len(added))
	}
}
