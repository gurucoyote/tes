package main

import (
	"testing"
	"time"
)

// One look at the windows can find several changes at once. All of them have to
// arrive; only a repetition on the same window is noise.
func TestCondenseKeepsDifferentEventsOfOneLook(t *testing.T) {
	in := make(chan observerEvent, 4)
	in <- observerEvent{Kind: "vanished", Window: "Splash"}
	in <- observerEvent{Kind: "dialog", Window: "Save changes?"}
	in <- observerEvent{Kind: "dialog", Window: "Save changes?"}
	in <- observerEvent{Kind: "appeared", Window: "Setup"}
	close(in)
	var got []string
	for e := range condense(in, 20*time.Millisecond, time.Second) {
		got = append(got, e.Window)
	}
	if len(got) != 3 || got[1] != "Save changes?" || got[2] != "Setup" {
		t.Errorf("got %q, want Splash, Save changes? and Setup once each", got)
	}
}
