//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"math"
	"runtime"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	ximPreeditCallbacks = 0x0002
	ximPreeditNothing   = 0x0008
	ximStatusNothing    = 0x0400
)

type ximStyles struct {
	count  uint16
	styles *uintptr
}

type ximCallback struct {
	client *Window
	fn     uintptr
}

type inputMethod struct {
	available       atomic.Bool
	pin             runtime.Pinner
	im, ic          uintptr
	active, focused bool
	composing, done bool
	preedit         preedit
}

var (
	xim             ximLib
	ximReady        bool
	startCallback   = purego.NewCallback(preeditStart)
	doneCallback    = purego.NewCallback(preeditDone)
	drawCallback    = purego.NewCallback(drawPreedit)
	caretCallback   = purego.NewCallback(movePreeditCaret)
	destroyCallback = purego.NewCallback(inputMethodDestroyed)
)

func initXIM() {
	// Xlib chooses its input module and multibyte encoding from LC_CTYPE.
	const lcCType = 0
	ximReady = xlib.free != nil && xim.load() == nil &&
		xim.setLocale(lcCType, "") != nil && xim.setLocaleModifiers("") != nil
}

func (w *Window) openInputMethod() {
	if !ximReady {
		return
	}
	m := &w.ime
	m.im = xim.openIM(w.display, 0, 0, 0)
	if m.im == 0 {
		return
	}
	m.pin.Pin(w)
	defer func() {
		if m.ic == 0 {
			w.closeInputMethod()
		}
	}()
	cb := ximCallback{w, destroyCallback}
	if xim.setDestroy(m.im, "destroyCallback", &cb, 0) != nil || m.im == 0 {
		return
	}
	var supported *ximStyles
	if xim.getStyles(m.im, "queryInputStyle", &supported, 0) != nil || supported == nil {
		return
	}
	defer xlib.free(unsafe.Pointer(supported))
	styles := unsafe.Slice(supported.styles, supported.count)
	for _, style := range []uintptr{ximPreeditCallbacks, ximPreeditNothing} {
		style |= ximStatusNothing
		if m.im == 0 || !slices.Contains(styles, style) {
			continue
		}
		if ic := w.createInputContext(style); ic != 0 && m.im != 0 {
			m.ic = ic
			m.available.Store(true)

			return
		}
	}
}

func (w *Window) createInputContext(style uintptr) uintptr {
	var name *byte
	var list unsafe.Pointer
	if style&ximPreeditCallbacks != 0 {
		// Nested lists retain names and values until XCreateIC consumes them.
		callbacks := [4]ximCallback{
			{w, startCallback}, {w, doneCallback}, {w, drawCallback}, {w, caretCallback},
		}
		list = xim.preeditList(0,
			"preeditStartCallback\x00", &callbacks[0],
			"preeditDoneCallback\x00", &callbacks[1],
			"preeditDrawCallback\x00", &callbacks[2],
			"preeditCaretCallback\x00", &callbacks[3], 0)
		if list == nil {
			return 0
		}
		defer runtime.KeepAlive(&callbacks)
		defer xlib.free(list)
		name = unsafe.StringData("preeditAttributes\x00")
	}

	return xim.createIC(w.ime.im, "inputStyle", style,
		"clientWindow", w.window, "focusWindow", w.window, name, list, 0)
}

func (w *Window) closeInputMethod() {
	m := &w.ime
	m.available.Store(false)
	if m.ic != 0 {
		xim.destroyIC(m.ic)
		m.ic = 0
	}
	if m.im != 0 {
		xim.closeIM(m.im)
		m.im = 0
	}
	m.pin.Unpin()
}

func inputMethodDestroyed(_ uintptr, w *Window, _ uintptr) {
	m := &w.ime
	m.im, m.ic = 0, 0
	if m.available.Swap(false) {
		w.endPreedit("")
		w.mu.Lock()
		w.emit(&backend.RawCapsChangeEvent{Caps: w.Capabilities()})
		w.mu.Unlock()
	}
}

func (w *Window) syncInputFocus() {
	m := &w.ime
	focus := w.focused && m.active
	if m.ic == 0 || m.focused == focus {
		return
	}
	m.focused = focus
	if focus {
		xim.setICFocus(m.ic)
	} else {
		xim.unsetICFocus(m.ic)
		w.endPreedit("")
	}
}

// SetIMECaretRect anchors XIM candidates on the platform thread.
func (w *Window) SetIMECaretRect(c backend.IMECaret) {
	w.ime.active = c.Active
	w.syncInputFocus()
	if !c.Active || w.ime.ic == 0 {
		return
	}
	pixel := func(v float32) int16 {
		return int16(max(math.MinInt16, min(roundPixels(v, w.scale), math.MaxInt16)))
	}
	spot := [2]int16{pixel(c.Rect.Origin.X), pixel(c.Rect.Origin.Y + c.Rect.Size.Height)}
	list := xim.spotList(0, "spotLocation\x00", &spot, 0)
	if list != nil {
		xim.setICValues(w.ime.ic, "preeditAttributes", list, 0)
		runtime.KeepAlive(&spot)
		xlib.free(list)
	}
}
