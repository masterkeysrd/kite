package termtest_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTimeoutSignalTask(t *testing.T) {
	clock := termtest.NewClock(time.Unix(100, 0))
	env := termtest.New(t, termtest.Config{Clock: clock})
	host := env.Document().Host()
	target := host.NewEventTarget()
	signal := host.TimeoutSignal(time.Second)
	order := ""
	target.AddEventListener("probe", func(e dom.Event) {
		if !scheduler.IsTask(e.Context()) || e.IsTrusted() || e.Target() != target {
			t.Error("wrong standalone dispatch state")
		}
		order += "target"
	})
	target.AddEventListener("probe", func(dom.Event) {
		t.Error("aborted listener ran")
	}, dom.WithSignal(signal))
	signal.AddEventListener("abort", func(e dom.Event) {
		if !scheduler.IsTask(e.Context()) || !e.IsTrusted() || e.Target() != signal {
			t.Error("wrong timeout dispatch state")
		}
		host.Document().Body().SetID("expired")
		target.DispatchEvent(event.New("probe", event.Init{}))
		scheduler.FromContext(e.Context()).QueueMicrotask(func() { order += "micro" })
	})
	signal.AddEventListener("abort", func(dom.Event) { order += "last" })

	clock.Advance(time.Second - time.Nanosecond)
	env.Flush()
	if signal.Aborted() {
		t.Fatal("early timeout")
	}
	clock.Advance(time.Nanosecond)
	env.Flush()
	if signal.Reason() != dom.TimeoutError || order != "targetmicrolast" {
		t.Fatalf("reason = %v, order = %q", signal.Reason(), order)
	}
	if host.Document().Body().ID() != "expired" {
		t.Error("DOM mutation missing")
	}
}
