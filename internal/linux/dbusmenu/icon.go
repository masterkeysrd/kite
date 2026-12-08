package dbusmenu

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// TintTemplateImage recolors non-transparent pixels of a monochrome template
// icon for dark or light backgrounds while preserving each pixel's alpha.
// Non-template icons (template == false) are returned unchanged.
func TintTemplateImage(img image.Image, template, darkBackground bool) image.Image {
	if !template || img == nil {
		return img
	}
	b := img.Bounds()
	if b.Empty() {
		return img
	}
	var fg uint8 = 0x1C
	if darkBackground {
		fg = 0xF5
	}
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	switch src := img.(type) {
	case *image.NRGBA:
		for y := range h {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * dst.Stride
			for x := range w {
				a := src.Pix[srcOff+x*4+3]
				if a != 0 {
					di := dstOff + x*4
					dst.Pix[di+0] = fg
					dst.Pix[di+1] = fg
					dst.Pix[di+2] = fg
					dst.Pix[di+3] = a
				}
			}
		}
		return dst
	case *image.RGBA:
		for y := range h {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * dst.Stride
			for x := range w {
				a := src.Pix[srcOff+x*4+3]
				if a != 0 {
					di := dstOff + x*4
					dst.Pix[di+0] = fg
					dst.Pix[di+1] = fg
					dst.Pix[di+2] = fg
					dst.Pix[di+3] = a
				}
			}
		}
		return dst
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		dstOff := (y - b.Min.Y) * dst.Stride
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A == 0 {
				continue
			}
			di := dstOff + (x-b.Min.X)*4
			dst.Pix[di+0] = fg
			dst.Pix[di+1] = fg
			dst.Pix[di+2] = fg
			dst.Pix[di+3] = c.A
		}
	}
	return dst
}

// EncodePNG encodes img as PNG bytes for com.canonical.dbusmenu icon-data.
func EncodePNG(img image.Image) []byte {
	if img == nil || img.Bounds().Empty() {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
