//go:build windows

package main

// Welche Muster ein Element anbietet. Damit ist "kein TextPattern" belegt und
// nicht bloß behauptet: steht IsTextPatternAvailable auf nein, ist das eine
// Antwort des Anbieters, kein gescheiterter Lesevorgang.

import (
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	UIA_IsTextPatternAvailablePropertyId  = 30040
	UIA_IsValuePatternAvailablePropertyId = 30043
)

// patternAvailability liefert je Muster: 1 = ja, 0 = nein, -1 = nicht lesbar.
func patternAvailability(e *wa.IUIAutomationElement, id wa.PROPERTYID) int {
	v, err := e.Get_CurrentPropertyValue(id)
	if err != nil {
		return -1
	}
	if v.Val != 0 {
		return 1
	}
	return 0
}

func availabilityText(v int) string {
	switch v {
	case 1:
		return "yes"
	case 0:
		return "no"
	}
	return "unknown"
}

func encodingNote(e *wa.IUIAutomationElement) string {
	tp := availabilityText(patternAvailability(e, UIA_IsTextPatternAvailablePropertyId))
	vp := availabilityText(patternAvailability(e, UIA_IsValuePatternAvailablePropertyId))
	if tp == "yes" && vp == "yes" {
		return ""
	}
	return " (TextPattern available: " + tp + ", ValuePattern available: " + vp + ")"
}
