package main

// The parts of tes gui that need no window, so they can be tested on any host.

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

// crlf gives a text the line ends a Windows edit field shows as line breaks.
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// windowQueue hands work to the window thread. Work that arrives before the
// window exists waits for it.
type windowQueue struct {
	mu    sync.Mutex
	post  func(func())
	early []func()
}

func (q *windowQueue) do(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.post == nil {
		q.early = append(q.early, f)
		return
	}
	q.post(f)
}

// open names the way to the window thread and sends what has waited. post must
// only enqueue, as walk's Synchronize does, and not run f itself.
func (q *windowQueue) open(post func(func())) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.post = post
	for _, f := range q.early {
		post(f)
	}
	q.early = nil
}

// tickSpec is one repeating callback, as asked for with tick(ms, fn).
type tickSpec struct {
	every time.Duration
	fn    goja.Callable
}

// minTick is the shortest interval a script may ask for. Below that the window
// thread would only run ticks and nothing else.
const minTick = 20 * time.Millisecond

// maxTick keeps the milliseconds of a script inside a time.Duration; an
// overflow is a negative interval, which ends the process.
const maxTick = 24 * time.Hour

func tickInterval(ms int64) (time.Duration, error) {
	if ms < int64(minTick/time.Millisecond) || ms > int64(maxTick/time.Millisecond) {
		return 0, fmt.Errorf("tick: interval must be %d to %d ms, got %d", minTick/time.Millisecond, maxTick/time.Millisecond, ms)
	}
	return time.Duration(ms) * time.Millisecond, nil
}

// runTick asks the window thread for one run per interval until stop closes.
// A run that has not finished is not stacked: skipped gets the time it has
// taken so far, slow the time of a finished run that was longer than its
// interval.
func runTick(every time.Duration, stop <-chan struct{}, post func(func()), run func(), skipped, slow func(time.Duration)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	var since atomic.Int64 // 0 while no run is waiting or running
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if start := since.Load(); start != 0 {
				skipped(time.Since(time.Unix(0, start)))
				continue
			}
			since.Store(time.Now().UnixNano())
			post(func() {
				defer since.Store(0)
				start := time.Now()
				run()
				if took := time.Since(start); took > every {
					slow(took)
				}
			})
		}
	}
}

// guiPayload is the JSON a gui run answers with. A result that JSON cannot
// carry must not take the values with it: they are what the user typed.
func guiPayload(values map[string]any, result goja.Value, counts map[string]int) ([]byte, error) {
	payload := map[string]any{"values": values}
	for name, n := range counts {
		if n > 0 {
			payload[name] = n
		}
	}
	if result != nil && !goja.IsUndefined(result) && !goja.IsNull(result) {
		payload["result"] = result.Export()
	}
	enc, err := json.Marshal(payload)
	if err == nil || payload["result"] == nil {
		return enc, err
	}
	delete(payload, "result")
	enc, valuesErr := json.Marshal(payload)
	if valuesErr != nil {
		return nil, valuesErr
	}
	return enc, fmt.Errorf("setResult: %w", err)
}
