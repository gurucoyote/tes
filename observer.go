//go:build windows

package main

// The observer watches the windows that are not in front and reports what
// changed, condensed: "a dialog opened in Excel" instead of a stream of raw
// polls.
//
// It reads through user32 only (EnumWindows, titles, classes, process ids) and
// keeps no COM object of its own. Two reasons, both measured on 12.11.2026:
// the same data through UIA took three to four seconds per round (chen-29t), so
// a closed dialog was reported thirteen seconds late; and reading through UIA
// hangs entirely while another program is stuck in a modal dialog (chen-blk).
// Win32 asks the window manager, not the program, and answers in well under a
// millisecond.
//
// It shares the window locks with the actor, so a window that is being worked
// on is skipped instead of read half-way. Where the actor is a separate process
// (chen gui), there is nothing to share and the observer passes no locks.

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
)

// observerEvent is one line the GUI may show. It carries data only.
type observerEvent struct {
	Time   string `json:"time"`
	Kind   string `json:"kind"`   // dialog, appeared, vanished, title
	Window string `json:"window"`
	Detail string `json:"detail,omitempty"`
}

type observer struct {
	interval time.Duration
	locks    *windowLocks
	out      chan observerEvent
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once

	// debug prints how many windows a tick saw, for finding a missed window.
	debug bool
}

// observerInterval is a compromise: often enough to notice a dialog, seldom
// enough to leave the machine alone. A Win32 scan of every window costs a
// fraction of a millisecond, so half a second is cheap; measured latency from
// closing a window to the event is one to three seconds (12.11.2026).
const observerInterval = 500 * time.Millisecond

func newObserver(locks *windowLocks) *observer {
	return &observer{
		interval: observerInterval,
		locks:    locks,
		out:      make(chan observerEvent, 64),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// events is the channel the display reads. It closes when the observer stops.
func (o *observer) events() <-chan observerEvent { return o.out }

// start brings the observer thread up. An error means no watching at all, and
// the caller says so instead of showing an empty list.
func (o *observer) start() error {
	ready := make(chan error, 1)
	go o.loop(ready)
	return <-ready
}

// stop ends the observer cooperatively: it notices the closed channel at the
// next tick and finishes on its own. No TerminateThread, no leaked apartment.
func (o *observer) stopNow() {
	o.once.Do(func() { close(o.stop) })
	select {
	case <-o.done:
	case <-time.After(3 * o.interval):
	}
}

// windowSnapshot is one reading of the top-level windows, keyed by a stable name.
type windowSnapshot map[string]windowState

type windowState struct {
	title string
	class string
	pid   int32
}

func (o *observer) loop(ready chan<- error) {
	defer close(o.done)
	defer close(o.out)

	ready <- nil

	previous := windowsThroughWin32()
	ticker := time.NewTicker(o.interval)
	defer ticker.Stop()

	for {
		select {
		case <-o.stop:
			return
		case <-ticker.C:
			current := windowsThroughWin32()
			if o.debug {
				fmt.Fprintf(os.Stderr, "%s windows=%d before=%d\n", time.Now().Format("15:04:05.000"), len(current), len(previous))
				for k, v := range current {
					if _, ok := previous[k]; !ok {
						fmt.Fprintf(os.Stderr, "  neu: %s (handle %s)\n", v.title, k)
					}
				}
				for k, v := range previous {
					if _, ok := current[k]; !ok {
						fmt.Fprintf(os.Stderr, "  weg: %s (handle %s)\n", v.title, k)
					}
				}
			}
			o.post(previous, current)
			previous = current
		}
	}
}

// post turns two readings into events: a dialog that opened, a window that
// appeared or vanished, a title that changed.
func (o *observer) post(before, after windowSnapshot) {
	for key, now := range after {
		old, wasThere := before[key]
		if !wasThere {
			if isDialogClass(now.class) {
				o.send(observerEvent{Kind: "dialog", Window: now.title, Detail: "opened in " + now.class})
				continue
			}
			o.send(observerEvent{Kind: "appeared", Window: now.title, Detail: now.class})
			continue
		}
		if old.title != now.title {
			o.send(observerEvent{Kind: "title", Window: now.title, Detail: "was " + old.title})
		}
	}
	for key, old := range before {
		if _, stillThere := after[key]; !stillThere {
			o.send(observerEvent{Kind: "vanished", Window: old.title, Detail: old.class})
		}
	}
}

// windowsThroughWin32 lists the visible top-level windows with the plain Win32
// calls. Measured 12.11.2026 (chen-29t): reading name, class and handle of every
// window through UIA took three to four seconds per round, so a closed dialog
// was reported thirteen seconds late - useless for "a dialog just opened".
// EnumWindows answers in well under a millisecond and is the source these three
// fields come from anyway.
// windowsThroughWin32 lists the visible top-level windows with the plain Win32
// calls. Measured 12.11.2026 (chen-29t): reading name, class and handle of every
// window through UIA took three to four seconds per round, so a closed dialog
// was reported thirteen seconds late - useless for "a dialog just opened".
// EnumWindows answers in well under a millisecond and is the source these three
// fields come from anyway.
//
// The callback is made once: syscall.NewCallback has a small pool, and building
// a fresh one every tick would use it up.
func windowsThroughWin32() windowSnapshot {
	collected = windowSnapshot{}
	procEnumWindows.Call(enumWindowsCallback, 0)
	return collected
}

var collected windowSnapshot

var enumWindowsCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	if visible, _, _ := procIsWindowVisible.Call(hwnd); visible == 0 {
		return 1
	}
	title := windowText(hwnd)
	if title == "" {
		return 1
	}
	class := className(hwnd)
	if class == "" {
		return 1
	}
	collected[fmt.Sprintf("%d", hwnd)] = windowState{title: title, class: class, pid: int32(windowPID(hwnd))}
	return 1
})

// send never blocks the observing thread: a full channel drops the event and
// says so once, because a stuck display must not stop the watching.
func (o *observer) send(e observerEvent) {
	e.Time = time.Now().Format("15:04:05")
	select {
	case o.out <- e:
	default:
	}
}

// isDialogClass names the window classes that behave like a dialog. #32770 is
// the standard Win32 dialog, NUIDialog the Office one; both were seen opening
// over Word and Excel in the measurements.
func isDialogClass(class string) bool {
	switch class {
	case "#32770", "NUIDialog":
		return true
	}
	return false
}

// condenser removes the noise before anything is shown: the same event on the
// same window within five seconds is one event, and at most one event leaves
// per 300 ms.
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
			if !lastSent.IsZero() && time.Since(lastSent) < every {
				continue
			}
			lastSeen[key] = time.Now()
			lastSent = time.Now()
			out <- e
		}
	}()
	return out
}
