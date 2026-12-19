package runtime

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
)

// FrameSettled checks the manually driven frame on the test goroutine.
// The next animation sample belongs to the next manual clock step.
func FrameSettled(w *Window) bool {
	loop := Loop(w)
	if w.painter.HasActiveAnimation || loop.HasPendingRAF() {
		return loop.FrameClean()
	}
	return loop.Idle()
}

// TrackBackgrounds enables test-only paint tracking during window setup.
func TrackBackgrounds(w *Window) { w.painter.TrackBackgrounds() }

// Background reads the last painted fill on the owning document loop.
func Background(w *Window, el dom.Element) backend.Color {
	return w.painter.Background(w.pipeline.RenderObject(el))
}

// LoopObserver connects a headless application to passive loop notifications.
type LoopObserver struct {
	// Pump tracks work scheduled for the backend thread.
	Pump *engine.Activity
	// Callbacks tracks the app callback queue.
	Callbacks *engine.Activity
	DocumentObserver
}

// DocumentObserver receives lifecycle notifications on the backend thread.
// Implementations must never wait for another loop.
type DocumentObserver interface {
	// ManagedMenu records a menu snapshot on its owning document loop.
	ManagedMenu(*Window, menu.Menu, geom.Point)
	// Started registers a window, panel or popup before its first turn.
	Started(backend.WindowID, *Window) *engine.Activity
	// Stopped releases the resource after its final turn.
	Stopped(backend.WindowID)
}
