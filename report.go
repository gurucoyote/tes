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

type button struct {
	Name    string `json:"name"`
	Art     string `json:"kind"`
	Default bool   `json:"default"`
	Pattern string `json:"pattern"`
}

type dialog struct {
	Title     string   `json:"title"`
	ClassName string   `json:"class"`
	Process   string   `json:"process"`
	PID       int32    `json:"pid"`
	Embedded  bool     `json:"embedded"`
	Texts     []string `json:"texts"`
	Buttons   []button `json:"buttons"`
	Fields    []string `json:"fields,omitempty"`
}

// istVorgabe fragt das Attribut ab; wenn der Anbieter es nicht kennt, gilt der
// übliche Name als Hinweis.
func isDefault(e *wa.IUIAutomationElement, name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, k := range []string{"ok", "ja", "yes", "übernehmen", "anwenden"} {
		if n == k {
			return true
		}
	}
	return false
}

// musternenne sagt in einem Wort, wie man das Element bedient.
func patternName(e *wa.IUIAutomationElement) string {
	for _, m := range []struct {
		id   int32
		name string
	}{
		{10000, "press"},
		{10015, "umschalten"},
		{10010, "select"},
		{10005, "expand"},
		{10018, "legacy layer"},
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
type item struct {
	kind string // "text", "button", "field"
	text string
	k    button
	top  uint32
	left uint32
}

// nachLesefluss sortiert von oben nach unten und innerhalb einer Zeile von
// links nach rechts. Zeilen werden über die Oberkante gruppiert, mit Toleranz,
// weil Texte einer Zeile selten pixelgenau beginnen.
func nachLesefluss(p []item) {
	sort.SliceStable(p, func(i, j int) bool {
		const tolerance = uint32(8)
		if p[i].top+tolerance < p[j].top {
			return true
		}
		if p[j].top+tolerance < p[i].top {
			return false
		}
		return p[i].left < p[j].left
	})
}

// dialogBeschreiben liest einen Dialog aus.
func describeDialog(e *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, eingebettet bool) *dialog {
	nd, _ := cachedNode(e)
	d := &dialog{
		Title:     strings.TrimSpace(nd.name),
		ClassName: nd.class,
		Process:   processName(nd.pid),
		PID:       nd.pid,
		Embedded:  eingebettet,
	}
	var list []item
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
				if t != "" && len(list) < 60 {
					list = append(list, item{kind: "text", text: t, top: r.Top, left: r.Left})
				}
			case "Button":
				list = append(list, item{
					kind: "button",
					k: button{
						Name:    strings.TrimSpace(cnd.name),
						Art:     cnd.class,
						Default: isDefault(child, cnd.name),
						Pattern: patternName(child),
					},
					top: r.Top, left: r.Left,
				})
			case "Edit":
				f := strings.TrimSpace(cnd.name)
				if f == "" {
					f = "(field without a name)"
				}
				list = append(list, item{kind: "field", text: f, top: r.Top, left: r.Left})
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
	nachLesefluss(list)
	for _, p := range list {
		switch p.kind {
		case "text":
			d.Texts = append(d.Texts, p.text)
		case "button":
			d.Buttons = append(d.Buttons, p.k)
		case "field":
			d.Fields = append(d.Fields, p.text)
		}
	}
	return d
}

// sammleDialoge findet eigene und eingebettete Dialoge.
func collectDialogs(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, deadline func() bool) []*dialog {
	var out []*dialog
	scanWindows(root, walker, func(w winRef) bool {
		if deadline() {
			return false
		}
		if w.candidat && (w.kind == "Dialog" || w.node.class == "#32770") {
			out = append(out, describeDialog(w.elem, walker, maxDepth, false))
			return true
		}
		if e := embeddedDialog(w.elem, walker, 4); e != nil {
			out = append(out, describeDialog(e, walker, maxDepth, true))
			e.Release()
		}
		return true
	})
	return out
}

// modeReport gibt den Bericht aus. jsonAus true liefert JSON für den Agenten.
func modeReport(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	maxDepth int, seconds int, jsonOut bool) {
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	list := collectDialogs(root, walker, maxDepth, func() bool {
		return time.Now().After(deadline)
	})
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if list == nil {
			list = []*dialog{}
		}
		enc.Encode(list)
		return
	}
	if len(list) == 0 {
		fmt.Println("no dialog open.")
		return
	}
	for i, d := range list {
		kind := "own window"
		if d.Embedded {
			kind = "eingebettet im Programmfenster"
		}
		fmt.Printf("dialog %d: %s\n", i+1, d.Title)
		if d.Title == "" {
			fmt.Printf("dialog %d: (no title)\n", i+1)
		}
		fmt.Printf("  process: %s (pid %d), %s, %s\n", d.Process, d.PID, d.ClassName, kind)
		if len(d.Texts) > 0 {
			fmt.Println("  text:")
			for _, t := range d.Texts {
				fmt.Printf("    %s\n", t)
			}
		}
		if len(d.Buttons) > 0 {
			fmt.Println("  buttons:")
			for _, k := range d.Buttons {
				extra := ""
				if k.Default {
					extra += " [default]"
				}
				if k.Pattern != "" {
					extra += " (" + k.Pattern + ")"
				}
				fmt.Printf("    %s%s\n", k.Name, extra)
			}
		}
		if len(d.Fields) > 0 {
			fmt.Println("  input fields:")
			for _, f := range d.Fields {
				fmt.Printf("    %s\n", f)
			}
		}
		fmt.Println()
	}
}
