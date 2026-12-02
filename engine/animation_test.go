package engine

import (
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/backend/mock"
)

type testFakeClock struct{ now time.Time }

func (c *testFakeClock) Now() time.Time                       { return c.now }
func (c *testFakeClock) After(time.Duration) <-chan time.Time { return nil }

func TestRequestAnimationFrame(t *testing.T) {
	clk := &testFakeClock{}
	e := New(mock.New(30, 10), Options{Clock: clk})
	defer e.Stop()

	var calls []int
	var cancel func()

	e.RequestAnimationFrame(func(now time.Time) {
		if now != clk.now {
			t.Fatal(now)
		}
		clk.now = clk.now.Add(time.Second)
		calls = append(calls, 1)
		cancel()
		e.RequestAnimationFrame(func(time.Time) {
			calls = append(calls, 3)
		})
	})

	cancel = e.RequestAnimationFrame(func(time.Time) {
		t.Fatal("cancelled during frame")
	})

	e.RequestAnimationFrame(func(now time.Time) {
		if !now.IsZero() {
			t.Fatal("timestamps differ")
		}
		calls = append(calls, 2)
	})

	e.RequestAnimationFrame(func(time.Time) {
		t.Fatal("cancelled before frame")
	})()

	e.Frame()
	if !slices.Equal(calls, []int{1, 2}) || !e.hasPendingRAF() || !e.shouldRunFrame() {
		t.Fatal(calls)
	}

	e.Frame()
	if !slices.Equal(calls, []int{1, 2, 3}) || e.hasPendingRAF() || e.shouldRunFrame() {
		t.Fatal(calls)
	}

	e.RequestAnimationFrame(func(time.Time) {
		t.Fatal("ran after stop")
	})
	e.Stop()

	e.RequestAnimationFrame(func(time.Time) {})
	if e.hasPendingRAF() {
		t.Fatal("queue survived shutdown")
	}
}

func TestConcurrentFrameRequests(t *testing.T) {
	e := New(mock.New(30, 10), Options{})
	defer e.Stop()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				e.RequestAnimationFrame(func(time.Time) {})()
			}
		})
	}

	e.Frame()
	wg.Wait()
	e.Frame()
}

func TestFrameTween(t *testing.T) {
	clk := &testFakeClock{}
	e := New(mock.New(30, 10), Options{Clock: clk})
	defer e.Stop()

	var values []int
	tween := animation.Int(0, 100, time.Second, func(v int) {
		values = append(values, v)
	}).Ease(animation.Linear)

	p := animation.Play(e, tween)
	for range 3 {
		e.Frame()
		clk.now = clk.now.Add(time.Second / 2)
	}

	done := p.IsDone()
	if !done || !slices.Equal(values, []int{0, 50, 100}) || e.frameRequested.Load() || e.hasPendingRAF() {
		t.Fatal(values)
	}
}

func TestCancelledRAFSkipsFrameAndReleasesCallback(t *testing.T) {
	e := New(mock.New(30, 10), Options{})
	defer e.Stop()

	e.Frame()

	rendered := 0
	e.OnFrameRendered(func() { rendered++ })

	var sentinelPtr weak.Pointer[[64]byte]
	var cancel func()
	func() {
		payload := new([64]byte)
		sentinelPtr = weak.Make(payload)
		cancel = e.RequestAnimationFrame(func(time.Time) {
			_ = payload[0]
			t.Fatal("cancelled RAF callback ran")
		})
	}()

	if !e.hasPendingRAF() || !e.shouldRunFrame() {
		t.Fatal("expected pending RAF before cancel")
	}

	cancel()

	e.rafMu.Lock()
	entry := e.rafCallbacks[0]
	e.rafMu.Unlock()
	if entry.fn.Load() != nil {
		t.Fatal("cancelled RAF entry retained callback pointer")
	}
	if e.hasPendingRAF() {
		t.Fatal("cancelled RAF still reported pending")
	}
	if e.shouldRunFrame() {
		t.Fatal("cancelled RAF triggered extra frame wakeup")
	}

	e.Frame()
	if rendered != 0 {
		t.Fatalf("rendered = %d, want 0 after cancelling RAF", rendered)
	}

	for range 4 {
		runtime.GC()
		if sentinelPtr.Value() == nil {
			break
		}
	}
	if sentinelPtr.Value() != nil {
		t.Fatal("cancelled RAF closure was not released for GC")
	}

	// Verify Stop releases queued callbacks as well.
	e.RequestAnimationFrame(func(time.Time) {})
	e.rafMu.Lock()
	pending := e.rafCallbacks[0]
	e.rafMu.Unlock()
	e.Stop()

	if pending.fn.Load() != nil {
		t.Fatal("Stop did not clear pending RAF callback pointer")
	}
}
