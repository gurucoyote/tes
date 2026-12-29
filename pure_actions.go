// The host-independent part of the action commands: no COM, no window handle,
// so it is tested with go test on any host (see pure_actions_test.go).

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// pickTitle chooses the one window a title part means. An exact title wins over
// a part of one, which is what makes a title taken from --pick hit its own
// window. Every candidate comes back when there is not exactly one.
func pickTitle(titles []string, want string) (int, []int) {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return -1, nil
	}
	hits := exactTitles(titles, want)
	if len(hits) == 0 {
		for i, t := range titles {
			if strings.Contains(strings.ToLower(t), want) {
				hits = append(hits, i)
			}
		}
	}
	if len(hits) != 1 {
		return -1, hits
	}
	return hits[0], hits
}

// exactTitles names the windows whose whole title is the wanted text.
func exactTitles(titles []string, want string) []int {
	want = strings.TrimSpace(want)
	var hits []int
	for i, t := range titles {
		if want != "" && strings.EqualFold(strings.TrimSpace(t), want) {
			hits = append(hits, i)
		}
	}
	return hits
}

// typedFinding compares the document text before and after typing. A text that
// already ended with the typed words proves nothing by itself, so an unchanged
// document is never a confirmation.
func typedFinding(before, after, text string) (bool, string) {
	added := len([]rune(after)) - len([]rune(before))
	chars := len([]rune(text))
	switch {
	case after == before:
		return false, "text unchanged"
	case strings.HasSuffix(after, text):
		return true, fmt.Sprintf("text grew by %d characters and ends with what was typed", added)
	case added == chars:
		return true, fmt.Sprintf("text grew by %d characters", added)
	}
	return false, fmt.Sprintf("text grew by %d characters instead of %d", added, chars)
}

// secretWords mark fields whose content is a secret. Typing there is refused
// outright - not even --yes opens that door. The rule is a guard, not proof:
// a field can be a secret without carrying one of these words.
var secretWords = []string{
	"passwort", "password", "passphrase", "kennwort", "geheim",
	"pin", "token", "schlüssel", "schluessel", "api key", "apikey", "secret",
}

// isSecretName reports whether the element name points at a secret field.
func isSecretName(name string) bool {
	// "API-Key" and "api_key" are the same word as "api key".
	lower := strings.NewReplacer("-", " ", "_", " ").Replace(strings.ToLower(name))
	for _, w := range secretWords {
		if strings.Contains(lower, w) {
			return true
		}
	}
	return false
}

// isEditClass names the window classes that take WM_SETTEXT as their content:
// Edit, RichEdit20W, RICHEDIT50W, WindowsForms10.EDIT.app...
func isEditClass(class string) bool {
	return strings.Contains(strings.ToLower(class), "edit")
}

// screenRect holds signed screen pixels. The UIA binding hands out unsigned
// ones, and a monitor left of or above the main one has negative coordinates.
type screenRect struct{ left, top, right, bottom int32 }

// besideLabel reports whether a field stands to the right of a label, on the
// same line and close by.
func besideLabel(label, field screenRect) bool {
	return field.top < label.bottom && field.bottom > label.top &&
		field.left > label.left && field.left-label.right < 200
}

// dangerousWords are matched against the element name, lower case, as whole
// words at the start of the name. They are a rule of thumb, not a guarantee.
var dangerousWords = []string{
	"save", "speichern", "sichern",
	"don't save", "nicht speichern", "nicht sichern",
	"delete", "löschen", "loeschen", "entfernen",
	"send", "senden", "absenden",
	"exit", "quit", "beenden", "schließen ohne", "verwerfen", "discard",
	"new", "neu", "reset", "zurücksetzen",
	"no", "nein", "cancel", "abbrechen",
}

// isDangerousName reports whether the element name carries a consequence. The
// word has to end there: "Speichern…" and "Save, then close" count, "Notes"
// and "Newsletter" do not.
func isDangerousName(name string) bool {
	lower := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "’", "'")
	for _, word := range dangerousWords {
		rest, ok := strings.CutPrefix(lower, word)
		if !ok {
			continue
		}
		if next, _ := utf8.DecodeRuneInString(rest); rest == "" || !unicode.IsLetter(next) && !unicode.IsDigit(next) {
			return true
		}
	}
	return false
}

// windowLine is one window in the text windowSet returns.
func windowLine(hwnd string, pid uint32, title string) string {
	return hwnd + "\t" + strconv.FormatUint(uint64(pid), 10) + "\t" + strings.ReplaceAll(title, "\n", " ")
}

// windowChanges compares two window sets by handle and names the titles that
// were added, that are gone, and that changed, for one process or for all
// (pid 0). The handle is the identity: compared by title alone, a window that
// was renamed counted as one that had closed.
func windowChanges(before, after string, pid uint32) (added, gone, renamed []string) {
	read := func(set string) (map[string]string, []string) {
		titles := map[string]string{}
		var order []string
		for line := range strings.SplitSeq(set, "\n") {
			parts := strings.SplitN(line, "\t", 3)
			if len(parts) != 3 || pid != 0 && parts[1] != strconv.FormatUint(uint64(pid), 10) {
				continue
			}
			titles[parts[0]] = parts[2]
			order = append(order, parts[0])
		}
		return titles, order
	}
	was, wasOrder := read(before)
	now, nowOrder := read(after)
	for _, h := range nowOrder {
		if _, ok := was[h]; !ok {
			added = append(added, now[h])
		}
	}
	for _, h := range wasOrder {
		title, ok := now[h]
		if !ok {
			gone = append(gone, was[h])
		} else if title != was[h] {
			renamed = append(renamed, was[h]+" -> "+title)
		}
	}
	return added, gone, renamed
}

// decodeOrder reads one order from one line. Unknown keys are an error, and so
// is anything behind the order: a second one on the same line would be dropped
// without an answer.
func decodeOrder(line []byte, order any) error {
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(order); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("more than one order on the line, nothing done")
	}
	return nil
}

// sameCellValue compares what was written into a cell with what it holds. A
// number comes back in Excel's own spelling: 42.0 as 42, 1e3 as 1000.
func sameCellValue(back, want string) bool {
	return strings.TrimSpace(back) == strings.TrimSpace(want) || typedValue(back) == typedValue(want)
}
