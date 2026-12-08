//go:build windows

package win32

import (
	"image"
	"unsafe"
)

var (
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procCreateBitmap       = gdi32.NewProc("CreateBitmap")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procCreateIconIndirect = user32.NewProc("CreateIconIndirect")
	procDestroyIcon        = user32.NewProc("DestroyIcon")
)

const (
	dibRGBColors = 0
	biRGB        = 0
)

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type bitmapInfo struct {
	bmiHeader bitmapInfoHeader
	bmiColors [1]uint32
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

const (
	iconIs64Bit = ^uintptr(0) >> 63

	_ = uint(40 - unsafe.Sizeof(bitmapInfoHeader{}))
	_ = uint(unsafe.Sizeof(bitmapInfoHeader{}) - 40)
	_ = uint(44 - unsafe.Sizeof(bitmapInfo{}))
	_ = uint(unsafe.Sizeof(bitmapInfo{}) - 44)
	_ = uint((32*iconIs64Bit + 20*(1-iconIs64Bit)) - unsafe.Sizeof(iconInfo{}))
	_ = uint(unsafe.Sizeof(iconInfo{}) - (32*iconIs64Bit + 20*(1-iconIs64Bit)))
)

// CreateMenuBitmap creates a 32-bit premultiplied ARGB HBITMAP via
// CreateDIBSection suitable for Win32 MENUITEMINFOW.hbmpItem.
func CreateMenuBitmap(img image.Image, size int) uintptr {
	if img == nil || size <= 0 {
		return 0
	}
	bgra := ImageToPremultipliedBGRA(img, size, size)
	if len(bgra) == 0 {
		return 0
	}

	bmi := bitmapInfo{
		bmiHeader: bitmapInfoHeader{
			biSize:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			biWidth:       int32(size),
			biHeight:      -int32(size), // top-down DIB
			biPlanes:      1,
			biBitCount:    32,
			biCompression: biRGB,
		},
	}

	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(
		0,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if hbmp == 0 || bits == nil {
		if hbmp != 0 {
			DeleteObject(hbmp)
		}
		return 0
	}
	copy(unsafe.Slice((*byte)(bits), len(bgra)), bgra)
	return hbmp
}

// CreateTrayIcon creates a Win32 HICON from img at size x size pixels via
// CreateDIBSection + CreateBitmap mask + CreateIconIndirect.
func CreateTrayIcon(img image.Image, size int) uintptr {
	if img == nil || size <= 0 {
		return 0
	}
	colorBmp := CreateMenuBitmap(img, size)
	if colorBmp == 0 {
		return 0
	}
	defer DeleteObject(colorBmp)

	stride := ((size + 15) / 16) * 2
	mask := make([]byte, stride*size)
	maskBmp, _, _ := procCreateBitmap.Call(
		uintptr(size),
		uintptr(size),
		1,
		1,
		uintptr(unsafe.Pointer(&mask[0])),
	)
	if maskBmp == 0 {
		return 0
	}
	defer DeleteObject(maskBmp)

	ii := iconInfo{
		fIcon:    1,
		hbmMask:  maskBmp,
		hbmColor: colorBmp,
	}
	hicon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	return hicon
}

// DeleteObject releases a Win32 GDI object handle (such as an HBITMAP).
func DeleteObject(handle uintptr) {
	if handle != 0 {
		_, _, _ = procDeleteObject.Call(handle)
	}
}

// DestroyIcon destroys a Win32 HICON handle.
func DestroyIcon(hicon uintptr) {
	if hicon != 0 {
		_, _, _ = procDestroyIcon.Call(hicon)
	}
}
