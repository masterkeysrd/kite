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

func TestEventBufKeepsOrder(t *testing.T) {
	var buf eventBuf
	if !buf.empty() {
		t.Fatal("new buffer is not empty")
	}
	buf.send(&backend.RawQuitRequestEvent{})
	buf.send(&backend.RawTraySupportEvent{Supported: true})
	buf.send(&backend.RawDisplayLostEvent{})
	got := buf.take(nil)
	if len(got) != 3 {
		t.Fatalf("took %d events, want 3", len(got))
	}
	if _, ok := got[0].(*backend.RawQuitRequestEvent); !ok {
		t.Fatalf("event 0 is %T, want a quit request", got[0])
	}
	if _, ok := got[2].(*backend.RawDisplayLostEvent); !ok {
		t.Fatalf("event 2 is %T, want a display loss", got[2])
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
				buf.send(&backend.RawQuitRequestEvent{})
			}
		})
	}
	workers.Wait()
	if n := len(buf.take(nil)); n != 1000 {
		t.Fatalf("took %d events, want 1000", n)
	}
}

// testInbox records the events posted to a window.
type testInbox struct {
	mu  sync.Mutex
	got []backend.RawEvent
}

func (i *testInbox) Post(raw backend.RawEvent) {
	i.mu.Lock()
	i.got = append(i.got, raw)
	i.mu.Unlock()
}

func (i *testInbox) take() []backend.RawEvent {
	i.mu.Lock()
	defer i.mu.Unlock()
	out := i.got
	i.got = nil
	return out
}

func (a *App) createWindow(opts backend.WindowOptions) (*Window, error) {
	return a.CreateWindow(opts, nil)
}

func TestWindowEmitPostsToItsInbox(t *testing.T) {
	tests := []struct {
		name string
		in   *testInbox
		want int
	}{
		{"an inbox receives the event", &testInbox{}, 1},
		{"no inbox drops the event", nil, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := &Window{}
			if tc.in != nil {
				w.in = tc.in
			}
			w.emit(&backend.RawFocusEvent{Focused: true})
			if tc.in == nil {
				return
			}
			if got := len(tc.in.take()); got != tc.want {
				t.Fatalf("inbox got %d events, want %d", got, tc.want)
			}
		})
	}
}
