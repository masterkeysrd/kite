//go:build linux

package wayland

import (
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// eventBuf holds the app events (display loss, tray support) the Wayland
// handlers translated until the app takes them in PollEvents. Window events go
// to the window's inbox instead.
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
