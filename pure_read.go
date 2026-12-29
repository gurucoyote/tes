// Pure logic of the read path: no COM, no window handle, no build tag, so it is
// tested on any host (pure_read_test.go).

package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// orderIndices returns the order to read the elements in.
//
// Plain "top, then left" fails on two columns: it interleaves the lines of both
// columns (measured 10.11.2026 at the Spaltenprobe: left column tops 20/64/108/
// 152, right column 50/94/138/182). So the elements are grouped into columns by
// horizontal overlap; a column is read top to bottom, columns from left to
// right. When the columns share their rows (a table), the row is read across
// instead, which is what a person does at a table.
func orderIndices(p []positioned) []int {
	n := len(p)
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	// Same line counts with a tolerance: a label sits a few pixels lower than
	// its field, and the label is still read first because it stands left.
	byTop := func(a, b int) bool {
		const tolerance = 8
		if p[a].top+tolerance < p[b].top {
			return true
		}
		if p[b].top+tolerance < p[a].top {
			return false
		}
		return p[a].left < p[b].left
	}
	sort.SliceStable(idx, func(i, j int) bool { return byTop(idx[i], idx[j]) })
	if n < 4 {
		// Too little material to tell a column from a line.
		return idx
	}

	minLeft, maxRight := p[0].left, p[0].right
	for _, q := range p {
		if q.left < minLeft {
			minLeft = q.left
		}
		if q.right > maxRight {
			maxRight = q.right
		}
	}
	span := maxRight - minLeft
	if span == 0 {
		return idx
	}

	// Wide elements (a footnote over both columns) belong to no column; they
	// are placed by their own position.
	var wide, narrow = []int{}, []int{}
	for _, i := range idx {
		if p[i].right-p[i].left > span*3/5 {
			wide = append(wide, i)
			continue
		}
		narrow = append(narrow, i)
	}
	if len(narrow) < 4 {
		return idx
	}

	// Columns by horizontal overlap.
	byLeft := append([]int{}, narrow...)
	sort.SliceStable(byLeft, func(i, j int) bool { return p[byLeft[i]].left < p[byLeft[j]].left })
	columns := [][]int{}
	for _, i := range byLeft {
		if len(columns) == 0 {
			columns = append(columns, []int{i})
			continue
		}
		last := columns[len(columns)-1]
		rightmost := p[last[0]].right
		for _, m := range last {
			if p[m].right > rightmost {
				rightmost = p[m].right
			}
		}
		if p[i].left <= rightmost {
			columns[len(columns)-1] = append(last, i)
			continue
		}
		columns = append(columns, []int{i})
	}
	columns, lone := keepRealColumns(columns)

	// A single column keeps the simple order.
	if len(columns) < 2 {
		return idx
	}
	// Columns that share their rows are a table: read the rows across.
	if rowsAligned(columns, p) {
		return idx
	}

	// Column by column, each from top to bottom; wide elements by their own
	// position; the whole thing from top to bottom.
	type unit struct {
		top int
		idx []int
	}
	units := []unit{}
	for _, c := range columns {
		sorted := append([]int{}, c...)
		sort.SliceStable(sorted, func(i, j int) bool { return byTop(sorted[i], sorted[j]) })
		top := p[sorted[0]].top
		units = append(units, unit{top: int(top), idx: sorted})
	}
	for _, i := range append(wide, lone...) {
		units = append(units, unit{top: int(p[i].top), idx: []int{i}})
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].top < units[j].top })
	out := make([]int, 0, n)
	for _, u := range units {
		out = append(out, u.idx...)
	}
	return out
}

// keepRealColumns separates out groups that hold a single element: a lone
// element is not a column, it is an aside that is placed by its own position.
func keepRealColumns(columns [][]int) (kept [][]int, lone []int) {
	for _, c := range columns {
		if len(c) >= 2 {
			kept = append(kept, c)
		} else {
			lone = append(lone, c...)
		}
	}
	return kept, lone
}

// exitError carries the process exit code that belongs to an error. The codes
// are the ones the README lists.
type exitError struct {
	err  error
	code int
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

// exitCodeFor maps the error of a run to its exit code. started says whether
// the command itself ran: an error before that is a mistake in the arguments.
func exitCodeFor(err error, started bool) int {
	var e *exitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &e):
		return e.code
	case !started:
		return 2
	}
	return 1
}

// readPositionals splits "[WINDOW] [depth] [seconds]". With --pick the window
// is already named, so the numbers start at the first argument.
func readPositionals(args []string, picked bool, depth, seconds int) (title string, d, s int, err error) {
	usage := func(format string, a ...any) (string, int, int, error) {
		return "", 0, 0, &exitError{fmt.Errorf(format, a...), 2}
	}
	numbers := args
	if !picked {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
			return usage("name a window or give --pick")
		}
		title, numbers = args[0], args[1:]
	}
	if len(numbers) > 2 {
		return usage("too many arguments: %q; put a title with spaces in quotes", numbers[2:])
	}
	for i, dst := range []*int{&depth, &seconds}[:len(numbers)] {
		v, e := strconv.Atoi(numbers[i])
		if e != nil {
			if picked {
				return usage("%q is not a number; give a window title or --pick, not both", numbers[i])
			}
			return usage("%q is not a number; put a title with spaces in quotes", numbers[i])
		}
		*dst = v
	}
	return title, depth, seconds, nil
}

// cleanText makes foreign text safe to print on one line: a window title can
// come from a web page, and a carriage return or an escape sequence in it would
// overwrite the line or reach the terminal. Matching and JSON keep the original.
func cleanText(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\t' && unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}

// cameForward reports whether the target took the foreground. A change to any
// other program is the user switching windows, which nobody may undo.
func cameForward(before, now uintptr, nowPID uint32, target [2]uint32) bool {
	return before != 0 && now != 0 && now != before && nowPID != 0 &&
		(nowPID == target[0] || nowPID == target[1])
}
