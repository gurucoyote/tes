//go:build windows

package main

// The observer watches the windows that are not in front and reports what
// changed, condensed: "a dialog opened in Excel" instead of a stream of raw
// polls.
//
// Why a thread of its own: UIA clients do not like being spread over threads
// with a message loop, and the main thread belongs to the window. The observer
// therefore brings its own automation object and hands out data only - never a
// COM pointer, which would belong to another thread's apartment.
//
// It shares the window locks with the actor, so a window that is being worked
// on is skipped instead of read half-way.

import (
	"fmt"
	"runtime"
	"sync"
	"time"

	ole "github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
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
}

// observerInterval is a compromise: often enough to notice a dialog, seldom
// enough to leave the machine alone. A UIA scan of every window costs tens of
// milliseconds, so a tight loop would keep the CPU warm for nothing.
const observerInterval = 1500 * time.Millisecond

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

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		ready <- fmt.Errorf("CoInitializeEx: %w", err)
		return
	}
	defer ole.CoUninitialize()

	auto, err := wa.NewUIAutomation()
	if err != nil {
		ready <- fmt.Errorf("NewUIAutomation: %w", err)
		return
	}
	defer auto.Release()

	walker, err := wa.NewTreeWalker(auto)
	if err != nil {
		ready <- fmt.Errorf("NewTreeWalker: %w", err)
		return
	}
	defer walker.Release()

	root, err := auto.GetRootElement()
	if err != nil {
		ready <- fmt.Errorf("GetRootElement: %w", err)
		return
	}
	defer root.Release()

	ready <- nil

	previous := o.read(root, walker)
	ticker := time.NewTicker(o.interval)
	defer ticker.Stop()

	for {
		select {
		case <-o.stop:
			return
		case <-ticker.C:
			current := o.read(root, walker)
			o.post(previous, current)
			previous = current
		}
	}
}

// read lists the visible top-level windows, keyed by their window handle. A
// window that is being worked on by the actor is skipped: its state would be
// read mid-change.
//
// The key is the handle, not the title: UIA keeps answering for a window that
// has just been destroyed, so a title never vanished and a closed dialog looked
// like a window that stayed (measured 12.11.2026). A dead handle is dropped,
// which is what makes "vanished" possible at all.
func (o *observer) read(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker) windowSnapshot {
	got := windowSnapshot{}
	scanWindows(root, walker, func(w winRef) bool {
		nd := w.node
		if nd.name == "" || nd.class == "" {
			return true
		}
		handle, herr := w.elem.Get_CurrentNativeWindowHandle()
		if herr != nil || handle == 0 {
			return true
		}
		if alive, _, _ := procIsWindow.Call(uintptr(handle)); alive == 0 {
			return true
		}
		if o.locks != nil {
			if !o.locks.tryLock(nd.name) {
				return true
			}
			defer o.locks.unlock(nd.name)
		}
		got[fmt.Sprintf("%d", handle)] = windowState{title: nd.name, class: nd.class, pid: nd.pid}
		return true
	})
	return got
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
