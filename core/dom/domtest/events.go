package domtest

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
)

// EventAssertion observes an event during one action.
type EventAssertion struct {
	tb     testing.TB
	target event.EventTarget
	kind   event.EventType
}

// ExpectEvent scopes an event expectation to a target.
func ExpectEvent(tb testing.TB, target event.EventTarget, kind event.EventType) *EventAssertion {
	tb.Helper()
	if target == nil {
		tb.Fatalf("missing target for %q", kind)
	}
	return &EventAssertion{tb, target, kind}
}

// ToFireWhen checks for at least one occurrence before action returns.
func (a *EventAssertion) ToFireWhen(action func()) {
	a.tb.Helper()
	spy, cancel := a.listen()
	defer cancel()
	action()
	spy.AssertFired(a.kind)
}

// EventSpy records events until test cleanup.
type EventSpy struct {
	tb     testing.TB
	mu     sync.Mutex
	events []event.Event
}

func (a *EventAssertion) listen() (*EventSpy, func()) {
	s := &EventSpy{tb: a.tb}
	sub := a.target.AddEventListener(a.kind, func(e event.Event) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.events = append(s.events, e)
	})
	return s, func() {
		if sub != nil {
			sub.Cancel()
		}
	}
}

// SpyEvents starts recording events on target.
func SpyEvents(tb testing.TB, target event.EventTarget, kind event.EventType) *EventSpy {
	tb.Helper()
	spy, cancel := ExpectEvent(tb, target, kind).listen()
	tb.Cleanup(cancel)
	return spy
}

// Count returns the number of events captured so far.
func (s *EventSpy) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.events)
}

// Events returns a snapshot in delivery order.
func (s *EventSpy) Events() []event.Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

// AssertFired checks for at least one occurrence.
func (s *EventSpy) AssertFired(msgs ...any) *EventSpy {
	s.tb.Helper()
	if s.Count() == 0 {
		s.tb.Errorf("expected event to fire%s", suffix(msgs))
	}
	return s
}

// AssertFiredCount checks the exact number of occurrences.
func (s *EventSpy) AssertFiredCount(want int, msgs ...any) *EventSpy {
	s.tb.Helper()
	if got := s.Count(); got != want {
		s.tb.Errorf("event count = %d, want %d%s", got, want, suffix(msgs))
	}
	return s
}

// Eventually checks immediately, every 10 ms by default, and at timeout.
func Eventually(
	tb testing.TB,
	predicate func() bool,
	timeout time.Duration,
	poll ...time.Duration,
) {
	tb.Helper()
	interval := 10 * time.Millisecond
	if len(poll) > 0 && poll[0] > 0 {
		interval = poll[0]
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for !predicate() {
		select {
		case <-deadline.C:
			if !predicate() {
				tb.Errorf("condition not met within %v", timeout)
			}
			return
		case <-tick.C:
		}
	}
}
