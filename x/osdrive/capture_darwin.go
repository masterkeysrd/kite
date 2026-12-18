package osdrive

import (
	"errors"
	"fmt"
	"image"
	"unsafe"
)

type captureRuntime struct {
	allowed func() bool
	quartz  func(capturePlan, Rect) (Capture, error)
	kit     func(capturePlan, Rect) (Capture, error)
}

func systemCapture() captureRuntime {
	r := captureRuntime{allowed: cg.capture, kit: capturePlan.snapshotImage}
	if cg.screenshot != nil {
		r.quartz = capturePlan.windowListImage
	}

	return r
}

var errEmptyImage = fmt.Errorf("capture returned no image: %w", ErrNotFound)

// selectCapture switches only when the symbol is absent or returns no image.
func (r captureRuntime) selectCapture(p capturePlan) (Capture, error) {
	if r.quartz != nil {
		shot, err := r.coreGraphics(p)
		if !errors.Is(err, errEmptyImage) {
			return shot, err
		}
	}

	return r.screenCaptureKit(p)
}

func (r captureRuntime) coreGraphics(p capturePlan) (Capture, error) {
	shot, err := r.read(p, r.quartz)
	if err == nil && shot.Image == nil {
		return Capture{}, errEmptyImage
	}

	return shot, err
}

func (r captureRuntime) screenCaptureKit(p capturePlan) (Capture, error) {
	return r.read(p, r.kit)
}

func (r captureRuntime) read(
	p capturePlan,
	take func(capturePlan, Rect) (Capture, error),
) (Capture, error) {
	if take == nil {
		return Capture{}, ErrUnsupported
	}
	if !r.allowed() {
		return Capture{}, fmt.Errorf("screen recording: %w", ErrPermission)
	}

	area, err := p.area(p.available())
	if err != nil {
		return Capture{}, err
	}

	return take(p, area)
}

// ScreenCaptureKit exposes no shadow origin. Use the same transparent canvas
// in both engines so negative regions address identical points.
func (p capturePlan) available() Rect {
	const margin = 128 // Points on each side to accommodate asymmetric window shadows.
	r := p.bounds
	if p.options == singleWindow && p.flags&ignoreFrame == 0 {
		r.Origin.X -= margin
		r.Origin.Y -= margin
		r.Size.Width += 2 * margin
		r.Size.Height += 2 * margin
	}

	return r
}

func (p capturePlan) windowListImage(area Rect) (Capture, error) {
	ref := cg.screenshot(area.relativeTo(Point{}), p.options, uint32(p.window), p.flags)
	if ref == 0 {
		return Capture{}, nil
	}

	return consumeImage(ref, area)
}

func (r Rect) relativeTo(origin Point) cgRect {
	return cgRect{
		X:      r.Origin.X - origin.X,
		Y:      r.Origin.Y - origin.Y,
		Width:  r.Size.Width,
		Height: r.Size.Height,
	}
}

func capture(p capturePlan) (Capture, error) {
	return systemCapture().selectCapture(p)
}

func consumeImage(ref uintptr, area Rect) (Capture, error) {
	defer cf.release(ref)
	img, err := copyImage(ref)
	if err != nil {
		return Capture{}, err
	}

	return measured(img, area)
}

func copyImage(ref uintptr) (*image.RGBA, error) {
	const (
		bits      = 32     // Quartz BGRA depth.
		orderMask = 0x7000 // kCGBitmapByteOrderMask
		little    = 0x2000 // kCGBitmapByteOrder32Little
		alphaMask = 0x1f   // kCGBitmapAlphaInfoMask
		skipFirst = 6      // kCGImageAlphaNoneSkipFirst
	)
	info := cg.info(ref)
	if cg.bits(ref) != bits || info&orderMask != little {
		return nil, errors.New("osdrive: expected a 32-bit BGRA screen image")
	}

	data := cg.data(cg.provider(ref))
	if data == 0 {
		return nil, errors.New("osdrive: missing pixels")
	}
	defer cf.release(data)
	b := bitmap{
		size:   image.Pt(cg.width(ref), cg.height(ref)),
		stride: cg.stride(ref),
		pixels: unsafe.Slice(cf.bytes(data), cf.length(data)),
		opaque: info&alphaMask == skipFirst || info&alphaMask == 0,
	}

	return b.rgba()
}
