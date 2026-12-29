package main

import "testing"

// Word answers 9999999 for a selection whose parts differ.
func TestMixedWordSelection(t *testing.T) {
	for name, got := range map[string]string{
		"bold": yesNo("9999999"), "underline": underline("9999999"), "alignment": alignment("9999999"),
		"color": orMixed("9999999", colorFromNumber),
		"text":  (&fontFinding{Mixed: []string{"bold"}}).truth("bold", false),
	} {
		if got != "mixed" {
			t.Errorf("%s of a mixed selection: %q", name, got)
		}
	}
	if got := orMixed("255", colorFromNumber); got != "#FF0000" {
		t.Errorf("red: %q", got)
	}
	if got := (&fontFinding{Mixed: []string{"bold"}}).truth("italic", true); got != "yes" {
		t.Errorf("italic: %q", got)
	}
}
