package style

import (
	"encoding/hex"
	"image/color"
	"math"
	"strings"
)

// Color is an 8-bit RGBA color with non-premultiplied channels.
// Its zero value is transparent black.
type Color struct {
	// R, G and B are the red, green and blue intensities, independent of alpha.
	R, G, B uint8
	// A ranges from 0 (transparent) to 255 (opaque).
	A uint8
}

var _ color.Color = Color{}

var (
	// Transparent is black with zero alpha.
	Transparent = Color{}
	// Black is opaque black.
	Black = RGB(0, 0, 0)
	// White is opaque white.
	White = RGB(255, 255, 255)
)

// RGB returns an opaque color with the given red, green and blue channels.
func RGB(r, g, b uint8) Color {
	return RGBA(r, g, b, 255)
}

// RGBA returns a color with the given non-premultiplied channels and alpha.
func RGBA(r, g, b, a uint8) Color {
	return Color{r, g, b, a}
}

// RGBA returns 16-bit alpha-premultiplied channels as required by [color.Color].
func (c Color) RGBA() (uint32, uint32, uint32, uint32) {
	return color.NRGBA(c).RGBA()
}

// ColorFromStd converts a standard library color, returning [Transparent] for nil.
func ColorFromStd(c color.Color) Color {
	if c == nil {
		return Transparent
	}
	return Color(color.NRGBAModel.Convert(c).(color.NRGBA))
}

// WithAlpha returns a copy with alpha clamped to [0, 1] and rounded to 8 bits.
func (c Color) WithAlpha(alpha float32) Color {
	c.A = uint8(math.Round(float64(max(0, min(1, alpha))) * 255))
	return c
}

// IsTransparent reports whether alpha is zero, regardless of the RGB channels.
func (c Color) IsTransparent() bool {
	return c.A == 0
}

// Hex parses RGB, RGBA, RRGGBB or RRGGBBAA with an optional leading #.
// An omitted alpha is opaque; malformed input returns [Transparent].
func Hex(s string) Color {
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 || len(s) == 4 {
		var expanded strings.Builder
		for i := range len(s) {
			expanded.WriteByte(s[i])
			expanded.WriteByte(s[i])
		}
		s = expanded.String()
	}
	if len(s) != 6 && len(s) != 8 {
		return Transparent
	}
	channels := [4]byte{0, 0, 0, 255}
	if _, err := hex.Decode(channels[:], []byte(s)); err != nil {
		return Transparent
	}
	return RGBA(channels[0], channels[1], channels[2], channels[3])
}
