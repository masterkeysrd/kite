//go:build js && wasm

package web

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	app, err := OpenApp(backend.StartOptions{}, "")
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestAppPollEventsWaiting(t *testing.T) {
	tests := []struct {
		name    string
		until   func() time.Time
		wake    bool
		maxTime time.Duration
		minTime time.Duration
	}{
		{"zero until never waits", func() time.Time {
			return time.Time{}
		}, false, 50 * time.Millisecond, 0},
		{"past until returns at once", func() time.Time {
			return time.Now().Add(-time.Hour)
		}, false, 50 * time.Millisecond, 0},
		{"future until returns at the deadline", func() time.Time {
			return time.Now().Add(30 * time.Millisecond)
		}, false, 2 * time.Second, 25 * time.Millisecond},
		{"a remembered wake returns at once", func() time.Time {
			return time.Now().Add(time.Hour)
		}, true, 50 * time.Millisecond, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestApp(t)
			if tc.wake {
				app.Wake()
			}
			start := time.Now()
			got := app.PollEvents(tc.until(), nil)
			elapsed := time.Since(start)
			if len(got) != 0 {
				t.Fatalf("PollEvents returned %d events, want none", len(got))
			}
			if elapsed > tc.maxTime || elapsed < tc.minTime {
				t.Fatalf("PollEvents took %v, want between %v and %v",
					elapsed, tc.minTime, tc.maxTime)
			}
		})
	}
}

func TestAppPollEventsReturnsEventsInOrder(t *testing.T) {
	app := newTestApp(t)
	app.events.Send(1, &backend.RawFocusInEvent{})
	app.events.Send(2, &backend.RawFocusOutEvent{})
	app.events.Send(1, &backend.RawVisibilityEvent{Visible: true})
	got := app.PollEvents(time.Now().Add(time.Hour), nil)
	wantWindows := []backend.WindowID{1, 2, 1}
	if len(got) != len(wantWindows) {
		t.Fatalf("PollEvents returned %d events, want %d", len(got), len(wantWindows))
	}
	for i, id := range wantWindows {
		if got[i].Window != id {
			t.Fatalf("event %d belongs to window %d, want %d", i, got[i].Window, id)
		}
	}
	if again := app.PollEvents(time.Time{}, nil); len(again) != 0 {
		t.Fatalf("second PollEvents returned %d events, want none", len(again))
	}
}

func TestAppWakeCoalescesAndIsSafeFromManyGoroutines(t *testing.T) {
	app := newTestApp(t)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 20 {
				app.Wake()
			}
		})
	}
	wg.Wait()
	if n := len(app.events.signal); n != 1 {
		t.Fatalf("pending wake signals = %d, want 1", n)
	}
	app.PollEvents(time.Time{}, nil)
	if n := len(app.events.signal); n != 0 {
		t.Fatalf("pending wake signals after PollEvents = %d, want 0", n)
	}
}

func TestAppWakeDoesNothingAfterClose(t *testing.T) {
	app := newTestApp(t)
	app.Close()
	app.Wake()
	if n := len(app.events.signal); n != 0 {
		t.Fatalf("pending wake signals after Close = %d, want 0", n)
	}
}

func TestAppWakeEndsAWaitingPollEvents(t *testing.T) {
	app := newTestApp(t)
	done := make(chan struct{})
	go func() {
		app.PollEvents(time.Now().Add(time.Hour), nil)
		close(done)
	}()
	timeout := time.After(5 * time.Second)
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			app.Wake()
		case <-timeout:
			t.Fatal("Wake did not end PollEvents")
		}
	}
}
