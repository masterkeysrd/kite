//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"math"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

var (
	_ platform.WindowSizeTarget  = (*Window)(nil)
	_ platform.FullscreenTarget  = (*Window)(nil)
	_ platform.WindowStateTarget = (*Window)(nil)
	_ platform.ActivationTarget  = (*Window)(nil)
)

// onLoop runs fn on the compositor loop thread, reporting whether the caller
// may continue because it is already there.
func (w *Window) onLoop(fn func()) bool {
	if w.app != nil && !w.app.onLoopThread() {
		w.app.post(fn)
		return false
	}
	return true
}

func (w *Window) frameUsable() bool {
	return !w.closed.Load() && w.display != 0
}

// SetContentSize resizes the content area.
func (w *Window) SetContentSize(width, height float32) {
	if !w.frameUsable() {
		return
	}
	w.SetSize(width, height)
}

// toplevelLimit converts a logical limit to the protocol value, which uses
// zero for "no limit".
func toplevelLimit(logical float32, extra int32) int32 {
	if logical <= 0 {
		return 0
	}
	return int32(math.Round(float64(logical))) + extra
}

// SetSizeLimits sends xdg_toplevel.set_min_size and set_max_size. The
// compositor applies them on the next configure; a zero axis means no limit.
func (w *Window) SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32) {
	if !w.frameUsable() || !w.onLoop(func() {
		w.SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight)
	}) {
		return
	}
	w.minW, w.minH = minWidth, minHeight
	w.maxW, w.maxH = maxWidth, maxHeight
	w.applyToplevelLimits()
}

// SetResizable pins or frees the toplevel size limits.
func (w *Window) SetResizable(resizable bool) {
	if !w.frameUsable() || !w.onLoop(func() { w.SetResizable(resizable) }) {
		return
	}
	w.resizable = resizable
	w.applyToplevelLimits()
}

func (w *Window) applyToplevelLimits() {
	var extra int32
	if w.decorMode == decorationBuiltinCSD {
		extra = csdTitlebarHeight
	}
	minW, minH := toplevelLimit(w.minW, 0), toplevelLimit(w.minH, extra)
	maxW, maxH := toplevelLimit(w.maxW, 0), toplevelLimit(w.maxH, extra)
	if !w.resizable {
		minW, minH = int32(math.Round(float64(w.logicalW))), int32(math.Round(float64(w.logicalH)))+extra
		maxW, maxH = minW, minH
	}
	switch {
	case w.xdgToplevel != 0:
		marshal(w.xdgToplevel, xdgToplevelOpSetMinSize, nil, 0, argInt(minW), argInt(minH))
		marshal(w.xdgToplevel, xdgToplevelOpSetMaxSize, nil, 0, argInt(maxW), argInt(maxH))
		marshal(w.surface, wlSurfaceOpCommit, nil, 0)
	case w.libdecorFrame != 0:
		ld.frameSetMinContentSize(w.libdecorFrame, minW, minH)
		ld.frameSetMaxContentSize(w.libdecorFrame, maxW, maxH)
	default:
		return
	}
	wl.displayFlush(w.display)
}

// SetFullscreen asks the compositor to make the toplevel fullscreen on its
// current output. The state is confirmed by xdg_toplevel.configure.
func (w *Window) SetFullscreen(fullscreen bool) {
	if !w.frameUsable() || w.xdgToplevel == 0 ||
		!w.onLoop(func() { w.SetFullscreen(fullscreen) }) {
		return
	}
	if fullscreen {
		marshal(w.xdgToplevel, xdgToplevelOpSetFullscreen, nil, 0, argPtr(0))
	} else {
		marshal(w.xdgToplevel, xdgToplevelOpUnsetFullscreen, nil, 0)
	}
	wl.displayFlush(w.display)
}

// Fullscreen reports the state last confirmed by xdg_toplevel.configure.
func (w *Window) Fullscreen() bool {
	return w.fullscreen
}

// Maximize asks the compositor to maximize the window.
func (w *Window) Maximize() {
	if w.maximized {
		return
	}
	w.ToggleMaximize()
}

// Restore un-maximizes the window. Wayland has no request to bring a minimized
// window back; the user or the compositor does that.
func (w *Window) Restore() {
	if !w.maximized {
		return
	}
	w.ToggleMaximize()
}

// Minimized reports whether the app minimized the window and the compositor
// has not activated it since. Wayland never says whether a window is
// minimized, so this is a best-effort record.
func (w *Window) Minimized() bool {
	return w.minimized
}

// Focus asks the compositor to activate the window through xdg-activation.
// Compositors may only highlight the window instead.
func (w *Window) Focus() {
	if !w.frameUsable() || !w.onLoop(w.Focus) {
		return
	}
	w.requestActivation()
}

// RequestAttention asks for activation without an input serial, which
// compositors answer by marking the window as demanding attention.
func (w *Window) RequestAttention() {
	if !w.frameUsable() || !w.onLoop(w.RequestAttention) {
		return
	}
	w.requestActivation()
}
