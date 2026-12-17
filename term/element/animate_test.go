package element_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

type frameClock struct{ now time.Time }

var _ term.Clock = (*frameClock)(nil)

func (c *frameClock) Now() time.Time                       { return c.now }
func (c *frameClock) After(time.Duration) <-chan time.Time { return nil }

func TestAnimateStyle(t *testing.T) {
	from := style.S().Width(style.Cells(4))
	to := style.S().Width(style.Cells(20))

	if !element.Box().Animate(from, to, animation.Options{}).IsDone() {
		t.Fatal("orphan animation active")
	}

	for _, stop := range []string{"finish", "cancel", "disconnect"} {
		t.Run(stop, func(t *testing.T) {
			clk := &frameClock{}
			e := term.New(headless.New(40, 10), term.WithOptions(term.Options{Clock: clk}))
			defer e.Stop()

			el := element.Box()
			root := element.Box(el)
			e.Mount(root)

			completed := 0
			p := el.Animate(from, to, animation.Options{
				Duration:   time.Second,
				OnComplete: func() { completed++ },
			})

			e.Frame()
			el.Style(el.RawStyle().Bold(true))
			clk.now = clk.now.Add(time.Second / 2)
			e.Frame()

			width := el.RawStyle().WidthOpt().Value()
			if width != style.Cells(16) {
				t.Fatalf("width halfway through default easing = %v; want 16 cells", width)
			}
			if !el.RawStyle().BoldOpt().Value() {
				t.Fatal("animation overwrote bold set between frames")
			}

			wantWidth, wantCompleted := 16, 0
			switch stop {
			case "finish":
				wantWidth, wantCompleted = 20, 1
			case "cancel":
				p.Cancel()
			case "disconnect":
				root.RemoveChild(el)
			}

			clk.now = clk.now.Add(time.Second / 2)
			e.Frame()
			e.Frame()

			gotWidth := el.RawStyle().WidthOpt().Value()
			if !p.IsDone() || completed != wantCompleted || gotWidth != style.Cells(wantWidth) {
				t.Fatalf("done=%v completed=%d width=%v", p.IsDone(), completed, gotWidth)
			}
		})
	}
}

func TestAnimatePreservesRulesWithoutDuplication(t *testing.T) {
	clk := &frameClock{}
	e := term.New(headless.New(40, 10), term.WithOptions(term.Options{Clock: clk}))
	defer e.Stop()

	hoverColor := style.Hex("#222222")
	focusColor := style.Hex("#333333")
	mediaBG := style.Hex("#444444")

	initial := style.S().
		Width(style.Cells(10)).
		Hover(style.S().Background(hoverColor)).
		Focus(style.S().Foreground(focusColor).Bold(true)).
		Media(style.Q().MinWidth(20), style.S().Background(mediaBG))

	btn := element.Button("Save").Style(initial)
	e.Mount(element.Box(btn))
	e.Frame()

	step := func(from, to style.Style) {
		p := btn.Animate(from, to, animation.Options{
			Duration: time.Second,
			Easing:   animation.Linear,
		})
		for range 5 {
			e.Frame()
			clk.now = clk.now.Add(250 * time.Millisecond)
		}
		if !p.IsDone() {
			t.Fatal("animation did not finish")
		}
	}

	step(btn.RawStyle(), style.S().Width(style.Cells(20)))
	step(btn.RawStyle(), style.S().Width(style.Cells(10)))

	if !btn.RawStyle().Equal(initial) {
		t.Fatal("repeated Animate from RawStyle duplicated or altered conditional rules")
	}

	hover := btn.RawStyle().EvaluatePseudo(style.PseudoHover)
	if got := hover.BackgroundOpt().Value(); got != hoverColor {
		t.Fatalf("hover background = %v, want %v", got, hoverColor)
	}

	focus := btn.RawStyle().EvaluatePseudo(style.PseudoFocus)
	if focus.ForegroundOpt().Value() != focusColor || !focus.BoldOpt().Value() {
		t.Fatalf(
			"focus rules corrupted: fg=%v bold=%v",
			focus.ForegroundOpt(),
			focus.BoldOpt(),
		)
	}

	media := btn.RawStyle().EvaluateMedia(geom.Size{Width: 30, Height: 10})
	if media.BackgroundOpt().Value() != mediaBG {
		t.Fatalf("media background = %v, want %v", media.BackgroundOpt(), mediaBG)
	}
}

func TestAnimateDisconnectedElementDoesNotWakeEngine(t *testing.T) {
	clk := &frameClock{}
	e := term.New(headless.New(40, 10), term.WithOptions(term.Options{Clock: clk}))
	defer e.Stop()

	el := element.Box()
	root := element.Box(el)
	e.Mount(root)
	e.Frame()

	root.RemoveChild(el)
	e.Frame()

	rendered := 0
	e.OnFrameRendered(func() { rendered++ })

	play := el.Animate(
		style.S().Width(style.Cells(4)),
		style.S().Width(style.Cells(16)),
		animation.Options{Duration: time.Second},
	)
	if !play.IsDone() {
		t.Fatal("expected Animate on detached element to return completed playback")
	}

	e.Frame()
	if rendered != 0 {
		t.Fatalf("rendered = %d, want 0 when animating detached element", rendered)
	}
}
