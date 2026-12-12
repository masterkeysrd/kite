//go:build js && wasm

package web

import (
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// eventSink collects the app events the browser produces until the app takes
// them in PollEvents. Window events go to the window's inbox instead. Send and
// wake never block.
type eventSink struct {
	mu      sync.Mutex
	pending []backend.RawEvent
	signal  chan struct{}
}

func newEventSink() *eventSink {
	return &eventSink{signal: make(chan struct{}, 1)}
}

// Send queues raw and wakes a waiting PollEvents.
func (s *eventSink) Send(raw backend.RawEvent) {
	s.mu.Lock()
	s.pending = append(s.pending, raw)
	s.mu.Unlock()
	s.wake()
}

// wake makes a waiting or the next PollEvents return. Repeated calls coalesce
// into the one signal the 1-buffered channel holds.
func (s *eventSink) wake() {
	select {
	case s.signal <- struct{}{}:
	default:
	}
}

func (s *eventSink) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending) == 0
}

func (s *eventSink) clearWake() {
	select {
	case <-s.signal:
	default:
	}
}

// take appends the queued events to buf and empties the queue.
func (s *eventSink) take(buf []backend.RawEvent) []backend.RawEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	buf = append(buf, s.pending...)
	clear(s.pending)
	s.pending = s.pending[:0]
	return buf
}
