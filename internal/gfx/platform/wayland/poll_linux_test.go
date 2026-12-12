//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/linux/wake"
)

const (
	pollSlack   = 5 * time.Second
	pollTimeout = 80 * time.Millisecond
)

func newPollApp(t *testing.T) *App {
	t.Helper()
	waker, err := wake.NewWaker()
	if err != nil {
		t.Skipf("eventfd unavailable: %v", err)
	}
	a := &App{waker: waker, started: true}
	t.Cleanup(a.Close)
	return a
}

func timedPoll(a *App, until time.Time) time.Duration {
	start := time.Now()
	a.PollEvents(until, nil)
	return time.Since(start)
}

func TestWakeBeforePollReturnsAtOnce(t *testing.T) {
	a := newPollApp(t)
	a.Wake()
	if !a.waker.Pending() {
		t.Fatal("Wake did not record a pending wake")
	}
	if took := timedPoll(a, time.Now().Add(time.Hour)); took > pollSlack {
		t.Errorf("PollEvents after a remembered wake took %v, want an immediate return", took)
	}
	if a.waker.Pending() {
		t.Error("PollEvents left the wake pending")
	}
}

func TestWakesCoalesceIntoOne(t *testing.T) {
	a := newPollApp(t)
	for range 5 {
		a.Wake()
	}
	if took := timedPoll(a, time.Now().Add(time.Hour)); took > pollSlack {
		t.Fatalf("first PollEvents took %v, want an immediate return", took)
	}
	if took := timedPoll(a, time.Now().Add(pollTimeout)); took < pollTimeout/2 {
		t.Errorf("second PollEvents returned after %v: repeated wakes did not coalesce", took)
	}
}

func TestWakeFromAnotherGoroutineEndsTheWait(t *testing.T) {
	a := newPollApp(t)
	go func() {
		time.Sleep(20 * time.Millisecond)
		a.Wake()
	}()
	if took := timedPoll(a, time.Now().Add(time.Hour)); took > pollSlack {
		t.Errorf("PollEvents took %v after a concurrent Wake, want it to end early", took)
	}
}

func TestPollWaitsUntilTheDeadline(t *testing.T) {
	a := newPollApp(t)
	if took := timedPoll(a, time.Now().Add(pollTimeout)); took < pollTimeout/2 {
		t.Errorf("PollEvents returned after %v, want about %v", took, pollTimeout)
	}
}

func TestPollWithZeroUntilDoesNotWait(t *testing.T) {
	a := newPollApp(t)
	if took := timedPoll(a, time.Time{}); took > pollSlack {
		t.Errorf("PollEvents with the zero until took %v", took)
	}
}

func TestPollReturnsQueuedEventsAtOnce(t *testing.T) {
	a := newPollApp(t)
	a.events.send(&backend.RawQuitRequestEvent{})
	start := time.Now()
	got := a.PollEvents(time.Now().Add(time.Hour), nil)
	if took := time.Since(start); took > pollSlack {
		t.Errorf("PollEvents with queued events took %v", took)
	}
	if len(got) != 1 {
		t.Fatalf("PollEvents = %+v, want the queued quit request", got)
	}
	if _, ok := got[0].(*backend.RawQuitRequestEvent); !ok {
		t.Errorf("PollEvents returned %T, want a quit request", got[0])
	}
}

func TestWakeAndPollAfterCloseDoNothing(t *testing.T) {
	a := newPollApp(t)
	a.Close()
	a.Wake()
	if a.waker.Pending() {
		t.Error("Wake after Close recorded a pending wake")
	}
	buf := []backend.RawEvent{&backend.RawDisplayLostEvent{}}
	start := time.Now()
	got := a.PollEvents(time.Now().Add(time.Hour), buf)
	if took := time.Since(start); took > pollSlack {
		t.Errorf("PollEvents after Close took %v, want an immediate return", took)
	}
	if len(got) != 1 || got[0] != buf[0] {
		t.Errorf("PollEvents after Close = %+v, want the buffer back", got)
	}
}
