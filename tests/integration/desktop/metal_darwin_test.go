//go:build darwin

package desktop_test

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/internal/gpu/metal"
	"github.com/masterkeysrd/kite/kitex"
)

func TestMetalDesktopCard(t *testing.T) {
	driver, err := metal.NewOffscreenDriver(360, 240, 2)
	if errors.Is(err, metal.ErrNoMetalDevice) {
		t.Skipf("GPU unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	eng := desktop.New(driver, desktop.WithViewport(180, 120), desktop.WithScaleFactor(2))
	t.Cleanup(eng.Close)
	card := style.S().
		Width(style.Px(174)).
		Height(style.Px(114)).
		Padding(style.EdgesAll(5)).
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
		return desktop.View(desktop.ViewProps{Style: card},
			desktop.Button(desktop.ButtonProps{
				ID:    "button",
				Style: button,
				OnPress: func() {
					setPressed(true)
				},
			}, kitex.Text("Press")),
			desktop.TextInput(desktop.TextInputProps{
				Value: "Hello Metal",
				Style: style.S().Width(style.Px(110)),
			}),
			desktop.Image(desktop.ImageProps{Source: badge}),
		)
	})
	desktop.CreateRoot(eng).Render(app())
	readFrame := func() *image.RGBA {
		t.Helper()
		eng.Flush()
		if err := eng.Err(); err != nil {
			t.Fatal(err)
		}
		pixels := image.NewRGBA(image.Rect(0, 0, 360, 240))
		if err := driver.ReadRGBA(pixels.Pix); err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	before := readFrame()
	if c := before.RGBAAt(320, 200); c != (color.RGBA{220, 230, 240, 255}) {
		t.Fatalf("card background = %v", c)
	}
	btn := eng.Document().GetElementByID("button")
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
	eng.SendMouse(x, y, event.ButtonLeft, false, false)
	eng.SendMouse(x, y, event.ButtonLeft, true, false)
	if n := countPixels(readFrame(), color.RGBA{170, 50, 20, 255}); n < 100 {
		t.Fatalf("clicked button: %d updated fill pixels", n)
	}
}
