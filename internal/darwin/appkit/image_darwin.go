//go:build darwin

package appkit

import (
	"image"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
)

// NewImageFromGoImage constructs a retained NSImage from img sized to
// (logicalW, logicalH) points (defaulting to pixel dimensions when <= 0).
// Callers own the returned Image and should call Release when finished.
func NewImageFromGoImage(img image.Image, logicalW, logicalH float64, template bool) Image {
	if EnsureInitialized() != nil {
		return Image{}
	}
	rgba, w, h := ImageToRGBA(img)
	if len(rgba) == 0 || w <= 0 || h <= 0 {
		return Image{}
	}
	if logicalW <= 0 {
		logicalW = float64(w)
	}
	if logicalH <= 0 {
		logicalH = float64(h)
	}

	colorSpace := calibratedRGBColorSpace
	if colorSpace == 0 {
		colorSpace = foundation.NewString("NSCalibratedRGBColorSpace").ID()
	}

	repAlloc := foundation.Send0(clsNSBitmapImageRep, selAlloc)
	rep := msgInitBitmap(
		repAlloc,
		selInitWithBitmapDataPlanes,
		0,
		w,
		h,
		8,
		4,
		true,
		false,
		colorSpace,
		w*4,
		32,
	)
	if rep == 0 {
		return Image{}
	}

	ptr := foundation.SendPtr(rep, selBitmapData)
	if ptr == nil {
		foundation.Release(rep)
		return Image{}
	}
	copy(unsafe.Slice((*byte)(ptr), len(rgba)), rgba)

	imgAlloc := foundation.Send0(clsNSImage, selAlloc)
	nsImg := Image{msgInitWithSize(imgAlloc, selInitWithSize, foundation.Size{
		Width:  logicalW,
		Height: logicalH,
	})}
	if nsImg.IsNil() {
		foundation.Release(rep)
		return Image{}
	}

	foundation.Send1(nsImg.id, selAddRepresentation, uintptr(rep))
	foundation.Release(rep)
	nsImg.SetTemplate(template)
	return nsImg
}
