package main

import (
	"path/filepath"
	"testing"
)

// Without the refusal --rounds -1 never ends and one of two windows is ignored.
func TestLatencyRefusesArguments(t *testing.T) {
	defer func(old latencyFlags) { latency = old }(latency)
	for _, f := range []latencyFlags{
		{rounds: -1}, {rounds: 1, in: "a", pick: "2"},
	} {
		f.interval, f.minutes, f.out = 1, 30, filepath.Join(t.TempDir(), "o.jsonl")
		latency = f
		if err := runLatency(); exitCodeFor(err, true) != 2 {
			t.Errorf("%+v: err %v, want exit 2", f, err)
		}
	}
	if newLatencyCmd().ValidateArgs([]string{"Outlook"}) == nil {
		t.Error("a window without --in is ignored without a word")
	}
}
