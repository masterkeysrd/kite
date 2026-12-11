//go:build windows

package win32

import (
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// eventBuf holds the events the window procedures translated until the app
// takes them in PollEvents.
type eventBuf struct {
	mu      sync.Mutex
	pending []backend.Event
}

func (b *eventBuf) send(id backend.WindowID, raw backend.RawEvent) {
	b.mu.Lock()
	b.pending = append(b.pending, backend.Event{Window: id, Raw: raw})
	b.mu.Unlock()
}

func (b *eventBuf) empty() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pending) == 0
}

// take appends the pending events to dst and empties the buffer.
func (b *eventBuf) take(dst []backend.Event) []backend.Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	dst = append(dst, b.pending...)
	clear(b.pending)
	b.pending = b.pending[:0]
	return dst
}
