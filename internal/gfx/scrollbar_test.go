package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/layout"
)

func TestComputeScrollbars_BorderBoxPlacementAndCorner(t *testing.T) {
	c := style.S().
		Border(style.Border{
			Widths: style.EdgesTRBL(2, 4, 6, 8),
			Color:  style.Black,
		}).
		Padding(12).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll).
		Apply(style.DefaultStyle())

	frag := &layout.Fragment{
		Size:          layout.Size{Width: PxToUnit(120), Height: PxToUnit(100)},
		HasScrollbarX: true,
		HasScrollbarY: true,
	}
	bounds := geom.Rect{
		Origin: geom.Point{X: 10, Y: 20},
		Size:   geom.Size{Width: 120, Height: 100},
	}

	// Padding-box: X=[10+8, 130-4]=[18, 126] (width 108), Y=[20+2, 120-6]=[22, 114] (height 92).
	bars := ComputeScrollbars(frag, &c, bounds, 0, 0, 200, 300)
	if !bars.HasX || !bars.HasY {
		t.Fatalf("expected both axes visible, got X=%v Y=%v", bars.HasX, bars.HasY)
	}
	// Y lane flush inside right border (126 - 10 = 116), length = 92 - 10 = 82.
	if bars.Y.Lane != (geom.Rect{Origin: geom.Point{X: 116, Y: 22}, Size: geom.Size{Width: 10, Height: 82}}) {
		t.Fatalf("Y.Lane = %+v, want {Origin:{116 22} Size:{10 82}}", bars.Y.Lane)
	}
	// X lane flush inside bottom border (114 - 10 = 104), length = 108 - 10 = 98.
	if bars.X.Lane != (geom.Rect{Origin: geom.Point{X: 18, Y: 104}, Size: geom.Size{Width: 98, Height: 10}}) {
		t.Fatalf("X.Lane = %+v, want {Origin:{18 104} Size:{98 10}}", bars.X.Lane)
	}

	// Only Y visible -> Y spans full padding-box height 92.
	onlyY := ComputeScrollbars(frag, &c, bounds, 0, 0, 0, 300)
	if onlyY.HasX || !onlyY.HasY {
		t.Fatalf("expected only Y visible, got X=%v Y=%v", onlyY.HasX, onlyY.HasY)
	}
	if onlyY.Y.Lane != (geom.Rect{Origin: geom.Point{X: 116, Y: 22}, Size: geom.Size{Width: 10, Height: 92}}) {
		t.Fatalf("onlyY.Y.Lane = %+v, want height 92", onlyY.Y.Lane)
	}
}

func TestComputeScrollbars_OverlayAndCustomVisuals(t *testing.T) {
	c := style.S().
		Border(style.BorderAll(1, style.Black)).
		Padding(16).
		OverflowY(style.OverflowAuto).
		Scrollbar(style.Scrollbar{
			Mode:             style.Some(style.ScrollbarOverlay),
			Width:            style.Some(float32(6)),
			Inset:            style.Some(float32(0)),
			Radius:           style.Some(float32(3)),
			TrackColor:       style.Some(style.Transparent),
			TrackBorderColor: style.Some(style.Transparent),
			ThumbColor:       style.Some(style.RGBA(0, 0, 0, 120)),
		}).
		Apply(style.DefaultStyle())

	// In overlay mode, layout flags HasScrollbarX/Y are false, yet scrollbar shows when maxY > 0.
	frag := &layout.Fragment{
		Size: layout.Size{Width: PxToUnit(100), Height: PxToUnit(80)},
	}
	bounds := geom.Rect{Size: geom.Size{Width: 100, Height: 80}}
	bars := ComputeScrollbars(frag, &c, bounds, 0, 0, 0, 200)
	if !bars.HasY || bars.HasX {
		t.Fatalf("expected overlay Y visible only, got X=%v Y=%v", bars.HasX, bars.HasY)
	}
	if bars.Y.TrackBorder != 0 || bars.Y.Track != bars.Y.Lane || bars.Y.Thumb.Size.Width != 6 {
		t.Fatalf("unexpected overlay custom geometry: %+v", bars.Y)
	}
	if bars.Y.Lane != (geom.Rect{Origin: geom.Point{X: 93, Y: 1}, Size: geom.Size{Width: 6, Height: 78}}) {
		t.Fatalf("overlay Y.Lane = %+v, want {Origin:{93 1} Size:{6 78}}", bars.Y.Lane)
	}

	// No overflow -> hidden in overlay mode even with OverflowScroll.
	cScroll := style.S().OverflowY(style.OverflowScroll).ScrollbarMode(style.ScrollbarOverlay).Apply(style.DefaultStyle())
	noOverflow := ComputeScrollbars(frag, &cScroll, bounds, 0, 0, 0, 0)
	if noOverflow.HasY || noOverflow.HasX {
		t.Fatalf("expected no overlay scrollbar without overflow, got %+v", noOverflow)
	}
}

func BenchmarkComputeScrollbars(b *testing.B) {
	c := style.S().
		Border(style.BorderAll(1, style.Black)).
		Padding(8).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll).
		Apply(style.DefaultStyle())
	frag := &layout.Fragment{
		Size:          layout.Size{Width: PxToUnit(400), Height: PxToUnit(300)},
		HasScrollbarX: true,
		HasScrollbarY: true,
	}
	bounds := geom.Rect{Size: geom.Size{Width: 400, Height: 300}}
	b.ReportAllocs()
	for b.Loop() {
		_ = ComputeScrollbars(frag, &c, bounds, 50, 120, 400, 600)
	}
}
