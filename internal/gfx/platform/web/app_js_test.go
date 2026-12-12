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
	app.events.Send(&backend.RawTraySupportEvent{Supported: true})
	app.events.Send(&backend.RawQuitRequestEvent{})
	app.events.Send(&backend.RawDisplayLostEvent{})
	got := app.PollEvents(time.Now().Add(time.Hour), nil)
	if len(got) != 3 {
		t.Fatalf("PollEvents returned %d events, want 3", len(got))
	}
	if _, ok := got[0].(*backend.RawTraySupportEvent); !ok {
		t.Fatalf("event 0 is %T, want a tray support event", got[0])
	}
	if _, ok := got[2].(*backend.RawDisplayLostEvent); !ok {
		t.Fatalf("event 2 is %T, want a display loss", got[2])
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
