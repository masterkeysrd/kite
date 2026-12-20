//go:build windows

package win32

import (
	"bytes"
	"fmt"
	"math"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	CFUnicodeText = 13
	CFDIB         = 8
	CFHDrop       = 15
	GMEMMoveable  = 0x0002
	gmemZeroInit  = 0x0040
	hwndMessage   = ^uintptr(2)
)

var (
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procEnumClipboardFormats       = user32.NewProc("EnumClipboardFormats")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procRegisterClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procSetClipboardData           = user32.NewProc("SetClipboardData")
	procCreateWindowEx             = user32.NewProc("CreateWindowExW")
	procDestroyWindow              = user32.NewProc("DestroyWindow")
	procGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                 = kernel32.NewProc("GlobalFree")
)

func WithClipboard(write bool, action func() error) (err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var owner uintptr
	if write {
		class, err := windows.UTF16PtrFromString("STATIC")
		if err != nil {
			return err
		}
		owner, _, err = procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, 0, 0)
		if owner == 0 {
			return fmt.Errorf("CreateWindowExW: %w", err)
		}
		defer procDestroyWindow.Call(owner)
	}
	if err := OpenClipboard(owner); err != nil {
		return err
	}
	defer func() {
		if closeErr := CloseClipboard(); err == nil {
			err = closeErr
		}
	}()
	return action()
}

func OpenClipboard(owner uintptr) error {
	const attempts = 5
	for attempt := range attempts {
		ok, _, err := procOpenClipboard.Call(owner)
		if ok != 0 {
			return nil
		}
		if attempt == attempts-1 {
			return fmt.Errorf("OpenClipboard: %w", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil
}

func CloseClipboard() error {
	ok, _, err := procCloseClipboard.Call()
	if ok == 0 {
		return fmt.Errorf("CloseClipboard: %w", err)
	}
	return nil
}

func EmptyClipboard() error {
	ok, _, err := procEmptyClipboard.Call()
	if ok == 0 {
		return fmt.Errorf("EmptyClipboard: %w", err)
	}
	return nil
}

// GetClipboardSequenceNumber returns the system-wide clipboard sequence
// number. It grows whenever the clipboard contents change and needs no open
// clipboard.
func GetClipboardSequenceNumber() uint32 {
	seq, _, _ := procGetClipboardSequenceNumber.Call()

	return uint32(seq)
}

func EnumClipboardFormats() ([]uint32, error) {
	var formats []uint32
	var format uintptr
	for {
		var err error
		format, _, err = procEnumClipboardFormats.Call(format)
		if format == 0 {
			if err != windows.ERROR_SUCCESS {
				return nil, fmt.Errorf("EnumClipboardFormats: %w", err)
			}
			return formats, nil
		}
		formats = append(formats, uint32(format))
	}
}

func IsClipboardFormatAvailable(format uint32) bool {
	ok, _, _ := procIsClipboardFormatAvailable.Call(uintptr(format))
	return ok != 0
}

func RegisterClipboardFormat(name string) (uint32, error) {
	str, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	id, _, err := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(str)))
	if id == 0 {
		return 0, fmt.Errorf("RegisterClipboardFormatW %q: %w", name, err)
	}
	return uint32(id), nil
}

func GetClipboardBytes(format uint32) ([]byte, error) {
	handle, _, err := procGetClipboardData.Call(uintptr(format))
	if handle == 0 {
		return nil, fmt.Errorf("GetClipboardData: %w", err)
	}
	size, _, err := procGlobalSize.Call(handle)
	if size == 0 {
		return nil, fmt.Errorf("GlobalSize: %w", err)
	}
	if size > math.MaxInt {
		return nil, fmt.Errorf("clipboard block too large: %d bytes", size)
	}
	ptr, _, err := procGlobalLock.Call(handle)
	if ptr == 0 {
		return nil, fmt.Errorf("GlobalLock: %w", err)
	}
	defer procGlobalUnlock.Call(handle)
	return bytes.Clone(unsafe.Slice(nativePtr[byte](ptr), int(size))), nil
}

func SetClipboardBytes(format uint32, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("empty clipboard block")
	}
	handle, _, err := procGlobalAlloc.Call(GMEMMoveable|gmemZeroInit, uintptr(len(data)))
	if handle == 0 {
		return fmt.Errorf("GlobalAlloc: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(handle)
	if ptr == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("GlobalLock: %w", err)
	}
	copy(unsafe.Slice(nativePtr[byte](ptr), len(data)), data)
	procGlobalUnlock.Call(handle)

	result, _, err := procSetClipboardData.Call(uintptr(format), handle)
	if result == 0 {
		procGlobalFree.Call(handle)
		return fmt.Errorf("SetClipboardData: %w", err)
	}
	return nil
}
