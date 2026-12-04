//go:build windows

package win32

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procCoInitializeEx = ole32.NewProc("CoInitializeEx")

type IUnknown struct {
	VTable *IUnknownVTable
}

type IUnknownVTable struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

func ReleaseCOM(ptr uintptr) {
	if ptr == 0 {
		return
	}
	object := (*IUnknown)(unsafe.Pointer(ptr))
	syscall.SyscallN(object.VTable.Release, ptr)
}

func CoInitializeEx(flags uint32) HRESULT {
	result, _, _ := procCoInitializeEx.Call(0, uintptr(flags))
	return HRESULT(result)
}

func CoUninitialize() {
	windows.CoUninitialize()
}

func CoTaskMemFree(ptr unsafe.Pointer) {
	windows.CoTaskMemFree(ptr)
}
