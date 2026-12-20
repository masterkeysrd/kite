package osdrive

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// fakeCOM is a Go-allocated COM object whose vtable is made of callbacks.
// The oversized vtable keeps comObject.call within the allocation.
type fakeCOM struct {
	vtable   *[vtableSlots]uintptr
	releases int
	number   int32
}

const (
	fakeNumberSlot = 21
	fakeChildSlot  = 4
	fakeTextSlot   = 23
)

func newFakeCOM(t *testing.T) *fakeCOM {
	t.Helper()

	f := &fakeCOM{vtable: new([vtableSlots]uintptr)}
	f.vtable[slotRelease] = syscall.NewCallback(func(this uintptr) uintptr {
		f.releases++

		return 0
	})
	f.vtable[fakeNumberSlot] = syscall.NewCallback(func(this uintptr, out *int32) uintptr {
		*out = f.number

		return 0
	})
	f.vtable[fakeChildSlot] = syscall.NewCallback(
		func(this uintptr, out *unsafe.Pointer) uintptr {
			*out = unsafe.Pointer(f)

			return 0
		},
	)
	f.vtable[fakeTextSlot] = syscall.NewCallback(func(this uintptr, out *unsafe.Pointer) uintptr {
		*out = nil

		return hresultElementGone
	})

	return f
}

func (f *fakeCOM) object() comObject { return comObject{ptr: unsafe.Pointer(f)} }

func TestComObjectCalls(t *testing.T) {
	f := newFakeCOM(t)
	f.number = 50004
	obj := f.object()

	if got := obj.number(fakeNumberSlot); got != f.number {
		t.Errorf("number: %d, want %d", got, f.number)
	}

	child, code := obj.object(fakeChildSlot)
	if failedHRESULT(code) || child.ptr != obj.ptr {
		t.Errorf("object: %v, %#x", child, code)
	}

	if got := obj.text(fakeTextSlot); got != "" {
		t.Errorf("failed BSTR read returned %q", got)
	}

	obj.release()
	comObject{}.release()
	if f.releases != 1 {
		t.Errorf("released %d times, want 1", f.releases)
	}
	runtime.KeepAlive(f)
}

func TestInitCOMBalances(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	uninitialize, err := initCOM()
	if err != nil {
		t.Fatal(err)
	}
	uninitialize()

	again, err := initCOM()
	if err != nil {
		t.Fatalf("COM did not reinitialize after uninitialize: %v", err)
	}
	again()
}
