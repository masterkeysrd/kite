package win32

import (
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

var (
	_ platform.WindowSizeTarget     = (*Window)(nil)
	_ platform.WindowPositionTarget = (*Window)(nil)
	_ platform.DisplayTarget        = (*Window)(nil)
	_ platform.AlwaysOnTopTarget    = (*Window)(nil)
	_ platform.FullscreenTarget     = (*Window)(nil)
	_ platform.WindowStateTarget    = (*Window)(nil)
	_ platform.ActivationTarget     = (*Window)(nil)
)

var procFlashWindowEx = user32.NewProc("FlashWindowEx")

const (
	// gwlStyle selects the window style slot for Get/SetWindowLongPtrW
	// (GWL_STYLE == -16).
	gwlStyle = ^uintptr(15)

	hwndNoTopMost = ^uintptr(1) // (HWND)-2

	swpNoOwnerZOrder = 0x0200

	// flashwAll flashes the caption and the taskbar button; flashwTimerNoFG
	// keeps flashing until the window comes to the foreground.
	flashwAll       = 0x00000003
	flashwTimerNoFG = 0x0000000C
)

// flashWInfo mirrors the Win32 FLASHWINFO struct.
type flashWInfo struct {
	cbSize    uint32
	hwnd      uintptr
	dwFlags   uint32
	uCount    uint32
	dwTimeout uint32
}

func (w *Window) usable() bool {
	return w.hwnd != 0 && !w.destroyed.Load()
}

// applySizeLimits writes the window's size limits into a WM_GETMINMAXINFO
// message, as outer window sizes. It reports whether it set any. Fullscreen
// windows ignore the limits so they can cover the monitor.
func (w *Window) applySizeLimits(mmi *minMaxInfo) bool {
	hasLimit := w.minWidth > 0 || w.minHeight > 0 || w.maxWidth > 0 || w.maxHeight > 0
	if mmi == nil || w.fullscreen || !hasLimit {
		return false
	}
	dpi := w.currentDPI()
	scale := dpiToScale(dpi)
	lo := rect{
		right:  logicalToPhysical(w.minWidth, scale),
		bottom: logicalToPhysical(w.minHeight, scale),
	}
	w.adjustOuterRect(&lo, dpi)
	hi := rect{
		right:  logicalToPhysical(w.maxWidth, scale),
		bottom: logicalToPhysical(w.maxHeight, scale),
	}
	w.adjustOuterRect(&hi, dpi)
	if w.minWidth > 0 {
		mmi.ptMinTrackSize.x = lo.right - lo.left
	}
	if w.minHeight > 0 {
		mmi.ptMinTrackSize.y = lo.bottom - lo.top
	}
	if w.maxWidth > 0 {
		mmi.ptMaxTrackSize.x = hi.right - hi.left
	}
	if w.maxHeight > 0 {
		mmi.ptMaxTrackSize.y = hi.bottom - hi.top
	}
	return true
}

// SetContentSize resizes the content area.
func (w *Window) SetContentSize(width, height float32) {
	if !w.usable() || w.fullscreen {
		return
	}
	w.SetSize(width, height)
}

// SetSizeLimits bounds the content size the user can resize to. A window that
// is already outside the new limits is resized to fit them.
func (w *Window) SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32) {
	if !w.usable() {
		return
	}
	w.minWidth, w.minHeight = minWidth, minHeight
	w.maxWidth, w.maxHeight = maxWidth, maxHeight
	if w.fullscreen {
		return
	}
	width, height, _ := w.Size()
	fitW := clampAxis(width, minWidth, maxWidth)
	fitH := clampAxis(height, minHeight, maxHeight)
	if fitW != width || fitH != height {
		w.SetSize(fitW, fitH)
	}
}

func (w *Window) windowStyle() uint32 {
	cur, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlStyle)
	return uint32(cur)
}

func (w *Window) setWindowStyle(style uint32) {
	_, _, _ = procSetWindowLongPtrW.Call(w.hwnd, gwlStyle, uintptr(style))
}

// SetResizable adds or removes the resize border and the maximize box, then
// puts the content area back to its size under the new frame.
func (w *Window) SetResizable(resizable bool) {
	if !w.usable() || w.role == platform.WindowRolePanel || w.fullscreen {
		return
	}
	cur := w.windowStyle()
	next := styleForResizable(cur, resizable)
	if next == cur {
		return
	}
	w.setWindowStyle(next)
	w.style = styleForResizable(w.style, resizable)
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
	width, height, _ := w.Size()
	w.SetSize(width, height)
}

// Position returns the window's top-left corner. Physical screen pixels are
// divided by the window's own scale, so on desktops mixing scales the value is
// only exact on monitors that share it.
func (w *Window) Position() (geom.Point, bool) {
	if !w.usable() {
		return geom.Point{}, false
	}
	var wr rect
	if ok, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr))); ok == 0 {
		return geom.Point{}, false
	}
	scale := w.currentScale()
	return geom.Point{
		X: physicalToLogical(wr.left, scale),
		Y: physicalToLogical(wr.top, scale),
	}, true
}

func (w *Window) moveTo(x, y int32) {
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, 0, uintptr(x), uintptr(y), 0, 0,
		swpNoSize|swpNoZOrder|swpNoActivate,
	)
}

// SetPosition moves the window's top-left corner.
func (w *Window) SetPosition(x, y float32) {
	if !w.usable() || w.fullscreen {
		return
	}
	scale := w.currentScale()
	w.moveTo(logicalToPhysical(x, scale), logicalToPhysical(y, scale))
}

// Center moves the window to the middle of the work area of its monitor.
func (w *Window) Center() {
	if !w.usable() || w.fullscreen {
		return
	}
	work := w.monitorWorkRect(w.hwnd)
	var wr rect
	if work == nil {
		return
	}
	if ok, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&wr))); ok == 0 {
		return
	}
	outerW := wr.right - wr.left
	outerH := wr.bottom - wr.top
	w.moveTo(
		work.left+(work.right-work.left-outerW)/2,
		work.top+(work.bottom-work.top-outerH)/2,
	)
}

func logicalRect(r rect, scale float32) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{
			X: physicalToLogical(r.left, scale),
			Y: physicalToLogical(r.top, scale),
		},
		Size: geom.Size{
			Width:  physicalToLogical(r.right-r.left, scale),
			Height: physicalToLogical(r.bottom-r.top, scale),
		},
	}
}

// Display describes the monitor the window is on, in the same logical points
// as [Window.Position].
func (w *Window) Display() (platform.DisplayInfo, bool) {
	if !w.usable() {
		return platform.DisplayInfo{}, false
	}
	mon, _, _ := procMonitorFromWindow.Call(w.hwnd, monitorDefaultToNearest)
	if mon == 0 {
		return platform.DisplayInfo{}, false
	}
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return platform.DisplayInfo{}, false
	}
	scale := w.currentScale()
	return platform.DisplayInfo{
		Bounds:   logicalRect(mi.rcMonitor, scale),
		WorkArea: logicalRect(mi.rcWork, scale),
		Scale:    scale,
	}, true
}

// SetAlwaysOnTop moves the window into or out of the topmost band. Panels
// always stay topmost.
func (w *Window) SetAlwaysOnTop(onTop bool) {
	if !w.usable() || w.role == platform.WindowRolePanel {
		return
	}
	after := hwndNoTopMost
	if onTop {
		after = hwndTopMost
	}
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, after, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate,
	)
}

// SetFullscreen restyles the window to a borderless popup that covers its
// monitor, or puts the saved frame back.
func (w *Window) SetFullscreen(fullscreen bool) {
	if !w.usable() || w.role == platform.WindowRolePanel || w.fullscreen == fullscreen {
		return
	}
	if fullscreen {
		w.enterFullscreen()
		return
	}
	w.leaveFullscreen()
}

func (w *Window) enterFullscreen() {
	mon, _, _ := procMonitorFromWindow.Call(w.hwnd, monitorDefaultToNearest)
	var mi monitorInfo
	mi.cbSize = uint32(unsafe.Sizeof(mi))
	if mon == 0 {
		return
	}
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return
	}
	w.fsMaximized = isWindowZoomed(w.hwnd)
	if w.fsMaximized {
		_, _, _ = procShowWindow.Call(w.hwnd, swRestore)
	}
	_, _, _ = procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&w.fsRect)))
	cur := w.windowStyle()
	w.fsChrome = cur & chromeStyleBits
	w.fsStyle = w.style
	w.fsCustomBar = w.customTitleBar
	w.fullscreen = true
	w.customTitleBar = false
	w.style = styleWithoutChrome(w.style)
	w.setWindowStyle(styleWithoutChrome(cur))
	m := mi.rcMonitor
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, 0,
		uintptr(m.left), uintptr(m.top),
		uintptr(m.right-m.left), uintptr(m.bottom-m.top),
		swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged,
	)
	w.needFrame = true
}

func (w *Window) leaveFullscreen() {
	cur := w.windowStyle()
	w.fullscreen = false
	w.customTitleBar = w.fsCustomBar
	w.style = w.fsStyle
	w.setWindowStyle(styleWithChrome(cur, w.fsChrome))
	r := w.fsRect
	_, _, _ = procSetWindowPos.Call(
		w.hwnd, 0,
		uintptr(r.left), uintptr(r.top),
		uintptr(r.right-r.left), uintptr(r.bottom-r.top),
		swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged,
	)
	if w.fsMaximized {
		_, _, _ = procShowWindow.Call(w.hwnd, swMaximize)
	}
	w.needFrame = true
}

// Fullscreen reports whether the window covers its monitor as a fullscreen
// window.
func (w *Window) Fullscreen() bool {
	return w.fullscreen
}

// Maximize maximizes the window unless it already is.
func (w *Window) Maximize() {
	if !w.usable() || w.fullscreen || isWindowZoomed(w.hwnd) {
		return
	}
	_, _, _ = procShowWindow.Call(w.hwnd, swMaximize)
	w.needFrame = true
}

// Restore returns a minimized or maximized window to its normal state.
func (w *Window) Restore() {
	if !w.usable() || w.fullscreen {
		return
	}
	if w.Minimized() || isWindowZoomed(w.hwnd) {
		_, _, _ = procShowWindow.Call(w.hwnd, swRestore)
		w.needFrame = true
	}
}

// Minimized reports whether the window is iconified.
func (w *Window) Minimized() bool {
	if !w.usable() {
		return false
	}
	r, _, _ := procIsIconic.Call(w.hwnd)
	return r != 0
}

// Focus brings the window to the foreground. Windows may only flash the
// taskbar button instead when another app owns the foreground.
func (w *Window) Focus() {
	if !w.usable() {
		return
	}
	if w.Minimized() {
		_, _, _ = procShowWindow.Call(w.hwnd, swRestore)
	}
	_, _, _ = procBringWindowToTop.Call(w.hwnd)
	_, _, _ = procSetForegroundWindow.Call(w.hwnd)
}

// RequestAttention flashes the taskbar button until the window comes to the
// foreground.
func (w *Window) RequestAttention() {
	if !w.usable() {
		return
	}
	info := flashWInfo{
		hwnd:    w.hwnd,
		dwFlags: flashwAll | flashwTimerNoFG,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	_, _, _ = procFlashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}
