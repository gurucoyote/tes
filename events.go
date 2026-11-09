//go:build windows

package main

// Ereignisse statt Polling: UIA ruft eine Go-Funktion auf, sobald sich etwas
// ändert. Der Nachweis nimmt Namensänderungen (die Taskleisten-Uhr) und
// Strukturänderungen eines Fensters.

import (
	"fmt"
	"os"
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
	TreeScope_Subtree                 = 7
)

// IID der beiden Handler-Schnittstellen.
var (
	IID_IUIAutomationEventHandler                = &ole.GUID{0x146c3c17, 0xf12e, 0x4e22, [8]byte{0x8c, 0x27, 0xf8, 0x94, 0xb9, 0xb7, 0x9c, 0x69}}
	IID_IUIAutomationPropertyChangedEventHandler = &ole.GUID{0x40cd37d4, 0xc756, 0x4b0c, [8]byte{0x8c, 0x6f, 0xbd, 0xdf, 0xee, 0xb1, 0x3b, 0x50}}
)

var (
	procPeekMessage     = user32.NewProc("PeekMessageW")
	procTranslateMsg    = user32.NewProc("TranslateMessage")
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

// pumpMessages verteilt die Nachrichten der aktuellen (STA-)Faden-Schleife.
// Ohne das kommen keine COM-Rückrufe an.
func pumpMessages(d time.Duration) {
	ende := time.Now().Add(d)
	var m msgStruct
	for time.Now().Before(ende) {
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

// --- Handler für Eigenschaftsänderungen -------------------------------------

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
	wartend      []erinnerung
)

// erinnerung ist ein Ereignis, das im Rückruf nur vorgemerkt wurde. Gelesen
// wird erst in der Hauptschleife: im Rückruf selbst UIA zu fragen führt bei
// Ereignis-Lawinen zum Absturz.
type erinnerung struct {
	elem  *wa.IUIAutomationElement
	prop  int32
	event int32
}

// drain liest die vorgemerkten Ereignisse und gibt sie aus.
func drain() {
	if len(wartend) == 0 {
		return
	}
	local := wartend
	wartend = nil
	for _, it := range local {
		name, _ := cachedString(it.elem, it.elem.VTable().Get_CachedName)
		kind := ""
		if ct, err := cachedInt(it.elem, it.elem.VTable().Get_CachedControlType); err == nil {
			if k, ok := controlTypes[ct]; ok {
				kind = k
			}
		}
		if it.event != 0 {
			was := "Struktur"
			if it.event == UIA_AutomationFocusChangedEventId {
				was = "Fokus"
			}
			melde(fmt.Sprintf("%s: %s %q", was, kind, name))
		} else {
			melde(fmt.Sprintf("Eigenschaft %d: %s %q", it.prop, kind, name))
		}
		it.elem.Release()
	}
}

// melde druckt ein Ereignis, unterdrückt aber Wiederholungen desselben Werts.
func melde(text string) {
	if text == lastKey {
		lastGleich++
		return
	}
	if lastGleich > 0 {
		fmt.Printf("  ... %d gleichlautende Ereignisse unterdrückt\n", lastGleich)
		lastGleich = 0
	}
	lastKey = text
	fmt.Printf("[%s] %s\n", time.Now().Format("15:04:05"), text)
}

// handlePropertyChanged läuft im UIA-Faden. Nur Lesen, kein Blockieren.
func handlePropertyChanged(this *ole.IUnknown, sender *wa.IUIAutomationElement, propertyId int32, newValue uintptr) uintptr {
	if sender == nil {
		return 0
	}
	eventZaehler++
	ev := sender
	ev.AddRef()
	wartend = append(wartend, erinnerung{elem: ev, prop: propertyId})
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
		IUnknownVtbl: ole.IUnknownVtbl{
			QueryInterface: syscall.NewCallback(propQueryInterface),
			AddRef:         syscall.NewCallback(propAddRef),
			Release:        syscall.NewCallback(propRelease),
		},
		HandlePropertyChangedEvent: syscall.NewCallback(handlePropertyChanged),
	}
	h.RawVTable = (*interface{})(unsafe.Pointer(vt))
	return h
}

// addPropertyChanged meldet den Handler für eine Eigenschaft an einem Element an.
func addPropertyChanged(auto *wa.IUIAutomation, element *wa.IUIAutomationElement,
	cache *wa.IUIAutomationCacheRequest, handler *propHandler, propertyID int32) uintptr {
	prop := uintptr(propertyID)
	hr, _, _ := syscall.Syscall9(
		auto.VTable().AddPropertyChangedEventHandlerNativeArray,
		7,
		uintptr(unsafe.Pointer(auto)),
		uintptr(unsafe.Pointer(element)),
		uintptr(TreeScope_Subtree),
		uintptr(unsafe.Pointer(cache)),
		uintptr(unsafe.Pointer(handler)),
		uintptr(unsafe.Pointer(&prop)),
		1,
		0,
		0)
	return hr
}

// addStructureChanged meldet Strukturänderungen (Kind hinzu, weg, umsortiert) an.
func addStructureChanged(auto *wa.IUIAutomation, element *wa.IUIAutomationElement,
	cache *wa.IUIAutomationCacheRequest, handler *structHandler) uintptr {
	hr, _, _ := syscall.Syscall6(
		auto.VTable().AddAutomationEventHandler,
		6,
		uintptr(unsafe.Pointer(auto)),
		uintptr(UIA_StructureChangedEventId),
		uintptr(unsafe.Pointer(element)),
		uintptr(TreeScope_Subtree),
		uintptr(unsafe.Pointer(cache)),
		uintptr(unsafe.Pointer(handler)))
	return hr
}

// --- Handler für Struktur- und Fokus-Ereignisse -----------------------------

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
	eventZaehler++
	ev := sender
	ev.AddRef()
	wartend = append(wartend, erinnerung{elem: ev, event: eventId})
	return 0
}

func newStructHandler() *structHandler {
	h := &structHandler{ref: 1}
	vt := &structHandlerVtbl{
		IUnknownVtbl: ole.IUnknownVtbl{
			QueryInterface: syscall.NewCallback(structQueryInterface),
			AddRef:         syscall.NewCallback(structAddRef),
			Release:        syscall.NewCallback(structRelease),
		},
		HandleAutomationEvent: syscall.NewCallback(handleAutomationEvent),
	}
	h.RawVTable = (*interface{})(unsafe.Pointer(vt))
	return h
}

// modeEvents wartet auf Ereignisse eines Fensters und gibt sie mit Zeitstempel aus.
func modeEvents(auto *wa.IUIAutomation, target *wa.IUIAutomationElement, seconds int) {
	// Eigener Cache-Request: Name und Steuerelementtyp, damit der Rückruf nicht
	// selbst über die Prozessgrenze fragen muss.
	evCache, err := createCacheRequest(auto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "CacheRequest:", err)
		return
	}
	defer evCache.Release()
	for _, id := range []wa.PROPERTYID{wa.UIA_NamePropertyId, wa.UIA_ControlTypePropertyId} {
		if err := addCachedProperty(evCache, id); err != nil {
			fmt.Fprintln(os.Stderr, "AddProperty:", err)
		}
	}

	ph := newPropHandler()
	sh := newStructHandler()

	hr := addPropertyChanged(auto, target, evCache, ph, UIA_NamePropertyId)
	fmt.Printf("Anmeldung Eigenschaft Name: HRESULT 0x%08x\n", uint32(hr))
	hr = addStructureChanged(auto, target, evCache, sh)
	fmt.Printf("Anmeldung Struktur: HRESULT 0x%08x\n", uint32(hr))
	fmt.Printf("Warte %d Sekunden auf Ereignisse, Ende %s\n\n", seconds, time.Now().Add(time.Duration(seconds)*time.Second).Format("15:04:05"))

	pumpMessages(time.Duration(seconds) * time.Second)
	fmt.Printf("\n%d Ereignisse\n", eventZaehler)
}
