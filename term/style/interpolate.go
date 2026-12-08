package style

import (
	"image/color"
	"math"
)

func interpolateFloat(start, end, progress float64) float64 {
	return start + (end-start)*progress
}

func interpolateInt(start, end int, progress float64) int {
	return int(interpolateFloat(float64(start), float64(end), progress))
}

func interpolateDimension(a, b Dimension, p float64) Dimension {
	if a.Kind() == b.Kind() {
		switch a.Kind() {
		case KindCells:
			return Cells(interpolateInt(a.CellsValue(), b.CellsValue(), p))
		case KindPercent:
			v := interpolateFloat(
				float64(a.PercentValue()),
				float64(b.PercentValue()),
				p,
			)
			return Pct(float32(v))
		case KindFr:
			v := interpolateFloat(
				float64(a.FrValue()),
				float64(b.FrValue()),
				p,
			)
			return Fr(float32(v))
		}
	}
	if p < 0.5 {
		return a
	}
	return b
}

func tint(a, b color.Color, p float64) color.Color {
	if a != nil && b != nil {
		ar, ag, ab, aa := a.RGBA()
		br, bg, bb, ba := b.RGBA()
		channel := func(start, end uint32) uint16 {
			return uint16(interpolateFloat(float64(start), float64(end), p))
		}
		return color.RGBA64{R: channel(ar, br), G: channel(ag, bg), B: channel(ab, bb), A: channel(aa, ba)}
	}
	if p < 0.5 {
		return a
	}
	return b
}

// Interpolate blends two sparse styles at normalized progress p in [0, 1].
// Numeric dimensions, colors, spacing, flex, and grid tracks interpolate when
// both sides set compatible values; discrete properties switch at p == 0.5.
func Interpolate(start, end Style, p float64) Style {
	if p <= 0 {
		return start
	}
	if p >= 1 {
		return end
	}

	frame := start
	if p >= 0.5 {
		frame = end
	}

	frame = interpolateDimensions(frame, start, end, p)
	frame = interpolateColors(frame, start, end, p)
	frame = interpolateOpacity(frame, start, end, p)
	frame = interpolateTransform(frame, start, end, p)
	frame = interpolateGrid(frame, start, end, p)
	frame = interpolateBoxSpacing(frame, start, end, p)
	frame = interpolateBorder(frame, start, end, p)
	return frame
}

func interpolateTransform(frame, start, end Style, p float64) Style {
	if x, y := start.TransformOpt(), end.TransformOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Transform(interpolateTransformValue(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateTransformValue(a, b Transform, p float64) Transform {
	return Transform{
		TranslateX: interpolateTransformDimension(a.TranslateX, b.TranslateX, p),
		TranslateY: interpolateTransformDimension(a.TranslateY, b.TranslateY, p),
	}
}

func interpolateTransformDimension(a, b Dimension, p float64) Dimension {
	if a.Kind() == b.Kind() {
		switch a.Kind() {
		case KindCells:
			return Cells(int(math.Round(interpolateFloat(float64(a.CellsValue()), float64(b.CellsValue()), p))))
		case KindPercent:
			return Pct(float32(interpolateFloat(float64(a.PercentValue()), float64(b.PercentValue()), p)))
		}
	}
	if isZeroTranslateDim(a) {
		switch b.Kind() {
		case KindCells:
			return Cells(int(math.Round(float64(b.CellsValue()) * p)))
		case KindPercent:
			return Pct(float32(float64(b.PercentValue()) * p))
		}
	}
	if isZeroTranslateDim(b) {
		switch a.Kind() {
		case KindCells:
			return Cells(int(math.Round(float64(a.CellsValue()) * (1 - p))))
		case KindPercent:
			return Pct(float32(float64(a.PercentValue()) * (1 - p)))
		}
	}
	if p < 0.5 {
		return a
	}
	return b
}

func interpolateOpacity(frame, start, end Style, p float64) Style {
	if x, y := start.OpacityOpt(), end.OpacityOpt(); x.IsSet() && y.IsSet() {
		v := interpolateFloat(float64(x.Value()), float64(y.Value()), p)
		frame = frame.Opacity(float32(v))
	}
	return frame
}

func interpolateDimensions(frame, start, end Style, p float64) Style {
	if x, y := start.WidthOpt(), end.WidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Width(interpolateDimension(x.Value(), y.Value(), p))
	}
	if x, y := start.HeightOpt(), end.HeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Height(interpolateDimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MinWidthOpt(), end.MinWidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MinWidth(interpolateDimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MinHeightOpt(), end.MinHeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MinHeight(interpolateDimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MaxWidthOpt(), end.MaxWidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MaxWidth(interpolateDimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MaxHeightOpt(), end.MaxHeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MaxHeight(interpolateDimension(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateColors(frame, start, end Style, p float64) Style {
	if x, y := start.ForegroundOpt(), end.ForegroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Foreground(tint(x.Value(), y.Value(), p))
	}
	if x, y := start.BackgroundOpt(), end.BackgroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Background(tint(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateGrid(frame, start, end Style, p float64) Style {
	if x, y := start.GridColumnGapOpt(), end.GridColumnGapOpt(); x.IsSet() && y.IsSet() {
		frame = frame.GridColumnGap(interpolateInt(x.Value(), y.Value(), p))
	}
	if x, y := start.GridRowGapOpt(), end.GridRowGapOpt(); x.IsSet() && y.IsSet() {
		frame = frame.GridRowGap(interpolateInt(x.Value(), y.Value(), p))
	}
	if x, y := start.GridTemplateRowsOpt(), end.GridTemplateRowsOpt(); x.IsSet() && y.IsSet() {
		tracks := InterpolateGridTracks(x.Value(), y.Value(), p)
		frame = frame.GridTemplateRows(tracks...)
	}
	if x, y := start.GridTemplateColumnsOpt(), end.GridTemplateColumnsOpt(); x.IsSet() && y.IsSet() {
		tracks := InterpolateGridTracks(x.Value(), y.Value(), p)
		frame = frame.GridTemplateColumns(tracks...)
	}
	return frame
}

func interpolateBoxSpacing(frame, start, end Style, p float64) Style {
	if x, y := start.PaddingOpt(), end.PaddingOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Padding(
			interpolateInt(a.Top, b.Top, p),
			interpolateInt(a.Right, b.Right, p),
			interpolateInt(a.Bottom, b.Bottom, p),
			interpolateInt(a.Left, b.Left, p),
		)
	}
	if x, y := start.MarginOpt(), end.MarginOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Margin(
			interpolateInt(a.Top, b.Top, p),
			interpolateInt(a.Right, b.Right, p),
			interpolateInt(a.Bottom, b.Bottom, p),
			interpolateInt(a.Left, b.Left, p),
		)
	}
	if x, y := start.GapOpt(), end.GapOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Gap(
			interpolateInt(a.Row, b.Row, p),
			interpolateInt(a.Column, b.Column, p),
		)
	}
	if x, y := start.FlexOpt(), end.FlexOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Flex(
			interpolateInt(a.Grow, b.Grow, p),
			interpolateInt(a.Shrink, b.Shrink, p),
			interpolateDimension(a.Basis, b.Basis, p),
		)
	}
	if x, y := start.OrderOpt(), end.OrderOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Order(interpolateInt(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateBorder(frame, start, end Style, p float64) Style {
	if x, y := start.BorderOpt(), end.BorderOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		border := frame.BorderOpt().Value()
		border.Colors.Top = tint(a.Colors.Top, b.Colors.Top, p)
		border.Colors.Right = tint(a.Colors.Right, b.Colors.Right, p)
		border.Colors.Bottom = tint(a.Colors.Bottom, b.Colors.Bottom, p)
		border.Colors.Left = tint(a.Colors.Left, b.Colors.Left, p)
		frame = frame.Border(border)
	}
	return frame
}

// InterpolateGridTracks blends compatible tracks at matching indices.
// Track count and incompatible units switch to the end value at the midpoint.
func InterpolateGridTracks(start, end []GridTrackSize, progress float64) []GridTrackSize {
	size := len(start)
	if progress >= 0.5 {
		size = len(end)
	}
	tracks := make([]GridTrackSize, size)
	for i := range tracks {
		switch {
		case i >= len(start):
			tracks[i] = end[i]
		case i >= len(end):
			tracks[i] = start[i]
		default:
			tracks[i] = interpolateDimension(start[i], end[i], progress)
		}
	}
	return tracks
}
