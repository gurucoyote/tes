//go:build windows

package main

// Erfolgskontrolle nach einer Aktion.
//
// Bisher meldete chen "Ausgefuehrt", sobald der Aufruf zurueckkam. Das ist eine
// Aussage ueber den Aufruf, nicht ueber die Wirkung: ein Knopf kann gedrueckt
// werden, ohne dass sich etwas aendert, und ein geschlossenes Fenster kann
// einen Nachfragedialog hinterlassen.
//
// Deshalb wird nach jeder Aktion kurz nachgesehen, was sich im Zustand getan
// hat: Musterszustand (Haken, auf/zu, ausgewaehlt) oder die Menge der Fenster.
// Gemeldet wird bestaetigt oder unbestätigt, mit dem, was sich geaendert hat.

import (
	"fmt"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

const (
	UIA_ToggleStatePropertyId         = 30086
	UIA_ExpandCollapseStatePropertyId = 30070
	UIA_SelectionItemIsSelectedPropID = 30079
	confirmationWait                  = 1200 * time.Millisecond
	confirmationStep                  = 80 * time.Millisecond
)

// musterZustand liest den Zustand, der sich durch die Aktion aendern muesste.
// -1 heisst: fuer dieses Muster gibt es hier keinen lesbaren Zustand.
func patternState(e *wa.IUIAutomationElement, patternID int32) int {
	if e == nil {
		return -1
	}
	var id wa.PROPERTYID
	switch patternID {
	case UIA_TogglePatternId:
		id = UIA_ToggleStatePropertyId
	case UIA_ExpandCollapsePatternId:
		id = UIA_ExpandCollapseStatePropertyId
	case UIA_SelectionItemPatternId:
		id = UIA_SelectionItemIsSelectedPropID
	default:
		return -1
	}
	v, err := e.Get_CurrentPropertyValue(id)
	if err != nil {
		return -1
	}
	return int(v.Val)
}

// zustandText macht aus dem Zahlenwert lesbaren Text.
func stateText(patternID int32, value int) string {
	if value < 0 {
		return "unreadable"
	}
	switch patternID {
	case UIA_TogglePatternId:
		switch value {
		case 0:
			return "off"
		case 1:
			return "on"
		case 2:
			return "indeterminate"
		}
	case UIA_ExpandCollapsePatternId:
		switch value {
		case 0:
			return "collapsed"
		case 1:
			return "expanded"
		case 2:
			return "partly expanded"
		case 3:
			return "no expand"
		}
	case UIA_SelectionItemPatternId:
		if value == 1 {
			return "selected"
		}
		return "not selected"
	}
	return fmt.Sprintf("%d", value)
}

// fensterStand sammelt eine billige Kennung der offenen Fenster: Anzahl und
// Titel. Aendert sich das, hat die Aktion etwas bewegt.
func windowSet(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (int, string) {
	titel := []string{}
	scanWindows(root, walker, func(w winRef) bool {
		nd, _ := cachedNode(w.elem)
		titel = append(titel, nd.name)
		return true
	})
	return len(titel), strings.Join(titel, "|")
}

// bestaetigeAktion sieht nach, ob die Aktion gewirkt hat, und beschreibt es.
func confirmAction(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	elem *wa.IUIAutomationElement, patternID int32, stateBefore int,
	windowsBefore int, titelVorher string) (bool, string) {

	ende := time.Now().Add(confirmationWait)
	var letzter string
	for {
		// 1. Musterzustand: bei Haken, Aufklappen und Auswahl ist das die
		//    direkte Antwort auf die Frage.
		if stateBefore >= 0 {
			jetzt := patternState(elem, patternID)
			if jetzt >= 0 && jetzt != stateBefore {
				return true, fmt.Sprintf("%s -> %s", stateText(patternID, stateBefore), stateText(patternID, jetzt))
			}
			letzter = "state stayed " + stateText(patternID, stateBefore)
		}
		// 2. Fensterlage: ein Dialog, der zugeht, oder ein Fenster, das
		//    aufgeht, aendert Anzahl oder Titel.
		count, titel := windowSet(root, walker)
		if count != windowsBefore || titel != titelVorher {
			hinzu, via := unterschied(titelVorher, titel)
			switch {
			case hinzu != "" && via != "":
				return true, "window gone: " + via + ", new: " + hinzu
			case via != "":
				return true, "window gone: " + via
			case hinzu != "":
				return true, "new window: " + hinzu
			}
			return true, "window set changed"
		}
		letzter = "window set unchanged"
		if time.Now().After(ende) {
			return false, letzter
		}
		time.Sleep(confirmationStep)
	}
}

// unterschied nennt die neu hinzugekommenen und die verschwundenen Titel.
func unterschied(vorher, nachher string) (hinzu, via string) {
	alt := map[string]bool{}
	for _, t := range strings.Split(vorher, "|") {
		alt[t] = true
	}
	neu := map[string]bool{}
	for _, t := range strings.Split(nachher, "|") {
		neu[t] = true
	}
	var h, w []string
	for t := range neu {
		if !alt[t] {
			h = append(h, t)
		}
	}
	for t := range alt {
		if !neu[t] {
			w = append(w, t)
		}
	}
	return strings.Join(h, ", "), strings.Join(w, ", ")
}
