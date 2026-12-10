//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"runtime"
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

func (w *Window) usable() bool {
	return !w.closed.Load() && w.display != 0 && w.window != 0
}

// applySizeHints writes WM_NORMAL_HINTS from the window's resizability and
// size limits.
func (w *Window) applySizeHints() {
	if !w.usable() {
		return
	}
	hints := sizeHintsFor(
		w.resizable,
		w.physW, w.physH,
		physicalLimit(w.minWidth, w.scale), physicalLimit(w.minHeight, w.scale),
		physicalLimit(w.maxWidth, w.scale), physicalLimit(w.maxHeight, w.scale),
	)
	xlib.setWMNormalHints(w.display, w.window, &hints)
	runtime.KeepAlive(hints)
	xlib.flush(w.display)
}

// notifyFrameChanged tells the app something about the window's frame changed
// that is not its size, such as its position or maximized state, by repeating
// the current size. The app reads the new frame state when it handles it.
func (w *Window) notifyFrameChanged() {
	if w.handler.OnResize == nil {
		return
	}
	width, height, scale := w.Size()
	w.handler.OnResize(width, height, scale)
}

// sendToRoot sends a client message to the root window, where the window
// manager listens for requests about managed windows.
func (w *Window) sendToRoot(msg xClientMessageEvent) {
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	var ev xEvent
	*(*xClientMessageEvent)(unsafe.Pointer(&ev)) = msg
	xlib.sendEvent(w.display, root, 0, int64(substructureRedirectMask|substructureNotifyMask), &ev)
	xlib.flush(w.display)
}

// setWMState adds or removes up to two _NET_WM_STATE atoms. A mapped window
// asks the window manager with a client message; a window that is not mapped
// has no manager to ask, so its state property is edited directly.
func (w *Window) setWMState(first, second uintptr, add bool) {
	if !w.usable() || w.netWMState == 0 || first == 0 {
		return
	}
	if w.mapped {
		w.sendToRoot(buildWMStateMessage(w.window, w.netWMState, add, first, second))
		return
	}
	w.netWMStateAtoms = withStateAtom(w.netWMStateAtoms, first, add)
	w.netWMStateAtoms = withStateAtom(w.netWMStateAtoms, second, add)
	if len(w.netWMStateAtoms) == 0 {
		if xlib.deleteProperty != nil {
			xlib.deleteProperty(w.display, w.window, w.netWMState)
			xlib.flush(w.display)
		}
		return
	}
	w.applyNetWMState()
	xlib.flush(w.display)
}

// SetContentSize resizes the content area.
func (w *Window) SetContentSize(width, height float32) {
	if !w.usable() {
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
	w.applySizeHints()
	width, height, _ := w.Size()
	fitW := clampLimit(width, minWidth, maxWidth)
	fitH := clampLimit(height, minHeight, maxHeight)
	if fitW != width || fitH != height {
		w.SetSize(fitW, fitH)
	}
}

// SetResizable allows or forbids the user to resize the window by pinning or
// freeing its size hints.
func (w *Window) SetResizable(resizable bool) {
	if !w.usable() {
		return
	}
	w.resizable = resizable
	w.applySizeHints()
}

// Position returns the position of the window's content area in logical screen
// points. It is unknown while the window is not mapped.
func (w *Window) Position() (geom.Point, bool) {
	if !w.usable() || !w.mapped {
		return geom.Point{}, false
	}
	root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
	var x, y int32
	var child uintptr
	if xlib.translateCoordinates(w.display, w.window, root, 0, 0, &x, &y, &child) == 0 {
		return geom.Point{}, false
	}
	return geom.Point{X: scaleToLogical(x, w.scale), Y: scaleToLogical(y, w.scale)}, true
}

// SetPosition moves the content area to (x, y) in logical screen points. The
// size hints ask the window manager for static gravity, so it is the content
// area, not the frame, that lands there.
func (w *Window) SetPosition(x, y float32) {
	if !w.usable() {
		return
	}
	w.applySizeHints()
	xlib.moveWindow(w.display, w.window, roundPixels(x, w.scale), roundPixels(y, w.scale))
	xlib.flush(w.display)
}

// Center moves the window to the middle of the desktop work area. X11 has no
// per-monitor work area without XRandR, so with several monitors the middle is
// that of the whole desktop.
func (w *Window) Center() {
	if !w.usable() {
		return
	}
	wx, wy, ww, wh := w.workAreaPixels()
	if ww <= 0 || wh <= 0 {
		return
	}
	w.applySizeHints()
	xlib.moveWindow(w.display, w.window, wx+(ww-w.physW)/2, wy+(wh-w.physH)/2)
	xlib.flush(w.display)
}

// Display describes the X screen. X11 reports one rectangle for all monitors,
// so on a multi-monitor desktop this is the whole desktop, not one monitor.
func (w *Window) Display() (platform.DisplayInfo, bool) {
	if !w.usable() {
		return platform.DisplayInfo{}, false
	}
	screen := xlib.defaultScreen(w.display)
	screenW := xlib.displayWidth(w.display, screen)
	screenH := xlib.displayHeight(w.display, screen)
	wx, wy, ww, wh := w.workAreaPixels()
	scale := w.scale
	return platform.DisplayInfo{
		Bounds: geom.Rect{Size: geom.Size{
			Width:  scaleToLogical(screenW, scale),
			Height: scaleToLogical(screenH, scale),
		}},
		WorkArea: geom.Rect{
			Origin: geom.Point{X: scaleToLogical(wx, scale), Y: scaleToLogical(wy, scale)},
			Size: geom.Size{
				Width:  scaleToLogical(ww, scale),
				Height: scaleToLogical(wh, scale),
			},
		},
		Scale: scale,
	}, true
}

// SetAlwaysOnTop adds or removes _NET_WM_STATE_ABOVE. Panels always stay above.
func (w *Window) SetAlwaysOnTop(onTop bool) {
	if w.role == platform.WindowRolePanel {
		return
	}
	w.setWMState(w.netWMStateAbove, 0, onTop)
}

// SetFullscreen adds or removes _NET_WM_STATE_FULLSCREEN. The window manager
// resizes the window and the new size arrives as a configure event.
func (w *Window) SetFullscreen(fullscreen bool) {
	if w.role == platform.WindowRolePanel {
		return
	}
	w.setWMState(w.netWMStateFullscreen, 0, fullscreen)
}

// Fullscreen reports the fullscreen state the window manager last confirmed.
func (w *Window) Fullscreen() bool {
	return w.fullscreen
}

// Maximize asks the window manager to maximize the window.
func (w *Window) Maximize() {
	if w.maximized {
		return
	}
	w.setWMState(w.netWMStateHorz, w.netWMStateVert, true)
}

// Restore deiconifies a minimized window, or un-maximizes a maximized one.
func (w *Window) Restore() {
	if !w.usable() {
		return
	}
	switch {
	case w.minimized:
		xlib.mapRaised(w.display, w.window)
		xlib.flush(w.display)
	case w.maximized:
		w.setWMState(w.netWMStateHorz, w.netWMStateVert, false)
	}
}

// Minimized reports whether the window manager last confirmed the window as
// hidden (iconified).
func (w *Window) Minimized() bool {
	return w.minimized
}

// Focus asks the window manager to activate the window. Many window managers
// only mark the window as demanding attention instead.
func (w *Window) Focus() {
	if !w.usable() || w.netActiveWindow == 0 {
		return
	}
	if w.minimized {
		xlib.mapRaised(w.display, w.window)
	}
	w.sendToRoot(buildActivateMessage(w.window, w.netActiveWindow))
}

// RequestAttention sets _NET_WM_STATE_DEMANDS_ATTENTION, which the window
// manager shows on the taskbar entry until the window is focused.
func (w *Window) RequestAttention() {
	w.setWMState(w.netWMStateAttention, 0, true)
}
