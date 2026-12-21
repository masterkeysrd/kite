package gfx

import (
	"math"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/layout"
)

func LayoutStyle(c *style.Computed) layout.Style {
	if c == nil {
		return layout.Style{}
	}
	var reserveX, autoX, reserveY, autoY bool
	var sbSize layout.Unit
	sb := c.ScrollbarStyle()
	if sb.Mode == style.ScrollbarClassic && sb.Width > 0 {
		reserveX = c.ScrollbarX && c.OverflowX == style.OverflowScroll
		autoX = c.ScrollbarX && c.OverflowX == style.OverflowAuto
		reserveY = c.ScrollbarY && c.OverflowY == style.OverflowScroll
		autoY = c.ScrollbarY && c.OverflowY == style.OverflowAuto
		sbSize = PxToUnit(sb.Width)
	}
	return layout.Style{
		Display:             layout.Display(c.Display),
		ListStyleType:       layout.ListStyleType(c.ListStyleType),
		FlexDirection:       layout.FlexDirection(c.FlexDirection),
		FlexWrap:            layout.FlexWrap(c.FlexWrap),
		JustifyContent:      layout.Justify(c.JustifyContent),
		AlignItems:          layout.Align(c.AlignItems),
		AlignContent:        layout.Align(c.AlignContent),
		AlignSelf:           layout.Align(c.AlignSelf),
		Gap:                 layout.Gap{Row: PxToUnit(c.Gap.Row), Column: PxToUnit(c.Gap.Column)},
		Flex:                layout.FlexItem{Grow: int(c.Flex.Grow), Shrink: int(c.Flex.Shrink), Basis: dimension(c.Flex.Basis)},
		Order:               c.Order,
		GridTemplateColumns: tracks(c.GridTemplateColumns),
		GridTemplateRows:    tracks(c.GridTemplateRows),
		GridColumnGap:       PxToUnit(c.GridGap.Column),
		GridRowGap:          PxToUnit(c.GridGap.Row),
		GridColumn:          layout.GridPlacement{Span: int(c.GridColumn.Span), Start: int(c.GridColumn.Start), End: int(c.GridColumn.End)},
		GridRow:             layout.GridPlacement{Span: int(c.GridRow.Span), Start: int(c.GridRow.Start), End: int(c.GridRow.End)},
		Width:               dimension(c.Width),
		Height:              dimension(c.Height),
		MinWidth:            dimension(c.MinWidth),
		MaxWidth:            dimension(c.MaxWidth),
		MinHeight:           dimension(c.MinHeight),
		MaxHeight:           dimension(c.MaxHeight),
		Padding:             layoutEdges(c.Padding),
		Margin:              layoutEdges(c.Margin),
		TextAlign:           layout.TextAlign(c.TextAlign),
		TextWrap:            layout.TextWrap(c.TextWrap),
		TextOverflow:        layout.TextOverflow(c.TextOverflow),
		WhiteSpace:          layout.WhiteSpace(c.WhiteSpace),
		WordBreak:           layout.WordBreak(c.WordBreak),
		OverflowWrap:        layout.OverflowWrap(c.OverflowWrap),
		OverflowX:           layout.Overflow(c.OverflowX),
		OverflowY:           layout.Overflow(c.OverflowY),
		BorderWidth:         layoutEdges(c.Border.Widths),
		BorderCollapse:      layout.BorderCollapseMode(c.BorderCollapse),
		Visibility:          layout.Visibility(c.Visibility),
		PointerEvents:       layout.PointerEvents(c.PointerEvents),
		UserSelect:          layout.UserSelect(c.UserSelect),
		Anchor:              anchorPosition(c.Anchor),
		BorderPrecedence:    borderPrecedence(c.Border.Widths),
		ReserveScrollbarX:   reserveX,
		AutoScrollbarX:      autoX,
		ReserveScrollbarY:   reserveY,
		AutoScrollbarY:      autoY,
		ScrollbarWidth:      sbSize,
		ScrollbarHeight:     sbSize,
	}
}

// ProjectInteraction refreshes only the interaction fields of ls from c, for
// paint-only style changes that skip the full layout projection.
func ProjectInteraction(c *style.Computed, ls *layout.Style) {
	ls.Visibility = layout.Visibility(c.Visibility)
	ls.PointerEvents = layout.PointerEvents(c.PointerEvents)
	ls.UserSelect = layout.UserSelect(c.UserSelect)
}

// anchorPosition projects the interned anchor configuration into the
// allocation-free layout form.
func anchorPosition(spec style.AnchorSpec) layout.AnchorPosition {
	if !spec.IsSet() {
		return layout.AnchorPosition{}
	}

	data := spec.Value()
	var buf [layout.MaxAnchorFallbacks]layout.AnchorFallback
	n := min(len(data.Fallbacks), layout.MaxAnchorFallbacks)
	for i := range n {
		buf[i] = layout.AnchorFallback(data.Fallbacks[i])
	}

	return layout.NewAnchorPosition(layout.PositionArea(data.Area), buf[:n]...)
}

func dimension(d style.Dimension) layout.Dimension {
	switch d.Kind() {
	case style.KindPx:
		return layout.Length(PxToUnit(d.PxValue()))
	case style.KindPercent:
		return layout.Percent(d.PercentValue())
	case style.KindContent:
		return layout.Content()
	case style.KindMaxContent:
		return layout.MaxContent()
	case style.KindFr:
		return layout.Fr(d.FrValue())
	default:
		return layout.Auto()
	}
}

func tracks(list style.GridTracks) []layout.GridTrackSize {
	if list.Len() == 0 {
		return nil
	}
	source := list.Slice()
	result := make([]layout.GridTrackSize, len(source))
	for i, d := range source {
		result[i] = dimension(d)
	}
	return result
}

func layoutEdges(e style.Edges) layout.Edges {
	return layout.Edges{Top: PxToUnit(e.Top), Right: PxToUnit(e.Right), Bottom: PxToUnit(e.Bottom), Left: PxToUnit(e.Left)}
}

func borderPrecedence(widths style.Edges) layout.BorderPrecedence {
	var p layout.BorderPrecedence
	if widths.Top > 0 {
		p.Top = 3
	}
	if widths.Right > 0 {
		p.Right = 3
	}
	if widths.Bottom > 0 {
		p.Bottom = 3
	}
	if widths.Left > 0 {
		p.Left = 3
	}
	return p
}

const QuantumPerPixel = 64

func PxToUnit(px float32) layout.Unit { return layout.Unit(math.Round(float64(px) * QuantumPerPixel)) }
func UnitToPx(u layout.Unit) float32  { return float32(u) / QuantumPerPixel }
func DefaultLayoutMetrics() layout.LayoutMetrics {
	return layout.LayoutMetrics{
		ScrollbarWidth:    10 * QuantumPerPixel,
		ScrollbarHeight:   10 * QuantumPerPixel,
		DefaultLineHeight: 20 * QuantumPerPixel,
		ListMarkerGap:     8 * QuantumPerPixel,
		CaretWidth:        2 * QuantumPerPixel,
	}
}
