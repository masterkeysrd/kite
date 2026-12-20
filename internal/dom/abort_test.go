package dom

import (
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestSignalConstructors(t *testing.T) {
	h := new(testHost)
	first := h.AbortedSignal(nil)
	other := h.AbortedSignal(dom.NetworkError)
	initial := h.AnySignal(nil, other, first)
	if first.Reason() != dom.AbortError || initial.Reason() != dom.NetworkError {
		t.Fatal("wrong initial abort reason")
	}
	if h.AnySignal(nil).Aborted() {
		t.Fatal("empty combination aborted")
	}

	timeout := h.TimeoutSignal(time.Minute)
	parent := h.NewAbortController()
	combined := h.AnySignal(nil, parent.Signal(), timeout)
	h.advance(time.Minute - time.Nanosecond)
	if combined.Aborted() || timeout.Aborted() {
		t.Fatal("timeout fired early")
	}

	calls := 0
	for _, signal := range []dom.AbortSignal{combined, timeout} {
		signal.AddEventListener("abort", func(e dom.Event) {
			calls++
			if !e.IsTrusted() || e.Cancelable() || e.Composed() || e.Bubbles() {
				t.Error("invalid timeout notification")
			}
			if e.Target() != signal || signal.Reason() != dom.TimeoutError {
				t.Error("wrong signal identity or reason")
			}
		})
	}
	h.advance(time.Nanosecond)
	if calls != 2 || len(parent.Signal().(*abortSignal).hooks) != 0 {
		t.Fatal("missing notifications or retained dependencies")
	}
}

func TestAbortOrder(t *testing.T) {
	c := new(testHost).NewAbortController()
	s := c.Signal()
	order := ""
	s.AddEventListener("abort", func(dom.Event) { order += "e" })
	onAbort(s, func() { order += "a" })
	remove := onAbort(s, func() { order += "b" })
	onAbort(s, func() { order += "c" })
	onAbort(s, func() { order += "d" })
	remove()
	c.Abort()
	if order != "acde" {
		t.Errorf("delivery order = %q", order)
	}
}

func TestAbortController(t *testing.T) {
	custom := errors.New("cancelled by caller")
	for _, tc := range []struct {
		name   string
		reason []error
		want   error
	}{
		{name: "omitted", want: dom.AbortError},
		{name: "nil", reason: []error{nil}, want: dom.AbortError},
		{name: "custom", reason: []error{custom}, want: custom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := new(testHost).NewAbortController()
			s := c.Signal()
			if s != c.Signal() || s.Aborted() || s.Reason() != nil || s.ThrowIfAborted() != nil {
				t.Fatal("invalid initial signal")
			}

			calls := 0
			s.AddEventListener("abort", func(e dom.Event) {
				calls++
				if e.Target() != s || e.CurrentTarget() != s || e.Phase() != dom.PhaseTarget {
					t.Error("wrong signal identity or phase")
				}
				e.PreventDefault()
				if e.Type() != "abort" || !e.IsTrusted() || e.Bubbles() || e.DefaultPrevented() {
					t.Error("wrong abort event flags")
				}
				if !s.Aborted() || s.Reason() != tc.want || len(s.(*abortSignal).hooks) != 0 {
					t.Error("abort delivery preceded cancellation")
				}
				c.Abort(dom.DataError)
				e.StopPropagation()
			})
			self := func(dom.Event) { t.Error("self-bound listener") }
			s.AddEventListener("abort", self, dom.WithSignal(s))
			c.Abort(tc.reason...)
			c.Abort(dom.SecurityError)
			if calls != 1 || s.ThrowIfAborted() != tc.want {
				t.Errorf("calls = %d, reason = %v", calls, s.Reason())
			}
		})
	}
}

func TestSignalHookLifetime(t *testing.T) {
	for _, mode := range []string{"early", "once", "before", "during"} {
		t.Run(mode, func(t *testing.T) {
			h := new(testHost)
			c := h.NewAbortController()
			s := c.Signal().(*abortSignal)
			target := h.NewEventTarget()
			if mode == "before" {
				c.Abort()
			}
			if mode == "during" {
				target.AddEventListener("abort", func(dom.Event) { c.Abort() }, dom.Capture())
			}

			calls := 0
			fn := func(dom.Event) { calls++ }
			sub := target.AddEventListener("abort", fn, dom.Once(), dom.WithSignal(s))
			if mode == "early" {
				dom.RemoveEventListener(sub)
			}
			if (mode == "before" || mode == "early") && len(s.hooks) != 0 {
				t.Fatal("inactive registration retained")
			}

			target.DispatchEvent(testEvent("abort"))
			target.DispatchEvent(testEvent("abort"))
			remaining := 0
			if mode == "during" {
				remaining = 1
			}
			if len(s.hooks) != 0 || len(storageOf(target).listeners["abort"]) != remaining {
				t.Fatal("listener or abort hook retained")
			}
			want := 0
			if mode == "once" {
				want = 1
			}
			if calls != want {
				t.Errorf("calls = %d, want %d", calls, want)
			}
			sub.Cancel()
		})
	}
}

func TestPassiveRestoration(t *testing.T) {
	var base BaseEvent
	var target Target
	target.AddEventListener("nested", func(dom.Event) {
		if base.passive {
			t.Error("nested ordinary listener inherited passive mode")
		}
		panic("nested")
	})
	target.AddEventListener("outer", func(dom.Event) {
		defer func() {
			if recover() != "nested" || !base.passive {
				t.Error("panic did not restore enclosing passive mode")
			}
		}()
		target.listeners["nested"].deliver(&base, &base, nil, false)
	}, dom.Passive())

	target.listeners["outer"].deliver(&base, &base, nil, false)
	if base.passive {
		t.Error("outer listener left passive mode enabled")
	}
}
