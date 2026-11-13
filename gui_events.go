//go:build windows

package main

// Showing the observer in the GUI (chen-f2o).
//
// What the observer reports goes into one label at the bottom of the window,
// newest line first. Four lines are enough: the label is a glance at what
// happens behind the window, not a log file. chen observe is the log.
//
// The events arrive on the observer's own goroutine, so every change of the
// label is handed to the window thread with Synchronize. Without that the label
// would be written from the wrong thread and the window would freeze.

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
)

// eventLines is how many events the label keeps.
const eventLines = 4

// eventDisplay holds what the label shows and the lock around it: the observer
// writes, the window thread reads.
type eventDisplay struct {
	mu    sync.Mutex
	lines []string
	label *walk.Label
	mw    *walk.MainWindow
	stop  func()
	once  sync.Once
}

// startEventDisplay brings the observer up and keeps the label current. It
// returns a stop function that is safe to call twice and after the window is
// gone.
func startEventDisplay(mw *walk.MainWindow, label *walk.Label, deliver func(observerEvent)) (func(), error) {
	if label == nil {
		return func() {}, nil
	}
	obs := newObserver(nil)
	if err := obs.start(); err != nil {
		return nil, err
	}
	d := &eventDisplay{label: label, mw: mw}
	d.stop = obs.stopNow

	go func() {
		for e := range condense(obs.events(), 300*time.Millisecond, 5*time.Second) {
			d.add(fmt.Sprintf("%s %s %s", e.Time, e.Kind, e.Window))
			if deliver != nil {
				// The label is only half of it: a script that asked with
				// onEvent gets the event itself, on the window thread.
				ev := e
				mw.Synchronize(func() { deliver(ev) })
			}
		}
	}()
	return d.close, nil
}

// add puts one line in front and drops the oldest.
func (d *eventDisplay) add(line string) {
	d.mu.Lock()
	d.lines = append([]string{line}, d.lines...)
	if len(d.lines) > eventLines {
		d.lines = d.lines[:eventLines]
	}
	text := strings.Join(d.lines, "\n")
	d.mu.Unlock()

	// The window may be closing; a label that is already destroyed would take
	// the program down, so the update is skipped and not retried.
	if d.mw == nil || d.mw.IsDisposed() {
		return
	}
	d.mw.Synchronize(func() {
		if !d.label.IsDisposed() {
			d.label.SetText(text)
		}
	})
}

// close ends the observer and whatever is still waiting in the window queue.
func (d *eventDisplay) close() {
	d.once.Do(func() {
		if d.stop != nil {
			d.stop()
		}
	})
}
