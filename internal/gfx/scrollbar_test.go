package gfx

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/layout"
)

func TestChildClipRectPaddingAndGutters(t *testing.T) {
	c := style.S().Padding(4).OverflowX(style.OverflowHidden).OverflowY(style.OverflowScroll).
		Apply(style.DefaultStyle())
	f := &layout.Fragment{
		HasScrollbarY: true, HasScrollbarX: true,
		Metrics: layout.LayoutMetrics{ScrollbarWidth: PxToUnit(6), ScrollbarHeight: PxToUnit(2)},
	}
	bounds := geom.Rect{Size: geom.Size{Width: 80, Height: 40}}
	content, clip, ok := ChildClipRect(f, &c, bounds, bounds.Size)
	if !ok || clip != (geom.Rect{Size: geom.Size{Width: 74, Height: 38}}) {
		t.Errorf("padding clip = %v, %t", clip, ok)
	}
	want := geom.Rect{Origin: geom.Point{X: 4, Y: 4}, Size: geom.Size{Width: 66, Height: 30}}
	if content != want {
		t.Errorf("content = %v, want %v", content, want)
	}
}

func TestRoundedScrollbarEnds(t *testing.T) {
	for _, tc := range []struct {
		name           string
		radii          style.CornerRadii
		mx, my         float32
		x0, x1, y0, y1 float32
	}{
		{"top left", style.CornerRadii{TopLeft: 22}, 100, 100, 2, 88, 2, 68},
		{"right", style.CornerRadii{TopRight: 14}, 0, 100, 0, 0, 14, 78},
		{"left", style.CornerRadii{BottomLeft: 18}, 100, 0, 18, 98, 0, 0},
		{"uneven", style.CornerRadii{TopRight: 9, BottomRight: 22, BottomLeft: 14},
			100, 100, 14, 78, 9, 58},
		{"lane wider", style.CornerRadii{BottomRight: 7}, 100, 100, 2, 88, 2, 68},
		{"vertical only", style.CornerRadii{BottomRight: 7}, 0, 100, 0, 0, 2, 73},
		{"horizontal only", style.CornerRadii{BottomRight: 7}, 100, 0, 2, 93, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			border := style.BorderAll(2, style.Black)
			border.Radius = tc.radii
			c := style.S().Border(border).OverflowX(style.OverflowAuto).
				OverflowY(style.OverflowAuto).Apply(style.DefaultStyle())
			f := &layout.Fragment{HasScrollbarX: tc.mx > 0, HasScrollbarY: tc.my > 0}
			bounds := geom.Rect{Size: geom.Size{Width: 100, Height: 80}}
			start := ComputeScrollbars(f, &c, bounds, 0, 0, tc.mx, tc.my)
			end := ComputeScrollbars(f, &c, bounds, tc.mx, tc.my, tc.mx, tc.my)
			if start.HasX != f.HasScrollbarX || start.HasY != f.HasScrollbarY {
				t.Fatalf("unexpected axes: %+v", start)
			}
			x, y := start.X, start.Y
			if x.Lane.Origin.X != tc.x0 || x.Track.Origin.X != tc.x0 ||
				x.TrackLength != tc.x1-tc.x0 || x.Thumb.Origin.X != tc.x0 ||
				end.X.Thumb.Origin.X+end.X.Thumb.Size.Width != tc.x1 {
				t.Errorf("horizontal: %+v, want [%g,%g)", x, tc.x0, tc.x1)
			}
			if y.Lane.Origin.Y != tc.y0 || y.Track.Origin.Y != tc.y0 ||
				y.TrackLength != tc.y1-tc.y0 || y.Thumb.Origin.Y != tc.y0 ||
				end.Y.Thumb.Origin.Y+end.Y.Thumb.Size.Height != tc.y1 {
				t.Errorf("vertical: %+v, want [%g,%g)", y, tc.y0, tc.y1)
			}
		})
	}
}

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

	mixed := ComputeScrollbars(frag, &c, bounds, 0, 0, 0, 300)
	if !mixed.HasX || !mixed.HasY || mixed.X.Thumb != (geom.Rect{}) || mixed.X.ThumbLength != 0 {
		t.Fatalf("expected a disabled X and active Y, got %+v", mixed)
	}
	if mixed.Y != bars.Y || mixed.X.Lane != bars.X.Lane || mixed.X.Track != bars.X.Track {
		t.Fatalf("disabled X changed shared corner geometry: %+v", mixed)
	}
}

func TestComputeScrollbars_FittingAxes(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		mode                     style.ScrollbarMode
		maxY                     float32
		wantXLength, wantYLength float32
	}{
		{"classic fitting", style.ScrollbarClassic, 0, 90, 70},
		{"classic mixed", style.ScrollbarClassic, 200, 90, 70},
		{"overlay fitting", style.ScrollbarOverlay, 0, 0, 0},
		{"overlay mixed", style.ScrollbarOverlay, 200, 0, 80},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := style.S().OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll).
				ScrollbarMode(tc.mode).Apply(style.DefaultStyle())
			classic := tc.mode == style.ScrollbarClassic
			frag := &layout.Fragment{HasScrollbarX: classic, HasScrollbarY: classic}
			bounds := geom.Rect{Size: geom.Size{Width: 100, Height: 80}}
			bars := ComputeScrollbars(frag, &c, bounds, 0, 0, 0, tc.maxY)
			if bars.HasX != (tc.wantXLength > 0) || bars.HasY != (tc.wantYLength > 0) ||
				bars.X.TrackLength != tc.wantXLength || bars.Y.TrackLength != tc.wantYLength ||
				bars.X.ThumbLength != 0 || (bars.Y.ThumbLength > 0) != (tc.maxY > 0) {
				t.Errorf("unexpected bars: %+v", bars)
			}
		})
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
