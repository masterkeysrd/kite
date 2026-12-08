package engine_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/term/engine"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/mock"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

func clickAt(eng *engine.Engine, x, y int) {
	eng.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: event.ButtonLeft,
		Up:     false,
	})
	eng.ProcessRawEvent(&backend.RawMouseEvent{
		X:      x,
		Y:      y,
		Button: event.ButtonLeft,
		Up:     true,
	})
}

func TestEngine_HitTestTranslatedAndNestedElements(t *testing.T) {
	b := mock.New(30, 10)
	eng := engine.New(b, engine.Options{})
	defer eng.Stop()

	bgClicks := 0
	btnClicks := 0

	bg := element.Box(
		style.S().Width(style.Cells(30)).Height(style.Cells(10)),
	)
	bg.AddEventListener(event.EventClick, func(ev event.Event) {
		if ev.Target() == bg {
			bgClicks++
		}
	})

	// Outer shifts (+4, +1); inner (6x2) shifts (+50%, +1) = (+3, +1) -> total visual offset (+7, +2).
	btn := element.Box(
		style.S().
			Width(style.Cells(6)).
			Height(style.Cells(2)).
			Background(style.RGB(40, 120, 200)).
			Transform(style.Translate(style.Pct(50), style.Cells(1))),
		element.Text("HIT"),
	)
	btn.AddEventListener(event.EventClick, func(ev event.Event) {
		btnClicks++
	})

	outer := element.Box(
		style.S().
			Width(style.Cells(10)).
			Height(style.Cells(4)).
			Transform(style.Translate(style.Cells(4), style.Cells(1))),
		btn,
	)

	bg.AppendChild(outer)
	eng.Mount(bg)
	eng.Frame()

	// Layout origin of btn is (0, 0); visual origin is (7, 2)..(12, 3).
	// Clicking original layout position (1, 0) must NOT hit btn.
	clickAt(eng, 1, 0)
	if btnClicks != 0 {
		t.Fatalf("click at untranslated layout (1,0) hit btn (%d times)", btnClicks)
	}
	if bgClicks != 1 {
		t.Fatalf("click at (1,0) bgClicks = %d, want 1", bgClicks)
	}

	// Clicking translated visual position (8, 2) MUST hit btn.
	clickAt(eng, 8, 2)
	if btnClicks != 1 {
		t.Fatalf("click at translated visual (8,2) btnClicks = %d, want 1", btnClicks)
	}
}

func TestEngine_DeclarativeAnimationTickingHitTestAndVisibilityGating(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := newFakeClock(t0)
	b := mock.New(30, 6)
	eng := engine.New(b, engine.Options{Clock: clk})
	defer eng.Stop()

	slide := &style.Animation{
		From:     style.S().Transform(style.TranslateX(style.Cells(0))),
		To:       style.S().Transform(style.TranslateX(style.Cells(10))),
		Duration: 400 * time.Millisecond,
	}

	clicks := 0
	mover := element.Box(
		style.S().
			Width(style.Cells(4)).
			Height(style.Cells(1)).
			Background(style.RGB(50, 150, 220)).
			Animation(slide),
		element.Text("MOVE"),
	)
	mover.AddEventListener(event.EventClick, func(event.Event) { clicks++ })

	root := element.Box(
		style.S().Width(style.Cells(30)).Height(style.Cells(6)),
		mover,
	)
	eng.Mount(root)

	// Frame 0 (t=0): starts at x=0, active animation schedules RAF.
	eng.Frame()
	if !eng.PaintEngine().HasActiveAnimation {
		t.Fatal("expected HasActiveAnimation == true at t=0")
	}
	if got := b.LastFrame().Surface.CellAt(0, 0).Content; got != "M" {
		t.Fatalf("t=0 cell (0,0) = %q, want 'M'", got)
	}

	// Frame 1 (t=200ms -> 50% -> x=5): painted at x=5 and hit-testable at x=6!
	clk.Advance(200 * time.Millisecond)
	eng.Frame()
	if !eng.PaintEngine().HasActiveAnimation {
		t.Fatal("expected HasActiveAnimation == true at t=200ms")
	}
	if got := b.LastFrame().Surface.CellAt(5, 0).Content; got != "M" {
		t.Fatalf("t=200ms cell (5,0) = %q, want 'M'", got)
	}
	clickAt(eng, 6, 0)
	if clicks != 1 {
		t.Fatalf("click on animated mover at visual x=6 gave clicks=%d, want 1", clicks)
	}

	// Frame 2 (t=500ms -> finished -> x=10): HasActiveAnimation becomes false.
	clk.Advance(300 * time.Millisecond)
	eng.Frame()
	if eng.PaintEngine().HasActiveAnimation {
		t.Fatal("expected HasActiveAnimation == false after finite animation completes")
	}
	if got := b.LastFrame().Surface.CellAt(10, 0).Content; got != "M" {
		t.Fatalf("t=500ms cell (10,0) = %q, want 'M'", got)
	}

	// Visibility gating via OverflowScroll: place an infinite spinner below the fold.
	spinnerAnim := &style.Animation{
		From:     style.S().Opacity(0.2),
		To:       style.S().Opacity(1.0),
		Duration: 500 * time.Millisecond,
		Infinite: true,
	}
	spacer := element.Box(style.S().Width(style.Cells(10)).Height(style.Cells(10)))
	spinner := element.Box(
		style.S().Width(style.Cells(10)).Height(style.Cells(2)).Animation(spinnerAnim),
		element.Text("SPIN"),
	)
	scroller := element.Box(
		style.S().
			Width(style.Cells(20)).
			Height(style.Cells(4)).
			OverflowY(style.OverflowScroll),
		spacer,
		spinner,
	)
	eng.Mount(scroller)
	eng.Frame()

	// Spinner is at y=10..12, outside viewport height 4 -> must NOT animate!
	if eng.PaintEngine().HasActiveAnimation {
		t.Fatal("offscreen scrolled spinner must NOT set HasActiveAnimation == true")
	}

	// Scroll spinner into view -> must activate animation!
	scroller.ScrollTo(0, 8)
	eng.Frame()
	if !eng.PaintEngine().HasActiveAnimation {
		t.Fatal("scrolled-into-view spinner MUST set HasActiveAnimation == true")
	}

	// Hide spinner via DisplayNone -> stops animating and resets timeline when shown again!
	spinner.SetStyle(style.S().Display(style.DisplayNone).Width(style.Cells(10)).Height(style.Cells(2)).Animation(spinnerAnim))
	eng.Frame()
	if eng.PaintEngine().HasActiveAnimation {
		t.Fatal("DisplayNone spinner must NOT set HasActiveAnimation == true")
	}
}
