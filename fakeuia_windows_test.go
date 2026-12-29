package main

// A UIA tree made of Go structs with real vtables. The tree walks run against
// it unchanged, through the same COM calls as on a desktop, so they can be
// tested without opening a window. Every AddRef and Release is counted.

import (
	"io"
	"os"
	"runtime/debug"
	"syscall"
	"testing"
	"unsafe"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	hrGone    = 0x80040201 // UIA_E_ELEMENTNOTAVAILABLE
	hrTimeOut = 0x80131505 // UIA_E_TIMEOUT
)

// fakeElem starts with the vtable pointer, like every COM object.
type fakeElem struct {
	vtbl *wa.IUIAutomationElementVtbl
	refs int

	ct                int32
	name, id, class   string
	left, top         int32
	width, height     int32
	pid, hwnd         int32
	kids              []*fakeElem
	next              *fakeElem
	cacheErr, kidsErr uintptr
	nextErr           uintptr
	text              string // offered through the TextPattern when set
	reads             int
	onRead            func()
}

func (f *fakeElem) elem() *wa.IUIAutomationElement {
	return (*wa.IUIAutomationElement)(unsafe.Pointer(f))
}

// fakeObj is any further COM object: the walker, a pattern, a text range.
type fakeObj struct {
	vtbl unsafe.Pointer
	text string
}

var (
	fakeElems = map[uintptr]*fakeElem{}
	fakeObjs  = map[uintptr]*fakeObj{}

	fakeElemVtbl   wa.IUIAutomationElementVtbl
	fakeWalkerVtbl wa.IUIAutomationTreeWalkerVtbl
	fakePattern    textPatternVtbl
	fakeRange      textRangeVtbl
)

func setPtr(out, v uintptr) uintptr {
	*(*uintptr)(unsafe.Pointer(out)) = v
	return 0
}

func setElem(out uintptr, f *fakeElem) uintptr {
	if f == nil {
		return setPtr(out, 0)
	}
	f.refs++
	return setPtr(out, uintptr(unsafe.Pointer(f)))
}

func newFakeObj(vtbl unsafe.Pointer, text string) uintptr {
	o := &fakeObj{vtbl: vtbl, text: text}
	p := uintptr(unsafe.Pointer(o))
	fakeObjs[p] = o
	return p
}

func init() {
	str := func(get func(*fakeElem) string) uintptr {
		return syscall.NewCallback(func(this, out uintptr) uintptr {
			return setPtr(out, uintptr(unsafe.Pointer(ole.SysAllocString(get(fakeElems[this])))))
		})
	}
	num := func(get func(*fakeElem) int32) uintptr {
		return syscall.NewCallback(func(this, out uintptr) uintptr {
			*(*int32)(unsafe.Pointer(out)) = get(fakeElems[this])
			return 0
		})
	}
	keep := syscall.NewCallback(func(uintptr) uintptr { return 1 })
	v := &fakeElemVtbl
	v.AddRef = syscall.NewCallback(func(this uintptr) uintptr { fakeElems[this].refs++; return 1 })
	v.Release = syscall.NewCallback(func(this uintptr) uintptr { fakeElems[this].refs--; return 1 })
	v.BuildUpdatedCache = syscall.NewCallback(func(this, _, out uintptr) uintptr {
		f := fakeElems[this]
		f.reads++
		if f.onRead != nil {
			f.onRead()
		}
		if f.cacheErr != 0 {
			return f.cacheErr
		}
		return setElem(out, f)
	})
	v.Get_CachedName = str(func(f *fakeElem) string { return f.name })
	v.Get_CurrentName = v.Get_CachedName
	v.Get_CachedAutomationId = str(func(f *fakeElem) string { return f.id })
	v.Get_CachedClassName = str(func(f *fakeElem) string { return f.class })
	v.Get_CurrentClassName = v.Get_CachedClassName
	v.Get_CachedControlType = num(func(f *fakeElem) int32 { return f.ct })
	v.Get_CachedProcessId = num(func(f *fakeElem) int32 { return f.pid })
	v.Get_CachedIsOffscreen = num(func(*fakeElem) int32 { return 0 })
	v.Get_CurrentNativeWindowHandle = num(func(f *fakeElem) int32 { return f.hwnd })
	v.Get_CurrentBoundingRectangle = syscall.NewCallback(func(this, out uintptr) uintptr {
		f := fakeElems[this]
		*(*[4]int32)(unsafe.Pointer(out)) = [4]int32{f.left, f.top, f.left + f.width, f.top + f.height}
		return 0
	})
	v.GetCurrentPropertyValue = syscall.NewCallback(func(this, id, out uintptr) uintptr { return 0 })
	v.GetCurrentPattern = syscall.NewCallback(func(this, id, out uintptr) uintptr {
		f := fakeElems[this]
		if id != wa.UIA_TextPatternId || f.text == "" {
			return setPtr(out, 0)
		}
		return setPtr(out, newFakeObj(unsafe.Pointer(&fakePattern), f.text))
	})

	w := &fakeWalkerVtbl
	w.AddRef, w.Release = keep, keep
	w.GetFirstChildElement = syscall.NewCallback(func(_, e, out uintptr) uintptr {
		f := fakeElems[e]
		if f.kidsErr != 0 {
			return f.kidsErr
		}
		if len(f.kids) == 0 {
			return setPtr(out, 0)
		}
		return setElem(out, f.kids[0])
	})
	w.GetNextSiblingElement = syscall.NewCallback(func(_, e, out uintptr) uintptr {
		f := fakeElems[e]
		if f.nextErr != 0 {
			return f.nextErr
		}
		return setElem(out, f.next)
	})

	query := syscall.NewCallback(func(this, _, out uintptr) uintptr { return setPtr(out, this) })
	fakePattern.QueryInterface, fakePattern.AddRef, fakePattern.Release = query, keep, keep
	fakePattern.GetDocumentRange = syscall.NewCallback(func(this, out uintptr) uintptr {
		return setPtr(out, newFakeObj(unsafe.Pointer(&fakeRange), fakeObjs[this].text))
	})
	fakeRange.AddRef, fakeRange.Release = keep, keep
	fakeRange.GetText = syscall.NewCallback(func(this, _, out uintptr) uintptr {
		return setPtr(out, uintptr(unsafe.Pointer(ole.SysAllocString(fakeObjs[this].text))))
	})
}

// el builds one element; the kids are linked as siblings.
func el(kind, name string, kids ...*fakeElem) *fakeElem {
	f := &fakeElem{vtbl: &fakeElemVtbl, name: name, kids: kids, pid: 0}
	for ct, k := range controlTypes {
		if k == kind {
			f.ct = ct
		}
	}
	for i := 1; i < len(kids); i++ {
		kids[i-1].next = kids[i]
	}
	fakeElems[uintptr(unsafe.Pointer(f))] = f
	return f
}

// growStack makes the stack large before the walk runs. A callback into Go
// runs on the caller's stack; if that stack had to grow, the out parameters of
// the COM call above it would move away from under the fake provider.
//
//go:noinline
func growStack(n int) byte {
	var b [1024]byte
	if n > 0 {
		b[n%1024] = growStack(n - 1)
	}
	return b[(n+1)%1024]
}

// onFakeTree runs fn on a fake desktop whose windows are the kids of root, and
// returns what it printed. References left over on any element fail the test.
func onFakeTree(t *testing.T, root *fakeElem, fn func(walker *wa.IUIAutomationTreeWalker)) string {
	t.Helper()
	old := debug.SetGCPercent(-1)
	defer debug.SetGCPercent(old)
	growStack(4000)

	walker := (*wa.IUIAutomationTreeWalker)(unsafe.Pointer(newFakeObj(unsafe.Pointer(&fakeWalkerVtbl), "")))
	uiaWalker, uiaRoot = walker, root.elem()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stdout := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = stdout }()
	fn(walker)
	os.Stdout = stdout

	left := 0
	for _, e := range fakeElems {
		if e.refs != 0 {
			left++
			e.refs = 0
		}
	}
	if left > 0 {
		t.Errorf("%d elements were not released", left)
	}
	f.Seek(0, io.SeekStart)
	b, _ := io.ReadAll(f)
	return string(b)
}
