package main

import (
	"testing"

	"github.com/go-ole/go-ole"
)

// A selection with both kinds arrives as VT_UNKNOWN for every attribute.
func TestMixedAttributeIsReportedAsMixed(t *testing.T) {
	mixed := ole.NewVariant(ole.VT_UNKNOWN, 0x1000)
	for _, a := range fontAttributes {
		if got := describeAttribute(a.ID, mixed); got != "mixed" {
			t.Errorf("%s: %q, want mixed", a.Name, got)
		}
	}
	if got := describeAttribute(40030, ole.NewVariant(ole.VT_I4, 0)); got != "none" {
		t.Errorf("no underline: %q", got)
	}
}
