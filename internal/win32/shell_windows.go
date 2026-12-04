//go:build windows

package win32

import (
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const SWShowNormal = 1

var (
	procILCreateFromPath           = shell32.NewProc("ILCreateFromPathW")
	procILFree                     = shell32.NewProc("ILFree")
	procSHOpenFolderAndSelectItems = shell32.NewProc("SHOpenFolderAndSelectItems")
)

func ShellOpen(target string) error {
	path, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, path, nil, nil, SWShowNormal)
}

func RevealInExplorer(absPath string) error {
	path, err := windows.UTF16PtrFromString(absPath)
	if err != nil {
		return err
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr := CoInitializeEx(windows.COINIT_APARTMENTTHREADED); !hr.Succeeded() {
		return hr
	}
	defer CoUninitialize()

	pidl, _, _ := procILCreateFromPath.Call(uintptr(unsafe.Pointer(path)))
	if pidl == 0 {
		return fmt.Errorf("ILCreateFromPathW could not resolve %q", absPath)
	}
	defer procILFree.Call(pidl)

	result, _, _ := procSHOpenFolderAndSelectItems.Call(pidl, 0, 0, 0)
	if hr := HRESULT(result); !hr.Succeeded() {
		return hr
	}
	return nil
}
