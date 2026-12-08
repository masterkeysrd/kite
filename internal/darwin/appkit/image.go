package appkit

import "image"

// ImageToRGBA converts img into tightly-packed top-down 32-bit premultiplied
// RGBA bytes ([R, G, B, A] per pixel) suitable for NSBitmapImageRep.
func ImageToRGBA(img image.Image) (rgba []byte, width, height int) {
	if img == nil {
		return nil, 0, 0
	}
	b := img.Bounds()
	if b.Empty() {
		return nil, 0, 0
	}

	width = b.Dx()
	height = b.Dy()
	out := make([]byte, width*height*4)

	switch src := img.(type) {
	case *image.RGBA:
		rowBytes := width * 4
		for y := range height {
			srcOff := src.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * rowBytes
			copy(out[dstOff:dstOff+rowBytes], src.Pix[srcOff:srcOff+rowBytes])
		}
		return out, width, height
	case *image.NRGBA:
		for y := range height {
			row := src.Pix[src.PixOffset(b.Min.X, b.Min.Y+y):]
			dstRow := y * width * 4
			for x := range width {
				si := x * 4
				di := dstRow + si
				a := row[si+3]
				switch a {
				case 0:
				case 0xff:
					out[di+0] = row[si+0]
					out[di+1] = row[si+1]
					out[di+2] = row[si+2]
					out[di+3] = 0xff
				default:
					a32 := uint32(a)
					out[di+0] = min(uint8(((uint32(row[si+0])*0x101*a32)/0xff)>>8), a)
					out[di+1] = min(uint8(((uint32(row[si+1])*0x101*a32)/0xff)>>8), a)
					out[di+2] = min(uint8(((uint32(row[si+2])*0x101*a32)/0xff)>>8), a)
					out[di+3] = a
				}
			}
		}
		return out, width, height
	}

	for y := range height {
		rowOff := y * width * 4
		sy := b.Min.Y + y
		for x := range width {
			r16, g16, b16, a16 := img.At(b.Min.X+x, sy).RGBA()
			a8 := uint8(a16 >> 8)
			r8 := min(uint8(r16>>8), a8)
			g8 := min(uint8(g16>>8), a8)
			b8 := min(uint8(b16>>8), a8)
			px := rowOff + x*4
			out[px] = r8
			out[px+1] = g8
			out[px+2] = b8
			out[px+3] = a8
		}
	}
	return out, width, height
}
