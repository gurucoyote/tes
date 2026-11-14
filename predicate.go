//go:build windows

package main

import (
	"fmt"
	"strings"

	wa "github.com/hnakamur/w32uiautomation"
)

// finding is one element search. hits holds the paths of the first two
// matches: chen does not need to tell three apart, it needs to refuse. Before
// 14.11.2026 the search stopped at the first match and said nothing about a
// second one, which is how a press landed on the wrong of two identical
// buttons (measured on the twin probe: press hit the group button, silently).
type finding struct {
	elem    *wa.IUIAutomationElement
	path    string
	similar []string
	window  string
	pid     int32
	hits    []string
}

func (f finding) ambiguous() bool { return len(f.hits) > 1 }

// ambiguity is the refusal text. It names every place, because "ambiguous"
// alone leaves the reader with nothing to do.
func (f finding) ambiguity(word, name string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "refused: %s %q is ambiguous, %d hits, nothing done.\n", word, name, len(f.hits))
	for _, h := range f.hits {
		fmt.Fprintf(&b, "  at: %s\n", h)
	}
	return b.String()
}

// discard releases a finding that will not be acted on. The first match is
// kept with its own reference, so a refusal has to give it back.
func (f *finding) discard() {
	if f.elem != nil {
		f.elem.Release()
		f.elem = nil
	}
}
