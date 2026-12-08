package sni

import (
	"image"
	"image/color"

	"github.com/masterkeysrd/kite/internal/xdg"
)

// isGNOMEDesktop reports whether XDG_CURRENT_DESKTOP identifies a GNOME or
// Ubuntu Shell session whose top panel bar is dark regardless of light/dark mode.
func isGNOMEDesktop(xdgDesktop string) bool {
	return xdg.IsGNOME(xdgDesktop)
}

// isDarkTrayBar reports whether the desktop's system tray panel uses a dark
// background where monochrome template icons should be rendered in light ink.
func isDarkTrayBar(darkScheme bool, xdgDesktop string) bool {
	return darkScheme || isGNOMEDesktop(xdgDesktop)
}

// EncodeSNIPixmap encodes img as big-endian network-byte-order ARGB32 bytes
// per the org.kde.StatusNotifierItem IconPixmap specification.
func EncodeSNIPixmap(img image.Image) (w, h int32, argb []byte) {
	if img == nil {
		return 0, 0, nil
	}
	b := img.Bounds()
	if b.Empty() {
		return 0, 0, nil
	}
	w = int32(b.Dx())
	h = int32(b.Dy())
	argb = make([]byte, int(w)*int(h)*4)

	off := 0
	switch src := img.(type) {
	case *image.NRGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := src.Pix[src.PixOffset(b.Min.X, y):]
			for x := range int(w) {
				si := x * 4
				argb[off+0] = row[si+3]
				argb[off+1] = row[si+0]
				argb[off+2] = row[si+1]
				argb[off+3] = row[si+2]
				off += 4
			}
		}
		return w, h, argb
	case *image.RGBA:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			row := src.Pix[src.PixOffset(b.Min.X, y):]
			for x := range int(w) {
				si := x * 4
				a := row[si+3]
				if a == 0 {
					off += 4
					continue
				}
				if a == 0xff {
					argb[off+0] = 0xff
					argb[off+1] = row[si+0]
					argb[off+2] = row[si+1]
					argb[off+3] = row[si+2]
				} else {
					a32 := uint32(a)
					argb[off+0] = a
					argb[off+1] = uint8((uint32(row[si+0]) * 0xffff / a32) >> 8)
					argb[off+2] = uint8((uint32(row[si+1]) * 0xffff / a32) >> 8)
					argb[off+3] = uint8((uint32(row[si+2]) * 0xffff / a32) >> 8)
				}
				off += 4
			}
		}
		return w, h, argb
	}

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			argb[off+0] = c.A
			argb[off+1] = c.R
			argb[off+2] = c.G
			argb[off+3] = c.B
			off += 4
		}
	}
	return w, h, argb
}
