//go:build windows

package main

// Events instead of polling: UIA calls a Go function as soon as something
// changes. The proof uses name changes (the taskbar clock) and structure
// changes of a window.

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	UIA_PropertyChangedEventId        = 20001
	UIA_StructureChangedEventId       = 20002
	UIA_AutomationFocusChangedEventId = 20005
	UIA_NamePropertyId                = 30005
	// UIA_ValueValuePropertyId and UIA_ToggleToggleStatePropertyId: the two
	// that carry typing and ticking.
	UIA_ValueValuePropertyId        = 30045
	UIA_ToggleToggleStatePropertyId = 30086
	TreeScope_Subtree               = 7
)

// IIDs of the two handler interfaces.
var (
	IID_IUIAutomationEventHandler                = &ole.GUID{0x146c3c17, 0xf12e, 0x4e22, [8]byte{0x8c, 0x27, 0xf8, 0x94, 0xb9, 0xb7, 0x9c, 0x69}}
	IID_IUIAutomationPropertyChangedEventHandler = &ole.GUID{0x40cd37d4, 0xc756, 0x4b0c, [8]byte{0x8c, 0x6f, 0xbd, 0xdf, 0xee, 0xb1, 0x3b, 0x50}}
)

var (
	procPeekMessage     = user32.NewProc("PeekMessageW")
	procDispatchMessage = user32.NewProc("DispatchMessageW")
)

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

// pumpMessages distributes the messages of the current (STA) thread loop.
// Without that no COM callbacks arrive.
func pumpMessages(d time.Duration) {
	deadline := time.Now().Add(d)
	var m msgStruct
	for time.Now().Before(deadline) {
		for {
			r, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) // PM_REMOVE
			if r == 0 {
				break
			}
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		drain()
		time.Sleep(20 * time.Millisecond)
	}
}

// pinnedHandlers keeps every handler reachable. UIA holds only a raw pointer
// that the garbage collector does not see; a handler whose last Go reference is
// the registration call would be collected while events still arrive.
var pinnedHandlers []any

// --- Handler for property changes ------------------------------------------

type propHandler struct {
	ole.IUnknown
	ref int32
}

type propHandlerVtbl struct {
	ole.IUnknownVtbl
	HandlePropertyChangedEvent uintptr
}

var (
	eventZaehler int
	lastKey      string
	lastGleich   int
	pending      []pendingEvent

	// eventMu guards pending and eventZaehler. UIA calls the handlers from
	// COM threads, while drain() reads on the main thread. Without the lock
	// the slice header tears under event load, which showed up as
	// "unexpected return pc" and a corrupted stack inside the runtime.
	eventMu sync.Mutex
)

// pendingEvent is an event that was only noted down in the callback. It is read
// first in the main loop: asking UIA inside the callback itself leads to a
// crash under event avalanches.
type pendingEvent struct {
	elem  *wa.IUIAutomationElement
	prop  int32
	event int32
}

// drain reads the noted events and prints them.
func drain() {
	eventMu.Lock()
	if len(pending) == 0 {
		eventMu.Unlock()
		return
	}
	local := pending
	pending = nil
	eventMu.Unlock()
	for _, it := range local {
		if !treeWatched && it.event != UIA_AutomationFocusChangedEventId {
			it.elem.Release()
			continue
		}
		// Focus events arrive for the whole desktop, because that is the only
		// subscription UIA offers for them. A bound watcher keeps only the ones
		// from the process it watches; otherwise every click somewhere else
		// would appear in the stream.
		if it.event == UIA_AutomationFocusChangedEventId && watchPID != 0 {
			if nd, err := cachedNode(it.elem); err == nil && nd.pid != watchPID {
				it.elem.Release()
				continue
			}
		}
		name, _ := cachedString(it.elem, it.elem.VTable().Get_CachedName)
		kind := ""
		if ct, err := cachedInt(it.elem, it.elem.VTable().Get_CachedControlType); err == nil {
			if k, ok := controlTypes[ct]; ok {
				kind = k
			}
		}
		if it.event != 0 {
			was := "structure"
			if it.event == UIA_AutomationFocusChangedEventId {
				was = "focus"
			}
			emitEvent(fmt.Sprintf("%s: %s %q", was, kind, name))
			eventLine(was, map[string]any{"kind": kind, "name": name})
		} else {
			emitEvent(fmt.Sprintf("property %d: %s %q", it.prop, kind, name))
			eventLine("property", map[string]any{"property": it.prop, "kind": kind, "name": name})
		}
		it.elem.Release()
	}
}

// emitEvent prints an event but suppresses repetitions of the same value.
func emitEvent(text string) {
	if text == lastKey {
		lastGleich++
		return
	}
	if lastGleich > 0 {
		fmt.Printf("  ... %d identical events suppressed\n", lastGleich)
		lastGleich = 0
	}
	lastKey = text
	fmt.Printf("[%s] %s\n", time.Now().Format("15:04:05"), text)
}

// handlePropertyChanged runs in the UIA thread. Read only, no blocking.
//
// The new value is a VARIANT by value, four stack words on 386. A stdcall
// callback removes its own arguments, so all four have to be declared even
// though nobody reads them. On amd64 the VARIANT is one pointer and the extra
// parameters are never looked at.
func handlePropertyChanged(this *ole.IUnknown, sender *wa.IUIAutomationElement, propertyId int32,
	_, _, _, _ uintptr) uintptr {
	if sender == nil {
		return 0
	}
	ev := sender
	ev.AddRef()
	eventMu.Lock()
	eventZaehler++
	pending = append(pending, pendingEvent{elem: ev, prop: propertyId})
	eventMu.Unlock()
	return 0
}

func propQueryInterface(this *ole.IUnknown, iid *ole.GUID, punk **ole.IUnknown) uint32 {
	*punk = nil
	if ole.IsEqualGUID(iid, ole.IID_IUnknown) || ole.IsEqualGUID(iid, IID_IUIAutomationPropertyChangedEventHandler) {
		propAddRef(this)
		*punk = this
		return ole.S_OK
	}
	return ole.E_NOINTERFACE
}

func propAddRef(this *ole.IUnknown) int32 {
	h := (*propHandler)(unsafe.Pointer(this))
	h.ref++
	return h.ref
}

func propRelease(this *ole.IUnknown) int32 {
	h := (*propHandler)(unsafe.Pointer(this))
	h.ref--
	return h.ref
}
func newPropHandler() *propHandler {
	h := &propHandler{ref: 1}
	vt := &propHandlerVtbl{
		QueryInterface:             syscall.NewCallback(propQueryInterface),
		AddRef:                     syscall.NewCallback(propAddRef),
		Release:                    syscall.NewCallback(propRelease),
		HandlePropertyChangedEvent: syscall.NewCallback(handlePropertyChanged),
	}
	h.RawVTable = (*any)(unsafe.Pointer(vt))
	pinnedHandlers = append(pinnedHandlers, h)
	return h
}

// addPropertyChanged registers the handler for a property on an element.
// addPropertyChanged registers the handler for a set of properties on an
// element and its subtree. Name alone is not enough: typing into an edit
// changes Value, ticking a box changes ToggleState, and both stayed silent
// until they were listed here (measured 12.11.2026).
func addPropertyChanged(auto *wa.IUIAutomation, element *wa.IUIAutomationElement,
	cache *wa.IUIAutomationCacheRequest, handler *propHandler, propertyIDs ...int32) uintptr {
	props := make([]uintptr, len(propertyIDs))
	for i, id := range propertyIDs {
		props[i] = uintptr(id)
	}
	hr, _, _ := syscall.SyscallN(auto.VTable().AddPropertyChangedEventHandlerNativeArray, uintptr(unsafe.Pointer(auto)), uintptr(unsafe.Pointer(element)), uintptr(TreeScope_Subtree), uintptr(unsafe.Pointer(cache)), uintptr(unsafe.Pointer(handler)), uintptr(unsafe.Pointer(&props[0])), uintptr(len(props)))
	return hr
}

// addStructureChanged registers structure changes (child added, gone,
// reordered).
func addStructureChanged(auto *wa.IUIAutomation, element *wa.IUIAutomationElement,
	cache *wa.IUIAutomationCacheRequest, handler *structHandler) uintptr {
	return addAutomationEvent(auto, element, cache, handler, UIA_StructureChangedEventId)
}

// addAutomationEvent registers any automation event on an element. Focus
// changes are NOT part of this: they have their own registration call, see
// addFocusChanged.
func addAutomationEvent(auto *wa.IUIAutomation, element *wa.IUIAutomationElement,
	cache *wa.IUIAutomationCacheRequest, handler *structHandler, eventID int32) uintptr {
	hr, _, _ := syscall.SyscallN(auto.VTable().AddAutomationEventHandler, uintptr(unsafe.Pointer(auto)), uintptr(eventID), uintptr(unsafe.Pointer(element)), uintptr(TreeScope_Subtree), uintptr(unsafe.Pointer(cache)), uintptr(unsafe.Pointer(handler)))
	return hr
}

// --- Handlers for structure and focus events -------------------------------

type structHandler struct {
	ole.IUnknown
	ref int32
}

type structHandlerVtbl struct {
	ole.IUnknownVtbl
	HandleAutomationEvent uintptr
}

func structQueryInterface(this *ole.IUnknown, iid *ole.GUID, punk **ole.IUnknown) uint32 {
	*punk = nil
	if ole.IsEqualGUID(iid, ole.IID_IUnknown) || ole.IsEqualGUID(iid, IID_IUIAutomationEventHandler) {
		structAddRef(this)
		*punk = this
		return ole.S_OK
	}
	return ole.E_NOINTERFACE
}

func structAddRef(this *ole.IUnknown) int32 {
	h := (*structHandler)(unsafe.Pointer(this))
	h.ref++
	return h.ref
}

func structRelease(this *ole.IUnknown) int32 {
	h := (*structHandler)(unsafe.Pointer(this))
	h.ref--
	return h.ref
}

func handleAutomationEvent(this *ole.IUnknown, sender *wa.IUIAutomationElement, eventId int32) uintptr {
	if sender == nil {
		return 0
	}
	ev := sender
	ev.AddRef()
	eventMu.Lock()
	eventZaehler++
	pending = append(pending, pendingEvent{elem: ev, event: eventId})
	eventMu.Unlock()
	return 0
}

func newStructHandler() *structHandler {
	h := &structHandler{ref: 1}
	vt := &structHandlerVtbl{
		QueryInterface:        syscall.NewCallback(structQueryInterface),
		AddRef:                syscall.NewCallback(structAddRef),
		Release:               syscall.NewCallback(structRelease),
		HandleAutomationEvent: syscall.NewCallback(handleAutomationEvent),
	}
	h.RawVTable = (*any)(unsafe.Pointer(vt))
	pinnedHandlers = append(pinnedHandlers, h)
	return h
}

// --- Handler for focus changes ---------------------------------------------
//
// Focus changes have their own registration call and their own handler
// interface. Registering the focus event id as an automation event is refused
// with E_INVALIDARG (0x80070057, measured 12.11.2026).

var IID_IUIAutomationFocusChangedEventHandler = &ole.GUID{0xc270f6b5, 0x5c69, 0x4290, [8]byte{0x97, 0x45, 0x7a, 0x7f, 0x97, 0x16, 0x94, 0x68}}

type focusHandler struct {
	ole.IUnknown
	ref int32
}

type focusHandlerVtbl struct {
	ole.IUnknownVtbl
	HandleFocusChangedEvent uintptr
}

func focusQueryInterface(this *ole.IUnknown, iid *ole.GUID, punk **ole.IUnknown) uint32 {
	*punk = nil
	if ole.IsEqualGUID(iid, ole.IID_IUnknown) || ole.IsEqualGUID(iid, IID_IUIAutomationFocusChangedEventHandler) {
		focusAddRef(this)
		*punk = this
		return ole.S_OK
	}
	return ole.E_NOINTERFACE
}

func focusAddRef(this *ole.IUnknown) int32 {
	h := (*focusHandler)(unsafe.Pointer(this))
	h.ref++
	return h.ref
}

func focusRelease(this *ole.IUnknown) int32 {
	h := (*focusHandler)(unsafe.Pointer(this))
	h.ref--
	return h.ref
}

// handleFocusChanged runs in the UIA thread. Read only, no blocking.
func handleFocusChanged(this *ole.IUnknown, sender *wa.IUIAutomationElement) uintptr {
	if sender == nil {
		return 0
	}
	ev := sender
	ev.AddRef()
	eventMu.Lock()
	eventZaehler++
	pending = append(pending, pendingEvent{elem: ev, event: UIA_AutomationFocusChangedEventId})
	eventMu.Unlock()
	return 0
}

func newFocusHandler() *focusHandler {
	h := &focusHandler{ref: 1}
	vt := &focusHandlerVtbl{
		QueryInterface:          syscall.NewCallback(focusQueryInterface),
		AddRef:                  syscall.NewCallback(focusAddRef),
		Release:                 syscall.NewCallback(focusRelease),
		HandleFocusChangedEvent: syscall.NewCallback(handleFocusChanged),
	}
	h.RawVTable = (*any)(unsafe.Pointer(vt))
	pinnedHandlers = append(pinnedHandlers, h)
	return h
}

// addFocusChanged registers the handler for focus changes. UIA reports them for
// the whole desktop; the stream narrows them to the watched process in drain.
func addFocusChanged(auto *wa.IUIAutomation, cache *wa.IUIAutomationCacheRequest,
	handler *focusHandler) uintptr {
	hr, _, _ := syscall.SyscallN(auto.VTable().AddFocusChangedEventHandler, uintptr(unsafe.Pointer(auto)), uintptr(unsafe.Pointer(cache)), uintptr(unsafe.Pointer(handler)))
	return hr
}

// resolveWindowSpec finds a window from a number, a title part or "pid:N".
// A number is only a snapshot: while a program starts, its windows shift, and
// a watcher bound to the number ends up on the wrong one (measured 12.11.2026
// with Outlook). The title part and the process form stay stable.
func resolveWindowSpec(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	spec string) (*wa.IUIAutomationElement, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	if n, err := strconv.Atoi(spec); err == nil {
		e := findWindowByIndex(root, walker, n)
		if e == nil {
			return nil, fmt.Errorf("no window %d", n)
		}
		return e, nil
	}
	if after, ok := strings.CutPrefix(spec, "pid:"); ok {
		pid, err := strconv.Atoi(after)
		if err != nil {
			return nil, fmt.Errorf("pid:%s is not a number", strings.TrimPrefix(spec, "pid:"))
		}
		e := firstWindowOfProcess(root, walker, int32(pid))
		if e == nil {
			return nil, fmt.Errorf("no window of process %d", pid)
		}
		return e, nil
	}
	lower := strings.ToLower(spec)
	var found *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		if strings.Contains(strings.ToLower(w.node.name), lower) {
			w.elem.AddRef()
			found = w.elem
			return false
		}
		return true
	})
	if found == nil {
		return nil, fmt.Errorf("no window with %q in the title", spec)
	}
	return found, nil
}

// firstWindowOfProcess returns the first top-level window of a process, with an
// extra reference that the caller releases. It keeps a watcher working when the
// window it started on closes while the program lives on.
func firstWindowOfProcess(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	pid int32) *wa.IUIAutomationElement {
	if pid == 0 {
		return nil
	}
	var found *wa.IUIAutomationElement
	scanWindows(root, walker, func(w winRef) bool {
		if w.node.pid != pid {
			return true
		}
		w.elem.AddRef()
		found = w.elem
		return false
	})
	return found
}

// modeEvents waits for events of a window and prints them with a timestamp.
func modeEvents(auto *wa.IUIAutomation, root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker, target *wa.IUIAutomationElement, seconds int, sinkPath string) {
	if sinkPath != "" {
		if err := openEventSink(sinkPath); err != nil {
			fmt.Fprintln(os.Stderr, "sink:", err)
			os.Exit(2)
		}
		defer closeEventSink()
		fmt.Printf("writing events to %s\n", sinkPath)
	}
	// Own cache request: name and control type, so that the callback does not
	// have to ask across the process boundary itself.
	evCache, err := createCacheRequest(auto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "CacheRequest:", err)
		os.Exit(1)
	}
	defer evCache.Release()
	for _, id := range []wa.PROPERTYID{wa.UIA_NamePropertyId, wa.UIA_ControlTypePropertyId} {
		if err := addCachedProperty(evCache, id); err != nil {
			fmt.Fprintln(os.Stderr, "AddProperty:", err)
		}
	}

	ph := newPropHandler()
	sh := newStructHandler()

	hr := addPropertyChanged(auto, target, evCache, ph, watchedProperties()...)
	fmt.Printf("subscribe property name: HRESULT 0x%08x\n", uint32(hr))
	hr = addStructureChanged(auto, target, evCache, sh)
	fmt.Printf("subscribe structure: HRESULT 0x%08x\n", uint32(hr))
	fh := newFocusHandler()
	hr = addFocusChanged(auto, evCache, fh)
	fmt.Printf("subscribe focus: HRESULT 0x%08x\n", uint32(hr))
	fmt.Printf("waiting %d seconds for events, until %s\n\n", seconds, time.Now().Add(time.Duration(seconds)*time.Second).Format("15:04:05"))

	// Dialogs are polled once a second next to the event stream: a dialog that
	// appears is exactly what a waiting agent has to hear about, and UIA does
	// not report it as a property change of the desktop.
	treeWatched = target != root
	// A bound watcher only looks for dialogs of the watched process: the
	// embedded-dialog search over every top-level window took one to two
	// seconds per round and delayed the event stream by the same amount.
	if treeWatched {
		if nd, err := cachedNode(target); err == nil {
			watchPID = nd.pid
			watchTitle = nd.name
		}
		if h, err := target.Get_CurrentNativeWindowHandle(); err == nil {
			watchHandle = uintptr(h)
		}
	}
	// Room for the callbacks, so that the append in the hot path rarely has to
	// grow: allocating inside a callback on a COM thread is the part we want
	// to keep rare.
	eventMu.Lock()
	pending = make([]pendingEvent, 0, 256)
	eventMu.Unlock()
	seen := map[string]*dialog{}
	deadline := time.Now().Add(time.Duration(seconds) * time.Second)
	ticks := 0
	for time.Now().Before(deadline) {
		ticks++
		// A tick per second on stderr: when the loop hangs inside a UIA call
		// the ticks stop, and that tells a hang apart from "no events".
		eventMu.Lock()
		noted := eventZaehler
		nPending := len(pending)
		eventMu.Unlock()
		fmt.Fprintf(os.Stderr, "[%s] tick %d, %d events, %d pending\n",
			time.Now().Format("15:04:05"), ticks, noted, nPending)
		pumpMessages(time.Second)
		pollDialogs(root, walker, seen, watchPID)
		if treeWatched && windowVanished(watchHandle, watchTitle, root, walker) {
			// The program can outlive the window we started on: Outlook closes
			// its item window and keeps the main window. Then the watcher moves
			// to another window of the same process instead of ending.
			if next := firstWindowOfProcess(root, walker, watchPID); next != nil {
				nd, _ := cachedNode(next)
				watchTitle = nd.name
				if h, err := next.Get_CurrentNativeWindowHandle(); err == nil {
					watchHandle = uintptr(h)
				}
				addPropertyChanged(auto, next, evCache, ph, watchedProperties()...)
				addStructureChanged(auto, next, evCache, sh)
				next.Release()
				emitEvent(fmt.Sprintf("window changed: %q", watchTitle))
				eventLine("window-changed", map[string]any{"title": watchTitle, "pid": watchPID})
				continue
			}
			emitEvent(fmt.Sprintf("window gone: %q", watchTitle))
			eventLine("window-gone", map[string]any{"title": watchTitle, "pid": watchPID})
			break
		}
	}
	eventMu.Lock()
	total := eventZaehler
	eventMu.Unlock()
	fmt.Printf("\n%d events\n", total)
}

// --- Sink: the same events as JSON lines in a file -------------------------
//
// One line per event, written at once and unbuffered, so a reader sees it while
// tes still runs and a crash costs at most the line in flight. Keys are
// English like the rest of tes's output.

var sinkFile *os.File

// eventFilter narrows the dialog stream to a title or process part;
// treeWatched says whether a single window is watched. Without a window the
// stream stays quiet about property noise of the whole desktop (252 lines in
// 30 seconds, measured 10.11.2026) and reports dialogs and focus only.
var eventFilter string
var treeWatched bool

// watchPID holds the process of the watched window; focus events of every other
// process are dropped, and the dialog search is limited to it. watchHandle and
// watchTitle identify the window itself, so the stream can report that it is
// gone instead of staying silent until the timeout.
var watchPID int32
var watchHandle uintptr
var watchTitle string

func openEventSink(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	sinkFile = f
	return nil
}

func closeEventSink() {
	if sinkFile != nil {
		sinkFile.Close()
		sinkFile = nil
	}
}

// sinkLine writes one JSON line. A write error is reported once and then
// silently dropped: the human output must not stop because a path went away.
func eventLine(kind string, fields map[string]any) {
	if sinkFile == nil {
		return
	}
	rec := map[string]any{
		"time":  time.Now().Format(time.RFC3339),
		"event": kind,
	}
	maps.Copy(rec, fields)
	line, err := json.Marshal(rec)
	if err == nil {
		_, err = sinkFile.Write(append(line, '\n'))
	}
	if err != nil && !sinkErrorShown {
		sinkErrorShown = true
		fmt.Fprintln(os.Stderr, "sink:", err)
	}
}

var sinkErrorShown bool

func windowFields(d *dialog) map[string]any {
	return map[string]any{
		"title":    d.Title,
		"pid":      d.PID,
		"process":  d.Process,
		"class":    d.ClassName,
		"embedded": d.Embedded,
	}
}

// windowVanished reports whether the watched window is gone. With a native
// handle IsWindow answers directly; a window without one is looked up by title.
func windowVanished(handle uintptr, title string, root *wa.IUIAutomationElement,
	walker *wa.IUIAutomationTreeWalker) bool {
	if handle != 0 {
		ok, _, _ := procIsWindow.Call(handle)
		return ok == 0
	}
	lower := strings.ToLower(strings.TrimSpace(title))
	if lower == "" {
		return false
	}
	found := false
	scanWindows(root, walker, func(w winRef) bool {
		if strings.ToLower(strings.TrimSpace(w.node.name)) == lower {
			found = true
			return false
		}
		return true
	})
	return !found
}

// pollDialogs reports dialogs that appeared or disappeared since the last look.
// This is the part that makes searching unnecessary: the stream says when a
// dialog is there, with its text and buttons.
func pollDialogs(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	seen map[string]*dialog, pid int32) {
	// The polling round has no budget of its own: the event stream runs until
	// it is stopped, so nil is right here (Phase 8, tes-ebg).
	list, _ := collectDialogsOwned(root, walker, 8, nil, pid)
	reportDialogs(list, seen)
}

// passesEventFilter applies --filter to the title and the process name.
func passesEventFilter(d *dialog) bool {
	filter := strings.ToLower(strings.TrimSpace(eventFilter))
	return strings.Contains(strings.ToLower(d.Title), filter) ||
		strings.Contains(strings.ToLower(d.Process), filter)
}

// reportDialogs compares one look with the last one and updates seen.
func reportDialogs(list []*dialog, seen map[string]*dialog) {
	now := map[string]*dialog{}
	for _, d := range list {
		key := dialogKey(d)
		if !passesEventFilter(d) {
			// Not this one, but it stays in the seen map so that a dialog
			// leaving the filter does not look like it appeared twice.
			now[key] = d
			continue
		}
		now[key] = d
		if _, had := seen[key]; had {
			continue
		}
		fields := windowFields(d)
		fields["text"] = d.Texts
		fields["buttons"] = d.Buttons
		eventLine("dialog-appeared", fields)
		names := []string{}
		for _, b := range d.Buttons {
			names = append(names, b.Name)
		}
		emitEvent(fmt.Sprintf("dialog appeared: %q [%s]", d.Title, strings.Join(names, ", ")))
	}
	for key, d := range seen {
		if _, still := now[key]; still || !passesEventFilter(d) {
			continue
		}
		eventLine("dialog-gone", windowFields(d))
		emitEvent(fmt.Sprintf("dialog gone: %q", d.Title))
	}
	for k := range seen {
		delete(seen, k)
	}
	maps.Copy(seen, now)
}

// dialogKey identifies a dialog across polls: process, title and its first text
// line, so two dialogs of the same program stay apart.
func dialogKey(d *dialog) string {
	first := ""
	if len(d.Texts) > 0 {
		first = d.Texts[0]
	}
	return fmt.Sprintf("%d|%s|%s", d.PID, d.Title, first)
}

// watchedProperties is what the stream reports besides structure and dialogs.
// Name covers labels and titles, Value the content of an edit, ToggleState the
// state of a check box.
func watchedProperties() []int32 {
	return []int32{UIA_NamePropertyId, UIA_ValueValuePropertyId, UIA_ToggleToggleStatePropertyId}
}
