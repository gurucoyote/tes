//go:build windows

package main

// Accessible names for named elements.
//
// walk has no API for the accessibility name of a control, and the MSAA rule
// that takes the text of the preceding static does not fire here: walk wraps
// every label in its own container class, so the static and the edit sit under
// different parents (measured 12.11.2026 - chen read showed a bare "Edit" and
// NVDA had nothing to say, while chen press and chen type could not find the
// field).
//
// The documented way for exactly this is MSAA dynamic annotation:
// IAccPropServices::SetHwndPropStr with the property id for the name.
//
// Two things cost a crash and a session on 12.11.2026:
//   - MSAAPROPID is a GUID, not a number. It goes by value, which is four
//     dwords on 386. Passing a plain integer corrupted the stack and the call
//     died inside oleacc with an access violation.
//   - The first field of a COM object is the pointer to its vtable, so the
//     slot has to be read through that pointer, not through the object.
//
// PROPID_ACC_NAME is {608d3df8-8128-4aa7-a428-f55e49267291}.

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/lxn/win"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")

	clsidAccPropServices = ole.NewGUID("{B5F8350B-0548-48B1-A6EE-88BD00B4A5E7}")
	iidAccPropServices   = ole.NewGUID("{6E26E776-04F0-495D-80E4-3330352E3169}")
)

const (
	objidClient = 0xFFFFFFFC // OBJID_CLIENT
	childidSelf = 0
)

// setAccessibleName annotates a control with the name the script gave it.
// A failing call is not fatal: the window keeps working, only the name would
// be missing.
func setAccessibleName(hwnd win.HWND, name string) bool {
	if hwnd == 0 || name == "" {
		return false
	}
	var svc unsafe.Pointer
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(clsidAccPropServices)),
		0,
		ole.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(iidAccPropServices)),
		uintptr(unsafe.Pointer(&svc)),
	)
	if hr != 0 || svc == nil {
		return false
	}
	vtable := *(*uintptr)(svc)
	slot := func(i uintptr) uintptr {
		return *(*uintptr)(unsafe.Pointer(vtable + i*unsafe.Sizeof(uintptr(0))))
	}
	defer syscall.SyscallN(slot(2), uintptr(svc)) // Release

	wide, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return false
	}
	// SetHwndPropStr(hwnd, idObject, idChild, idProp, str); idProp is the
	// PROPID_ACC_NAME GUID, passed as four dwords.
	res, _, _ := syscall.SyscallN(slot(7),
		uintptr(svc),
		uintptr(hwnd),
		uintptr(objidClient),
		uintptr(childidSelf),
		0x608d3df8, 0x4aa78128, 0x5ef528a4, 0x91722649,
		uintptr(unsafe.Pointer(wide)),
	)
	if res != 0 {
		fmt.Fprintf(os.Stderr, "gui: accessible name for %q failed (HRESULT %#x)\n", name, res)
		return false
	}
	return true
}
