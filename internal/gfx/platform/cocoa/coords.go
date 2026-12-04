package cocoa

import (
	"strings"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
)

func FlipY(cocoaY, viewHeight float64) float32 {
	return float32(viewHeight - cocoaY)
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
	pending atomic.Bool
}

func (b *wakeBatch) request() bool {
	return b.pending.CompareAndSwap(false, true)
}

func (b *wakeBatch) consume() {
	b.pending.Store(false)
}
