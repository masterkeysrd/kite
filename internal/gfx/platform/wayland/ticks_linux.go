//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type waylandTicks struct {
	platform.Demand
	bound    bool
	id       uintptr
	manager  uintptr
	callback atomic.Uintptr
	args     [2]wlArg
}

var tickListener = [1]uintptr{purego.NewCallback(onTickDone)}

// DisplayTicks pairs a frame request on the default queue with each WSI commit.
func (w *Window) DisplayTicks(target platform.TickTarget) platform.TickSource {
	w.displayClock.bound = true
	w.displayClock.id = w.id
	w.displayClock.Bind(target)
	return &w.displayClock
}

func (t *waylandTicks) arm(w *Window) {
	if !t.Active() || t.callback.Load() != 0 {
		return
	}
	t.args[0] = argPtr(0)
	cb := marshal(w.surface, wlSurfaceOpFrame, &wlCallbackIface, 0, t.args[:1]...)
	if t.listen(cb, &tickListener[0]) {
		return
	}
	manager := w.rootDisplayWindow().displayClock.manager
	if manager != 0 {
		t.args[0], t.args[1] = argPtr(w.surface), argPtr(0)
		cb = marshal(manager, wpPresentationOpFeedback, &wpPresentationFeedbackIface, 0,
			t.args[:]...)
		t.listen(cb, &feedbackListener[0])
	}
}

var clockListener = [1]uintptr{purego.NewCallback(func(uintptr, uintptr, uint32) {})}
var feedbackListener = [3]uintptr{
	purego.NewCallback(func(uintptr, uintptr, uintptr) {}),
	purego.NewCallback(onFeedback),
	purego.NewCallback(onFeedback),
}

func onFeedback(id, cb uintptr) { onTickDone(id, cb, 0) }

func (t *waylandTicks) bindManager(manager uintptr) {
	if manager != 0 {
		t.manager = manager
		wl.proxyAddListener(manager, unsafe.Pointer(&clockListener[0]), 0)
	}
}

func (t *waylandTicks) listen(cb uintptr, listener *uintptr) bool {
	if cb == 0 {
		return false
	}
	t.callback.Store(cb)
	if wl.proxyAddListener(cb, unsafe.Pointer(listener), t.id) != 0 {
		t.cancel()
		return false
	}
	return true
}

func (t *waylandTicks) cancel() {
	if cb := t.callback.Swap(0); cb != 0 {
		wl.proxyDestroy(cb)
	}
}

func onTickDone(id, cb uintptr, _ uint32) {
	w := lookupWindow(id)
	if w != nil && w.displayClock.callback.CompareAndSwap(cb, 0) {
		wl.proxyDestroy(cb)
		w.displayClock.Fire()
	}
}
