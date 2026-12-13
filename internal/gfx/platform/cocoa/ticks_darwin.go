package cocoa

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

var (
	refreshSelector = objc.RegisterName("kiteRefresh:")
	updateSelector  = objc.RegisterName("kiteUpdateClock:")
	videoLinks      sync.Map
	videoCallback   = purego.NewCallback(videoTick)
)

type displayClock struct {
	platform.Demand
	ca      objc.ID
	cv      uintptr
	video   videoLib
	running bool
	pending atomic.Bool
}

var _ platform.Clock = (*displayClock)(nil)

func videoTick(link uintptr) int32 {
	if value, ok := videoLinks.Load(link); ok {
		value.(*displayClock).Fire()
	}
	return 0
}

// DisplayTicks installs a view display link or a Core Video display link.
func (w *Window) DisplayTicks(target platform.TickTarget) platform.TickSource {
	t := &w.displayClock
	t.Bind(target)
	if w.view.SupportsSelector(appkit.DisplayLinkSelector) {
		t.ca = w.view.DisplayLink(w.view.ID(), refreshSelector)
	}
	if t.ca != 0 {
		foundation.Send1(t.ca, appkit.PauseLinkSelector, 1)
		loop := foundation.Send0(appkit.RunLoopClass, appkit.MainRunLoopSelector)
		mode := appkit.CommonRunLoopModes()
		foundation.Send2(t.ca, appkit.AddLinkSelector, uintptr(loop), uintptr(mode))
	} else if t.video.load() == nil && t.video.create(&t.cv) == 0 {
		videoLinks.Store(t.cv, t)
		t.video.callback(t.cv, videoCallback, 0)
	}
	t.Start(t)
	return t
}

func (t *displayClock) UpdateTicks() {
	if !t.pending.Swap(true) {
		foundation.Send3(presents.target, postSelector, uintptr(updateSelector), 0, 0)
	}
}

func updateClocks(objc.ID, objc.SEL, objc.ID) {
	for _, w := range windows {
		if w.displayClock.pending.Swap(false) {
			w.updateClock()
		}
	}
}

func (w *Window) updateClock() {
	t := &w.displayClock
	const visible = 1 << 1
	run := t.Active() && !w.closed.Load() && w.native.OcclusionState()&visible != 0
	if run == t.running {
		return
	}
	t.running = run
	if t.ca != 0 {
		paused := uintptr(1)
		if run {
			paused = 0
		}
		foundation.Send1(t.ca, appkit.PauseLinkSelector, paused)
	} else if t.cv != 0 {
		if run {
			t.video.start(t.cv)
		} else {
			t.video.stop(t.cv)
		}
	}
}

func (t *displayClock) close() {
	t.Stop()
	if t.ca != 0 {
		foundation.Send0(t.ca, appkit.InvalidateLinkSelector)
		t.ca = 0
	}
	if t.cv != 0 {
		videoLinks.Delete(t.cv)
		if t.running {
			t.video.stop(t.cv)
		}
		t.video.release(t.cv)
		t.cv = 0
	}
}
