//go:build windows

package main

import "encoding/json"

// The verdict answers two questions separately. chen used to answer both with
// one bool: "confirmed" or "not confirmed". That mixes up "the call never
// reached the target" with "the call ran but nothing showed", and it made a
// delivered-but-unprovable action look like an error in the exit code.
//
// A caller that reads the text can tell the cases apart; a macro or a script
// cannot. The verdict is for them, and the exit code follows it.

type verdict int

const (
	// notDelivered: refused by the policy, or the call failed. Nothing
	// reached the target, so repeating it is safe.
	notDelivered verdict = iota
	// deliveredUnverified: the call ran (legacy or pattern layer), but no
	// effect showed. It may have worked - the program may simply not
	// report it.
	deliveredUnverified
	// deliveredVerified: the call ran and something showed for it.
	deliveredVerified
	// deliveredUnobserved: the call ran and the effect can never be read
	// back, e.g. text in a field that masks its value.
	deliveredUnobserved
)

func (v verdict) String() string {
	switch v {
	case notDelivered:
		return "not delivered"
	case deliveredUnverified:
		return "delivered, unverified"
	case deliveredVerified:
		return "delivered, verified"
	case deliveredUnobserved:
		return "delivered, unobserved"
	}
	return "unknown"
}

// MarshalJSON writes the verdict as its readable name, so a JSON reader sees
// "delivered, unverified" and not the number.
func (v verdict) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.String())
}

// exitNotFound is the process code for "the target is not there at all". It is
// deliberately not 3: 3 means the target exists and the policy refused it. A
// script that reads 3 must not repeat, one that reads 5 may wait for the window
// or hand the name to a person. Decided 15.11.2026 (chen-hdh): the difference is
// worth its own code, because "absent" and "locked" lead to different next
// steps.
const exitNotFound = 5

// delivered reports whether the call reached the target. It is the question
// the old bool could not answer at all.
func (v verdict) delivered() bool {
	return v != notDelivered
}

// exitCode is the process exit status that belongs to the verdict. Error (1)
// and arguments (2) stay outside: those are not statements about the action.
func (v verdict) exitCode() int {
	switch v {
	case deliveredVerified:
		return 0
	case notDelivered:
		return 3
	case deliveredUnverified, deliveredUnobserved:
		return 4
	}
	return 1
}

// retrySafe tells a caller whether repeating the action is harmless. True
// while nothing provably happened; false once the effect was seen, because a
// second press would press twice.
func (v verdict) retrySafe() bool {
	return v != deliveredVerified
}
