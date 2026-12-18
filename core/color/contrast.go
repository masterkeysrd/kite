package color

import (
	stdcolor "image/color"
	"math"
)

// Level is a WCAG 2 text contrast conformance level.
type Level uint8

const (
	// LevelAA requires minimum contrast.
	LevelAA Level = iota
	// LevelAAA requires enhanced contrast.
	LevelAAA
)

// TextSize selects the WCAG 2 text size category.
type TextSize uint8

const (
	// TextNormal is text below the large-text threshold.
	TextNormal TextSize = iota
	// TextLarge is at least 18 pt, or at least 14 pt when bold.
	TextLarge
)

// Min returns the minimum contrast ratio for size at this level.
func (l Level) Min(size TextSize) float64 {
	const (
		largeAA   = 3
		normalAA  = 4.5
		normalAAA = 7
	)

	switch {
	case l == LevelAAA && size == TextNormal:
		return normalAAA
	case l == LevelAA && size == TextLarge:
		return largeAA
	default:
		return normalAA
	}
}

// Ratio returns the WCAG 2 contrast ratio (1 to 21) of fg composited
// over bg. The background is treated as opaque regardless of its alpha.
func Ratio(fg, bg stdcolor.Color) float64 {
	const flare = 0.05
	base := opaque(bg)
	text := luminance(over(fg, base))
	back := luminance(base)

	return (max(text, back) + flare) / (min(text, back) + flare)
}

// Over composites top over under in sRGB, treating under as opaque.
func Over(top, under stdcolor.Color) stdcolor.RGBA {
	return over(top, opaque(under))
}

func opaque(c stdcolor.Color) stdcolor.RGBA {
	if v, ok := c.(stdcolor.NRGBA); ok {
		return stdcolor.RGBA{R: v.R, G: v.G, B: v.B, A: math.MaxUint8}
	}

	r, g, b, a := c.RGBA()
	channel := func(v uint32) uint8 {
		if a == 0 {
			return 0
		}

		return uint8((v*math.MaxUint8 + a/2) / a)
	}

	return stdcolor.RGBA{R: channel(r), G: channel(g), B: channel(b), A: math.MaxUint8}
}

func over(top stdcolor.Color, base stdcolor.RGBA) stdcolor.RGBA {
	const full = math.MaxUint16
	r, g, b, a := top.RGBA()
	mix := func(src uint32, dst uint8) uint8 {
		return uint8((src*math.MaxUint8 + uint32(dst)*(full-a) + full/2) / full)
	}

	return stdcolor.RGBA{
		R: mix(r, base.R),
		G: mix(g, base.G),
		B: mix(b, base.B),
		A: math.MaxUint8,
	}
}

func luminance(c stdcolor.RGBA) float64 {
	const (
		cutoff = 0.04045
		slope  = 12.92
		offset = 0.055
		gamma  = 2.4
	)
	linear := func(channel uint8) float64 {
		v := float64(channel) / math.MaxUint8
		if v <= cutoff {
			return v / slope
		}

		return math.Pow((v+offset)/(1+offset), gamma)
	}

	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}
