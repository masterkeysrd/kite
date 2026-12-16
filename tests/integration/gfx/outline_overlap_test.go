package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"

	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
)

// Regression for the light sliver in a focused input's ring at rounded corners
// (see metal_outline_seam_darwin_test.go): a flush outline is widened inward
// under the box edge it hugs, but its outer edge does not move, and a ring with
// a gap is left alone.
func TestFlushOutlineReachesUnderTheBoxEdgeOnly(t *testing.T) {
	red := backend.Color{R: 1, A: 1}
	for _, tc := range []struct {
		name       string
		offset     float32
		wantWidth  float32
		wantBounds float32
	}{
		{"flush", 0, 2.5, 2},
		{"with a gap", 1, 2, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := element.Box().Style(style.S().
				Width(style.Px(100)).Height(style.Px(40)).
				Margin(20).
				Border(style.BorderRounded(1, style.Hex("#000000"), 8)).
				Outline(style.Outline{Width: 2, Offset: tc.offset, Color: style.Hex("#ff0000")}))
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: 200, Height: 120},
			})
			env.Window.Body().AppendChild(element.Box(box))
			env.Flush()

			boxRect := rectOf(t, box)
			scene := env.LastScene()
			found := false
			for _, cmd := range scene.Commands {
				if cmd.Kind != gfxtest.DrawRect {
					continue
				}
				q := scene.Rects[cmd.Index]
				if q.BorderColor != red || q.Background.A != 0 {
					continue
				}
				found = true
				if q.BorderWidths.Top != tc.wantWidth {
					t.Errorf("ring width %g, want %g", q.BorderWidths.Top, tc.wantWidth)
				}
				if got := boxRect.Origin.X - q.Bounds.Origin.X; got != tc.wantBounds {
					t.Errorf("ring outer edge sits %g px outside the box, want %g", got, tc.wantBounds)
				}
			}
			if !found {
				t.Fatal("no outline quad drawn")
			}
		})
	}
}
