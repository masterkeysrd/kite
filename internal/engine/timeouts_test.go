package engine

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestLiveSignalDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make(chan struct{})
		loop := Loop[int]{
			Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
			Runner:    &delegatedPort{},
			Scheduler: &Scheduler{},
			Clock:     RealClock(),
			Driver:    testFrames{},
		}
		loop.SetDone(done)
		realm := internaldom.NewRealm(loop.AssertInTask, loop.DispatchState, loop.ScheduleTimeout)
		start := loop.Clock.Now()
		signal := realm.TimeoutSignal(time.Hour)
		signal.AddEventListener("abort", func(dom.Event) { close(done) })
		if err := loop.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if elapsed := loop.Clock.Now().Sub(start); elapsed != time.Hour {
			t.Fatalf("timeout elapsed = %v", elapsed)
		}
	})
}

func TestClearTimeouts(t *testing.T) {
	clock := new(frameClock)
	queue := new(Scheduler)
	loop := Loop[int]{
		Inbox:     NewInbox(func(int) InputKey { return InputKey{} }),
		Clock:     clock,
		Scheduler: queue,
	}
	realm := internaldom.NewRealm(loop.AssertInTask, loop.DispatchState, loop.ScheduleTimeout)
	pending := realm.TimeoutSignal(time.Second)
	queued := realm.TimeoutSignal(0)
	loop.queueTimeouts()
	if queue.PendingMacrotasks() != 1 || queued.Aborted() {
		t.Fatal("zero timeout did not queue exactly one asynchronous task")
	}

	loop.ClearTimeouts()
	clock.now = clock.now.Add(time.Second)
	current := realm.TimeoutSignal(0)
	loop.queueTimeouts()
	queue.drainMacrotasks(3, &loop)
	if pending.Aborted() || queued.Aborted() || current.Reason() != dom.TimeoutError {
		t.Fatal("timeout crossed session boundary or current timeout lost")
	}
}
