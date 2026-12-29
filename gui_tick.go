//go:build windows

package main

// Tick and events for GUI scripts (tes-3lf).
//
// Without a tick the window is only a surface: the script runs once before the
// window is built, and afterwards only on a click. A program has to look by
// itself as well. tick(ms, fn) calls a script function on an interval,
// onEvent(fn) receives the observer's events.
//
// Rules that come from past mistakes:
//   - Both paths run on the window thread (Synchronize). Widgets may only be
//     read there, and a script error must not take the process down, so it is
//     caught and written.
//   - A tick that takes longer than its interval is skipped, not stacked. Two
//     runs of the same function at the same time would be an error nobody
//     sees.
//   - On close the tick ends before the widgets are disposed.

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// call runs a script callback on the window thread and swallows its errors: a
// script error is written and counted, it does not take the process down. After
// the closing handler nothing runs any more, because the controls answer empty
// then and a late callback would act on those empty values.
func (s *guiState) call(what string, fn goja.Callable, args ...goja.Value) {
	if s.snapshot != nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			s.scriptErrors++
			fmt.Fprintf(os.Stderr, "gui: script error in %s: %v\n", what, r)
		}
	}()
	if _, err := fn(goja.Undefined(), args...); err != nil {
		s.scriptErrors++
		fmt.Fprintf(os.Stderr, "gui: script error in %s: %s\n", what, scriptErrorText(err))
	}
}

// startTicks starts every tick the script asked for. It must be called after
// the window exists, because the callbacks touch widgets. The returned stop
// function is safe to call more than once.
func (s *guiState) startTicks() func() {
	stop := make(chan struct{})
	var once sync.Once
	for _, t := range s.ticks {
		go runTick(t.every, stop, s.window.do,
			func() { s.call("tick", t.fn) },
			func(running time.Duration) {
				s.eventMu.Lock()
				s.tickSkips++
				skips := s.tickSkips
				s.eventMu.Unlock()
				fmt.Fprintf(os.Stderr, "gui: tick skipped (number %d), the running one is at %s of a %s interval\n", skips, running.Round(time.Millisecond), t.every)
			},
			func(took time.Duration) {
				fmt.Fprintf(os.Stderr, "gui: tick took %s, longer than its %s interval\n", took.Round(time.Millisecond), t.every)
			})
	}
	return func() { once.Do(func() { close(stop) }) }
}

// maxEvents is how many observer events may wait for the window thread. A
// window that is busy for a while must not lose the events of that while, but
// an endless queue would grow without bound either.
const maxEvents = 2000

// eventPumpInterval is how often the window thread looks for waiting events.
const eventPumpInterval = 100 * time.Millisecond

// enqueueEvent takes one observer event into the queue. Called from the
// observer's goroutine, which must never block on the window.
func (s *guiState) enqueueEvent(e observerEvent) {
	s.eventMu.Lock()
	defer s.eventMu.Unlock()
	if len(s.eventQueue) >= maxEvents {
		s.eventDropped++
		return
	}
	s.eventQueue = append(s.eventQueue, e)
}

// takeEvents hands the queue to the window thread and empties it.
func (s *guiState) takeEvents() []observerEvent {
	s.eventMu.Lock()
	defer s.eventMu.Unlock()
	if len(s.eventQueue) == 0 {
		return nil
	}
	queued := s.eventQueue
	s.eventQueue = nil
	return queued
}

// startEventPump delivers queued events whenever the window thread has time.
// A slow tick delays them, it does not lose them.
func (s *guiState) startEventPump() func() {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(eventPumpInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				queued := s.takeEvents()
				if len(queued) == 0 {
					continue
				}
				s.window.do(func() {
					for _, e := range queued {
						s.deliverEvent(e)
					}
				})
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(stop) }) }
}

// deliverEvent hands one observer event to every onEvent callback. It runs on
// the window thread; the observer's goroutine does the Synchronize.
func (s *guiState) deliverEvent(e observerEvent) {
	if len(s.eventFns) == 0 || s.vm == nil {
		return
	}
	payload := s.vm.ToValue(map[string]any{
		"time":   e.Time,
		"kind":   e.Kind,
		"window": e.Window,
		"detail": e.Detail,
	})
	for _, fn := range s.eventFns {
		s.call("onEvent", fn, payload)
	}
}
