//go:build darwin

package gfx_test

import (
	"errors"
	"image"
	"testing"

	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/kitex"
)

// Regression: a focused text input — a recolored border with a flush outline
// around it — showed a light sliver in the middle of the ring at its rounded
// corners. The border's outer edge and the outline's inner edge are both
// anti-aliased along the curve and were composited separately, so the page
// behind them showed through where each covered about half a pixel. The
// outline must reach slightly under the border it hugs.
func TestMetalFlushOutlineHasNoSeamAtRoundedCorners(t *testing.T) {
	driver, err := metal.NewDriver()
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	surface, err := driver.NewOffscreenSurface(160, 120, 2)
	if err != nil {
		_ = driver.Close()
		t.Fatal(err)
	}
	eng := gfxtest.NewWindow(t, gfxtest.WindowConfig{
		Width:       80,
		Height:      60,
		ScaleFactor: 2,
		Frames:      gputest.NewFrames(driver, surface),
	})
	t.Cleanup(eng.Close)

	teal := style.RGB(17, 111, 115)
	const radius = 8
	app := kitex.FC("OutlineCard", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().
			Width(style.Pct(100)).Height(style.Pct(100)).
			Padding(10).Background(style.White)},
			ui.Box(ui.BoxProps{ID: "box", Style: style.S().
				Width(style.Px(60)).Height(style.Px(40)).
				Background(style.White).
				Border(style.BorderRounded(1, teal, radius)).
				Outline(style.Outline{Width: 1, Color: teal})}),
		)
	})
	ui.CreateRoot(eng.Document().Body()).Render(app())
	eng.Flush()
	if err := eng.Err(); err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 160, 120))
	if err := surface.ReadRGBA(pixels.Pix); err != nil {
		t.Fatal(err)
	}

	box := eng.Document().GetElementByID("box")
	r, ok := box.GetBoundingClientRect()
	if !ok {
		t.Fatal("box not laid out")
	}
	// The 2-device-pixel outline hugs the box, so the ring is 4 pixels thick and
	// its outer arc crosses a corner's diagonal about 5.3 pixels from the
	// outline's own corner. The seam between outline and border lies 2 pixels
	// inside that arc; pixels 6 and 7 along the diagonal straddle it.
	left, top := int(2*r.Origin.X)-2, int(2*r.Origin.Y)-2
	right, bottom := int(2*(r.Origin.X+r.Size.Width))+1, int(2*(r.Origin.Y+r.Size.Height))+1
	for _, corner := range []struct {
		name           string
		dx, dy, ox, oy int
	}{
		{"top-left", 1, 1, left, top},
		{"top-right", -1, 1, right, top},
		{"bottom-left", 1, -1, left, bottom},
		{"bottom-right", -1, -1, right, bottom},
	} {
		for k := 6; k <= 7; k++ {
			c := pixels.RGBAAt(corner.ox+corner.dx*k, corner.oy+corner.dy*k)
			if c.R > 40 {
				t.Errorf("%s corner, %d px in: %v is too light for a solid teal ring; the page leaked into the seam", corner.name, k, c)
			}
		}
	}
}
