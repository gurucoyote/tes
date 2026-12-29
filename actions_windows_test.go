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
