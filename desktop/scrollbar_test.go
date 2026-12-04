package desktop_test

import (
	"testing"

	"github.com/masterkeysrd/kite/desktop/desktoptest"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func TestScrollbarTrackAndThumbTravel(t *testing.T) {
	env := desktoptest.New(t, 120, 120)
	child := element.View().Style(style.S().Width(style.Px(1000)).Height(style.Px(1000)))
	box := element.View(child).Style(style.S().Width(style.Px(100)).Height(style.Px(100)).
		OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll).ScrollbarX(true).ScrollbarY(true))
	env.Mount(box)
	for _, scroll := range []float32{0, 10000} {
		box.ScrollTo(scroll, scroll)
		env.Flush()
		quads := env.LastScene().Quads
		if len(quads) < 4 {
			t.Fatalf("expected two tracks and thumbs, got %+v", quads)
		}
		bars := quads[len(quads)-4:]
		for axis := range 2 {
			track, thumb := bars[axis*2], bars[axis*2+1]
			if track.BorderWidths != gpu.UniformBorder(1) || track.CornerRadii != gpu.UniformRadii(4) || thumb.CornerRadii != gpu.UniformRadii(3) {
				t.Fatalf("incorrect scrollbar decoration: %+v", bars)
			}
			along, across := thumb.Bounds.Origin.Y-track.Bounds.Origin.Y, thumb.Bounds.Origin.X-track.Bounds.Origin.X
			length, thickness := thumb.Bounds.Size.Height, thumb.Bounds.Size.Width
			trackLength, trackWidth := track.Bounds.Size.Height, track.Bounds.Size.Width
			if axis == 1 {
				along, across = across, along
				length, thickness = thickness, length
				trackLength, trackWidth = trackWidth, trackLength
			}
			want := float32(0)
			if scroll > 0 {
				want = trackLength - length
			}
			if along != want || across != 1 || length != 20 || thickness != 6 || trackWidth != 8 {
				t.Fatalf("axis %d scroll %g: track %+v thumb %+v", axis, scroll, track, thumb)
			}
		}
	}
}
