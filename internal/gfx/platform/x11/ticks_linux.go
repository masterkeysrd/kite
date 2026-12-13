//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"unsafe"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const genericEvent = 35

type xTicks struct {
	platform.Demand
	fallback platform.Refresh
	present  presentLib
	app      *App
	opcode   int32
	serial   uint32
	pending  bool
}

var _ platform.Clock = (*xTicks)(nil)

// DisplayTicks selects NotifyMSC completions or the RandR refresh period.
func (w *Window) DisplayTicks(target platform.TickTarget) platform.TickSource {
	t := &w.ticks
	var event, fault int32
	const completeMask = 1 << 1
	if t.present.load() == nil && t.present.query(w.display, &t.opcode, &event, &fault) != 0 &&
		t.present.selectInput(w.display, w.window, completeMask) != 0 {
		t.app = w.app
		t.Bind(target)
		t.Start(t)
		return t
	}
	var rr randrLib
	var hz int
	if rr.load() == nil {
		root := xlib.rootWindow(w.display, xlib.defaultScreen(w.display))
		if info := rr.info(w.display, root); info != 0 {
			hz = int(rr.rate(info))
			rr.free(info)
		}
	}
	t.fallback.Init(target, hz)
	return &t.fallback
}

func (t *xTicks) UpdateTicks() {
	if t.Active() && t.app != nil {
		t.app.Wake()
	}
}

func (w *Window) armTicks() {
	t := &w.ticks
	if w.closed.Load() || !t.Active() || t.pending {
		return
	}
	t.pending = true
	t.serial++
	t.present.notify(w.display, w.window, t.serial, 0, 1, 0)
	xlib.flush(w.display)
}

type genericCookie struct {
	_                [32]byte
	extension, event int32
	cookie           uint32
	data             *completeEvent
}

type completeEvent struct {
	_      [48]byte
	window uintptr
	serial uint32
}

func (w *Window) presentComplete(ev *xEvent) {
	const complete = 1
	t := &w.ticks
	c := (*genericCookie)(unsafe.Pointer(ev))
	if c.extension != t.opcode || c.event != complete || xlib.eventData(w.display, ev) == 0 {
		return
	}
	defer xlib.freeEventData(w.display, ev)
	if t.pending && c.data != nil && c.data.window == w.window && c.data.serial == t.serial {
		t.pending = false
		t.Fire()
	}
}
