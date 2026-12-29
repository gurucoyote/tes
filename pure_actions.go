// The host-independent part of the action commands: no COM, no window handle,
// so it is tested with go test on any host (see pure_actions_test.go).

package main

import (
	"fmt"
	"strings"
)

// pickTitle chooses the one window a title part means. An exact title wins over
// a part of one, which is what makes a title taken from --pick hit its own
// window. Every candidate comes back when there is not exactly one.
func pickTitle(titles []string, want string) (int, []int) {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return -1, nil
	}
	var exact, part []int
	for i, t := range titles {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == want {
			exact = append(exact, i)
		}
		if strings.Contains(t, want) {
			part = append(part, i)
		}
	}
	hits := part
	if len(exact) > 0 {
		hits = exact
	}
	if len(hits) != 1 {
		return -1, hits
	}
	return hits[0], hits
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
