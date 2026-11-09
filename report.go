//go:build windows

package main

// Dialogbericht: was ein offenes Fenster will. Das ist der Teil, an dem ein
// Screenreader scheitert, wenn der Dialog keinen Fokus bekommt oder nur
// Bruchstücke liest. chen geht den Baum durch und ordnet: Titel, Prozess,
// Texte in Baumreihenfolge, Knöpfe, Vorgabeknopf.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

// Der Vorgabeknopf lässt sich über eine Eigenschaft abfragen, deren Kennung in
// der gespiegelten IDL fehlt. Geraten wird nicht: am 09.11.2026 ergab eine
// Vermutung (30099) stillschweigend falsch - 30099 ist in Wahrheit die
// LegacyIAccessible-Auswahl. Deshalb vorerst über den Namen, und das offen
// benannt.

type knopf struct {
	Name    string `json:"name"`
	Art     string `json:"art"`
	Vorgabe bool   `json:"vorgabe"`
	Muster  string `json:"muster"`
}

type dialog struct {
	Titel       string   `json:"titel"`
	Klasse      string   `json:"klasse"`
	Prozess     string   `json:"prozess"`
	PID         int32    `json:"pid"`
	Eingebettet bool     `json:"eingebettet"`
	Texte       []string `json:"texte"`
	Knoepfe     []knopf  `json:"knoepfe"`
	Felder      []string `json:"felder,omitempty"`
}

// istVorgabe fragt das Attribut ab; wenn der Anbieter es nicht kennt, gilt der
// übliche Name als Hinweis.
func istVorgabe(e *wa.IUIAutomationElement, name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, k := range []string{"ok", "ja", "yes", "übernehmen", "anwenden"} {
		if n == k {
			return true
		}
	}
	return false
}

// musternenne sagt in einem Wort, wie man das Element bedient.
func musternenne(e *wa.IUIAutomationElement) string {
	for _, m := range []struct {
		id   int32
		name string
	}{
		{10000, "drücken"},
		{10015, "umschalten"},
		{10010, "auswählen"},
		{10005, "aufklappen"},
		{10018, "alte Schicht"},
	} {
		if p, _ := currentPattern(e, wa.PATTERNID(m.id)); p != nil {
			return m.name
		}
	}
	return ""
}

// posten ist ein Element mit seiner Lage auf dem Schirm. Die Lage wird
// gebraucht, weil die Baumreihenfolge nicht die Lesereihenfolge ist: Formulare
// stehen im Baum oft anders, als sie aussehen.
type posten struct {
	art   string // "text", "knopf", "feld"
	text  string
	k     knopf
	top   uint32
	links uint32
}

// nachLesefluss sortiert von oben nach unten und innerhalb einer Zeile von
// links nach rechts. Zeilen werden über die Oberkante gruppiert, mit Toleranz,
// weil Texte einer Zeile selten pixelgenau beginnen.
func nachLesefluss(p []posten) {
	sort.SliceStable(p, func(i, j int) bool {
		const toleranz = uint32(8)
		if p[i].top+toleranz < p[j].top {
			return true
		}
		if p[j].top+toleranz < p[i].top {
			return false
		}
		return p[i].links < p[j].links
	})
}

// dialogBeschreiben liest einen Dialog aus.
func dialogBeschreiben(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, eingebettet bool) *dialog {
	nd, _ := cachedNode(e)
	d := &dialog{
		Titel:       strings.TrimSpace(nd.name),
		Klasse:      nd.class,
		Prozess:     processName(nd.pid),
		PID:         nd.pid,
		Eingebettet: eingebettet,
	}
	var liste []posten
	var walk func(x *wa.IUIAutomationElement, depth int) bool
	walk = func(x *wa.IUIAutomationElement, depth int) bool {
		if depth > maxDepth {
			return false
		}
		child, err := walker.GetFirstChildElement(x)
		if err != nil || child == nil {
			return true
		}
		for {
			cnd, _ := cachedNode(child)
			r, _ := child.Get_CurrentBoundingRectangle()
			switch cnd.kind {
			case "Text":
				t := strings.TrimSpace(cnd.name)
				if t != "" && len(liste) < 60 {
					liste = append(liste, posten{art: "text", text: t, top: r.Top, links: r.Left})
				}
			case "Button":
				liste = append(liste, posten{
					art: "knopf",
					k: knopf{
						Name:    strings.TrimSpace(cnd.name),
						Art:     cnd.class,
						Vorgabe: istVorgabe(child, cnd.name),
						Muster:  musternenne(child),
					},
					top: r.Top, links: r.Left,
				})
			case "Edit":
				f := strings.TrimSpace(cnd.name)
				if f == "" {
					f = "(Feld ohne Namen)"
				}
				liste = append(liste, posten{art: "feld", text: f, top: r.Top, links: r.Left})
			}
			if !walk(child, depth+1) {
				child.Release()
				return false
			}
			next, err := walker.GetNextSiblingElement(child)
			child.Release()
			if err != nil || next == nil {
				return true
			}
			child = next
		}
	}
	walk(e, 1)
	nachLesefluss(liste)
	for _, p := range liste {
		switch p.art {
		case "text":
			d.Texte = append(d.Texte, p.text)
		case "knopf":
			d.Knoepfe = append(d.Knoepfe, p.k)
		case "feld":
			d.Felder = append(d.Felder, p.text)
		}
	}
	return d
}

// sammleDialoge findet eigene und eingebettete Dialoge.
func sammleDialoge(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool) []*dialog {
	var out []*dialog
	scanWindows(root, walker, func(w winRef) bool {
		if deadline() {
			return false
		}
		if w.candidat && (w.kind == "Dialog" || w.node.class == "#32770") {
			out = append(out, dialogBeschreiben(w.elem, walker, maxDepth, false))
			return true
		}
		if e := embeddedDialog(w.elem, walker, 4); e != nil {
			out = append(out, dialogBeschreiben(e, walker, maxDepth, true))
			e.Release()
		}
		return true
	})
	return out
}

// modeReport gibt den Bericht aus. jsonAus true liefert JSON für den Agenten.
func modeReport(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int, jsonAus bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	liste := sammleDialoge(root, walker, maxDepth, func() bool {
		return time.Now().After(deadline)
	})
	if jsonAus {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if liste == nil {
			liste = []*dialog{}
		}
		enc.Encode(liste)
		return
	}
	if len(liste) == 0 {
		fmt.Println("Kein Dialog offen.")
		return
	}
	for i, d := range liste {
		art := "eigenes Fenster"
		if d.Eingebettet {
			art = "eingebettet im Programmfenster"
		}
		fmt.Printf("Dialog %d: %s\n", i+1, d.Titel)
		if d.Titel == "" {
			fmt.Printf("Dialog %d: (ohne Titel)\n", i+1)
		}
		fmt.Printf("  Prozess: %s (pid %d), %s, %s\n", d.Prozess, d.PID, d.Klasse, art)
		if len(d.Texte) > 0 {
			fmt.Println("  Text:")
			for _, t := range d.Texte {
				fmt.Printf("    %s\n", t)
			}
		}
		if len(d.Knoepfe) > 0 {
			fmt.Println("  Knöpfe:")
			for _, k := range d.Knoepfe {
				zusatz := ""
				if k.Vorgabe {
					zusatz += " [Vorgabe]"
				}
				if k.Muster != "" {
					zusatz += " (" + k.Muster + ")"
				}
				fmt.Printf("    %s%s\n", k.Name, zusatz)
			}
		}
		if len(d.Felder) > 0 {
			fmt.Println("  Eingabefelder:")
			for _, f := range d.Felder {
				fmt.Printf("    %s\n", f)
			}
		}
		fmt.Println()
	}
}
