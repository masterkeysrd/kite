//go:build darwin

package cocoa

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestWakeFlagCoalescesConcurrentCalls(t *testing.T) {
	var flag wakeFlag
	for range 3 {
		var workers sync.WaitGroup
		var posts atomic.Int32
		for range 100 {
			workers.Go(func() {
				if flag.set() {
					posts.Add(1)
				}
			})
		}
		workers.Wait()
		if n := posts.Load(); n != 1 {
			t.Fatalf("posted %d events for one wake, want 1", n)
		}
		flag.clear()
	}
}

func TestWakeFlagRemembersAWakeUntilCleared(t *testing.T) {
	var flag wakeFlag
	if !flag.set() {
		t.Fatal("first set did not post")
	}
	if flag.set() {
		t.Fatal("second set posted before the wait ended")
	}
	flag.clear()
	if !flag.set() {
		t.Fatal("set after clear did not post")
	}
}

func TestEventBufKeepsOrderAndTagsWindows(t *testing.T) {
	var buf eventBuf
	if !buf.empty() {
		t.Fatal("new buffer is not empty")
	}
	buf.send(1, &backend.RawFocusInEvent{})
	buf.send(2, &backend.RawFocusOutEvent{})
	buf.send(1, &backend.RawVisibilityEvent{Visible: true})
	got := buf.take(nil)
	want := []backend.WindowID{1, 2, 1}
	if len(got) != len(want) {
		t.Fatalf("took %d events, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].Window != id {
			t.Fatalf("event %d belongs to window %d, want %d", i, got[i].Window, id)
		}
	}
	if !buf.empty() || len(buf.take(nil)) != 0 {
		t.Fatal("buffer kept events after take")
	}
}

func TestEventBufIsSafeFromManyGoroutines(t *testing.T) {
	var buf eventBuf
	var workers sync.WaitGroup
	for range 50 {
		workers.Go(func() {
			for range 20 {
				buf.send(1, &backend.RawFocusInEvent{})
			}
		})
	}
	workers.Wait()
	if n := len(buf.take(nil)); n != 1000 {
		t.Fatalf("took %d events, want 1000", n)
	}
}

func TestDeliverModalHandsPendingEventsToTheHook(t *testing.T) {
	tests := []struct {
		name     string
		hook     bool
		pending  int
		wantSeen int
		wantLeft int
	}{
		{"no hook keeps the events", false, 2, 0, 2},
		{"a hook gets the pending events", true, 2, 2, 0},
		{"nothing pending does not call the hook", true, 0, 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{}
			seen := 0
			calls := 0
			if tc.hook {
				app.SetModalDelivery(func(evs []backend.Event) {
					calls++
					seen += len(evs)
				})
			}
			for range tc.pending {
				app.events.send(1, &backend.RawFocusInEvent{})
			}
			app.deliverModal()
			if seen != tc.wantSeen {
				t.Fatalf("hook saw %d events, want %d", seen, tc.wantSeen)
			}
			if tc.pending == 0 && calls != 0 {
				t.Fatalf("hook called %d times with nothing pending", calls)
			}
			if left := len(app.events.take(nil)); left != tc.wantLeft {
				t.Fatalf("%d events left, want %d", left, tc.wantLeft)
			}
		})
	}
}
