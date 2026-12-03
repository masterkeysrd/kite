package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func TestInfiniteClipAtTerminalBoundary(t *testing.T) {
	clip := layout.InfiniteRect()
	points := []layout.Point{
		layout.Pt(-80, -24),
		layout.Pt(0, 0),
		layout.Pt(80, 24),
	}
	for _, point := range points {
		if !clip.Contains(point) {
			t.Errorf("unbounded terminal clip %v excludes %v", clip, point)
		}
	}
}
