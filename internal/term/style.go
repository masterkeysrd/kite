package term

import (
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/term/style"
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
		BorderCollapse:      layout.BorderCollapseMode(c.BorderCollapse),
		Visibility:          layout.Visibility(c.Visibility),
		PointerEvents:       layout.PointerEvents(c.PointerEvents),
		UserSelect:          layout.UserSelect(c.UserSelect),
		Anchor:              anchorPosition(c.Anchor),
		BorderPrecedence:    borderPrecedence(c.Border),
		ReserveScrollbarX:   c.Scrollbar.X.UnwrapOr(false) && c.OverflowX == style.OverflowScroll,
		AutoScrollbarX:      c.Scrollbar.X.UnwrapOr(false) && c.OverflowX == style.OverflowAuto,
		ReserveScrollbarY:   c.Scrollbar.Y.UnwrapOr(false) && c.OverflowY == style.OverflowScroll,
		AutoScrollbarY:      c.Scrollbar.Y.UnwrapOr(false) && c.OverflowY == style.OverflowAuto,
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
func layoutEdges(e style.EdgeValues[int]) layout.Edges {
	return layout.Edges{Top: layout.Unit(e.Top), Right: layout.Unit(e.Right), Bottom: layout.Unit(e.Bottom), Left: layout.Unit(e.Left)}
}

func borderPrecedence(b style.Border) layout.BorderPrecedence {
	return layout.BorderPrecedence{
		Top:    edgePrecedence(b.Edges.Top, b.Styles.Top),
		Right:  edgePrecedence(b.Edges.Right, b.Styles.Right),
		Bottom: edgePrecedence(b.Edges.Bottom, b.Styles.Bottom),
		Left:   edgePrecedence(b.Edges.Left, b.Styles.Left),
	}
}

func edgePrecedence(enabled bool, s style.BorderStyle) uint8 {
	if !enabled {
		return 0
	}
	switch s {
	case style.BorderNone:
		return 0
	case style.BorderDouble:
		return 5
	case style.BorderThick:
		return 4
	case style.BorderSingle, style.BorderRounded, style.BorderASCII, style.BorderCustom:
		return 3
	default:
		return 3
	}
}
