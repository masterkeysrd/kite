package engine

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func BenchmarkHitTestScrollbar_1000Nodes(b *testing.B) {
	rec := new(gputest.Recorder)
	e := New(Options{Width: 800, Height: 600, ScaleFactor: 1})
	e.Bind(rec, rec)
	b.Cleanup(e.Close)

	rows := make([]any, 200)
	for i := range rows {
		rows[i] = element.View(
			element.View(fmt.Sprintf("Item Title #%d", i)).Style(style.S().Width(style.Pct(50))),
			element.View("ACTIVE").Style(style.S().Padding(2, 6).Background(style.RGB(100, 200, 100))),
		).Style(style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Padding(4, 8).
			Border(style.BorderAll(1, style.RGB(200, 200, 200))))
	}
	root := element.View(rows...).Style(style.S().
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true))

	e.Mount(root)
	e.StepFrame()

	b.Run("MissOverContent", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = e.hitTestScrollbar(100, 100)
		}
	})
	b.Run("HitThumb", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = e.hitTestScrollbar(795, 10)
		}
	})
}
