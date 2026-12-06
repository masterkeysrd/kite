//go:build linux

package text

import (
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/linux/freetype"
)

type linuxNativeFace struct {
	face *freetype.Face
}

var _ nativeFace = (*linuxNativeFace)(nil)

func openNativeFace(origin fontOrigin, weight style.FontWeight, italic, _ bool) nativeFace {
	var (
		face *freetype.Face
		err  error
	)
	switch {
	case origin.path != "":
		face, err = freetype.OpenFile(origin.path, origin.faceIndex, float32(weight), italic)
	case len(origin.data) > 0:
		face, err = freetype.OpenBytes(origin.data, origin.faceIndex, float32(weight), italic)
	default:
		return nil
	}
	if err != nil || face == nil {
		return nil
	}
	return &linuxNativeFace{face: face}
}

func (f *linuxNativeFace) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (GlyphBitmap, bool) {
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

func (f *linuxNativeFace) Close() {
	f.face.Close()
}
