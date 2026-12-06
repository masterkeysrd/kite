//go:build darwin

package text

import (
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/darwin/coretext"
)

type darwinNativeFace struct {
	face *coretext.Face
}

var _ nativeFace = (*darwinNativeFace)(nil)

func openNativeFace(origin fontOrigin, weight style.FontWeight, italic, _ bool) nativeFace {
	var (
		face *coretext.Face
		err  error
	)
	switch {
	case origin.path != "":
		face, err = coretext.OpenFile(origin.path, origin.faceIndex, float32(weight), italic)
	case len(origin.data) > 0:
		face, err = coretext.OpenBytes(origin.data, origin.faceIndex, float32(weight), italic)
	default:
		return nil
	}
	if err != nil || face == nil {
		return nil
	}
	return &darwinNativeFace{face: face}
}

func (f *darwinNativeFace) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (GlyphBitmap, bool) {
	bmp, ok := f.face.Rasterize(glyphID, ppem, opticalSize, subpixelX, isColor)
	if !ok {
		return GlyphBitmap{}, false
	}
	pixels := bmp.Pixels
	if bmp.IsColor && len(pixels) > 0 {
		pixels = premulToStraightRGBA(pixels)
	}
	return GlyphBitmap{
		Width:    bmp.Width,
		Height:   bmp.Height,
		BearingX: bmp.BearingX,
		BearingY: bmp.BearingY,
		Pixels:   pixels,
		IsColor:  bmp.IsColor,
	}, true
}

func (f *darwinNativeFace) Close() {
	f.face.Close()
}
