//go:build windows

package main

// Thin syscall shell over the UIA vtable, there where the library provides
// only the vtable pointer and no Go method. Shows how much handwork a Go
// program needs: pointers, HRESULT, BSTR.

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// IUIAutomationCacheRequest inherits from IUnknown; Clone is method 1, then
// AddProperty, then AddPattern.
type cacheReqVtbl struct {
	ole.IUnknownVtbl
	AddProperty uintptr
	AddPattern  uintptr
	Clone       uintptr
}

// elementFromHandle wraps IUIAutomation::ElementFromHandle, which the Go
// binding keeps as a bare vtable slot.
func elementFromHandle(a *wa.IUIAutomation, hwnd uintptr) (*wa.IUIAutomationElement, error) {
	var elem *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(a.VTable().ElementFromHandle, 3,
		uintptr(unsafe.Pointer(a)), hwnd, uintptr(unsafe.Pointer(&elem)))
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	return elem, nil
}

// focusElementInFront puts the keyboard focus onto a window of another process.
// Win32 SetFocus acts only inside the calling thread's input queue, so it does
// nothing to a chrome.exe window; UIA runs SetFocus inside the target process
// itself (measured 16.11.2026, chen-kjy). A short-lived multi-threaded UIA
// instance keeps this off the UI thread's apartment.
func focusElementInFront(hwnd uintptr) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		return false
	}
	defer ole.CoUninitialize()
	auto, err := wa.NewUIAutomation()
	if err != nil {
		return false
	}
	defer auto.Release()
	elem, err := elementFromHandle(auto, hwnd)
	if err != nil || elem == nil {
		return false
	}
	defer elem.Release()
	return elem.SetFocus() == nil
}

func createCacheRequest(a *wa.IUIAutomation) (*wa.IUIAutomationCacheRequest, error) {
	var cr *wa.IUIAutomationCacheRequest
	hr, _, _ := syscall.Syscall(a.VTable().CreateCacheRequest, 2,
		uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&cr)), 0)
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	return cr, nil
}

func addCachedProperty(cr *wa.IUIAutomationCacheRequest, id wa.PROPERTYID) error {
	vt := (*cacheReqVtbl)(unsafe.Pointer(cr.RawVTable))
	hr, _, _ := syscall.Syscall(vt.AddProperty, 2,
		uintptr(unsafe.Pointer(cr)), uintptr(id), 0)
	if hr != 0 {
		return ole.NewError(hr)
	}
	return nil
}

func buildUpdatedCache(e *wa.IUIAutomationElement, cr *wa.IUIAutomationCacheRequest) (*wa.IUIAutomationElement, error) {
	var out *wa.IUIAutomationElement
	hr, _, _ := syscall.Syscall(e.VTable().BuildUpdatedCache, 3,
		uintptr(unsafe.Pointer(e)),
		uintptr(unsafe.Pointer(cr)),
		uintptr(unsafe.Pointer(&out)))
	if hr != 0 {
		return nil, ole.NewError(hr)
	}
	return out, nil
}

func cachedString(e *wa.IUIAutomationElement, method uintptr) (string, error) {
	var p *uint16
	hr, _, _ := syscall.Syscall(method, 2,
		uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&p)), 0)
	if hr != 0 {
		return "", ole.NewError(hr)
	}
	if p == nil {
		return "", nil
	}
	s := ole.BstrToString(p)
	ole.SysFreeString((*int16)(unsafe.Pointer(p)))
	return s, nil
}

func cachedInt(e *wa.IUIAutomationElement, method uintptr) (int32, error) {
	var v int32
	hr, _, _ := syscall.Syscall(method, 2,
		uintptr(unsafe.Pointer(e)), uintptr(unsafe.Pointer(&v)), 0)
	if hr != 0 {
		return -1, ole.NewError(hr)
	}
	return v, nil
}

func cachedBool(e *wa.IUIAutomationElement, method uintptr) bool {
	v, err := cachedInt(e, method)
	return err == nil && v != 0
}
