package animation

import (
	"image/color"

	"github.com/masterkeysrd/kite/style"
)

func dimension(a, b style.Dimension, p float64) style.Dimension {
	if a.Kind() == b.Kind() {
		switch a.Kind() {
		case style.KindCells:
			return style.Cells(IntInterpolator(a.CellsValue(), b.CellsValue(), p))
		case style.KindPercent:
			v := FloatInterpolator(
				float64(a.PercentValue()),
				float64(b.PercentValue()),
				p,
			)
			return style.Percent(float32(v))
		case style.KindFr:
			v := FloatInterpolator(
				float64(a.FrValue()),
				float64(b.FrValue()),
				p,
			)
			return style.Fr(float32(v))
		}
	}
	if p < 0.5 {
		return a
	}
	return b
}

func tint(a, b color.Color, p float64) color.Color {
	if a != nil && b != nil {
		return ColorInterpolator(a, b, p)
	}
	if p < 0.5 {
		return a
	}
	return b
}

// InterpolateStyle blends two sparse styles at normalized progress p in [0, 1].
// Numeric dimensions, colors, spacing, flex, and grid tracks interpolate when
// both sides set compatible values; discrete properties switch at p == 0.5.
func InterpolateStyle(start, end style.Style, p float64) style.Style {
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
	frame = interpolateGrid(frame, start, end, p)
	frame = interpolateBoxSpacing(frame, start, end, p)
	frame = interpolateBorder(frame, start, end, p)
	return frame
}

func interpolateDimensions(frame, start, end style.Style, p float64) style.Style {
	if x, y := start.WidthOpt(), end.WidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Width(dimension(x.Value(), y.Value(), p))
	}
	if x, y := start.HeightOpt(), end.HeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Height(dimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MinWidthOpt(), end.MinWidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MinWidth(dimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MinHeightOpt(), end.MinHeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MinHeight(dimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MaxWidthOpt(), end.MaxWidthOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MaxWidth(dimension(x.Value(), y.Value(), p))
	}
	if x, y := start.MaxHeightOpt(), end.MaxHeightOpt(); x.IsSet() && y.IsSet() {
		frame = frame.MaxHeight(dimension(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateColors(frame, start, end style.Style, p float64) style.Style {
	if x, y := start.ForegroundOpt(), end.ForegroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Foreground(tint(x.Value(), y.Value(), p))
	}
	if x, y := start.BackgroundOpt(), end.BackgroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Background(tint(x.Value(), y.Value(), p))
	}
	if x, y := start.SelectionForegroundOpt(), end.SelectionForegroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.SelectionForeground(tint(x.Value(), y.Value(), p))
	}
	if x, y := start.SelectionBackgroundOpt(), end.SelectionBackgroundOpt(); x.IsSet() && y.IsSet() {
		frame = frame.SelectionBackground(tint(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateGrid(frame, start, end style.Style, p float64) style.Style {
	if x, y := start.GridColumnGapOpt(), end.GridColumnGapOpt(); x.IsSet() && y.IsSet() {
		frame = frame.GridColumnGap(IntInterpolator(x.Value(), y.Value(), p))
	}
	if x, y := start.GridRowGapOpt(), end.GridRowGapOpt(); x.IsSet() && y.IsSet() {
		frame = frame.GridRowGap(IntInterpolator(x.Value(), y.Value(), p))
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

func interpolateBoxSpacing(frame, start, end style.Style, p float64) style.Style {
	if x, y := start.PaddingOpt(), end.PaddingOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Padding(
			IntInterpolator(a.Top, b.Top, p),
			IntInterpolator(a.Right, b.Right, p),
			IntInterpolator(a.Bottom, b.Bottom, p),
			IntInterpolator(a.Left, b.Left, p),
		)
	}
	if x, y := start.MarginOpt(), end.MarginOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Margin(
			IntInterpolator(a.Top, b.Top, p),
			IntInterpolator(a.Right, b.Right, p),
			IntInterpolator(a.Bottom, b.Bottom, p),
			IntInterpolator(a.Left, b.Left, p),
		)
	}
	if x, y := start.GapOpt(), end.GapOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Gap(
			IntInterpolator(a.Row, b.Row, p),
			IntInterpolator(a.Column, b.Column, p),
		)
	}
	if x, y := start.FlexOpt(), end.FlexOpt(); x.IsSet() && y.IsSet() {
		a, b := x.Value(), y.Value()
		frame = frame.Flex(
			IntInterpolator(a.Grow, b.Grow, p),
			IntInterpolator(a.Shrink, b.Shrink, p),
			dimension(a.Basis, b.Basis, p),
		)
	}
	if x, y := start.OrderOpt(), end.OrderOpt(); x.IsSet() && y.IsSet() {
		frame = frame.Order(IntInterpolator(x.Value(), y.Value(), p))
	}
	return frame
}

func interpolateBorder(frame, start, end style.Style, p float64) style.Style {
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
