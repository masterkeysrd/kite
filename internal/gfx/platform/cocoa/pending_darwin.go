//go:build darwin

package cocoa

import (
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// eventBuf holds the app events (quit requests) the AppKit callbacks
// translated until the app takes them in PollEvents. Window events go to the
// window's inbox instead.
type eventBuf struct {
	mu      sync.Mutex
	pending []backend.RawEvent
}

func (b *eventBuf) send(raw backend.RawEvent) {
	b.mu.Lock()
	b.pending = append(b.pending, raw)
	b.mu.Unlock()
}

func (b *eventBuf) empty() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pending) == 0
}

// take appends the pending events to dst and empties the buffer.
func (b *eventBuf) take(dst []backend.RawEvent) []backend.RawEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	dst = append(dst, b.pending...)
	clear(b.pending)
	b.pending = b.pending[:0]
	return dst
}

// wakeFlag coalesces wake requests: only the call that sets it posts the
// native event, and PollEvents clears it when its wait ends.
type wakeFlag struct{ pending atomic.Bool }

func (f *wakeFlag) set() bool { return f.pending.CompareAndSwap(false, true) }

func (f *wakeFlag) clear() { f.pending.Store(false) }
