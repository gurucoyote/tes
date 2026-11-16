//go:build windows

package main

// A rung is one stage in the order an action is tried.
//
// Phase 7: until now the order lived in a chain of if-branches inside
// handleAction, and the escalation rule ("a later stage that fails must not
// turn a delivered action into a refused one") was written out in every branch.
// The order is now a slice and the rule is one function, so a reader can see
// both at a glance, and every rung leaves one line that says whether it was
// skipped or tried.
type rung struct {
	label string
	// gate answers whether this rung applies at all. A rung whose gate says no
	// was skipped, which is not the same as tried and failed.
	gate func() bool
	// run tries the rung. The argument says whether an earlier rung already put
	// the action into the program.
	run func(delivered bool) rungResult
}

// rungResult is what one rung reports back.
type rungResult struct {
	verdict verdict
	// result and finding are the words the act line carries; they stay what
	// they were before Phase 7, so scripts keep working.
	result  string
	stage   string
	finding string
	// stop ends the run with this result. Without it the machine goes on to the
	// next rung, which only makes sense after a delivery whose effect was
	// unseen.
	stop bool
	// undelivered says the step did not reach the program (no legacy layer,
	// no window handle, pattern absent). The next free step may still run, and
	// the run is not counted as delivered.
	undelivered bool
	// note is one short line for a human that the finding alone does not say.
	note string
	// notes are further lines of the same kind.
	notes []string
	// code is the exit code when it differs from the verdict's own code, for
	// the legacy stage failing before anything was delivered (1, not 3).
	code int
}

// runRungs walks the rungs in order and applies the escalation rule in one
// place: once a rung has delivered, a later rung failing keeps the run at
// delivered-and-unverified instead of falling back to "nothing delivered".
//
// It prints nothing on purpose: the same ladder serves the command line, the
// actor and a macro, and only the command line has someone to talk to.
func runRungs(rungs []rung) rungResult {
	delivered := false
	var last rungResult
	for _, r := range rungs {
		if r.gate != nil && !r.gate() {
			continue
		}
		res := r.run(delivered)
		if res.stop {
			return res
		}
		if res.undelivered {
			last = res
			continue
		}
		delivered = true
		last = res
	}
	if delivered {
		last.verdict = deliveredUnverified
		last.stop = true
		return last
	}
	finding := "no stage delivered"
	if last.finding != "" {
		finding = last.finding
	}
	return rungResult{verdict: notDelivered, result: "no stage", finding: finding, stop: true}
}
