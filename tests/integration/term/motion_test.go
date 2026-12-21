package term_test

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestMotion_ImperativeAnimateTransformAndBorderIsolation(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 24, Height: 6})

	white := style.RGB(255, 255, 255)
	bg := style.RGB(24, 30, 44)

	staticBox := element.Box(
		style.S().
			Width(style.Cells(8)).
			Height(style.Cells(4)).
			Background(bg).
			Border(style.SingleBorder().Color(white)),
		element.Text("BASE"),
	)
	floatingBox := element.Box(
		style.S().
			Width(style.Cells(8)).
			Height(style.Cells(3)).
			Background(bg).
			Border(style.SingleBorder().Color(white)).
			Transform(style.Translate(style.Cells(-4), style.Cells(0))),
		element.Text("MOVE"),
	)

	row := element.Box(
		style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow),
		staticBox,
		floatingBox,
	)
	env.Mount(row)
	env.Flush()

	// floatingBox starts at layout x=8, translated -4 -> visual x=4, overlapping staticBox [0..8).
	// Neither box's border should falsely merge into a T-junction or cross.
	s := env.Backend.LastFrame().Surface
	if got := s.CellAt(0, 0).Content; got != "┌" {
		t.Fatalf("static top-left (0,0) = %q, want ┌", got)
	}
	if got := s.CellAt(4, 0).Content; got != "┌" {
		t.Fatalf("floating top-left (4,0) = %q, want ┌ (isolated from static top edge)", got)
	}
	if got := s.CellAt(3, 0).Content; got != "─" {
		t.Fatalf("static top edge (3,0) = %q, want ─ (isolated from floating corner)", got)
	}
	if got := s.CellAt(11, 0).Content; got != "┐" {
		t.Fatalf("floating top-right (11,0) = %q, want ┐", got)
	}

	// Verify imperative Element.Animate interpolates Transform without changing layout bounds.
	layoutBefore, ok := floatingBox.GetBoundingClientRect()
	if !ok {
		t.Fatal("expected layout bounds for floatingBox")
	}

	ctrl := floatingBox.Animate(
		animation.FromTo(
			style.S().Transform(style.TranslateX(style.Cells(0))),
			style.S().Transform(style.TranslateX(style.Cells(6))),
		),
		animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: 40 * time.Millisecond,
				Fill:     animation.FillForwards,
			},
		},
	)
	if ctrl == nil {
		t.Fatal("expected non-nil Animation controller")
	}
	defer ctrl.Cancel()

	// Step animation to completion and verify layout bounds never changed while visual position moved.
	env.Frame()
	time.Sleep(50 * time.Millisecond)
	env.Frame()
	env.Flush()
	layoutAfter, _ := floatingBox.GetBoundingClientRect()
	wantAfter := layoutBefore
	wantAfter.Origin.X = 14
	if layoutAfter != wantAfter {
		t.Fatalf("Animate(Transform) client rect: got %+v, want %+v", layoutAfter, wantAfter)
	}
	// Layout x=8 + Transform(+6) -> visual x=14 ("┌" at (14,0)).
	if got := env.Backend.LastFrame().Surface.CellAt(14, 0).Content; got != "┌" {
		t.Fatalf("after Element.Animate(TranslateX(6)), cell (14,0) = %q, want ┌", got)
	}
}
