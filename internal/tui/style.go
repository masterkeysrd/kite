package tui

import (
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func LayoutStyle(c *style.Computed) layout.Style {
	if c == nil {
		return layout.Style{}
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
		Gap:                 layout.Gap{Row: layout.Unit(c.Gap.Row), Column: layout.Unit(c.Gap.Column)},
		Flex:                layout.FlexItem{Grow: c.Flex.Grow, Shrink: c.Flex.Shrink, Basis: dimension(c.Flex.Basis)},
		Order:               c.Order,
		GridTemplateColumns: tracks(c.GridTemplateColumns),
		GridTemplateRows:    tracks(c.GridTemplateRows),
		GridColumnGap:       layout.Unit(c.GridColumnGap),
		GridRowGap:          layout.Unit(c.GridRowGap),
		GridColumn:          layout.GridPlacement(c.GridColumn),
		GridRow:             layout.GridPlacement(c.GridRow),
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
		BorderWidth:         layoutEdges(c.Border.Widths()),
		ReserveScrollbarX:   c.Scrollbar.X.UnwrapOr(false) && c.OverflowX == style.OverflowScroll,
		AutoScrollbarX:      c.Scrollbar.X.UnwrapOr(false) && c.OverflowX == style.OverflowAuto,
		ReserveScrollbarY:   c.Scrollbar.Y.UnwrapOr(false) && c.OverflowY == style.OverflowScroll,
		AutoScrollbarY:      c.Scrollbar.Y.UnwrapOr(false) && c.OverflowY == style.OverflowAuto,
	}
}
func dimension(d style.Dimension) layout.Dimension {
	switch d.Kind() {
	case style.KindCells:
		return layout.Length(layout.Unit(d.CellsValue()))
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
func tracks(source []style.GridTrackSize) []layout.GridTrackSize {
	if len(source) == 0 {
		return nil
	}
	result := make([]layout.GridTrackSize, len(source))
	for i, d := range source {
		result[i] = dimension(d)
	}
	return result
}
func layoutEdges(e style.EdgeValues[int]) layout.Edges {
	return layout.Edges{Top: layout.Unit(e.Top), Right: layout.Unit(e.Right), Bottom: layout.Unit(e.Bottom), Left: layout.Unit(e.Left)}
}
