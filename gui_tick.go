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
			for {
				select {
				case <-stop:
					return
				case <-ticker.C:
					if !atomic.CompareAndSwapInt32(&busy, 0, 1) {
						fmt.Fprintln(os.Stderr, "gui: tick skipped, the previous one still runs")
						continue
					}
					s.mw.Synchronize(func() {
						defer atomic.StoreInt32(&busy, 0)
						s.callTick(t)
					})
				}
			}
		}()
	}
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
