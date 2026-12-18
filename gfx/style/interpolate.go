package style

import "math"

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
	boxFields := from.box.set & to.box.set
	if boxFields&boxWidth != 0 {
		frame.box.width = dimension(from.box.width, to.box.width, t)
	}
	if boxFields&boxHeight != 0 {
		frame.box.height = dimension(from.box.height, to.box.height, t)
	}
	if boxFields&boxMinWidth != 0 {
		frame.box.minWidth = dimension(from.box.minWidth, to.box.minWidth, t)
	}
	if boxFields&boxMaxWidth != 0 {
		frame.box.maxWidth = dimension(from.box.maxWidth, to.box.maxWidth, t)
	}
	if boxFields&boxMinHeight != 0 {
		frame.box.minHeight = dimension(from.box.minHeight, to.box.minHeight, t)
	}
	if boxFields&boxMaxHeight != 0 {
		frame.box.maxHeight = dimension(from.box.maxHeight, to.box.maxHeight, t)
	}
	if boxFields&boxPadding != 0 {
		frame.box.padding = edges(from.box.padding, to.box.padding, t)
	}
	if boxFields&boxMargin != 0 {
		frame.box.margin = edges(from.box.margin, to.box.margin, t)
	}

	if both := from.visual.set & to.visual.set; both != 0 {
		if both&visualColor != 0 {
			frame.visual.color = tint(from.visual.color, to.visual.color, t)
		}
		if both&visualBackground != 0 {
			frame.visual.background = tint(from.visual.background, to.visual.background, t)
		}
		if both&visualBorder != 0 {
			frame.visual.border = border(from.visual.border, to.visual.border, t)
		}
		if both&visualOpacity != 0 {
			frame.visual.opacity = scalar(from.visual.opacity, to.visual.opacity, t)
		}
	}
	if from.text.set&to.text.set&textFontSize != 0 {
		frame.text.fontSize = scalar(from.text.fontSize, to.text.fontSize, t)
	}
	if from.effects != nil && to.effects != nil {
		frame.interpolateEffects(from, to, t)
	}
	return frame
}

func (s *Style) interpolateEffects(from, to Style, t float64) {
	const interpEffects = effectsBoxShadow | effectsOutline | effectsTransform
	if both := from.effects.set & to.effects.set & interpEffects; both != 0 {
		e := s.cloneEffects()
		if both&effectsBoxShadow != 0 {
			e.boxShadow = shadow(from.effects.boxShadow, to.effects.boxShadow, t)
			e.set |= effectsBoxShadow
		}
		if both&effectsOutline != 0 {
			e.outline = outline(from.effects.outline, to.effects.outline, t)
			e.set |= effectsOutline
		}
		if both&effectsTransform != 0 {
			e.transform = transform(from.effects.transform, to.effects.transform, t)
			e.set |= effectsTransform
		}
		s.effects = &e
	}
}
