package osdrive

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	baselineDPI     = 96              // Windows DIPs and Xft's default point density.
	desktopDeadline = 5 * time.Second // Bound synchronous foreign capture calls.
)

type monitor struct {
	id     DisplayID
	pixels image.Rectangle
	scale  float64
	main   bool
}

type desktop struct {
	origin   image.Point
	monitors []monitor
}

type nativeWindow struct {
	id     WindowID
	owner  App
	title  string
	pixels image.Rectangle
	hidden bool
}

func verifiedOwner(active func() uintptr, owner func(uintptr) (App, error)) (App, error) {
	id := active()
	if id == 0 {
		return App{}, ErrNotFound
	}
	app, err := owner(id)
	if err != nil {
		return App{}, err
	}
	if app.PID <= 0 || active() != id {
		return App{}, ErrNotFound
	}

	return app, nil
}

func xFailure(code uint32) error {
	const (
		badWindow   = 3 // Stale resource IDs.
		badPixmap   = 4
		badDrawable = 9
		badAccess   = 10 // Server policy denial.
	)
	switch code {
	case 0:
		return nil
	case badWindow, badPixmap, badDrawable:
		return ErrNotFound
	case badAccess:
		return ErrPermission
	default:
		return ErrUnsupported
	}
}

func desktopScale(gdk, qt, resources string) float64 {
	for _, value := range []string{gdk, qt} {
		if n, err := strconv.ParseFloat(value, 64); err == nil && n > 0 && !math.IsInf(n, 0) {
			return n
		}
	}

	for line := range strings.SplitSeq(resources, "\n") {
		if rest, ok := strings.CutPrefix(line, "Xft.dpi:"); ok {
			dpi, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
			if err == nil && dpi > 0 && !math.IsInf(dpi, 0) {
				return dpi / baselineDPI
			}
		}
	}

	return 1
}

func newDesktop(monitors []monitor) (desktop, error) {
	if len(monitors) == 0 {
		return desktop{}, ErrNotFound
	}

	for i, m := range monitors {
		if m.main {
			monitors[0], monitors[i] = m, monitors[0]

			break
		}
	}

	return desktop{origin: monitors[0].pixels.Min, monitors: monitors}, nil
}

func (d desktop) displays() []Display {
	out := make([]Display, len(d.monitors))
	for i, m := range d.monitors {
		out[i] = Display{
			ID:     m.id,
			Main:   i == 0,
			Bounds: d.points(m.pixels, m.scale),
			Scale:  m.scale,
		}
	}

	return out
}

func (d desktop) points(r image.Rectangle, scale float64) Rect {
	p := r.Min.Sub(d.origin)

	return Rect{
		Origin: Point{X: float64(p.X) / scale, Y: float64(p.Y) / scale},
		Size:   Size{Width: float64(r.Dx()) / scale, Height: float64(r.Dy()) / scale},
	}
}

func (d desktop) pixel(p Point, scale float64) image.Point {
	return image.Pt(int(math.Round(p.X*scale)), int(math.Round(p.Y*scale))).Add(d.origin)
}

func absoluteAxis(offset, size int) int32 {
	const units = 1 << 16 // SendInput uses normalized virtual-desktop coordinates.

	return int32((int64(offset)*units + units/2) / int64(size))
}

func (d desktop) pointer(p Point, preferred DisplayID) (image.Point, error) {
	var candidate image.Point
	found := false
	for _, m := range d.monitors {
		pixel := d.pixel(p, m.scale)
		if pixel.In(m.pixels) {
			if preferred == m.id {
				return pixel, nil
			}
			candidate, found = pixel, true
		}
	}
	if !found {
		return image.Point{}, ErrNotFound
	}

	return candidate, nil
}

func (d desktop) monitor(id DisplayID) (monitor, error) {
	for _, m := range d.monitors {
		if m.id == id {
			return m, nil
		}
	}

	return monitor{}, ErrNotFound
}

func (d desktop) window(n nativeWindow) Window {
	var id DisplayID
	best, scale := 0, d.monitors[0].scale
	for _, m := range d.monitors {
		part := n.pixels.Intersect(m.pixels)
		if area := part.Dx() * part.Dy(); area > best {
			best, id, scale = area, m.id, m.scale
		}
	}

	return Window{
		ID:       n.id,
		Owner:    n.owner,
		Title:    n.title,
		Bounds:   d.points(n.pixels, scale),
		OnScreen: !n.hidden && id != 0,
		Display:  id,
	}
}

func (d desktop) list(
	ids []uintptr,
	opts WindowOptions,
	lookup func(uintptr) nativeWindow,
) []Window {
	var out []Window
	for _, id := range ids {
		n := lookup(id)
		if n.id == 0 || opts.PID != 0 && opts.PID != n.owner.PID {
			continue
		}
		w := d.window(n)
		if opts.IncludeAll || w.OnScreen {
			out = append(out, w)
		}
	}

	return out
}

func frontToBack(stacking []uintptr) []uintptr {
	slices.Reverse(stacking)

	return stacking
}

func (d desktop) region(
	p capturePlan,
	available image.Rectangle,
) (Capture, image.Rectangle, error) {
	m, err := d.monitor(p.display)
	if err != nil {
		return Capture{}, image.Rectangle{}, err
	}
	area, err := p.area(d.points(available, m.scale))
	if err != nil {
		return Capture{}, image.Rectangle{}, err
	}

	start := d.pixel(area.Origin, m.scale)
	width := int(math.Round(area.Size.Width * m.scale))
	height := int(math.Round(area.Size.Height * m.scale))
	r := image.Rectangle{Min: start, Max: start.Add(image.Pt(width, height))}.Intersect(available)
	if r.Empty() {
		return Capture{}, image.Rectangle{}, ErrNotFound
	}
	area.Size = d.points(r, m.scale).Size

	return Capture{Bounds: area, Scale: m.scale}, r, nil
}

func (d desktop) rectangle(r Rect, scale float64) image.Rectangle {
	start := d.pixel(r.Origin, scale)
	size := d.pixel(Point{X: r.Size.Width, Y: r.Size.Height}, scale).Sub(d.origin)

	return image.Rectangle{Min: start, Max: start.Add(size)}
}

func (p capturePlan) windowArea(content, frame image.Rectangle) image.Rectangle {
	if p.flags&ignoreFrame != 0 {
		return content
	}

	return frame
}

func uncovered(
	ids []uintptr,
	target WindowID,
	r image.Rectangle,
	lookup func(uintptr) nativeWindow,
) error {
	for _, id := range ids {
		if WindowID(id) == target {
			return nil
		}
		above := lookup(id)
		if above.id == 0 || !above.hidden && above.pixels.Overlaps(r) {
			return ErrUnsupported
		}
	}

	return ErrNotFound
}

// captureGate serializes synchronous native captures process-wide.
var captureGate = newCaptureLimiter()

// captureLimiter admits one native capture call at a time. A call that outlives
// its deadline keeps the slot, so wedged OS calls never pile up goroutines.
type captureLimiter struct {
	slot chan struct{}
}

func newCaptureLimiter() *captureLimiter {
	return &captureLimiter{slot: make(chan struct{}, 1)}
}

func boundedCapture(p capturePlan, take func(capturePlan) (Capture, error)) (Capture, error) {
	return captureGate.run(p, take)
}

// run waits for the slot and then for take, both within the plan's deadline.
func (l *captureLimiter) run(
	p capturePlan,
	take func(capturePlan) (Capture, error),
) (Capture, error) {
	type result struct {
		shot Capture
		err  error
	}

	timer := time.NewTimer(p.deadline())
	defer timer.Stop()

	select {
	case l.slot <- struct{}{}:
	case <-timer.C:
		return Capture{}, ErrTimeout
	}

	done := make(chan result, 1)
	go func() {
		defer func() { <-l.slot }()

		shot, err := take(p)
		done <- result{shot: shot, err: err}
	}()

	select {
	case got := <-done:
		return got.shot, got.err
	case <-timer.C:
		return Capture{}, ErrTimeout
	}
}
