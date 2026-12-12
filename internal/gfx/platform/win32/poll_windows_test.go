//go:build windows

package win32

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	pollSlack   = 5 * time.Second
	pollTimeout = 80 * time.Millisecond
)

func TestWaitMilliseconds(t *testing.T) {
	tests := []struct {
		name  string
		until time.Time
		check func(int64) bool
		want  string
	}{
		{"zero until never waits", time.Time{}, func(ms int64) bool { return ms == 0 }, "0"},
		{
			"a past deadline never waits",
			time.Now().Add(-time.Second),
			func(ms int64) bool { return ms == 0 },
			"0",
		},
		{
			"a near deadline rounds up",
			time.Now().Add(1500 * time.Microsecond),
			func(ms int64) bool { return ms >= 1 && ms <= 2 },
			"1 or 2",
		},
		{
			"a far deadline is capped",
			time.Now().Add(1000 * time.Hour),
			func(ms int64) bool { return ms == maxWaitMilliseconds },
			"maxWaitMilliseconds",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := waitMilliseconds(tc.until); !tc.check(got) {
				t.Errorf("waitMilliseconds = %d, want %s", got, tc.want)
			}
		})
	}
}

func TestWakeDoesNothingWithoutAMessageWindow(t *testing.T) {
	a := &App{}
	a.Wake()
	if a.wakePending.Load() {
		t.Error("Wake without a message-only window set the pending flag")
	}
}

func TestWakeAfterCloseDoesNothing(t *testing.T) {
	a := &App{appHwnd: 1}
	a.quit.Store(true)
	a.Wake()
	if a.wakePending.Load() {
		t.Error("Wake after Close set the pending flag")
	}
}

func TestWakeMessageClearsThePendingFlag(t *testing.T) {
	a := &App{appHwnd: 1}
	a.wakePending.Store(true)
	a.handleMessage(a.appHwnd, wmKiteWake, 0, 0)
	if a.wakePending.Load() {
		t.Error("the wake message left the pending flag set")
	}
}

func openPollApp(t *testing.T) *App {
	t.Helper()
	a, err := OpenApp(backend.StartOptions{})
	if err != nil {
		t.Skipf("cannot open a message-only window: %v", err)
	}
	t.Cleanup(a.Close)
	return a
}

func timedPoll(a *App, until time.Time) time.Duration {
	start := time.Now()
	a.PollEvents(until, nil)
	return time.Since(start)
}

func TestWakesCoalesceAndPollClearsTheFlag(t *testing.T) {
	a := openPollApp(t)
	for range 5 {
		a.Wake()
	}
	if !a.wakePending.Load() {
		t.Fatal("Wake did not set the pending flag")
	}
	if took := timedPoll(a, time.Now().Add(time.Hour)); took > pollSlack {
		t.Fatalf("PollEvents after a remembered wake took %v, want an immediate return", took)
	}
	if a.wakePending.Load() {
		t.Error("PollEvents left the pending flag set")
	}
	if took := timedPoll(a, time.Now().Add(pollTimeout)); took < pollTimeout/2 {
		t.Errorf("second PollEvents returned after %v: repeated wakes did not coalesce", took)
	}
}

func TestWakeFromAnotherGoroutineEndsTheWait(t *testing.T) {
	a := openPollApp(t)
	go func() {
		time.Sleep(20 * time.Millisecond)
		a.Wake()
	}()
	if took := timedPoll(a, time.Now().Add(time.Hour)); took > pollSlack {
		t.Errorf("PollEvents took %v after a concurrent Wake, want it to end early", took)
	}
}

func TestPollWaitsUntilTheDeadline(t *testing.T) {
	a := openPollApp(t)
	if took := timedPoll(a, time.Now().Add(pollTimeout)); took < pollTimeout/2 {
		t.Errorf("PollEvents returned after %v, want about %v", took, pollTimeout)
	}
}

func TestPollWithZeroUntilDoesNotWait(t *testing.T) {
	a := openPollApp(t)
	if took := timedPoll(a, time.Time{}); took > pollSlack {
		t.Errorf("PollEvents with the zero until took %v", took)
	}
}

func TestPollReturnsQueuedEventsAtOnce(t *testing.T) {
	a := openPollApp(t)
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
	a := openPollApp(t)
	a.Close()
	a.Wake()
	if a.wakePending.Load() {
		t.Error("Wake after Close set the pending flag")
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
