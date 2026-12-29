package main

// The parts of the office, event and screenshot readers that need no Windows
// API, so that `go test` covers them on any host (see pure.go).

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// observerEvent is one line the GUI may show. It carries data only.
type observerEvent struct {
	Time   string `json:"time"`
	Kind   string `json:"kind"` // dialog, appeared, vanished, title
	Window string `json:"window"`
	Detail string `json:"detail,omitempty"`
}

// condense removes the noise before anything is shown: the same event on the
// same window within the quiet time is one event, and at most one event leaves
// per interval. An event that comes too early waits for its turn. One look at
// the windows often finds several changes at once, and dropping all but the
// first lost the dialog that had just opened (the GUI had the same loss,
// tes-3lf).
func condense(in <-chan observerEvent, every time.Duration, quiet time.Duration) <-chan observerEvent {
	out := make(chan observerEvent, 16)
	go func() {
		defer close(out)
		lastSeen := map[string]time.Time{}
		var lastSent time.Time
		for e := range in {
			key := e.Kind + "|" + e.Window
			if t, ok := lastSeen[key]; ok && time.Since(t) < quiet {
				lastSeen[key] = time.Now()
				continue
			}
			time.Sleep(time.Until(lastSent.Add(every)))
			lastSeen[key] = time.Now()
			lastSent = time.Now()
			out <- e
		}
	}()
	return out
}

// samePath reports whether two names lead to the same file. Windows ignores
// case, and the same file can be named through a share or a relative path.
func samePath(a, b string) bool {
	if ia, err := os.Stat(a); err == nil {
		if ib, err := os.Stat(b); err == nil {
			return os.SameFile(ia, ib)
		}
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && strings.EqualFold(aa, bb)
}
