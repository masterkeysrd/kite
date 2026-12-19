//go:build e2e

package e2e

import (
	"context"
	"image"
	"image/color"
	"runtime"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/internal/kitedrive"
	"github.com/masterkeysrd/kite/x/osdrive"
)

const (
	textExample  = "./examples/gfx/text"
	desktopWait  = 10 * time.Second      // Bound asynchronous desktop and AX updates.
	pollInterval = 30 * time.Millisecond // Observe changes across display frames.
)

func TestMain(m *testing.M) {
	m.Run()
	_ = kitedrive.RemoveCaptureTool()
}

func TestCaptureToolSerializes(t *testing.T) {
	client := Launch(t, App{Example: textExample})
	opened, err := client.app.Window()
	check(t, err)
	w := settledWindow(t, opened)
	opts := osdrive.CaptureOptions{}
	warm, err := kitedrive.CaptureWindow(t.Context(), w.ID, opts)
	check(t, err)
	assertCapture(t, warm)

	const rounds = 3 // Repeat after the tool build is cached.
	for range rounds {
		capturePair(t, w.ID)
	}
}

func capturePair(t *testing.T, id osdrive.WindowID) {
	t.Helper()
	const (
		workers = 2               // Independent children sharing the default lock file.
		limit   = 5 * time.Second // A stalled native call takes about 30 seconds.
	)
	type result struct {
		shot    osdrive.Capture
		err     error
		elapsed time.Duration
	}
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	start := make(chan struct{})
	finished := make(chan result, workers)
	for range workers {
		go func() {
			<-start
			before := time.Now()
			shot, err := kitedrive.CaptureWindow(ctx, id, osdrive.CaptureOptions{})
			finished <- result{shot: shot, err: err, elapsed: time.Since(before)}
		}()
	}
	close(start)
	for range workers {
		got := <-finished
		check(t, got.err)
		if got.elapsed >= limit {
			t.Errorf("capture took %v", got.elapsed)
		}
		assertCapture(t, got.shot)
	}
}

func TestDesktopCapture(t *testing.T) {
	client := Launch(t, App{Example: textExample})
	opened, err := client.app.Window()
	check(t, err)
	w := settledWindow(t, opened)
	front, err := osdrive.Frontmost()
	check(t, err)
	if front.PID != w.Owner.PID || !w.OnScreen {
		t.Fatalf("unexpected window %+v", w)
	}

	screens, err := osdrive.Displays()
	check(t, err)
	if len(screens) == 0 || !screens[0].Main {
		t.Fatalf("main display missing: %+v", screens)
	}
	d, err := osdrive.DisplayByID(w.Display)
	check(t, err)
	if d.Scale <= 0 {
		t.Fatalf("invalid display %+v", d)
	}

	modes := []osdrive.CaptureMode{osdrive.WindowOnly, osdrive.OnScreen, osdrive.WithFrame}
	for _, mode := range modes {
		shot, err := kitedrive.CaptureWindow(t.Context(), w.ID, osdrive.CaptureOptions{Mode: mode})
		check(t, err)
		assertCapture(t, shot)
		if mode == osdrive.WithFrame {
			assertFrame(t, w.Bounds, shot.Bounds)
		}
		if mode != osdrive.WithFrame && shot.Bounds != w.Bounds {
			t.Errorf("bad bounds %+v", shot.Bounds)
		}
	}

	shot, err := kitedrive.CaptureDisplay(t.Context(), d.ID, osdrive.Rect{})
	check(t, err)
	assertCapture(t, shot)

	region := osdrive.Rect{
		Origin: osdrive.Point{X: 8, Y: 8},
		Size:   osdrive.Size{Width: 80, Height: 40},
	}
	crop, err := kitedrive.CaptureWindow(t.Context(), w.ID, osdrive.CaptureOptions{Region: region})
	check(t, err)
	region.Origin.X += w.Bounds.Origin.X
	region.Origin.Y += w.Bounds.Origin.Y
	if crop.Bounds != region || crop.Scale <= 0 || crop.Image == nil {
		t.Fatalf("bad crop %+v, want %+v", crop.Bounds, region)
	}
	size, s := crop.Image.Bounds().Size(), region.Size
	if float64(size.X) != s.Width*crop.Scale || float64(size.Y) != s.Height*crop.Scale {
		t.Errorf("crop pixels %v for %+v at %v", size, region, crop.Scale)
	}
}

// settledWindow returns the window once its bounds stop changing, because a
// window that is still opening reports different bounds on every read.
func settledWindow(t *testing.T, w osdrive.Window) osdrive.Window {
	t.Helper()
	const stable = 3 // Consecutive identical reads that end the open animation.
	var last osdrive.Window
	same := 0
	eventually(t, "window bounds settle", func() bool {
		live, err := osdrive.WindowByID(w.ID)
		check(t, err)
		if live.Bounds == last.Bounds {
			same++
		} else {
			same = 0
		}
		last = live

		return same >= stable
	})

	return last
}

func assertFrame(t *testing.T, window, frame osdrive.Rect) {
	t.Helper()
	if runtime.GOOS == "darwin" && frame.Size.Width <= window.Size.Width {
		t.Errorf("missing frame: %+v", frame)
	}
	if frame.Origin.X > window.Origin.X || frame.Origin.Y > window.Origin.Y ||
		frame.Origin.X+frame.Size.Width < window.Origin.X+window.Size.Width ||
		frame.Origin.Y+frame.Size.Height < window.Origin.Y+window.Size.Height {
		t.Errorf("frame %+v does not contain window %+v", frame, window)
	}
}

func assertCapture(t *testing.T, c osdrive.Capture) {
	t.Helper()
	if c.Image == nil || c.Scale <= 0 {
		t.Fatalf("missing capture: %+v", c)
	}
	size := c.Image.Bounds().Size()
	s := c.Bounds.Size
	if float64(size.X) != s.Width*c.Scale || float64(size.Y) != s.Height*c.Scale {
		t.Fatalf("pixels %v for %+v at %v", size, s, c.Scale)
	}
	if !varied(c.Image) {
		t.Fatal("blank capture")
	}
}

func varied(img image.Image) bool {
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

func TestCoveredWindow(t *testing.T) {
	client := Launch(t, App{Example: textExample})
	w, err := client.app.Window()
	check(t, err)
	cover := Launch(t, App{Example: "./examples/gfx/counter"})
	top, err := cover.app.Window()
	check(t, err)

	eventually(t, "composite shows covering window", func() bool {
		own, err := kitedrive.CaptureWindow(t.Context(), w.ID, osdrive.CaptureOptions{})
		check(t, err)
		assertCapture(t, own)
		opts := osdrive.CaptureOptions{Mode: osdrive.OnScreen}
		screen, err := kitedrive.CaptureWindow(t.Context(), w.ID, opts)
		check(t, err)
		overlay, err := kitedrive.CaptureWindow(t.Context(), top.ID, osdrive.CaptureOptions{})
		check(t, err)

		return showsCover(own, screen, overlay)
	})
	check(t, w.Focus())
	if runtime.GOOS == "linux" {
		eventually(t, "foreground after focus", func() bool {
			front, err := osdrive.Frontmost()

			return err == nil && front.PID == w.Owner.PID
		})
	}
	front, err := osdrive.Frontmost()
	check(t, err)
	if front.PID != w.Owner.PID {
		t.Fatalf("foreground after focus: %+v", front)
	}
}

func showsCover(own, screen, cover osdrive.Capture) bool {
	const step = 10 // Compare samples in the opaque interior of the cover.
	size := cover.Bounds.Size
	for y := size.Height / 4; y < size.Height*3/4; y += step {
		for x := size.Width / 4; x < size.Width*3/4; x += step {
			p := osdrive.Point{X: cover.Bounds.Origin.X + x, Y: cover.Bounds.Origin.Y + y}
			visible := pixel(screen, p)
			if visible.A != 0 && visible == pixel(cover, p) && visible != pixel(own, p) {
				return true
			}
		}
	}

	return false
}

func pixel(c osdrive.Capture, p osdrive.Point) color.RGBA {
	x := int((p.X - c.Bounds.Origin.X) * c.Scale)
	y := int((p.Y - c.Bounds.Origin.Y) * c.Scale)
	r, g, b, a := c.Image.At(x, y).RGBA()

	return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(a)}
}

func TestPointerSelection(t *testing.T) {
	client := Launch(t, App{Example: "./tests/e2e/testdata/word"})
	w, err := client.app.Window()
	check(t, err)
	session := guarded(t, w)
	const field = "id=words"
	n := client.Query(t, field)
	if n.Screen == nil {
		t.Fatal("field has no screen coordinates")
	}

	const inset = 28 // Inside the first word, past the field padding.
	p := osdrive.Point{
		X: float64(n.Screen.Origin.X) + inset,
		Y: float64(n.Screen.Origin.Y + n.Screen.Size.Height/2),
	}
	check(t, session.Mouse(osdrive.MouseEvent{Position: p, Count: 2}))
	eventually(t, "double-click selects watermelon", func() bool {
		return client.Query(t, field).Selection == [2]int{0, len("watermelon")}
	})

	end := p
	end.X += inset
	check(t, session.Drag(osdrive.DragOptions{From: p, To: end}))
	eventually(t, "drag selects part of first word", func() bool {
		span := client.Query(t, field).Selection

		return span[0] > 0 && span[0] < span[1] && span[1] < len("watermelon")
	})
}

func TestScrollExample(t *testing.T) {
	client := Launch(t, App{Example: textExample})
	w, err := client.app.Window()
	check(t, err)
	session := guarded(t, w)
	const field = "id=ime-input"
	before := client.Query(t, field)
	p := (&osdrive.Node{Bounds: w.Bounds}).Center()
	const lines = -5 // Move content up from its initial top position.
	check(t, session.Scroll(osdrive.ScrollEvent{Position: p, DeltaY: lines}))
	eventually(t, "scroll moves input up", func() bool {
		return client.Query(t, field).Rect.Origin.Y < before.Rect.Origin.Y
	})
}

func guarded(t *testing.T, w osdrive.Window) *osdrive.Session {
	t.Helper()
	session, err := osdrive.Open(osdrive.Config{Guard: osdrive.ProcessGuard(w.Owner.PID)})
	check(t, err)
	t.Cleanup(func() { check(t, session.Close()) })

	return session
}

func eventually(t *testing.T, description string, ready func() bool) {
	t.Helper()
	deadline := time.NewTimer(desktopWait)
	defer deadline.Stop()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for !ready() {
		select {
		case <-deadline.C:
			t.Fatalf("timed out: %s", description)
		case <-ticker.C:
		}
	}
}
