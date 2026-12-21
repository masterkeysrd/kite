package termtest_test

import (
	"slices"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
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

func TestResizeObserverDeliversOnTerminalLoop(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	body := env.Document().Body()

	var got []dom.ResizeObserverEntry
	observer := env.Document().Host().NewResizeObserver(
		func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
			got = append(got, entries...)
			body.SetID("observed")
		},
	)
	observer.Observe(body, dom.ResizeObserverOptions{})
	env.Flush()

	if len(got) != 1 || got[0].Target != body {
		t.Fatalf("entries = %+v, want one entry for the body", got)
	}

	content := got[0].ContentBoxSize[0]
	if content.InlineSize <= 0 || content.BlockSize <= 0 {
		t.Errorf("ContentBoxSize = %+v, want a laid-out size", content)
	}
	if got[0].DevicePixelContentBoxSize[0] != content {
		t.Errorf("DevicePixelContentBoxSize = %+v, want %+v at ratio 1",
			got[0].DevicePixelContentBoxSize[0], content)
	}
	if body.ID() != "observed" {
		t.Error("callback mutation did not run in task scope")
	}

	observer.Disconnect()
}

func TestIntersectionObserverDeliversOnTerminalLoop(t *testing.T) {
	const step = 50 * time.Millisecond

	clock := termtest.NewClock(time.Unix(100, 0))
	env := termtest.New(t, termtest.Config{Width: 40, Height: 20, Clock: clock})

	target := element.Box().Style(style.S().Width(style.Cells(5)).Height(style.Cells(1)))
	spacer := element.Box().Style(style.S().Width(style.Cells(5)).Height(style.Cells(10)))
	scroller := element.Box(spacer, target).Style(
		style.S().
			Width(style.Cells(10)).
			Height(style.Cells(5)).
			OverflowY(style.OverflowHidden),
	)
	env.Mount(scroller)

	var got []dom.IntersectionObserverEntry
	observer, err := env.Document().Host().NewIntersectionObserver(
		func(entries []dom.IntersectionObserverEntry, _ dom.IntersectionObserver) {
			got = append(got, entries...)
			scroller.SetID("observed")
		},
		dom.IntersectionObserverInit{},
	)
	if err != nil {
		t.Fatal(err)
	}

	observer.Observe(target)
	env.Flush()

	if len(got) != 1 || got[0].Target != target || got[0].IsIntersecting {
		t.Fatalf("entries = %+v, want one non-intersecting entry for the target", got)
	}

	if !got[0].HasRootBounds || got[0].RootBounds.Size.Width <= 0 {
		t.Errorf("RootBounds = %+v, want the terminal viewport", got[0].RootBounds)
	}

	if scroller.ID() != "observed" {
		t.Error("callback mutation did not run in task scope")
	}

	clock.Advance(step)
	scroller.ScrollTo(0, 10)
	env.Flush()

	if len(got) != 2 || !got[1].IsIntersecting || got[1].IntersectionRatio != 1 {
		t.Fatalf("entries = %+v, want a fully visible second entry after scrolling", got)
	}

	if elapsed := got[1].Time - got[0].Time; elapsed != step {
		t.Errorf("entry times differ by %v, want the stepped clock's %v", elapsed, step)
	}

	scroller.ScrollTo(0, 0)
	env.Flush()

	if len(got) != 3 || got[2].IsIntersecting {
		t.Errorf("entries = %d, want a third entry once scrolled out", len(got))
	}

	observer.Disconnect()
}

func TestCloseWatcherEscape(t *testing.T) {
	tests := []struct {
		name          string
		preventKey    bool
		preventCancel bool
		want          []string
	}{
		{name: "escape closes", want: []string{"cancel", "close"}},
		{name: "prevented cancel keeps open", preventCancel: true, want: []string{"cancel"}},
		{name: "prevented keydown skips watcher", preventKey: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{})
			doc := env.Document()
			watcher := doc.Host().NewCloseWatcher(dom.CloseWatcherOptions{})

			var got []string
			watcher.AddEventListener(event.EventCancel, func(ev dom.Event) {
				got = append(got, "cancel")
				if tt.preventCancel {
					ev.PreventDefault()
				}
			})
			watcher.AddEventListener(event.EventClose, func(dom.Event) {
				got = append(got, "close")
			})
			doc.AddEventListener(event.EventKeyDown, func(ev dom.Event) {
				if tt.preventKey {
					ev.PreventDefault()
				}
			})

			env.Press("esc")

			if !slices.Equal(got, tt.want) {
				t.Errorf("events = %v, want %v", got, tt.want)
			}
		})
	}
}
