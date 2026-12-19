package osdrive

import (
	"image"
	"unsafe"

	win "golang.org/x/sys/windows"
)

type dibHeader struct {
	size               uint32
	width, height      int32
	planes, bits       uint16
	compression, bytes uint32
	xDensity, yDensity int32
	used, important    uint32
}

var gdi = win.NewLazySystemDLL("gdi32.dll")

func capture(p capturePlan) (Capture, error) { return boundedCapture(p, captureWin) }

func captureWin(p capturePlan) (Capture, error) {
	if _, err := Request(); err != nil {
		return Capture{}, err
	}
	defer physicalThread()()
	d, err := winDesktop()
	if err != nil {
		return Capture{}, err
	}
	m, err := d.monitor(p.display)
	if err != nil {
		return Capture{}, err
	}

	available := d.rectangle(p.bounds, m.scale)
	surface := available
	if p.window != 0 {
		frame, outer := winBounds(uintptr(p.window))
		surface = outer
		available = p.windowArea(frame, outer)
	}
	shot, r, err := d.region(p, available)
	if err != nil {
		return Capture{}, err
	}
	if p.window == 0 {
		surface = r
	}
	shot.Image, err = winBitmap(uintptr(p.window), surface, r.Sub(surface.Min))

	return shot, err
}

func winBitmap(hwnd uintptr, surface, crop image.Rectangle) (image.Image, error) {
	const bitsPerPixel = 32 // BI_RGB with a negative height is top-down BGRX.
	screen, _, _ := user.NewProc("GetDC").Call(0)
	if screen == 0 {
		return nil, ErrPermission
	}
	defer user.NewProc("ReleaseDC").Call(0, screen)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(screen)
	if dc == 0 {
		return nil, ErrPermission
	}
	defer gdi.NewProc("DeleteDC").Call(dc)

	header := dibHeader{
		width:  int32(surface.Dx()),
		height: -int32(surface.Dy()),
		planes: 1,
		bits:   bitsPerPixel,
	}
	header.size = uint32(unsafe.Sizeof(header))
	var data *byte
	bmp, _, _ := gdi.NewProc("CreateDIBSection").Call(
		screen,
		uintptr(unsafe.Pointer(&header)),
		0,
		uintptr(unsafe.Pointer(&data)),
		0,
		0,
	)
	if bmp == 0 || data == nil {
		return nil, ErrPermission
	}
	defer gdi.NewProc("DeleteObject").Call(bmp)
	selectObject := gdi.NewProc("SelectObject")
	old, _, _ := selectObject.Call(dc, bmp)
	if old == 0 {
		return nil, ErrPermission
	}
	defer selectObject.Call(dc, old)

	if err := renderWin(hwnd, screen, dc, surface); err != nil {
		return nil, err
	}
	gdi.NewProc("GdiFlush").Call()
	stride := surface.Dx() * pixelBytes
	b := bitmap{
		size:   surface.Size(),
		stride: stride,
		pixels: unsafe.Slice(data, stride*surface.Dy()),
		opaque: true,
	}
	img, err := b.rgba()
	if err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rectangle{Max: crop.Size()})
	for y := range crop.Dy() {
		start := img.PixOffset(crop.Min.X, crop.Min.Y+y)
		copy(out.Pix[y*out.Stride:], img.Pix[start:start+out.Stride])
	}

	return out, nil
}

func renderWin(hwnd, screen, dc uintptr, r image.Rectangle) error {
	const (
		fullContent = 2                       // PW_RENDERFULLCONTENT for GPU windows.
		copyLayers  = 0x00cc0020 | 0x40000000 // SRCCOPY | CAPTUREBLT
	)
	var ok uintptr
	var err error
	if hwnd != 0 {
		ok, _, err = user.NewProc("PrintWindow").Call(hwnd, dc, fullContent)
	} else {
		ok, _, err = gdi.NewProc("BitBlt").Call(
			dc,
			0,
			0,
			uintptr(r.Dx()),
			uintptr(r.Dy()),
			screen,
			uintptr(r.Min.X),
			uintptr(r.Min.Y),
			copyLayers,
		)
	}
	if ok != 0 {
		return nil
	}
	switch err {
	case win.ERROR_INVALID_WINDOW_HANDLE, win.ERROR_INVALID_HANDLE:
		return ErrNotFound
	case win.ERROR_TIMEOUT:
		return ErrTimeout
	default:
		return ErrPermission
	}
}
