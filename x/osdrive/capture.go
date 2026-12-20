package osdrive

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"
)

// Capture pairs backing pixels with their global point bounds and pixels per point.
type Capture struct {
	Image  image.Image
	Bounds Rect
	Scale  float64
}

// CaptureOptions selects a region relative to the object's origin in points.
// Zero Region includes the entire object. Mode applies only to windows.
// Timeout bounds the native capture call; zero or negative selects five seconds.
type CaptureOptions struct {
	Region  Rect
	Mode    CaptureMode
	Timeout time.Duration
}

// ErrTimeout indicates that a capture request exceeded its deadline.
var ErrTimeout = errors.New("osdrive: capture timed out")

// CaptureMode selects the layers included in a window capture.
type CaptureMode uint8

const (
	// WindowOnly excludes shadows and covering windows.
	WindowOnly CaptureMode = iota
	// WithFrame includes native frame margins and macOS shadows.
	WithFrame
	// OnScreen includes overlapping windows as displayed.
	OnScreen
)

const (
	composite      = 1      // kCGWindowListOptionOnScreenOnly
	singleWindow   = 1 << 3 // kCGWindowListOptionIncludingWindow
	ignoreFrame    = 1      // kCGWindowImageBoundsIgnoreFraming
	bestResolution = 1 << 3 // kCGWindowImageBestResolution
	pixelBytes     = 4      // Eight bits per BGRA component.
)

type capturePlan struct {
	display DisplayID
	bounds  Rect
	options uint32
	window  WindowID
	flags   uint32
	region  Rect
	timeout time.Duration
}

// deadline returns the request's timeout, or the default when unset.
func (p capturePlan) deadline() time.Duration {
	if p.timeout <= 0 {
		return desktopDeadline
	}

	return p.timeout
}

type bitmap struct {
	size   image.Point
	stride int
	pixels []byte
	opaque bool
}

// Capture reads the display composite at native resolution.
func (d Display) Capture(opts CaptureOptions) (Capture, error) {
	if opts.Mode != WindowOnly {
		return Capture{}, errors.New("osdrive: display cannot use window mode")
	}
	live, err := DisplayByID(d.ID)
	if err != nil {
		return Capture{}, err
	}

	p := live.plan(opts.Region)
	p.timeout = opts.Timeout

	return capture(p)
}

func (d Display) plan(region Rect) capturePlan {
	return capturePlan{
		display: d.ID,
		bounds:  d.Bounds,
		options: composite,
		flags:   bestResolution,
		region:  region,
	}
}

// Capture reads a visible window. Negative offsets can address its shadow
// with WithFrame. Regions are clipped to the available bounds.
func (w Window) Capture(opts CaptureOptions) (Capture, error) {
	live, err := w.refresh()
	if err != nil {
		return Capture{}, err
	}
	plan, err := live.plan(opts)
	if err != nil {
		return Capture{}, err
	}

	return capture(plan)
}

func (w Window) plan(opts CaptureOptions) (capturePlan, error) {
	if !w.OnScreen || w.Display == 0 {
		return capturePlan{}, fmt.Errorf("window %d: %w", w.ID, ErrNotFound)
	}
	p := capturePlan{
		display: w.Display,
		bounds:  w.Bounds,
		options: singleWindow,
		window:  w.ID,
		flags:   bestResolution,
		region:  opts.Region,
		timeout: opts.Timeout,
	}
	switch opts.Mode {
	case WindowOnly:
		p.flags |= ignoreFrame
	case WithFrame:
	case OnScreen:
		p.options, p.window = composite, 0
	default:
		return capturePlan{}, errors.New("osdrive: invalid capture mode")
	}

	return p, nil
}

func (p capturePlan) area(available Rect) (Rect, error) {
	r := p.region
	if r == (Rect{}) {
		return available, nil
	}
	r.Origin.X += p.bounds.Origin.X
	r.Origin.Y += p.bounds.Origin.Y
	r = r.intersect(available)
	if !(r.Size.Width > 0 && r.Size.Height > 0) {
		return Rect{}, errors.New("osdrive: empty region")
	}

	return r, nil
}

func (b bitmap) rgba() (*image.RGBA, error) {
	width, height := b.size.X, b.size.Y
	invalid := width <= 0 || height <= 0 || b.stride <= 0
	if invalid || width > b.stride/pixelBytes || height > len(b.pixels)/b.stride {
		return nil, errors.New("osdrive: invalid BGRA dimensions")
	}

	dst := image.NewRGBA(image.Rectangle{Max: b.size})
	for y := range height {
		row := b.pixels[y*b.stride:]
		for x := range width {
			i := x * pixelBytes
			out := dst.Pix[y*dst.Stride+i:]
			out[0], out[1], out[2], out[3] = row[i+2], row[i+1], row[i], row[i+3]
			if b.opaque {
				out[3] = math.MaxUint8
			}
		}
	}

	return dst, nil
}

func measured(img image.Image, bounds Rect) (Capture, error) {
	size := img.Bounds().Size()
	scale := float64(size.X) / bounds.Size.Width
	if scale <= 0 || size.Y <= 0 || math.Round(bounds.Size.Height*scale) != float64(size.Y) {
		return Capture{}, fmt.Errorf("osdrive: inconsistent pixels %v for %+v", size, bounds)
	}
	bounds.Size.Height = float64(size.Y) / scale

	return Capture{Image: img, Bounds: bounds, Scale: scale}, nil
}
