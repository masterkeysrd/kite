package cocoa

import (
	"strings"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
)

func FlipY(cocoaY, viewHeight float64) float32 {
	return float32(viewHeight - cocoaY)
}

// imeRectToAppKitView converts a Kite top-left logical caret rectangle into
// AppKit's bottom-left view coordinate system.
func imeRectToAppKitView(r geom.Rect, viewHeight float64) (x, y, w, h float64) {
	x = float64(r.Origin.X)
	w = float64(r.Size.Width)
	h = float64(r.Size.Height)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	y = viewHeight - float64(r.Origin.Y) - h
	return x, y, w, h
}

func backingPixels(points, scale float64) float64 {
	return points * scale
}

func scrollDelta(delta float64, precise bool) float32 {
	if precise {
		return float32(delta)
	}
	return float32(delta * 16)
}

func appearance(name string) event.ColorScheme {
	if strings.Contains(name, "Dark") {
		return event.ColorSchemeDark
	}
	return event.ColorSchemeLight
}

type wakeBatch struct {
	pending  atomic.Bool
	sleeping atomic.Bool
}

// request marks a frame wake pending and reports whether the main thread is
// currently sleeping in NextEvent and needs a synthetic NSEvent posted.
func (b *wakeBatch) request() bool {
	if !b.pending.CompareAndSwap(false, true) {
		return false
	}
	return b.sleeping.Load()
}

// beginSleep prepares to block in NextEvent. It returns true when the caller
// should block until an event arrives, or false when a wake is already pending.
func (b *wakeBatch) beginSleep() bool {
	if b.pending.Load() {
		return false
	}
	b.sleeping.Store(true)
	if b.pending.Load() {
		b.sleeping.Store(false)
		return false
	}
	return true
}

func (b *wakeBatch) endSleep() {
	b.sleeping.Store(false)
}

func (b *wakeBatch) consume() {
	b.pending.Store(false)
}
