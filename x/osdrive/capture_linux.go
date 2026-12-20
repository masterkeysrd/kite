package osdrive

import (
	"image"
	"sync"
	"unsafe"
)

type xImage struct {
	_, height, _, _                 int32
	data                            *byte
	order, _, _, _, _, stride, bits int32
	red, green, blue                uintptr
}

var (
	xComposite    compositeLibrary
	loadComposite = sync.OnceValue(xComposite.load)
)

func capture(p capturePlan) (Capture, error) {
	if waylandActive() {
		return boundedCapture(p, captureWayland)
	}

	return boundedCapture(p, captureX)
}

func captureX(p capturePlan) (Capture, error) {
	c, err := connectX()
	if err != nil {
		return Capture{}, err
	}
	defer c.close()
	d, err := c.desktop()
	if err != nil {
		return Capture{}, err
	}
	m, err := d.monitor(p.display)
	if err != nil {
		return Capture{}, err
	}
	available := d.rectangle(p.bounds, m.scale)
	if p.window == 0 {
		root := c.geometry(c.root)
		shot, r, err := d.region(p, available.Intersect(root.pixels))
		if err != nil {
			return Capture{}, err
		}
		shot.Image, err = c.image(c.root, r)

		return shot, err
	}

	frame, err := c.frame(uintptr(p.window))
	if err != nil {
		return Capture{}, err
	}
	area := p.windowArea(available, frame.pixels)
	shot, r, err := d.region(p, area)
	if err != nil {
		return Capture{}, err
	}
	shot.Image, err = c.windowPixels(frame, r)

	return shot, err
}

func (c *xConnection) tree(w uintptr) (uintptr, []uintptr, error) {
	var root, parent uintptr
	var items *uintptr
	var count uint32
	if xlib.tree(c.d, w, &root, &parent, &items, &count) == 0 {
		return 0, nil, ErrNotFound
	}
	if items != nil {
		defer xlib.free((*byte)(unsafe.Pointer(items)))
	}

	return parent, append([]uintptr(nil), unsafe.Slice(items, count)...), nil
}

// Compositors redirect root children, including the WM's reparenting frame.
func (c *xConnection) frame(w uintptr) (nativeWindow, error) {
	const maxParents = 32 // Bound traversal if the WM reparents during discovery.
	for range maxParents {
		parent, _, err := c.tree(w)
		if err != nil {
			return nativeWindow{}, err
		}
		if parent == c.root {
			frame := c.geometry(w)
			if frame.id == 0 || frame.hidden {
				return nativeWindow{}, ErrNotFound
			}

			return frame, nil
		}
		w = parent
	}

	return nativeWindow{}, ErrNotFound
}

func (c *xConnection) windowPixels(frame nativeWindow, r image.Rectangle) (image.Image, error) {
	const namedPixmap = 2 // Composite 0.2 introduced NameWindowPixmap.
	var major, minor int32
	id := uintptr(frame.id)
	available := loadComposite() == nil && xComposite.version(c.d, &major, &minor) != 0
	if available && (major > 0 || minor >= namedPixmap) {
		pixmap := xComposite.pixmap(c.d, id)
		err := c.check()
		if err == nil && pixmap != 0 {
			defer xlib.freePixmap(c.d, pixmap)

			return c.image(pixmap, r.Sub(frame.pixels.Min))
		}
		if err != nil && err != ErrUnsupported {
			return nil, err
		}
	}

	_, ids, err := c.tree(c.root)
	if err != nil {
		return nil, err
	}
	if err := uncovered(frontToBack(ids), frame.id, r, c.geometry); err != nil {
		return nil, err
	}

	return c.image(id, r.Sub(frame.pixels.Min))
}

func (c *xConnection) image(drawable uintptr, r image.Rectangle) (image.Image, error) {
	const (
		zPixmap   = 2  // Packed pixels rather than bit planes.
		bgrx      = 32 // TrueColor on little-endian X servers.
		redMask   = 0xff0000
		greenMask = 0xff00
		blueMask  = 0xff
	)
	img := xlib.image(
		c.d,
		drawable,
		int32(r.Min.X),
		int32(r.Min.Y),
		uint32(r.Dx()),
		uint32(r.Dy()),
		^uintptr(0),
		zPixmap,
	)
	if img != nil {
		defer xlib.destroy(img)
	}
	if err := c.check(); err != nil {
		return nil, err
	}
	if img == nil || img.data == nil {
		return nil, ErrNotFound
	}
	masks := img.red == redMask && img.green == greenMask && img.blue == blueMask
	pixmap := img.red|img.green|img.blue == 0
	if img.bits != bgrx || img.order != 0 || !masks && !pixmap || img.stride <= 0 {
		return nil, ErrUnsupported
	}
	b := bitmap{
		size:   r.Size(),
		stride: int(img.stride),
		pixels: unsafe.Slice(img.data, int(img.stride)*int(img.height)),
		opaque: true,
	}

	return b.rgba()
}
