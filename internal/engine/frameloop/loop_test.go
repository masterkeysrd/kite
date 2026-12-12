package frameloop

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/internal/trace"
)

type delegatedPort struct {
	dirty  bool
	events []string
}

var _ FrameRunner = (*delegatedPort)(nil)

func (p *delegatedPort) NeedsFrame() bool { return p.dirty }

func (p *delegatedPort) Render(*trace.Tracer) error {
	p.events = append(p.events, "commit")
	p.dirty = false
	return nil
}

type taskQueue struct{ macro, micro func() }

var _ Scheduler = (*taskQueue)(nil)

func (q *taskQueue) DrainMacrotasks(_ int) {
	if q.macro != nil {
		q.macro()
		q.macro = nil
	}
}

func (q *taskQueue) DrainMicrotasks() {
	if q.micro != nil {
		q.micro()
		q.micro = nil
	}
}

type frameClock struct{ now time.Time }

func (c frameClock) Now() time.Time { return c.now }

func TestFrameLoopDrivesDelegatedPort(t *testing.T) {
	port := &delegatedPort{}
	queue := &taskQueue{}
	clock := frameClock{now: time.Unix(10, 0)}
	requested := false
	loop := FrameLoop{
		Runner:    port,
		Scheduler: queue,
		Clock:     clock,
		Requested: func() bool { return requested },
		AfterFrame: func() {
			port.events = append(port.events, "after")
			requested = false
		},
	}
	queue.macro = func() {
		port.events = append(port.events, "macro")
		queue.micro = func() {
			port.events = append(port.events, "micro")
			port.dirty = true
		}
	}
	checkFrame := func(want ...string) {
		t.Helper()
		port.events = nil
		if err := loop.Frame(nil); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(port.events, want) {
			t.Fatalf("frame events = %v, want %v", port.events, want)
		}
	}
	checkFrame("macro", "micro", "commit", "after")
	checkFrame()
	loop.RequestAnimationFrame(func(now time.Time) {
		if now != clock.now {
			t.Errorf("RAF time = %v, want %v", now, clock.now)
		}
		port.events = append(port.events, "raf")
	})
	checkFrame("raf", "commit", "after")
	requested = true
	checkFrame("commit", "after")
	checkFrame()
}

type benchRunner struct{ dirty bool }

func (r *benchRunner) NeedsFrame() bool { return r.dirty }
func (r *benchRunner) Render(*trace.Tracer) error {
	r.dirty = false
	return nil
}

type benchScheduler struct{}

func (benchScheduler) DrainMacrotasks(int) {}
func (benchScheduler) DrainMicrotasks()    {}

func BenchmarkFrameLoop_Idle(b *testing.B) {
	loop := FrameLoop{
		Runner:     &benchRunner{},
		Scheduler:  benchScheduler{},
		Clock:      frameClock{now: time.Unix(10, 0)},
		Requested:  func() bool { return false },
		AfterFrame: func() {},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = loop.Frame(nil)
	}
}

func BenchmarkFrameLoop_DirtyCommit(b *testing.B) {
	runner := &benchRunner{}
	loop := FrameLoop{
		Runner:     runner,
		Scheduler:  benchScheduler{},
		Clock:      frameClock{now: time.Unix(10, 0)},
		Requested:  func() bool { return false },
		AfterFrame: func() {},
	}
	b.ReportAllocs()
	for b.Loop() {
		runner.dirty = true
		_ = loop.Frame(nil)
	}
}

func BenchmarkFrameLoop_RAF(b *testing.B) {
	loop := FrameLoop{
		Runner:     &benchRunner{},
		Scheduler:  benchScheduler{},
		Clock:      frameClock{now: time.Unix(10, 0)},
		Requested:  func() bool { return false },
		AfterFrame: func() {},
	}
	var ticks int
	cb := func(time.Time) { ticks++ }
	b.ReportAllocs()
	for b.Loop() {
		loop.RequestAnimationFrame(cb)
		_ = loop.Frame(nil)
	}
	_ = ticks
}

func TestFrameLoopReleasesCancelledCallbacks(t *testing.T) {
	var loop FrameLoop
	cancel := loop.RequestAnimationFrame(func(time.Time) {})
	cancelled := loop.rafCallbacks[0]
	cancel()
	if cancelled.fn.Load() != nil {
		t.Fatal("cancel retained the animation callback")
	}
	loop.RequestAnimationFrame(func(time.Time) {})
	pending := loop.rafCallbacks[1]
	loop.ClearRAF()
	if pending.fn.Load() != nil || loop.HasPendingRAF() {
		t.Fatal("clearing the queue retained a callback")
	}
}
