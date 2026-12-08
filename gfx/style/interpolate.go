package style

import "math"

func mixOpt[T any](a, b Optional[T], t float64, mix func(T, T, float64) T) Optional[T] {
	if a.IsSet() && b.IsSet() {
		return Some(mix(a.Value(), b.Value(), t))
	}
	if t < 0.5 {
		return a
	}
	return b
}

func scalar(a, b float32, t float64) float32 {
	return float32(float64(a) + (float64(b)-float64(a))*t)
}

func dimension(a, b Dimension, t float64) Dimension {
	if a.kind == b.kind && (a.kind == KindPx || a.kind == KindPercent) {
		return Dimension{a.kind, scalar(a.value, b.value, t)}
	}
	if t < 0.5 {
		return a
	}
	return b
}

func edges(a, b Edges, t float64) Edges {
	return Edges{
		Top:    scalar(a.Top, b.Top, t),
		Right:  scalar(a.Right, b.Right, t),
		Bottom: scalar(a.Bottom, b.Bottom, t),
		Left:   scalar(a.Left, b.Left, t),
	}
}

func radii(a, b CornerRadii, t float64) CornerRadii {
	return CornerRadii{
		TopLeft:     scalar(a.TopLeft, b.TopLeft, t),
		TopRight:    scalar(a.TopRight, b.TopRight, t),
		BottomRight: scalar(a.BottomRight, b.BottomRight, t),
		BottomLeft:  scalar(a.BottomLeft, b.BottomLeft, t),
	}
}

func tint(a, b Color, t float64) Color {
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t))
	}
	return Color{
		R: channel(a.R, b.R),
		G: channel(a.G, b.G),
		B: channel(a.B, b.B),
		A: channel(a.A, b.A),
	}
}

func shadow(a, b BoxShadow, t float64) BoxShadow {
	return BoxShadow{
		OffsetX: scalar(a.OffsetX, b.OffsetX, t),
		OffsetY: scalar(a.OffsetY, b.OffsetY, t),
		Blur:    scalar(a.Blur, b.Blur, t),
		Spread:  scalar(a.Spread, b.Spread, t),
		Color:   tint(a.Color, b.Color, t),
	}
}

func border(a, b Border, t float64) Border {
	return Border{
		Widths: edges(a.Widths, b.Widths, t),
		Color:  tint(a.Color, b.Color, t),
		Radius: radii(a.Radius, b.Radius, t),
	}
}

func outline(a, b Outline, t float64) Outline {
	return Outline{
		Width:  scalar(a.Width, b.Width, t),
		Offset: scalar(a.Offset, b.Offset, t),
		Color:  tint(a.Color, b.Color, t),
	}
}

func transform(a, b Transform, t float64) Transform {
	return Transform{
		TranslateX: dimension(a.TranslateX, b.TranslateX, t),
		TranslateY: dimension(a.TranslateY, b.TranslateY, t),
	}
}

// Interpolate returns a style between from and to at progress t. Values at or
// below 0 return from; values at or above 1 return to. Colors, font size,
// opacity, edges, borders, shadows, and like-unit pixel or percentage sizes
// blend when set at both ends. Other properties, mismatched units, and unset
// declarations switch from the first style to the second at t = 0.5.
func Interpolate(from, to Style, t float64) Style {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	frame := from
	if t >= 0.5 {
		frame = to
	}
	frame.width = mixOpt(from.width, to.width, t, dimension)
	frame.height = mixOpt(from.height, to.height, t, dimension)
	frame.minWidth = mixOpt(from.minWidth, to.minWidth, t, dimension)
	frame.maxWidth = mixOpt(from.maxWidth, to.maxWidth, t, dimension)
	frame.minHeight = mixOpt(from.minHeight, to.minHeight, t, dimension)
	frame.maxHeight = mixOpt(from.maxHeight, to.maxHeight, t, dimension)
	frame.padding = mixOpt(from.padding, to.padding, t, edges)
	frame.margin = mixOpt(from.margin, to.margin, t, edges)
	frame.color = mixOpt(from.color, to.color, t, tint)
	frame.background = mixOpt(from.background, to.background, t, tint)
	frame.border = mixOpt(from.border, to.border, t, border)
	frame.boxShadow = mixOpt(from.boxShadow, to.boxShadow, t, shadow)
	frame.outline = mixOpt(from.outline, to.outline, t, outline)
	frame.transform = mixOpt(from.transform, to.transform, t, transform)
	frame.fontSize = mixOpt(from.fontSize, to.fontSize, t, scalar)
	frame.opacity = mixOpt(from.opacity, to.opacity, t, scalar)
	return frame
}
