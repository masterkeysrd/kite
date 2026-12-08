package win32

import (
	"image"
	"math"
)

// ImageToPremultipliedBGRA converts and scales img into top-down 32-bit
// premultiplied BGRA bytes ([B, G, R, A] per pixel) suitable for Win32
// CreateDIBSection bitmaps (with negative biHeight) and HICONs.
func ImageToPremultipliedBGRA(img image.Image, dstW, dstH int) []byte {
	if img == nil || dstW <= 0 || dstH <= 0 {
		return nil
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return nil
	}

	srcW := bounds.Dx()
	srcH := bounds.Dy()
	out := make([]byte, dstW*dstH*4)

	if srcW == dstW && srcH == dstH {
		switch src := img.(type) {
		case *image.NRGBA:
			for dy := range dstH {
				row := src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+dy):]
				dstRow := dy * dstW * 4
				for dx := range dstW {
					si := dx * 4
					px := dstRow + si
					a := row[si+3]
					switch a {
					case 0:
					case 0xff:
						out[px+0] = row[si+2]
						out[px+1] = row[si+1]
						out[px+2] = row[si+0]
						out[px+3] = 0xff
					default:
						a32 := uint32(a)
						out[px+0] = min(uint8(((uint32(row[si+2])*0x101*a32)/0xff)>>8), a)
						out[px+1] = min(uint8(((uint32(row[si+1])*0x101*a32)/0xff)>>8), a)
						out[px+2] = min(uint8(((uint32(row[si+0])*0x101*a32)/0xff)>>8), a)
						out[px+3] = a
					}
				}
			}
			return out
		case *image.RGBA:
			for dy := range dstH {
				row := src.Pix[src.PixOffset(bounds.Min.X, bounds.Min.Y+dy):]
				dstRow := dy * dstW * 4
				for dx := range dstW {
					si := dx * 4
					px := dstRow + si
					a := row[si+3]
					out[px+0] = min(row[si+2], a)
					out[px+1] = min(row[si+1], a)
					out[px+2] = min(row[si+0], a)
					out[px+3] = a
				}
			}
			return out
		}
		for dy := range dstH {
			rowOff := dy * dstW * 4
			sy := bounds.Min.Y + dy
			for dx := range dstW {
				r16, g16, b16, a16 := img.At(bounds.Min.X+dx, sy).RGBA()
				a8 := uint8(a16 >> 8)
				r8 := min(uint8(r16>>8), a8)
				g8 := min(uint8(g16>>8), a8)
				b8 := min(uint8(b16>>8), a8)
				px := rowOff + dx*4
				out[px] = b8
				out[px+1] = g8
				out[px+2] = r8
				out[px+3] = a8
			}
		}
		return out
	}

	src := make([]float64, srcW*srcH*4)
	switch s := img.(type) {
	case *image.NRGBA:
		const inv65535 = 1.0 / 65535.0
		const inv255 = 1.0 / 255.0
		for sy := range srcH {
			row := s.Pix[s.PixOffset(bounds.Min.X, bounds.Min.Y+sy):]
			rowOff := sy * srcW * 4
			for sx := range srcW {
				si := sx * 4
				di := rowOff + si
				a := uint32(row[si+3])
				if a == 0 {
					continue
				}
				src[di+0] = float64(uint32(row[si+0])*0x101*a/0xff) * inv65535
				src[di+1] = float64(uint32(row[si+1])*0x101*a/0xff) * inv65535
				src[di+2] = float64(uint32(row[si+2])*0x101*a/0xff) * inv65535
				src[di+3] = float64(a) * inv255
			}
		}
	case *image.RGBA:
		const inv255 = 1.0 / 255.0
		for sy := range srcH {
			row := s.Pix[s.PixOffset(bounds.Min.X, bounds.Min.Y+sy):]
			rowOff := sy * srcW * 4
			for sx := range srcW {
				si := sx * 4
				di := rowOff + si
				src[di+0] = float64(row[si+0]) * inv255
				src[di+1] = float64(row[si+1]) * inv255
				src[di+2] = float64(row[si+2]) * inv255
				src[di+3] = float64(row[si+3]) * inv255
			}
		}
	default:
		for sy := range srcH {
			rowOff := sy * srcW * 4
			for sx := range srcW {
				r16, g16, b16, a16 := img.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
				i := rowOff + sx*4
				src[i] = float64(r16) / 65535.0
				src[i+1] = float64(g16) / 65535.0
				src[i+2] = float64(b16) / 65535.0
				src[i+3] = float64(a16) / 65535.0
			}
		}
	}

	areaFilter := srcW >= dstW && srcH >= dstH
	for dy := range dstH {
		rowOff := dy * dstW * 4
		for dx := range dstW {
			var r, g, b, a float64
			if areaFilter {
				sx0 := float64(dx) * float64(srcW) / float64(dstW)
				sx1 := float64(dx+1) * float64(srcW) / float64(dstW)
				sy0 := float64(dy) * float64(srcH) / float64(dstH)
				sy1 := float64(dy+1) * float64(srcH) / float64(dstH)

				ixMin := max(0, int(math.Floor(sx0)))
				ixMax := min(srcW-1, int(math.Floor(sx1-1e-9)))
				iyMin := max(0, int(math.Floor(sy0)))
				iyMax := min(srcH-1, int(math.Floor(sy1-1e-9)))

				var totalW float64
				for iy := iyMin; iy <= iyMax; iy++ {
					wy := min(float64(iy+1), sy1) - max(float64(iy), sy0)
					if wy <= 0 {
						continue
					}
					for ix := ixMin; ix <= ixMax; ix++ {
						wx := min(float64(ix+1), sx1) - max(float64(ix), sx0)
						if wx <= 0 {
							continue
						}
						w := wx * wy
						si := (iy*srcW + ix) * 4
						r += src[si] * w
						g += src[si+1] * w
						b += src[si+2] * w
						a += src[si+3] * w
						totalW += w
					}
				}
				if totalW > 0 {
					inv := 1.0 / totalW
					r *= inv
					g *= inv
					b *= inv
					a *= inv
				}
			} else {
				fx := (float64(dx)+0.5)*float64(srcW)/float64(dstW) - 0.5
				fy := (float64(dy)+0.5)*float64(srcH)/float64(dstH) - 0.5
				fx = min(max(fx, 0), float64(srcW-1))
				fy = min(max(fy, 0), float64(srcH-1))

				x0 := int(math.Floor(fx))
				y0 := int(math.Floor(fy))
				x1 := min(srcW-1, x0+1)
				y1 := min(srcH-1, y0+1)
				tx := fx - float64(x0)
				ty := fy - float64(y0)

				i00 := (y0*srcW + x0) * 4
				i10 := (y0*srcW + x1) * 4
				i01 := (y1*srcW + x0) * 4
				i11 := (y1*srcW + x1) * 4

				w00 := (1 - tx) * (1 - ty)
				w10 := tx * (1 - ty)
				w01 := (1 - tx) * ty
				w11 := tx * ty

				r = src[i00]*w00 + src[i10]*w10 + src[i01]*w01 + src[i11]*w11
				g = src[i00+1]*w00 + src[i10+1]*w10 + src[i01+1]*w01 + src[i11+1]*w11
				b = src[i00+2]*w00 + src[i10+2]*w10 + src[i01+2]*w01 + src[i11+2]*w11
				a = src[i00+3]*w00 + src[i10+3]*w10 + src[i01+3]*w01 + src[i11+3]*w11
			}

			a8 := normToUint8(a)
			r8 := min(normToUint8(r), a8)
			g8 := min(normToUint8(g), a8)
			b8 := min(normToUint8(b), a8)
			px := rowOff + dx*4
			out[px] = b8
			out[px+1] = g8
			out[px+2] = r8
			out[px+3] = a8
		}
	}

	return out
}

func normToUint8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
