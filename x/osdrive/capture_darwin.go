package osdrive

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const (
	contentTimeout = 5 * time.Second // Include framework startup and window enumeration.
	imageTimeout   = 5 * time.Second // Bound a stalled screenshot service independently.
	resolutionBest = 1               // SCCaptureResolutionBest requests backing pixels.
)

var hasScreenshots = sync.OnceValue(func() bool {
	var kit screenKit
	if kit.load() != nil {
		return false
	}
	loadClasses()

	return clsManager != 0 && (scObject{id: clsManager}).responds(selImage)
})

// scRequest owns the submission block. The framework copies it for async use.
type scRequest struct {
	start   func(objc.Block) error
	retain  func(uintptr) uintptr
	release func(uintptr)
}

type scResult struct {
	ref uintptr
	err error
}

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

func (p capturePlan) snapshotImage(area Rect) (Capture, error) {
	content := scRequest{
		start: fetchContent,
		retain: func(id uintptr) uintptr {
			return uintptr(scObject{id: objc.ID(id)}.retain().id)
		},
		release: releaseObject,
	}
	ref, err := content.wait("SCShareableContent", contentTimeout)
	if err != nil {
		return Capture{}, err
	}

	shot := scRequest{
		start: func(block objc.Block) error {
			defer releaseObject(ref)

			return p.screenshot(scContent{id: objc.ID(ref)}, area, block)
		},
		retain:  cf.retain,
		release: cf.release,
	}
	image, err := shot.wait("SCScreenshotManager", imageTimeout)
	if err != nil {
		return Capture{}, err
	}

	return consumeImage(image, area)
}

func (p capturePlan) screenshot(content scContent, area Rect, block objc.Block) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer scObject{id: clsPool}.create().release()

	filter := p.filter(content)
	if filter.id == 0 {
		return fmt.Errorf("capture target: %w", ErrNotFound)
	}
	defer scObject(filter).release()

	origin := p.bounds.Origin
	if p.options == composite {
		origin = cg.bounds(p.display).points().Origin
	}

	config := scConfig(scObject{id: clsConfig}.create())
	defer scObject(config).release()
	if err := config.configure(p, area.relativeTo(origin), float64(filter.scale())); err != nil {
		return err
	}

	scManager{id: clsManager}.capture(filter, config, block)

	return nil
}

func (p capturePlan) filter(content scContent) scFilter {
	class := scFilter{id: clsFilter}
	if p.options == composite {
		list := content.displays()
		for i := range cf.count(list) {
			target := scTarget{id: objc.ID(cf.at(list, i))}
			if target.displayID() == p.display {
				excluded := scObject{id: clsArray}.create()
				defer excluded.release()

				return class.alloc().display(target, excluded)
			}
		}

		return scFilter{}
	}

	list := content.windows()
	for i := range cf.count(list) {
		target := scTarget{id: objc.ID(cf.at(list, i))}
		if target.windowID() == p.window && target.onScreen() {
			return class.alloc().window(target)
		}
	}

	return scFilter{}
}

func (c scConfig) configure(p capturePlan, source cgRect, scale float64) error {
	width := math.Round(source.Width * scale)
	height := math.Round(source.Height * scale)
	if !(width > 0 && height > 0) || c.id == 0 {
		return fmt.Errorf("invalid screenshot size: %w", ErrNotFound)
	}

	c.cursor(false)
	c.resolution(resolutionBest)
	c.width(uintptr(width))
	c.height(uintptr(height))
	c.source(source)
	if p.options == singleWindow {
		c.ignoreClip(true)
		c.ignoreShadow(p.flags&ignoreFrame != 0)
	}

	return nil
}

func (r Rect) relativeTo(origin Point) cgRect {
	return cgRect{
		X:      r.Origin.X - origin.X,
		Y:      r.Origin.Y - origin.Y,
		Width:  r.Size.Width,
		Height: r.Size.Height,
	}
}

// An unbuffered send transfers ownership only if the caller actually receives.
// The deadline covers submission too, in case the system service stalls there.
func (r scRequest) wait(operation string, timeout time.Duration) (uintptr, error) {
	result := make(chan scResult)
	finished := make(chan struct{})
	defer close(finished)

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	go r.submit(result, finished)

	select {
	case value := <-result:
		if value.err != nil {
			return 0, fmt.Errorf("%s: %w", operation, value.err)
		}

		return value.ref, nil
	case <-timer.C:
		return 0, fmt.Errorf("%s after %s: %w", operation, timeout, ErrTimeout)
	}
}

func (r scRequest) submit(result chan<- scResult, finished <-chan struct{}) {
	block := objc.NewBlock(func(_ objc.Block, ref uintptr, failure objc.ID) {
		select {
		case <-finished:
			return
		default:
		}

		value := r.borrow(ref, failure)
		select {
		case result <- value:
		case <-finished:
			if value.ref != 0 {
				r.release(value.ref)
			}
		}
	})
	defer block.Release()

	if err := r.start(block); err != nil {
		select {
		case result <- scResult{err: err}:
		case <-finished:
		}
	}
}

// Only retained references and copied error codes can outlive the callback.
func (r scRequest) borrow(ref uintptr, failure objc.ID) scResult {
	if failure != 0 {
		return scResult{err: captureFailure(scObject{id: failure}.code())}
	}
	if ref == 0 {
		return scResult{err: ErrNotFound}
	}

	return scResult{ref: r.retain(ref)}
}

func captureFailure(code int) error {
	const (
		declined  = -3801 // SCStreamErrorUserDeclined
		noWindows = -3813 // SCStreamErrorNoWindowList
		noScreens = -3814 // SCStreamErrorNoDisplayList
		missing   = -3815 // SCStreamErrorNoCaptureSource
	)
	switch code {
	case declined:
		return ErrPermission
	case noWindows, noScreens, missing:
		return ErrNotFound
	default:
		return fmt.Errorf("ScreenCaptureKit error %d", code)
	}
}

func fetchContent(block objc.Block) error {
	if !hasScreenshots() {
		return ErrUnsupported
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer scObject{id: clsPool}.create().release()
	scContent{id: clsContent}.fetch(block)

	return nil
}

func releaseObject(ref uintptr) {
	scObject{id: objc.ID(ref)}.release()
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
