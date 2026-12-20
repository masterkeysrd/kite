package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestSignalRemoval(t *testing.T) {
	host := new(testHost)
	for _, tc := range []struct {
		name string
		new  func() dom.EventTarget
	}{
		{name: "tree storage", new: func() dom.EventTarget { return new(Target) }},
		{name: "standalone", new: host.NewEventTarget},
		{name: "signal", new: func() dom.EventTarget { return host.NewAbortController().Signal() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := host.NewAbortController()
			target := tc.new()
			calls := 0
			fn := func(dom.Event) { calls++ }
			option := dom.WithSignal(c.Signal())
			target.AddEventListener("sample", fn, option)
			target.DispatchEvent(testEvent("sample"))
			if calls != 1 {
				t.Fatal("live registration did not run")
			}

			c.Signal().AddEventListener("abort", func(e dom.Event) {
				e.StopPropagation()
				target.DispatchEvent(testEvent("sample"))
			})
			abort := func(dom.Event) { c.Abort() }
			target.AddEventListener("sample", abort, dom.Capture(), dom.Once())
			target.DispatchEvent(testEvent("sample"))
			sub := target.AddEventListener("sample", fn, option)
			target.DispatchEvent(testEvent("sample"))
			sub.Cancel()
			if calls != 1 {
				t.Errorf("aborted registration ran %d extra times", calls-1)
			}
		})
	}
}

func TestConcurrentReasonRead(t *testing.T) {
	host := new(testHost)
	controller := host.NewAbortController()
	s := controller.Signal()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 64 {
			if s.Aborted() && s.Reason() != dom.AbortError {
				t.Error("inconsistent abort state")
			}
		}
	}()
	controller.Abort()
	<-done
}

func TestStandaloneDelivery(t *testing.T) {
	host := new(testHost)
	for _, stop := range []bool{true, false} {
		target := host.NewEventTarget()
		e := testEvent("sample")
		order := ""
		target.AddEventListener("sample", func(ev dom.Event) {
			order += "normal"
			ev.PreventDefault()
		})
		target.AddEventListener("sample", func(ev dom.Event) {
			order += "capture"
			if target.DispatchEvent(ev) || len(ev.ComposedPath()) != 1 || ev.IsTrusted() {
				t.Error("invalid standalone dispatch state")
			}
			if ev != e || ev.Target() != target || ev.CurrentTarget() != target {
				t.Error("event or target identity changed")
			}
			ev.PreventDefault()
			if ev.DefaultPrevented() || ev.Phase() != dom.PhaseTarget {
				t.Error("incorrect passive delivery")
			}
			if stop {
				ev.StopImmediatePropagation()
			} else {
				ev.StopPropagation()
			}
		}, dom.Capture(), dom.Passive())

		want := "capturenormal"
		if stop {
			want = "capture"
		}
		if allowed := target.DispatchEvent(e); allowed != stop || order != want {
			t.Errorf("stop = %v, order = %q, allowed = %v", stop, order, allowed)
		}
		if e.CurrentTarget() != nil || e.Phase() != dom.PhaseNone || e.Target() != target {
			t.Error("wrong state after dispatch")
		}
	}
}
