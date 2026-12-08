package blend

import (
	"image/color"
	"math"
)

// Mode identifies a CSS Compositing Level 1 separable blend mode.
type Mode uint8

const (
	Normal Mode = iota
	Multiply
	Screen
	Overlay
	Darken
	Lighten
	ColorDodge
	ColorBurn
	HardLight
	SoftLight
	Difference
	Exclusion
)

// String returns the canonical CSS lowercase name of m.
func (m Mode) String() string {
	switch m {
	case Multiply:
		return "multiply"
	case Screen:
		return "screen"
	case Overlay:
		return "overlay"
	case Darken:
		return "darken"
	case Lighten:
		return "lighten"
	case ColorDodge:
		return "color-dodge"
	case ColorBurn:
		return "color-burn"
	case HardLight:
		return "hard-light"
	case SoftLight:
		return "soft-light"
	case Difference:
		return "difference"
	case Exclusion:
		return "exclusion"
	default:
		return "normal"
	}
}

// BlendChannel evaluates the CSS separable blend function B(cb, cs) for
// normalized channel values in [0, 1].
func BlendChannel(cb, cs float32, mode Mode) float32 {
	switch mode {
	case Multiply:
		return cb * cs
	case Screen:
		return cb + cs - cb*cs
	case Overlay:
		return hardLight(cs, cb)
	case Darken:
		if cb < cs {
			return cb
		}
		return cs
	case Lighten:
		if cb > cs {
			return cb
		}
		return cs
	case ColorDodge:
		if cb <= 0 {
			return 0
		}
		if cs >= 1 {
			return 1
		}
		v := cb / (1 - cs)
		if v > 1 {
			return 1
		}
		return v
	case ColorBurn:
		if cb >= 1 {
			return 1
		}
		if cs <= 0 {
			return 0
		}
		v := (1 - cb) / cs
		if v > 1 {
			v = 1
		}
		return 1 - v
	case HardLight:
		return hardLight(cb, cs)
	case SoftLight:
		return softLight(cb, cs)
	case Difference:
		if cb > cs {
			return cb - cs
		}
		return cs - cb
	case Exclusion:
		return cb + cs - 2*cb*cs
	default:
		return cs
	}
}

func hardLight(cb, cs float32) float32 {
	if cs <= 0.5 {
		return 2 * cb * cs
	}
	return 1 - 2*(1-cb)*(1-cs)
}

func softLight(cb, cs float32) float32 {
	if cs <= 0.5 {
		return cb - (1-2*cs)*cb*(1-cb)
	}
	var d float32
	if cb <= 0.25 {
		d = ((16*cb-12)*cb + 4) * cb
	} else {
		d = float32(math.Sqrt(float64(cb)))
	}
	return cb + (2*cs-1)*(d-cb)
}

// BlendNRGBA composites straight-alpha src over straight-alpha dst using CSS
// Porter-Duff source-over compositing with the given separable blend mode.
func BlendNRGBA(dst, src color.NRGBA, mode Mode) color.NRGBA {
	if src.A == 0 {
		return dst
	}
	if dst.A == 0 {
		return src
	}
	if mode == Normal && src.A == 255 {
		return src
	}

	as := float32(src.A) / 255
	ab := float32(dst.A) / 255
	ao := as + ab*(1-as)
	if ao <= 0 {
		return color.NRGBA{}
	}

	sr, sg, sb := float32(src.R)/255, float32(src.G)/255, float32(src.B)/255
	br, bg, bb := float32(dst.R)/255, float32(dst.G)/255, float32(dst.B)/255

	rr := BlendChannel(br, sr, mode)
	rg := BlendChannel(bg, sg, mode)
	rb := BlendChannel(bb, sb, mode)

	// CSS Compositing §9.1:
	// co*ao = as*(1-ab)*cs + as*ab*B(cb, cs) + (1-as)*ab*cb
	cr := (1-ab)*sr + ab*rr
	cg := (1-ab)*sg + ab*rg
	cb := (1-ab)*sb + ab*rb

	outR := (as*cr + (1-as)*ab*br) / ao
	outG := (as*cg + (1-as)*ab*bg) / ao
	outB := (as*cb + (1-as)*ab*bb) / ao

	return color.NRGBA{
		R: clampByte(outR),
		G: clampByte(outG),
		B: clampByte(outB),
		A: clampByte(ao),
	}
}

func clampByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}
