package gfxtest_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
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

func TestResizeObserverDeliversOnWindowLoop(t *testing.T) {
	const scale = 2
	win := gfxtest.NewWindow(t, gfxtest.WindowConfig{ScaleFactor: scale})
	body := win.Body()

	var got []dom.ResizeObserverEntry
	observer := win.Document().Host().NewResizeObserver(
		func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
			got = append(got, entries...)
			body.SetID("observed")
		},
	)
	observer.Observe(body, dom.ResizeObserverOptions{})
	win.Flush()

	if len(got) != 1 || got[0].Target != body {
		t.Fatalf("entries = %+v, want one entry for the body", got)
	}

	entry := got[0]
	content := entry.ContentBoxSize[0]
	device := entry.DevicePixelContentBoxSize[0]
	if content.InlineSize <= 0 || content.BlockSize <= 0 {
		t.Errorf("ContentBoxSize = %+v, want a laid-out size", content)
	}
	wantInline := content.InlineSize * scale
	wantBlock := content.BlockSize * scale
	if device.InlineSize != wantInline || device.BlockSize != wantBlock {
		t.Errorf("DevicePixelContentBoxSize = %+v, want %v times %+v", device, scale, content)
	}
	if body.ID() != "observed" {
		t.Error("callback mutation did not run in task scope")
	}

	observer.Disconnect()
}

func TestIntersectionObserverDeliversOnWindowLoop(t *testing.T) {
	const step = 50 * time.Millisecond

	win := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:  200,
		Height: 200,
		Start:  time.Unix(100, 0),
	})
	host := win.Document().Host()

	target := element.Box().Style(style.S().Width(style.Px(40)).Height(style.Px(20)))
	spacer := element.Box().Style(style.S().Width(style.Px(40)).Height(style.Px(150)))
	scroller := element.Box(spacer, target).Style(
		style.S().
			Width(style.Px(100)).
			Height(style.Px(100)).
			OverflowY(style.OverflowHidden),
	)
	win.Body().AppendChild(scroller)

	var got []dom.IntersectionObserverEntry
	observer, err := host.NewIntersectionObserver(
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
	win.Flush()

	if len(got) != 1 || got[0].Target != target || got[0].IsIntersecting {
		t.Fatalf("entries = %+v, want one non-intersecting entry for the target", got)
	}

	if !got[0].HasRootBounds || got[0].RootBounds.Size.Width <= 0 {
		t.Errorf("RootBounds = %+v, want the window viewport", got[0].RootBounds)
	}

	if scroller.ID() != "observed" {
		t.Error("callback mutation did not run in task scope")
	}

	win.Driver.Advance(step)
	scroller.ScrollTo(0, 70)
	win.Flush()

	if len(got) != 2 || !got[1].IsIntersecting || got[1].IntersectionRatio != 1 {
		t.Fatalf("entries = %+v, want a fully visible second entry after scrolling", got)
	}

	if elapsed := got[1].Time - got[0].Time; elapsed != step {
		t.Errorf("entry times differ by %v, want the stepped clock's %v", elapsed, step)
	}

	scroller.ScrollTo(0, 0)
	win.Flush()

	if len(got) != 3 || got[2].IsIntersecting {
		t.Errorf("entries = %d, want a third entry once scrolled out", len(got))
	}

	observer.Disconnect()
}
