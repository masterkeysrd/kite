//go:build windows

package text

import (
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/win32/dwrite"
)

type windowsNativeFace struct {
	face *dwrite.Face
}

var _ nativeFace = (*windowsNativeFace)(nil)

func openNativeFace(origin fontOrigin, weight style.FontWeight, italic, isColor bool) nativeFace {
	if isColor {
		return nil
	}
	var (
		face *dwrite.Face
		err  error
	)
	switch {
	case origin.path != "":
		face, err = dwrite.OpenFile(origin.path, origin.faceIndex, float32(weight), italic)
	case len(origin.data) > 0:
		face, err = dwrite.OpenBytes(origin.data, origin.faceIndex, float32(weight), italic)
	default:
		return nil
	}
	if err != nil || face == nil {
		return nil
	}
	return &windowsNativeFace{face: face}
}

func (f *windowsNativeFace) Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (GlyphBitmap, bool) {
	bmp, ok := f.face.Rasterize(glyphID, ppem, opticalSize, subpixelX, isColor)
	if !ok {
		return GlyphBitmap{}, false
	}
	return GlyphBitmap{
		Width:    bmp.Width,
		Height:   bmp.Height,
		BearingX: bmp.BearingX,
		BearingY: bmp.BearingY,
		Pixels:   bmp.Pixels,
		IsColor:  bmp.IsColor,
	}, true
}

func (f *windowsNativeFace) Close() {
	f.face.Close()
}
