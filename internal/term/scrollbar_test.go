package term

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/term/style"
)

func TestComputeScrollbars(t *testing.T) {
	s := style.S().Border(style.SingleBorder()).Padding(1).ScrollbarX(true).ScrollbarY(true).Apply(style.DefaultStyle())
	frag := &layout.Fragment{
		Size:          layout.Size{Width: 12, Height: 8},
		HasScrollbarX: true,
		HasScrollbarY: true,
		Metrics:       LayoutMetrics(),
	}

	bars := ComputeScrollbars(frag, &s, geom.CellPoint{X: 2, Y: 3}, geom.CellSize{Width: 12, Height: 8}, 0, 10, 10, 10)
	if !bars.HasY || !bars.HasX {
		t.Fatalf("expected both axes visible, got %+v", bars)
	}

	// Vertical track sits flush inside right border (X = 2 + 12 - 1 - 1 = 12),
	// starting below top border (Y = 3 + 1 = 4), height = 8 - 2 (borders) - 1 (horiz scrollbar) = 5.
	wantYTrack := geom.CellRect{Origin: geom.CellPoint{X: 12, Y: 4}, Size: geom.CellSize{Width: 1, Height: 5}}
	if bars.Y.Track != wantYTrack {
		t.Fatalf("Y track = %+v, want %+v", bars.Y.Track, wantYTrack)
	}
	if bars.Y.Thumb.Origin.Y+bars.Y.Thumb.Size.Height != wantYTrack.Origin.Y+wantYTrack.Size.Height {
		t.Fatalf("expected Y thumb at bottom for max scroll, got %+v", bars.Y.Thumb)
	}

	// Horizontal track sits flush inside bottom border (Y = 3 + 8 - 1 - 1 = 9),
	// starting after left border (X = 2 + 1 = 3), width = 12 - 2 (borders) - 1 (vert scrollbar) = 9.
	wantXTrack := geom.CellRect{Origin: geom.CellPoint{X: 3, Y: 9}, Size: geom.CellSize{Width: 9, Height: 1}}
	if bars.X.Track != wantXTrack {
		t.Fatalf("X track = %+v, want %+v", bars.X.Track, wantXTrack)
	}
	if bars.X.Thumb.Origin.X != wantXTrack.Origin.X {
		t.Fatalf("expected X thumb at left for scroll 0, got %+v", bars.X.Thumb)
	}
}

func BenchmarkComputeScrollbars(b *testing.B) {
	s := style.S().Border(style.SingleBorder()).ScrollbarX(true).ScrollbarY(true).Apply(style.DefaultStyle())
	frag := &layout.Fragment{
		Size:          layout.Size{Width: 80, Height: 24},
		HasScrollbarX: true,
		HasScrollbarY: true,
		Metrics:       LayoutMetrics(),
	}
	origin := geom.CellPoint{X: 0, Y: 0}
	size := geom.CellSize{Width: 80, Height: 24}

	b.ReportAllocs()
	b.ResetTimer()
	var sink ScrollbarsGeometry
	for i := 0; i < b.N; i++ {
		sink = ComputeScrollbars(frag, &s, origin, size, i%50, i%100, 50, 100)
	}
	_ = sink
}
