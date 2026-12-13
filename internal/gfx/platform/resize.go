package platform

import (
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// ResizeTarget requests a frame without waiting for the window loop.
type ResizeTarget interface {
	ResizeFrame(backend.RawResizeEvent) <-chan struct{}
	EndResize(<-chan struct{})
}

// ResizePump services private presentation work on the window thread.
type ResizePump interface {
	Pending() <-chan struct{}
	PresentNext()
}

// ResizePeriod uses one display refresh, or 1/60 second without a rate.
func ResizePeriod(hz int) time.Duration {
	if hz <= 1 {
		hz = 60
	}
	return time.Second / time.Duration(hz)
}

// ResizeStep holds the native resize transaction for at most one refresh
// while waiting for a matching frame. Native calls already started finish.
func ResizeStep(target ResizeTarget, size backend.RawResizeEvent, hz int, pump ResizePump) {
	period := ResizePeriod(hz)
	deadline := time.Now().Add(period)
	timer := time.NewTimer(period)
	defer timer.Stop()
	done := target.ResizeFrame(size)
	defer target.EndResize(done)
	var pending <-chan struct{}
	if pump != nil {
		pending = pump.Pending()
	}
	// Keep the edge and frame together, but release a loop blocked in Open.
	// Event loop rules, exception 2: docs/architecture/index.md.
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return
		case <-timer.C:
			return
		case <-pending:
			if time.Now().Before(deadline) {
				pump.PresentNext()
				select {
				case <-done:
					return
				default:
				}
			}
		}
	}
}
