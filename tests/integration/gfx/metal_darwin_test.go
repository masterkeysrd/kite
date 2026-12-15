//go:build darwin

package gfx_test

import (
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/kitex"
)

func TestMetalGfxCard(t *testing.T) {
	driver, err := metal.NewDriver()
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	surface, err := driver.NewOffscreenSurface(360, 240, 2)
	if err != nil {
		_ = driver.Close()
		t.Fatal(err)
	}
	win := offscreen.New(offscreen.Config{
		Width:       180,
		Height:      120,
		ScaleFactor: 2,
		Frames:      gputest.NewFrames(driver, surface),
	})
	t.Cleanup(win.Close)
	card := style.S().
		Width(style.Px(174)).
		Height(style.Px(114)).
		Padding(5).
		Background(style.RGB(220, 230, 240)).
		Border(style.BorderRounded(1, style.RGB(60, 70, 80), 5)).
		BoxShadow(style.BoxShadow{
			OffsetY: 2,
			Blur:    3,
			Color:   style.RGBA(0, 0, 0, 80),
		})
	badge := image.NewRGBA(image.Rect(0, 0, 4, 4))
	badge.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	app := kitex.FC("MetalCard", func(kitex.NoProps) kitex.Node {
		pressed, setPressed := kitex.UseState(false)
		fill := style.RGB(10, 40, 80)
		if pressed() {
			fill = style.RGB(170, 50, 20)
		}
		button := style.S().
			Width(style.Px(80)).
			Background(fill).
			Color(style.RGB(255, 255, 255))
		return gfx.View(gfx.ViewProps{Style: card},
			gfx.Button(gfx.ButtonProps{
				ID:    "button",
				Style: button,
				OnPress: func() {
					setPressed(true)
				},
			}, kitex.Text("Press")),
			gfx.TextInput(gfx.TextInputProps{
				Value: "Hello Metal",
				Style: style.S().Width(style.Px(110)),
			}),
			gfx.Image(gfx.ImageProps{Source: badge}),
		)
	})
	gfx.CreateRoot(win.Document().Body()).Render(app())
	readFrame := func() *image.RGBA {
		t.Helper()
		win.Flush()
		if err := win.Err(); err != nil {
			t.Fatal(err)
		}
		pixels := image.NewRGBA(image.Rect(0, 0, 360, 240))
		if err := surface.ReadRGBA(pixels.Pix); err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	before := readFrame()
	if c := before.RGBAAt(320, 200); c != (color.RGBA{220, 230, 240, 255}) {
		t.Fatalf("card background = %v", c)
	}
	btn := win.Document().GetElementByID("button")
	if btn == nil {
		t.Fatal("button not mounted")
	}
	r, ok := btn.GetBoundingClientRect()
	if !ok {
		t.Fatal("button not laid out")
	}
	interior := image.Rect(
		int(2*r.Origin.X),
		int(2*r.Origin.Y),
		int(2*(r.Origin.X+r.Size.Width)),
		int(2*(r.Origin.Y+r.Size.Height)),
	).Inset(5)
	countPixels := func(frame *image.RGBA, want color.RGBA) int {
		count := 0
		for y := interior.Min.Y; y < interior.Max.Y; y++ {
			for x := interior.Min.X; x < interior.Max.X; x++ {
				if frame.RGBAAt(x, y) == want {
					count++
				}
			}
		}
		return count
	}
	fill := countPixels(before, color.RGBA{10, 40, 80, 255})
	ink := countPixels(before, color.RGBA{255, 255, 255, 255})
	if fill < 100 || ink < 5 {
		t.Fatalf("button interior %v: %d fill pixels, %d glyph pixels", interior, fill, ink)
	}
	x, y := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
	win.SendMouse(x, y, event.ButtonLeft, false, false)
	win.SendMouse(x, y, event.ButtonLeft, true, false)
	if n := countPixels(readFrame(), color.RGBA{170, 50, 20, 255}); n < 100 {
		t.Fatalf("clicked button: %d updated fill pixels", n)
	}
}

func absDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestMetalRoundedScrollbarCorners(t *testing.T) {
	driver, err := metal.NewDriver()
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	surface, err := driver.NewOffscreenSurface(100, 100, 1)
	if err != nil {
		_ = driver.Close()
		t.Fatal(err)
	}
	win := offscreen.New(offscreen.Config{
		Width: 100, Height: 100, ScaleFactor: 1, Frames: gputest.NewFrames(driver, surface),
	})
	t.Cleanup(win.Close)
	panel := style.S().Width(style.Px(100)).Height(style.Px(100)).Background(style.White).
		Border(style.BorderRounded(1, style.White, 20)).
		OverflowX(style.OverflowScroll).OverflowY(style.OverflowScroll).
		Scrollbar(style.Scrollbar{
			ThumbColor: style.Some(style.RGB(255, 0, 0)),
			Radius:     style.Some(float32(0)),
		})
	canvas := style.S().Width(style.Px(400)).Height(style.Px(400)).Background(style.Black)
	gfx.CreateRoot(win.Document().Body()).Render(gfx.View.Style(panel, gfx.View.Style(canvas)))
	win.Flush()
	if err := win.Err(); err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 100, 100))
	if err := surface.ReadRGBA(pixels.Pix); err != nil {
		t.Fatal(err)
	}
	for _, pt := range []image.Point{{X: 94, Y: 25}, {X: 25, Y: 94}} {
		if c := pixels.RGBAAt(pt.X, pt.Y); c != (color.RGBA{R: 255, A: 255}) {
			t.Errorf("thumb missing at %v: %v", pt, c)
		}
	}
	for y := range 100 {
		for x := range 100 {
			c := pixels.RGBAAt(x, y)
			if c.R <= c.G || c.R <= c.B {
				continue
			}
			dx := max(0, math.Abs(float64(x)-49.5)-30)
			dy := max(0, math.Abs(float64(y)-49.5)-30)
			if dx*dx+dy*dy > 19*19 {
				t.Fatalf("thumb pixel outside inner corner at (%d,%d): %v", x, y, c)
			}
		}
	}
}

func TestMetalNestedRoundedClipsAreExact(t *testing.T) {
	driver, err := metal.NewDriver()
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = driver.Close() })
	const size = 100
	surface, err := driver.NewOffscreenSurface(size, size, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = surface.Close() })

	disk := func(x, y, w, h float32) geom.Rect {
		return geom.Rect{Origin: geom.Point{X: x, Y: y}, Size: geom.Size{Width: w, Height: h}}
	}
	list := backend.NewDisplayList()
	list.SetViewport(geom.Size{Width: size, Height: size}, 1)
	inner := list.
		Clip(disk(10, 10, 80, 80), backend.UniformRadii(40)).
		Clip(disk(30, 30, 60, 60), backend.UniformRadii(30))
	inner.DrawRect(backend.Rect{
		Bounds:     disk(0, 0, size, size),
		Background: backend.RGBA8(255, 0, 0, 255),
	})
	if err := gputest.DrawAndPresent(surface, list); err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, size, size))
	if err := surface.ReadRGBA(pixels.Pix); err != nil {
		t.Fatal(err)
	}

	type circle struct{ x, y, r float64 }
	outer, second := circle{50, 50, 40}, circle{60, 60, 30}
	signed := func(c circle, x, y float64) float64 {
		return math.Hypot(x-c.x, y-c.y) - c.r
	}
	for y := range size {
		for x := range size {
			px, py := float64(x)+0.5, float64(y)+0.5
			a, b := signed(outer, px, py), signed(second, px, py)
			if math.Abs(a) < 1.5 || math.Abs(b) < 1.5 {
				continue
			}
			want := color.RGBA{}
			if a < 0 && b < 0 {
				want = color.RGBA{R: 255, A: 255}
			}
			if got := pixels.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d, %d) = %v, want %v: the clips must intersect exactly", x, y, got, want)
			}
		}
	}
}

func TestMetalGfxBackdropAndBlend(t *testing.T) {
	driver, err := metal.NewDriver()
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	surface, err := driver.NewOffscreenSurface(240, 120, 1)
	if err != nil {
		_ = driver.Close()
		t.Fatal(err)
	}
	win := offscreen.New(offscreen.Config{
		Width:       240,
		Height:      120,
		ScaleFactor: 1,
		Frames:      gputest.NewFrames(driver, surface),
	})
	t.Cleanup(win.Close)

	bg := color.NRGBA{R: 60, G: 120, B: 200, A: 255}
	blendFG := color.NRGBA{R: 220, G: 80, B: 100, A: 255}
	bf := style.BackdropInvert(1).Brightness(0.8)

	app := kitex.FC("BackdropAndBlend", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{
			Style: style.S().
				Width(style.Px(240)).
				Height(style.Px(120)).
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				Gap(20).
				Padding(20).
				Background(style.RGBA(bg.R, bg.G, bg.B, bg.A)),
		},
			gfx.View(gfx.ViewProps{
				Style: style.S().
					Width(style.Px(80)).
					Height(style.Px(80)).
					BackdropFilter(bf),
			}),
			gfx.View(gfx.ViewProps{
				Style: style.S().
					Width(style.Px(80)).
					Height(style.Px(80)).
					Background(style.RGBA(blendFG.R, blendFG.G, blendFG.B, blendFG.A)).
					MixBlendMode(style.BlendMultiply),
			}),
		)
	})

	gfx.CreateRoot(win.Document().Body()).Render(app())
	win.Flush()
	if err := win.Err(); err != nil {
		t.Fatal(err)
	}
	pixels := image.NewNRGBA(image.Rect(0, 0, 240, 120))
	if err := surface.ReadRGBA(pixels.Pix); err != nil {
		t.Fatal(err)
	}

	gotBF := pixels.NRGBAAt(60, 60)
	wantBF := bf.Matrix().ApplyNRGBA(bg)
	if absDiffU8(gotBF.R, wantBF.R) > 2 || absDiffU8(gotBF.G, wantBF.G) > 2 || absDiffU8(gotBF.B, wantBF.B) > 2 || absDiffU8(gotBF.A, wantBF.A) > 2 {
		t.Errorf("backdrop pixel = %v, want %v", gotBF, wantBF)
	}

	gotBlend := pixels.NRGBAAt(160, 60)
	wantBlend := blend.BlendNRGBA(bg, blendFG, blend.Multiply)
	if absDiffU8(gotBlend.R, wantBlend.R) > 2 || absDiffU8(gotBlend.G, wantBlend.G) > 2 || absDiffU8(gotBlend.B, wantBlend.B) > 2 || absDiffU8(gotBlend.A, wantBlend.A) > 2 {
		t.Errorf("blend pixel = %v, want %v", gotBlend, wantBlend)
	}
}
