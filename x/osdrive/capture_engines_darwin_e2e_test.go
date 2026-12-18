//go:build e2e && darwin

package osdrive

import (
	"image"
	"image/color"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestCaptureEngines(t *testing.T) {
	w := exampleWindow(t, "text")
	d, err := DisplayByID(w.Display)
	if err != nil {
		t.Fatal(err)
	}

	region := Rect{Origin: Point{X: 24, Y: 16}, Size: Size{Width: 160, Height: 100}}
	shadow := region
	shadow.Origin.X = -region.Origin.X
	for _, tc := range []struct {
		name string
		plan capturePlan
	}{
		{name: "display", plan: d.plan(Rect{})},
		{name: "display crop", plan: d.plan(region)},
		{name: "window", plan: windowPlan(t, w, WindowOnly, Rect{})},
		{name: "window crop", plan: windowPlan(t, w, WindowOnly, region)},
		{name: "frame", plan: windowPlan(t, w, WithFrame, Rect{})},
		{name: "shadow crop", plan: windowPlan(t, w, WithFrame, shadow)},
		{name: "screen", plan: windowPlan(t, w, OnScreen, Rect{})},
		{name: "screen crop", plan: windowPlan(t, w, OnScreen, region)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := systemCapture()
			first := directCapture(t, r.coreGraphics, tc.plan)
			second := directCapture(t, r.screenCaptureKit, tc.plan)
			if first.Bounds != second.Bounds || first.Scale != second.Scale {
				t.Fatalf("geometry differs: %+v vs %+v", first, second)
			}
			if first.Image.Bounds().Size() != second.Image.Bounds().Size() {
				t.Fatalf("size differs: %v vs %v", first.Image.Bounds(), second.Image.Bounds())
			}
		})
	}
}

func TestCoveredCapture(t *testing.T) {
	w := exampleWindow(t, "text")
	cover := exampleWindow(t, "counter")
	take := systemCapture().screenCaptureKit
	own := directCapture(t, take, windowPlan(t, w, WindowOnly, Rect{}))
	screen := directCapture(t, take, windowPlan(t, w, OnScreen, Rect{}))
	top := directCapture(t, take, windowPlan(t, cover, WindowOnly, Rect{}))

	const step = 10 // Sample the opaque interior, away from the rounded edges.
	overlap := own.Bounds.intersect(top.Bounds)
	for y := overlap.Size.Height / 4; y < overlap.Size.Height*3/4; y += step {
		for x := overlap.Size.Width / 4; x < overlap.Size.Width*3/4; x += step {
			p := Point{X: overlap.Origin.X + x, Y: overlap.Origin.Y + y}
			visible := capturePixel(screen, p)
			matchesCover := visible.A != 0 && visible == capturePixel(top, p)
			if matchesCover && visible != capturePixel(own, p) {
				return
			}
		}
	}
	t.Fatalf("cover not distinguishable from window in %+v", overlap)
}

func windowPlan(t *testing.T, w Window, mode CaptureMode, region Rect) capturePlan {
	t.Helper()
	plan, err := w.plan(CaptureOptions{Mode: mode, Region: region})
	if err != nil {
		t.Fatal(err)
	}

	return plan
}

func directCapture(t *testing.T, take func(capturePlan) (Capture, error), p capturePlan) Capture {
	t.Helper()
	shot, err := take(p)
	if err != nil || shot.Image == nil || shot.Scale <= 0 {
		t.Fatalf("capture %+v: %v", p, err)
	}

	pixels := shot.Image.Bounds().Size()
	size := shot.Bounds.Size
	if float64(pixels.X) != size.Width*shot.Scale || float64(pixels.Y) != size.Height*shot.Scale {
		t.Fatalf("pixels %v for %+v at %v", pixels, size, shot.Scale)
	}
	if p.region == (Rect{}) && !hasDetail(shot.Image) {
		t.Fatalf("blank capture for %+v", p)
	}

	return shot
}

func hasDetail(img image.Image) bool {
	const step = 7 // Sample the interior rather than the shadow or title bar.
	size := img.Bounds().Size()
	first := img.At(size.X/2, size.Y/2)
	for y := size.Y / 4; y < size.Y*3/4; y += step {
		for x := size.X / 4; x < size.X*3/4; x += step {
			if img.At(x, y) != first {
				return true
			}
		}
	}

	return false
}

func capturePixel(shot Capture, p Point) color.RGBA {
	x := int((p.X - shot.Bounds.Origin.X) * shot.Scale)
	y := int((p.Y - shot.Bounds.Origin.Y) * shot.Scale)
	r, g, b, a := shot.Image.At(x, y).RGBA()

	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}
}

// Separate processes keep the package independent of Kite and its test driver.
func exampleWindow(t *testing.T, name string) Window {
	t.Helper()
	if p := Check(); !p.Unlocked || !p.Accessibility || !p.ScreenRecording {
		t.Skipf("desktop unavailable: %+v", p)
	}

	binary := filepath.Join(t.TempDir(), name)
	example := "../../examples/gfx/" + name
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, example)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v: %s", name, err, out)
	}

	cmd := exec.CommandContext(t.Context(), binary)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Wait() })

	return awaitWindow(t, cmd.Process.Pid)
}

func awaitWindow(t *testing.T, pid int) Window {
	t.Helper()
	const (
		limit  = 10 * time.Second      // Bound startup on a busy desktop.
		poll   = 30 * time.Millisecond // Observe separate animation frames.
		stable = 3                     // Equal consecutive bounds signal a settled window.
	)
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()

	var previous Window
	same := 0
	for {
		select {
		case <-deadline.C:
			t.Fatalf("window for PID %d did not settle", pid)
		case <-tick.C:
		}

		all, err := Windows(WindowOptions{PID: pid})
		if err != nil {
			t.Fatal(err)
		}
		if len(all) == 0 || all[0] != previous {
			same = 0
		} else {
			same++
		}
		if same >= stable {
			return previous
		}
		if len(all) > 0 {
			previous = all[0]
		}
	}
}
