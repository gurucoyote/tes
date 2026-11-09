//go:build windows

package main

// Dünne syscall-Hülle über die UIA-Vtable, dort wo die Bibliothek nur den
// Vtable-Zeiger bereitstellt und keine Go-Methode. Zeigt, wie viel Handarbeit
// ein Go-Programm braucht: Zeiger, HRESULT, BSTR.

import (
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

// IUIAutomationCacheRequest erbt von IUnknown; Clone ist Methode 1, danach
// AddProperty, danach AddPattern.
type cacheReqVtbl struct {
	ole.IUnknownVtbl
	AddProperty uintptr
	AddPattern  uintptr
	Clone       uintptr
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
