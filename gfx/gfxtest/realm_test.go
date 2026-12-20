package gfxtest_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func TestTimeoutSignalTask(t *testing.T) {
	win := gfxtest.NewWindow(t, gfxtest.WindowConfig{Start: time.Unix(100, 0)})
	host := win.Document().Host()
	timeout := host.TimeoutSignal(time.Second)
	combined := host.AnySignal(host.NewAbortController().Signal(), timeout)
	order := ""
	combined.AddEventListener("abort", func(e dom.Event) {
		if !scheduler.IsTask(e.Context()) || !e.IsTrusted() || e.Target() != combined {
			t.Error("wrong timeout dispatch state")
		}
		host.Document().Body().SetID("expired")
		scheduler.FromContext(e.Context()).QueueMicrotask(func() { order += "micro" })
	})
	combined.AddEventListener("abort", func(dom.Event) { order += "last" })

	win.Driver.Advance(time.Second - time.Nanosecond)
	win.Flush()
	if timeout.Aborted() || combined.Aborted() {
		t.Fatal("early timeout")
	}
	win.Driver.Advance(time.Nanosecond)
	if !win.StepFrame() {
		t.Fatal("due timeout did not trigger a turn")
	}
	if combined.Reason() != dom.TimeoutError || order != "microlast" {
		t.Fatalf("reason = %v, order = %q", combined.Reason(), order)
	}
	if host.Document().Body().ID() != "expired" {
		t.Error("DOM mutation missing")
	}
}
