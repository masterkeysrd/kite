//go:build windows

package win32

import (
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	uxtheme = windows.NewLazySystemDLL("uxtheme.dll")

	procGetProcAddress   = kernel32.NewProc("GetProcAddress")
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procGetClientRectDM  = user32.NewProc("GetClientRect")
	procMapWindowPoints  = user32.NewProc("MapWindowPoints")
	procGetMenuBarInfo   = user32.NewProc("GetMenuBarInfo")
	procGetMenuItemInfoW = user32.NewProc("GetMenuItemInfoW")
	procGetWindowDC      = user32.NewProc("GetWindowDC")
	procReleaseDCDM      = user32.NewProc("ReleaseDC")
	procFillRect         = user32.NewProc("FillRect")
	procDrawTextW        = user32.NewProc("DrawTextW")

	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
)

const (
	// Undocumented uxtheme.dll ordinals (Windows 10 1903+ / Windows 11).
	ordAllowDarkModeForWindow = 133
	ordSetPreferredAppMode    = 135
	ordFlushMenuThemes        = 136

	preferredAppModeAllowDark = 1

	// Undocumented Win32 UAH menu bar messages (Windows Vista+).
	WMUAHDestroyWindow    = 0x0090
	WMUAHDrawMenu         = 0x0091
	WMUAHDrawMenuItem     = 0x0092
	WMUAHInitMenuPopup    = 0x0093
	WMUAHMeasureMenuItem  = 0x0094
	WMUAHNCPaintMenuPopup = 0x0095

	objIDMenu uintptr = 0xFFFFFFFD // (LONG)0xFFFFFFFD

	odsSelected = 0x0001
	odsGrayed   = 0x0002
	odsDisabled = 0x0004
	odsInactive = 0x0080
	odsHotLight = 0x0040
	odsNoAccel  = 0x0100

	dtCenter     = 0x00000001
	dtVCenter    = 0x00000004
	dtSingleLine = 0x00000020
	dtHidePrefix = 0x00100000

	bkTransparent = 1
)

var (
	darkModeInitOnce         sync.Once
	fnAllowDarkModeForWindow uintptr
	fnSetPreferredAppMode    uintptr
	fnFlushMenuThemes        uintptr
)

func initDarkModeProcs() {
	darkModeInitOnce.Do(func() {
		if err := uxtheme.Load(); err != nil {
			return
		}
		h := uxtheme.Handle()
		if h == 0 {
			return
		}
		fnAllowDarkModeForWindow, _, _ = procGetProcAddress.Call(h, ordAllowDarkModeForWindow)
		fnSetPreferredAppMode, _, _ = procGetProcAddress.Call(h, ordSetPreferredAppMode)
		fnFlushMenuThemes, _, _ = procGetProcAddress.Call(h, ordFlushMenuThemes)
	})
}

// AllowDarkModeForApp opts the current process into native Windows 10/11 dark
// mode for Win32 popup context menus, tray menus, and scrollbars. It is a safe
// no-op on older Windows versions that lack uxtheme dark-mode ordinals.
func AllowDarkModeForApp() {
	initDarkModeProcs()
	if fnSetPreferredAppMode != 0 {
		_, _, _ = syscall.SyscallN(fnSetPreferredAppMode, preferredAppModeAllowDark)
	}
	if fnFlushMenuThemes != 0 {
		_, _, _ = syscall.SyscallN(fnFlushMenuThemes)
	}
}

// AllowDarkModeForWindow enables or disables native dark-mode theming for hwnd.
func AllowDarkModeForWindow(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	initDarkModeProcs()
	if fnAllowDarkModeForWindow == 0 {
		return
	}
	var v uintptr
	if dark {
		v = 1
	}
	_, _, _ = syscall.SyscallN(fnAllowDarkModeForWindow, hwnd, v)
}

// FlushDarkMenuThemes refreshes cached Win32 popup menu themes after a system
// light/dark color-scheme change.
func FlushDarkMenuThemes() {
	initDarkModeProcs()
	if fnFlushMenuThemes != 0 {
		_, _, _ = syscall.SyscallN(fnFlushMenuThemes)
	}
}

type winRect struct {
	left, top, right, bottom int32
}

type menuBarInfo struct {
	cbSize   uint32
	rcBar    winRect
	hMenu    uintptr
	hwndMenu uintptr
	_        uint32 // flags
}

type uahMenu struct {
	hmenu uintptr
	hdc   uintptr
	_     uint32 // flags
}

type uahMenuItemMetrics struct {
	_ [2]struct{ cx, cy uint32 } // rgsizeBar
	_ [4]struct{ cx, cy uint32 } // rgsizePopup
}

type uahMenuPopupMetrics struct {
	_ [4]uint32 // rgcx
	_ uint32    // fUpdateMaxWidths
}

type uahMenuItem struct {
	iPosition int32
	_         uahMenuItemMetrics  // umim
	_         uahMenuPopupMetrics // umpm
}

type drawItemStruct struct {
	_         uint32 // ctlType
	_         uint32 // ctlID
	_         uint32 // itemID
	_         uint32 // itemAction
	itemState uint32
	_         uintptr // hwndItem
	_         uintptr // hDC
	rcItem    winRect
	_         uintptr // itemData
}

type uahDrawMenuItem struct {
	dis drawItemStruct
	um  uahMenu
	umi uahMenuItem
}

const (
	is64BitDM = ^uintptr(0) >> 63

	_ = uint((64*is64BitDM + 48*(1-is64BitDM)) - unsafe.Sizeof(drawItemStruct{}))
	_ = uint(unsafe.Sizeof(drawItemStruct{}) - (64*is64BitDM + 48*(1-is64BitDM)))
	_ = uint((24*is64BitDM + 12*(1-is64BitDM)) - unsafe.Sizeof(uahMenu{}))
	_ = uint(unsafe.Sizeof(uahMenu{}) - (24*is64BitDM + 12*(1-is64BitDM)))
	_ = uint(72 - unsafe.Sizeof(uahMenuItem{}))
	_ = uint(unsafe.Sizeof(uahMenuItem{}) - 72)
)

// BGR COLORREF values matching Windows 11 dark titlebar chrome.
const (
	darkMenuBarBG       uintptr = 0x00202020 // #202020
	darkMenuBarHotBG    uintptr = 0x00383838 // #383838
	darkMenuBarBorder   uintptr = 0x002E2E2E // #2E2E2E
	darkMenuBarText     uintptr = 0x00F0F0F0 // #F0F0F0
	darkMenuBarMutedTxt uintptr = 0x008A8A8A // #8A8A8A
)

// HandleDarkMenuBarMessage handles Win32 UAH menu bar paint messages so a
// native HMENU bar matches Windows 11 dark mode when dark is true.
func HandleDarkMenuBarMessage(hwnd, msg, wParam, lParam uintptr, dark bool) (bool, uintptr) {
	if !dark || hwnd == 0 {
		return false, 0
	}
	switch msg {
	case WMUAHDrawMenu:
		pUDM := nativePtr[uahMenu](lParam)
		if pUDM == nil || pUDM.hdc == 0 {
			return false, 0
		}
		var mbi menuBarInfo
		mbi.cbSize = uint32(unsafe.Sizeof(mbi))
		r, _, _ := procGetMenuBarInfo.Call(hwnd, objIDMenu, 0, uintptr(unsafe.Pointer(&mbi)))
		if r == 0 {
			return false, 0
		}
		var rcWin winRect
		_, _, _ = procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rcWin)))
		rcBar := winRect{
			left:   mbi.rcBar.left - rcWin.left,
			top:    mbi.rcBar.top - rcWin.top,
			right:  mbi.rcBar.right - rcWin.left,
			bottom: mbi.rcBar.bottom - rcWin.top,
		}
		fillSolidRect(pUDM.hdc, &rcBar, darkMenuBarBG)
		return true, 0

	case WMUAHDrawMenuItem:
		pUDMI := nativePtr[uahDrawMenuItem](lParam)
		if pUDMI == nil || pUDMI.um.hdc == 0 || pUDMI.um.hmenu == 0 {
			return false, 0
		}
		var textBuf [256]uint16
		var mii menuItemInfoW
		mii.cbSize = uint32(unsafe.Sizeof(mii))
		mii.fMask = miimString
		mii.dwTypeData = &textBuf[0]
		mii.cch = uint32(len(textBuf) - 1)
		r, _, _ := procGetMenuItemInfoW.Call(
			pUDMI.um.hmenu,
			uintptr(uint32(pUDMI.umi.iPosition)),
			1, // fByPosition = TRUE
			uintptr(unsafe.Pointer(&mii)),
		)

		bg := darkMenuBarBG
		fg := darkMenuBarText
		state := pUDMI.dis.itemState
		if state&(odsInactive|odsGrayed|odsDisabled) != 0 {
			fg = darkMenuBarMutedTxt
		} else if state&(odsHotLight|odsSelected) != 0 {
			bg = darkMenuBarHotBG
		}

		rc := pUDMI.dis.rcItem
		fillSolidRect(pUDMI.um.hdc, &rc, bg)

		if r != 0 && mii.cch > 0 {
			flags := uintptr(dtCenter | dtSingleLine | dtVCenter)
			if state&odsNoAccel != 0 {
				flags |= dtHidePrefix
			}
			_, _, _ = procSetBkMode.Call(pUDMI.um.hdc, bkTransparent)
			_, _, _ = procSetTextColor.Call(pUDMI.um.hdc, fg)
			_, _, _ = procDrawTextW.Call(
				pUDMI.um.hdc,
				uintptr(unsafe.Pointer(&textBuf[0])),
				uintptr(mii.cch),
				uintptr(unsafe.Pointer(&rc)),
				flags,
			)
		}
		return true, 0
	}
	return false, 0
}

// DrawDarkMenuBarBottomLine paints over the 1-pixel bright hairline that
// DefWindowProcW draws beneath a native HMENU bar on Windows 10/11 in dark mode.
func DrawDarkMenuBarBottomLine(hwnd uintptr, dark bool) {
	if !dark || hwnd == 0 {
		return
	}
	var rcClient winRect
	if r, _, _ := procGetClientRectDM.Call(hwnd, uintptr(unsafe.Pointer(&rcClient))); r == 0 {
		return
	}
	_, _, _ = procMapWindowPoints.Call(hwnd, 0, uintptr(unsafe.Pointer(&rcClient)), 2)

	var rcWin winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rcWin))); r == 0 {
		return
	}
	rcLine := winRect{
		left:   rcClient.left - rcWin.left,
		right:  rcClient.right - rcWin.left,
		bottom: rcClient.top - rcWin.top,
		top:    rcClient.top - rcWin.top - 1,
	}
	if rcLine.right <= rcLine.left || rcLine.top < 0 {
		return
	}

	hdc, _, _ := procGetWindowDC.Call(hwnd)
	if hdc == 0 {
		return
	}
	defer procReleaseDCDM.Call(hwnd, hdc)
	fillSolidRect(hdc, &rcLine, darkMenuBarBorder)
}

func fillSolidRect(hdc uintptr, rc *winRect, colorRef uintptr) {
	brush, _, _ := procCreateSolidBrush.Call(colorRef)
	if brush == 0 {
		return
	}
	defer DeleteObject(brush)
	_, _, _ = procFillRect.Call(hdc, uintptr(unsafe.Pointer(rc)), brush)
}
