package wasm

import (
	"image/color"
	"strconv"

	"github.com/masterkeysrd/kite/term/style"
)

const hexDigits = "0123456789abcdef"

func sameColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if style.IsTerminalDefault(a) != style.IsTerminalDefault(b) {
		return false
	}
	if style.IsTerminalDefault(a) {
		return true
	}
	if ca, ok := a.(color.RGBA); ok {
		if cb, ok := b.(color.RGBA); ok {
			return ca == cb
		}
	}
	if ca, ok := a.(color.NRGBA); ok {
		if cb, ok := b.(color.NRGBA); ok {
			return ca == cb
		}
	}
	if isRGBOrNRGBA(a) && isRGBOrNRGBA(b) {
		return toNRGBA(a) == toNRGBA(b)
	}

	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func isRGBOrNRGBA(c color.Color) bool {
	switch c.(type) {
	case color.RGBA, color.NRGBA:
		return true
	default:
		return false
	}
}

func toNRGBA(c color.Color) color.NRGBA {
	if c == nil || style.IsTerminalDefault(c) {
		return color.NRGBA{}
	}
	switch v := c.(type) {
	case color.NRGBA:
		return v
	case color.RGBA:
		switch v.A {
		case 255:
			return color.NRGBA{R: v.R, G: v.G, B: v.B, A: 255}
		case 0:
			return color.NRGBA{}
		default:
			a := uint32(v.A)
			return color.NRGBA{
				R: uint8(min(255, (uint32(v.R)*255)/a)),
				G: uint8(min(255, (uint32(v.G)*255)/a)),
				B: uint8(min(255, (uint32(v.B)*255)/a)),
				A: v.A,
			}
		}
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

func formatNRGBA(straight color.NRGBA) string {
	if straight.A == 255 {
		var buf [7]byte
		buf[0] = '#'
		buf[1] = hexDigits[straight.R>>4]
		buf[2] = hexDigits[straight.R&0x0f]
		buf[3] = hexDigits[straight.G>>4]
		buf[4] = hexDigits[straight.G&0x0f]
		buf[5] = hexDigits[straight.B>>4]
		buf[6] = hexDigits[straight.B&0x0f]
		return string(buf[:])
	}

	var buf [40]byte
	out := append(buf[:0], "rgba("...)
	out = strconv.AppendUint(out, uint64(straight.R), 10)
	out = append(out, ',')
	out = strconv.AppendUint(out, uint64(straight.G), 10)
	out = append(out, ',')
	out = strconv.AppendUint(out, uint64(straight.B), 10)
	out = append(out, ',')
	out = strconv.AppendFloat(out, float64(straight.A)/255, 'f', -1, 64)
	out = append(out, ')')
	return string(out)
}

func formatColor(c color.Color, fallback string) string {
	if c == nil || style.IsTerminalDefault(c) {
		return fallback
	}

	return formatNRGBA(toNRGBA(c))
}
