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
	bestaetigungWartezeit             = 1200 * time.Millisecond
	bestaetigungSchritt               = 80 * time.Millisecond
)

// musterZustand liest den Zustand, der sich durch die Aktion aendern muesste.
// -1 heisst: fuer dieses Muster gibt es hier keinen lesbaren Zustand.
func musterZustand(e *wa.IUIAutomationElement, patternID int32) int {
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
func zustandText(patternID int32, wert int) string {
	if wert < 0 {
		return "nicht lesbar"
	}
	switch patternID {
	case UIA_TogglePatternId:
		switch wert {
		case 0:
			return "aus"
		case 1:
			return "an"
		case 2:
			return "unbestimmt"
		}
	case UIA_ExpandCollapsePatternId:
		switch wert {
		case 0:
			return "zugeklappt"
		case 1:
			return "aufgeklappt"
		case 2:
			return "teilweise"
		case 3:
			return "kein Aufklappen"
		}
	case UIA_SelectionItemPatternId:
		if wert == 1 {
			return "ausgewählt"
		}
		return "nicht ausgewählt"
	}
	return fmt.Sprintf("%d", wert)
}

// fensterStand sammelt eine billige Kennung der offenen Fenster: Anzahl und
// Titel. Aendert sich das, hat die Aktion etwas bewegt.
func fensterStand(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) (int, string) {
	titel := []string{}
	scanWindows(root, walker, func(w winRef) bool {
		nd, _ := cachedNode(w.elem)
		titel = append(titel, nd.name)
		return true
	})
	return len(titel), strings.Join(titel, "|")
}

// bestaetigeAktion sieht nach, ob die Aktion gewirkt hat, und beschreibt es.
func bestaetigeAktion(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	elem *wa.IUIAutomationElement, patternID int32, zustandVorher int,
	fensterVorher int, titelVorher string) (bool, string) {

	ende := time.Now().Add(bestaetigungWartezeit)
	var letzter string
	for {
		// 1. Musterzustand: bei Haken, Aufklappen und Auswahl ist das die
		//    direkte Antwort auf die Frage.
		if zustandVorher >= 0 {
			jetzt := musterZustand(elem, patternID)
			if jetzt >= 0 && jetzt != zustandVorher {
				return true, fmt.Sprintf("%s -> %s", zustandText(patternID, zustandVorher), zustandText(patternID, jetzt))
			}
			letzter = "Zustand blieb " + zustandText(patternID, zustandVorher)
		}
		// 2. Fensterlage: ein Dialog, der zugeht, oder ein Fenster, das
		//    aufgeht, aendert Anzahl oder Titel.
		anzahl, titel := fensterStand(root, walker)
		if anzahl != fensterVorher || titel != titelVorher {
			hinzu, weg := unterschied(titelVorher, titel)
			switch {
			case hinzu != "" && weg != "":
				return true, "Fenster weg: " + weg + ", neu: " + hinzu
			case weg != "":
				return true, "Fenster weg: " + weg
			case hinzu != "":
				return true, "neues Fenster: " + hinzu
			}
			return true, "Fensterlage geändert"
		}
		letzter = "Fensterlage unverändert"
		if time.Now().After(ende) {
			return false, letzter
		}
		time.Sleep(bestaetigungSchritt)
	}
}

// unterschied nennt die neu hinzugekommenen und die verschwundenen Titel.
func unterschied(vorher, nachher string) (hinzu, weg string) {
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
