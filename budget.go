//go:build windows

package main

import (
	"fmt"
	"time"
)

// budget is one bounded run's limits as a value: when it has to end, and how
// many steps it may take. Until Phase 8 (chen-ebg) every loop built its own
// `deadline := time.Now().Add(...)` and its own `func() bool` next to it, so
// "time is up" was answered in eight places and "enough seen" in two more, each
// with its own wording and its own chance to be forgotten.
//
// A nil budget means "no limit at all", and that is not the same as a budget
// that happens to be far away: the tree search passes nil on purpose, and a
// reader that stops halfway must say so.
//
// There is no context.Context here on purpose: the UIA path has no
// concurrency, so a context would only add plumbing to every call (plan,
// Phase 8).
type budget struct {
	// limit is kept as given, not as an absolute deadline, so the reason
	// text can name the number the caller asked for.
	limit time.Duration
	start time.Time
	// steps is the step limit, 0 means none. A step is whatever the caller
	// counts: a node, a match, a ticket in the action loop.
	steps int
	used  int
}

// newBudget builds a budget from the seconds flag that read, report and find
// share.
func newBudget(seconds int) *budget {
	return newBudgetFor(time.Duration(seconds) * time.Second)
}

// newBudgetFor builds a budget from a duration for the places that have no
// seconds flag: the confirmation wait, the policy look, a macro call.
func newBudgetFor(d time.Duration) *budget {
	return &budget{limit: d, start: time.Now()}
}

// withSteps adds a step limit and returns the same value, so a caller that
// wants both writes one line: newBudget(20).withSteps(50).
func (b *budget) withSteps(n int) *budget {
	if b != nil {
		b.steps = n
	}
	return b
}

// expired reports whether the time alone is up. The find scan asks this to
// tell "the budget stopped me before the next window" from "I saw every window
// and there was nothing".
func (b *budget) expired() bool {
	if b == nil || b.limit <= 0 {
		return false
	}
	return time.Since(b.start) >= b.limit
}

// over reports whether the run has to stop now, for time or for steps. It is
// nil-safe, which is what makes "no limit" a plain nil instead of a closure
// that always says false.
func (b *budget) over() bool {
	if b == nil {
		return false
	}
	if b.steps > 0 && b.used >= b.steps {
		return true
	}
	return b.expired()
}

// tick counts one step and reports whether the run is over after it. Only
// callers with a step limit tick; a run without ticks keeps just its time
// limit.
func (b *budget) tick() bool {
	if b == nil {
		return false
	}
	b.used++
	return b.over()
}

// reason names what ended the run, for the reader who sees an incomplete tree
// and wants to know whether waiting longer would help. It is empty while the
// run is not over.
func (b *budget) reason() string {
	if b == nil || !b.over() {
		return ""
	}
	if b.steps > 0 && b.used >= b.steps {
		return fmt.Sprintf("step limit %d reached", b.steps)
	}
	return fmt.Sprintf("time limit %s reached", b.limit)
}
