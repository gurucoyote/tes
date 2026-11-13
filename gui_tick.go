//go:build windows

package main

// Takt und Ereignisse fuer GUI-Skripte (chen-3lf).
//
// Ohne Takt ist das Fenster nur eine Flaeche: das Skript laeuft einmal durch,
// bevor das Fenster gebaut wird, und danach nur bei einem Klick. Ein Programm
// muss aber auch von selbst nachsehen. tick(ms, fn) ruft eine Skriptfunktion im
// Intervall, onEvent(fn) bekommt die Ereignisse des Beobachters.
//
// Regeln, die aus Fehlern der Vergangenheit kommen:
//   - Beide Wege laufen im Fenster-Thread (Synchronize). Widgets duerfen nur
//     dort gelesen werden, und ein Skriptfehler darf den Prozess nicht
//     mitnehmen, also wird er gefangen und geschrieben.
//   - Ein Takt, der laenger dauert als sein Intervall, wird uebersprungen, nicht
//     gestapelt. Zwei Laeufe derselben Funktion gleichzeitig waeren ein Fehler,
//     den niemand sieht.
//   - Beim Schliessen endet der Takt, bevor die Widgets entsorgt werden.

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

// tickSpec is one repeating callback, as asked for with tick(ms, fn).
type tickSpec struct {
	every time.Duration
	fn    goja.Callable
}

// minTick is the shortest interval a script may ask for. Below that the window
// thread would only run ticks and nothing else.
const minTick = 20 * time.Millisecond

// callTick runs one tick on the window thread and swallows script errors.
func (s *guiState) callTick(t *tickSpec) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "gui: script error in tick: %v\n", r)
		}
	}()
	if _, err := t.fn(goja.Undefined()); err != nil {
		fmt.Fprintf(os.Stderr, "gui: script error in tick: %v\n", err)
	}
}

// startTicks starts every tick the script asked for. It must be called after
// the window exists, because the callbacks touch widgets. The returned stop
// function is safe to call more than once.
func (s *guiState) startTicks() func() {
	if len(s.ticks) == 0 || s.mw == nil {
		return func() {}
	}
	stop := make(chan struct{})
	var once sync.Once
	var busy int32
	for i := range s.ticks {
		t := &s.ticks[i]
		go func() {
			ticker := time.NewTicker(t.every)
			defer ticker.Stop()
			var last time.Duration
			var runningSince int64
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					// A tick that is still running must not be re-entered: two
					// runs touching the same widgets is the bug nobody sees.
					// The skip is counted and written with the duration that
					// caused it, so a slow script is visible instead of silent.
					if !atomic.CompareAndSwapInt32(&busy, 0, 1) {
						s.eventMu.Lock()
						s.tickSkips++
						skips := s.tickSkips
						s.eventMu.Unlock()
						running := time.Duration(0)
						if since := atomic.LoadInt64(&runningSince); since > 0 {
							running = time.Since(time.Unix(0, since))
						}
						fmt.Fprintf(os.Stderr, "gui: tick skipped (number %d), the running one is at %s of a %s interval\n", skips, running.Round(time.Millisecond), t.every)
						continue
					}
					start := time.Now()
					atomic.StoreInt64(&runningSince, start.UnixNano())
					s.mw.Synchronize(func() {
						defer atomic.StoreInt32(&busy, 0)
						s.callTick(t)
					})
					last = time.Since(start)
					if last > t.every {
						fmt.Fprintf(os.Stderr, "gui: tick took %s, longer than its %s interval\n", last.Round(time.Millisecond), t.every)
					}
				}
			}
		}()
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
	if s.mw == nil {
		return func() {}
	}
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
				s.mw.Synchronize(func() {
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
		func() {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "gui: script error in onEvent: %v\n", r)
				}
			}()
			if _, err := fn(goja.Undefined(), payload); err != nil {
				fmt.Fprintf(os.Stderr, "gui: script error in onEvent: %v\n", err)
			}
		}()
	}
}
