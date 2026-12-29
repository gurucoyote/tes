package main

import (
	"slices"
	"strings"
	"testing"
)

func TestPickTitle(t *testing.T) {
	titles := []string{"Notizen - Editor", "Editor", "Bericht.docx - Word", "Brief.docx - Word", "Doppelt", "Doppelt"}
	cases := []struct {
		want string
		idx  int
		hits int
	}{
		{"editor", 1, 1}, // the exact title wins over a part of another one
		{"Bericht", 2, 1},
		{"Word", -1, 2},    // two documents: nothing says which one
		{"Doppelt", -1, 2}, // the same title twice
		{"Fehlt", -1, 0},
		{"  ", -1, 0}, // an empty name is not "the first window"
	}
	for _, c := range cases {
		idx, hits := pickTitle(titles, c.want)
		if idx != c.idx || len(hits) != c.hits {
			t.Errorf("pickTitle(%q) = %d, %d hits, want %d, %d hits", c.want, idx, len(hits), c.idx, c.hits)
		}
	}
}

func TestTypedFinding(t *testing.T) {
	cases := []struct {
		before, after, text string
		want                bool
	}{
		{"Hallo", "Hallo Welt", " Welt", true},
		{"ab\r", "abc\r", "c", true},
		{"Ende: a", "Ende: a", "a", false}, // already there, nothing arrived
		{"Hallo", "Hallo W", " Welt", false},
		{"Hallo", "", "x", false},
	}
	for _, c := range cases {
		if got, finding := typedFinding(c.before, c.after, c.text); got != c.want {
			t.Errorf("typedFinding(%q, %q, %q) = %v (%s), want %v", c.before, c.after, c.text, got, finding, c.want)
		}
	}
}

func TestIsSecretName(t *testing.T) {
	for _, name := range []string{"Passwort", "API-Key", "api_key", "API Key", "txtPassword", "PIN", "Access-Token"} {
		if !isSecretName(name) {
			t.Errorf("%q is not seen as a secret field", name)
		}
	}
	for _, name := range []string{"", "Name", "Straße", "Keyboard"} {
		if isSecretName(name) {
			t.Errorf("%q is seen as a secret field", name)
		}
	}
}

func TestIsEditClass(t *testing.T) {
	for class, want := range map[string]bool{
		"Edit": true, "RICHEDIT50W": true, "WindowsForms10.EDIT.app.0.141b42a_r6_ad1": true,
		"Chrome_RenderWidgetHostHWND": false, "Notepad": false, "": false,
	} {
		if got := isEditClass(class); got != want {
			t.Errorf("isEditClass(%q) = %v, want %v", class, got, want)
		}
	}
}

func TestBesideLabel(t *testing.T) {
	label := screenRect{100, 100, 150, 120}
	cases := []struct {
		name         string
		label, field screenRect
		want         bool
	}{
		{"right of it", label, screenRect{160, 98, 300, 122}, true},
		{"touching the label", label, screenRect{140, 98, 300, 122}, true},
		{"line below", label, screenRect{160, 130, 300, 150}, false},
		{"left of it", label, screenRect{10, 98, 90, 122}, false},
		{"too far", label, screenRect{400, 98, 500, 122}, false},
		{"monitor above", screenRect{-300, -10, -250, 10}, screenRect{-240, -12, -100, 12}, true},
	}
	for _, c := range cases {
		if got := besideLabel(c.label, c.field); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestExactTitles(t *testing.T) {
	titles := []string{"Notizen - Editor", "Editor ", ""}
	if got := exactTitles(titles, "editor"); len(got) != 1 || got[0] != 1 {
		t.Errorf("exactTitles(editor) = %v, want [1]", got)
	}
	// Without a title (no --in, or pid:N) nothing is narrowed down, not even
	// to the windows that carry no title.
	if got := exactTitles(titles, ""); got != nil {
		t.Errorf("exactTitles(\"\") = %v, want none", got)
	}
}

func TestIsDangerousName(t *testing.T) {
	for _, name := range []string{
		"Speichern", "Speichern unter", "Speichern...", "Speichern…", "Löschen (Entf)", "Löschen, endgültig",
		"Nicht speichern", "Don't Save", "Don’t save", "Save\tCtrl+S", "Cancel", "No", "Nein",
	} {
		if !isDangerousName(name) {
			t.Errorf("%q needs --yes and is not seen", name)
		}
	}
	for _, name := range []string{"", "OK", "Weiter", "Notizen", "Newsletter", "Neuigkeiten", "Saved games", "Nonstop"} {
		if isDangerousName(name) {
			t.Errorf("%q is seen as consequential", name)
		}
	}
}

func TestWindowChanges(t *testing.T) {
	set := func(lines ...string) string { return strings.Join(lines, "\n") }
	before := set(windowLine("1", 10, "Setup | Firma"), windowLine("2", 10, "Setup"), windowLine("3", 20, "Terminal"))
	cases := []struct {
		name                 string
		after                string
		pid                  uint32
		added, gone, renamed string
	}{
		{"nothing", before, 10, "", "", ""},
		{"own window closed, bar in the title", set(windowLine("2", 10, "Setup"), windowLine("3", 20, "Terminal")), 10, "", "Setup | Firma", ""},
		{"foreign window renamed", set(windowLine("1", 10, "Setup | Firma"), windowLine("2", 10, "Setup"), windowLine("3", 20, "Terminal *")), 10, "", "", ""},
		{"foreign window closed", set(windowLine("1", 10, "Setup | Firma"), windowLine("2", 10, "Setup")), 10, "", "", ""},
		{"own window renamed is not gone", set(windowLine("1", 10, "Setup | Firma"), windowLine("2", 10, "Seite 2"), windowLine("3", 20, "Terminal")), 10, "", "", "Setup -> Seite 2"},
		{"second window with a known title", before + "\n" + windowLine("4", 10, "Setup"), 10, "Setup", "", ""},
		{"all processes", before + "\n" + windowLine("4", 30, "Neu"), 0, "Neu", "", ""},
	}
	for _, c := range cases {
		added, gone, renamed := windowChanges(before, c.after, c.pid)
		got := []string{strings.Join(added, ";"), strings.Join(gone, ";"), strings.Join(renamed, ";")}
		if want := []string{c.added, c.gone, c.renamed}; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}
}

func TestDecodeOrder(t *testing.T) {
	var order struct {
		Action string `json:"action"`
	}
	if err := decodeOrder([]byte(`{"action":"press"} `), &order); err != nil || order.Action != "press" {
		t.Errorf("one order: %v, %+v", err, order)
	}
	for _, line := range []string{
		`{"action":"press"} {"action":"close"}`, `{"action":"press"}]`, `{"action":"press","dryRun":true}`, `{"action":`, ``,
	} {
		if err := decodeOrder([]byte(line), &order); err == nil {
			t.Errorf("%s was accepted", line)
		}
	}
}

func TestSameCellValue(t *testing.T) {
	for _, c := range []struct {
		back, want string
		same       bool
	}{
		{"42", "42.0", true}, {"1000", "1e3", true}, {"Text", " Text ", true},
		{"42", "43", false}, {"", "x", false}, {"0", "", false},
	} {
		if got := sameCellValue(c.back, c.want); got != c.same {
			t.Errorf("sameCellValue(%q, %q) = %v", c.back, c.want, got)
		}
	}
}
