package osdrive

import (
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"
)

func capture(p capturePlan) (Capture, error) {
	if cg.screenshot == nil {
		return Capture{}, ErrUnsupported
	}
	if !cg.capture() {
		return Capture{}, fmt.Errorf("screen recording: %w", ErrPermission)
	}

	available := p.bounds
	if p.options == singleWindow && p.flags&ignoreFrame == 0 {
		frame, err := frameBounds(p)
		if err != nil {
			return Capture{}, err
		}
		available = frame
	}
	area, err := p.area(available)
	if err != nil {
		return Capture{}, err
	}

	rect := cgRect{
		X:      area.Origin.X,
		Y:      area.Origin.Y,
		Width:  area.Size.Width,
		Height: area.Size.Height,
	}
	ref := cg.screenshot(rect, p.options, uint32(p.window), p.flags)
	if ref == 0 {
		return Capture{}, fmt.Errorf("capture %+v: %w", area, ErrNotFound)
	}
	defer cf.release(ref)
	img, err := copyImage(ref)
	if err != nil {
		return Capture{}, err
	}

	return measured(img, area)
}

// CGRectNull measures the shadow but gives no origin. Reserve the full excess
// on either side so even asymmetric shadows fit in a known global rectangle.
func frameBounds(p capturePlan) (Rect, error) {
	null := cgRect{X: math.Inf(1), Y: math.Inf(1)}
	plain := cg.screenshot(null, p.options, uint32(p.window), p.flags|ignoreFrame)
	if plain == 0 {
		return Rect{}, fmt.Errorf("window pixels: %w", ErrNotFound)
	}
	width, height := cg.width(plain), cg.height(plain)
	cf.release(plain)

	framed := cg.screenshot(null, p.options, uint32(p.window), p.flags)
	if framed == 0 {
		return Rect{}, fmt.Errorf("frame pixels: %w", ErrNotFound)
	}
	defer cf.release(framed)

	r := p.bounds
	scale := float64(width) / r.Size.Width
	if scale <= 0 {
		return Rect{}, fmt.Errorf("empty window: %w", ErrNotFound)
	}
	dx := math.Ceil(float64(max(0, cg.width(framed)-width)) / scale)
	dy := math.Ceil(float64(max(0, cg.height(framed)-height)) / scale)
	r.Origin.X -= dx
	r.Origin.Y -= dy
	r.Size.Width += 2 * dx
	r.Size.Height += 2 * dy

	return r, nil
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
