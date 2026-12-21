package style

import (
	"encoding/json"
	"image/color"
	"slices"
	"strings"
)

// Style is a sparse set of visual and layout properties for a kitex element.
// Every property tracks explicit presence separately from its zero value so that
// callers can compose styles without overwriting fields they did not intend to
// change.
//
// Construct via [S] and fluent builders:
//
//	s := style.S().
//	    Display(style.DisplayFlex).
//	    FlexDirection(style.FlexColumn).
//	    Gap(1)
//
// Combine two styles with [Style.Merge] or [Style.When].
type Style struct {
	mediaRules  []MediaRule
	pseudoRules []PseudoRule
	border      *Border
	grid        *gridStyle
	effects     *effectsStyle
	scrollbar   *Scrollbar
	cursor      *Cursor
	visual      visualStyle
	flex        flexStyle
	box         boxStyle
}

// Apply returns a copy of base with every set field in s overlaid on top.
// It is the bridge between the sparse [Style] author model and the fully-resolved
// [Computed] type: the resolver calls it once per dirty node after applying
// inheritance, so all the per-property presence checks live here rather than
// in the resolver.
func (s Style) Apply(base Computed) Computed {
	if s.box.set != 0 {
		s.box.apply(&base)
	}
	if s.flex.set != 0 {
		s.flex.apply(&base)
	}
	if s.visual.set != 0 {
		s.visual.apply(&base)
	}
	if s.border != nil {
		base.Border = *s.border
	}
	if s.grid != nil {
		s.grid.apply(&base)
	}
	if s.effects != nil {
		s.effects.apply(&base)
	}
	if s.scrollbar != nil {
		base.Scrollbar = base.Scrollbar.Merge(*s.scrollbar)
	}
	if s.cursor != nil {
		base.Cursor = base.Cursor.Merge(*s.cursor)
	}
	return base
}

// Merge returns a new [Style] where each field is taken from override if it is
// set, otherwise from s. Neither s nor override is mutated.
//
// This implements field-level composition: callers can build up a final style
// from a base theme plus successive override layers:
//
//	final := theme.Merge(widgetDefault).Merge(userProvided)
func (s Style) Merge(override Style) Style {
	res := s
	if override.box.set != 0 {
		res.box.merge(override.box)
	}
	if override.flex.set != 0 {
		res.flex.merge(override.flex)
	}
	if override.visual.set != 0 {
		res.visual.merge(override.visual)
	}
	if override.border != nil {
		res.border = override.border
	}
	if override.grid != nil {
		res.grid = mergeGrid(res.grid, override.grid)
	}
	if override.effects != nil {
		res.effects = mergeEffects(res.effects, override.effects)
	}
	if override.scrollbar != nil {
		res.scrollbar = mergeScrollbarPtr(res.scrollbar, override.scrollbar)
	}
	if override.cursor != nil {
		res.cursor = mergeCursorPtr(res.cursor, override.cursor)
	}
	if len(override.mediaRules) > 0 {
		if len(res.mediaRules) == 0 {
			res.mediaRules = override.mediaRules
		} else {
			mediaRules := make([]MediaRule, 0, len(res.mediaRules)+len(override.mediaRules))
			mediaRules = append(mediaRules, res.mediaRules...)
			mediaRules = append(mediaRules, override.mediaRules...)
			res.mediaRules = mediaRules
		}
	}
	if len(override.pseudoRules) > 0 {
		if len(res.pseudoRules) == 0 {
			res.pseudoRules = override.pseudoRules
		} else {
			pseudoRules := make([]PseudoRule, 0, len(res.pseudoRules)+len(override.pseudoRules))
			pseudoRules = append(pseudoRules, res.pseudoRules...)
			pseudoRules = append(pseudoRules, override.pseudoRules...)
			res.pseudoRules = pseudoRules
		}
	}
	return res
}

// When returns s.Merge(other) when cond is true, or s unchanged when false.
func (s Style) When(cond bool, other Style) Style {
	if !cond {
		return s
	}
	return s.Merge(other)
}

// WithoutRules returns a copy of s with pseudo-state and media rules removed.
func (s Style) WithoutRules() Style {
	s.pseudoRules = nil
	s.mediaRules = nil
	return s
}

// Overflow sets both OverflowX and OverflowY to v and returns the modified style.
func (s Style) Overflow(v Overflow) Style {
	s.box.overflowX = v
	s.box.overflowY = v
	s.box.set |= boxOverflowX | boxOverflowY
	return s
}

// ScrollbarX enables or disables the horizontal scrollbar.
func (s Style) ScrollbarX(v bool) Style {
	if s.scrollbar != nil && s.scrollbar.X == Some(v) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.X = Some(v)
	s.scrollbar = sb
	return s
}

// ScrollbarY enables or disables the vertical scrollbar.
func (s Style) ScrollbarY(v bool) Style {
	if s.scrollbar != nil && s.scrollbar.Y == Some(v) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.Y = Some(v)
	s.scrollbar = sb
	return s
}

// ScrollbarThumb sets the glyph and color for the scrollbar thumb.
func (s Style) ScrollbarThumb(glyph rune, c color.Color) Style {
	if s.scrollbar != nil && s.scrollbar.ThumbGlyph == Some(glyph) && equalOptionalColor(s.scrollbar.ThumbColor, Some(c)) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.ThumbGlyph = Some(glyph)
	sb.ThumbColor = Some(c)
	s.scrollbar = sb
	return s
}

// ScrollbarTrack sets the glyph and color for the scrollbar track.
func (s Style) ScrollbarTrack(glyph rune, c color.Color) Style {
	if s.scrollbar != nil && s.scrollbar.TrackGlyph == Some(glyph) && equalOptionalColor(s.scrollbar.TrackColor, Some(c)) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.TrackGlyph = Some(glyph)
	sb.TrackColor = Some(c)
	s.scrollbar = sb
	return s
}

// ScrollbarColor sets the thumb and track colors for scrollbars.
func (s Style) ScrollbarColor(thumb, track color.Color) Style {
	if s.scrollbar != nil && equalOptionalColor(s.scrollbar.ThumbColor, Some(thumb)) && equalOptionalColor(s.scrollbar.TrackColor, Some(track)) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.ThumbColor = Some(thumb)
	sb.TrackColor = Some(track)
	s.scrollbar = sb
	return s
}

// ScrollbarThumbHover sets the thumb color used when the pointer hovers the scrollbar thumb.
func (s Style) ScrollbarThumbHover(c color.Color) Style {
	if s.scrollbar != nil && equalOptionalColor(s.scrollbar.ThumbHoverColor, Some(c)) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.ThumbHoverColor = Some(c)
	s.scrollbar = sb
	return s
}

// ScrollbarThumbActive sets the thumb color used while the scrollbar thumb is dragged.
func (s Style) ScrollbarThumbActive(c color.Color) Style {
	if s.scrollbar != nil && equalOptionalColor(s.scrollbar.ThumbActiveColor, Some(c)) {
		return s
	}
	sb := cloneScrollbar(s.scrollbar)
	sb.ThumbActiveColor = Some(c)
	s.scrollbar = sb
	return s
}

// --- Builder and Getter methods ---------------------------------------------

// S returns a new empty Style.
func S() Style { return Style{} }

// DisplayOpt returns the optional value of Display.
func (s Style) DisplayOpt() Optional[Display] {
	if s.box.set&boxDisplay == 0 {
		return Optional[Display]{}
	}
	return Some(s.box.display)
}

// Display sets the Display property.
func (s Style) Display(v Display) Style {
	s.box.display = v
	s.box.set |= boxDisplay
	return s
}

// ListStyleTypeOpt returns the optional value of ListStyleType.
func (s Style) ListStyleTypeOpt() Optional[ListStyleType] {
	if s.box.set&boxListStyleType == 0 {
		return Optional[ListStyleType]{}
	}
	return Some(s.box.listStyleType)
}

// ListStyleType sets the ListStyleType property.
func (s Style) ListStyleType(v ListStyleType) Style {
	s.box.listStyleType = v
	s.box.set |= boxListStyleType
	return s
}

// FlexDirectionOpt returns the optional value of FlexDirection.
func (s Style) FlexDirectionOpt() Optional[FlexDirection] {
	if s.flex.set&flexDirection == 0 {
		return Optional[FlexDirection]{}
	}
	return Some(s.flex.direction)
}

// FlexDirection sets the FlexDirection property.
func (s Style) FlexDirection(v FlexDirection) Style {
	s.flex.direction = v
	s.flex.set |= flexDirection
	return s
}

// FlexWrapOpt returns the optional value of FlexWrap.
func (s Style) FlexWrapOpt() Optional[FlexWrap] {
	if s.flex.set&flexWrap == 0 {
		return Optional[FlexWrap]{}
	}
	return Some(s.flex.wrap)
}

// FlexWrap sets the FlexWrap property.
func (s Style) FlexWrap(v FlexWrap) Style {
	s.flex.wrap = v
	s.flex.set |= flexWrap
	return s
}

// JustifyContentOpt returns the optional value of JustifyContent.
func (s Style) JustifyContentOpt() Optional[Justify] {
	if s.flex.set&flexJustify == 0 {
		return Optional[Justify]{}
	}
	return Some(s.flex.justify)
}

// JustifyContent sets the JustifyContent property.
func (s Style) JustifyContent(v Justify) Style {
	s.flex.justify = v
	s.flex.set |= flexJustify
	return s
}

// AlignItemsOpt returns the optional value of AlignItems.
func (s Style) AlignItemsOpt() Optional[Align] {
	if s.flex.set&flexAlignItems == 0 {
		return Optional[Align]{}
	}
	return Some(s.flex.alignItems)
}

// AlignItems sets the AlignItems property.
func (s Style) AlignItems(v Align) Style {
	s.flex.alignItems = v
	s.flex.set |= flexAlignItems
	return s
}

// AlignContentOpt returns the optional value of AlignContent.
func (s Style) AlignContentOpt() Optional[Align] {
	if s.flex.set&flexAlignContent == 0 {
		return Optional[Align]{}
	}
	return Some(s.flex.alignContent)
}

// AlignContent sets the AlignContent property.
func (s Style) AlignContent(v Align) Style {
	s.flex.alignContent = v
	s.flex.set |= flexAlignContent
	return s
}

// AlignSelfOpt returns the optional value of AlignSelf.
func (s Style) AlignSelfOpt() Optional[Align] {
	if s.flex.set&flexAlignSelf == 0 {
		return Optional[Align]{}
	}
	return Some(s.flex.alignSelf)
}

// AlignSelf sets the AlignSelf property.
func (s Style) AlignSelf(v Align) Style {
	s.flex.alignSelf = v
	s.flex.set |= flexAlignSelf
	return s
}

// GapOpt returns the optional value of Gap.
func (s Style) GapOpt() Optional[GapValue] {
	if s.flex.set&flexGap == 0 {
		return Optional[GapValue]{}
	}
	return Some(s.flex.gap)
}

// Gap sets the row and column gaps between flex/grid children.
// It expects 1 or 2 int values:
//
//   - Gap(n)    -> sets both row and column gap to n
//   - Gap(r, c) -> sets row gap to r and column gap to c
func (s Style) Gap(values ...int) Style {
	s.flex.gap = Gap(values...)
	s.flex.set |= flexGap
	return s
}

// FlexOpt returns the optional value of Flex.
func (s Style) FlexOpt() Optional[FlexItemValue] {
	if s.flex.set&flexItem == 0 {
		return Optional[FlexItemValue]{}
	}
	return Some(s.flex.flex)
}

// Flex sets the grow, shrink, and basis for a flex item.
// It expects a mandatory grow (int), followed by optional shrink (int) and basis (Dimension):
//
//   - Flex(g)           -> grow=g, shrink=1, basis=Auto
//   - Flex(g, s)        -> grow=g, shrink=s, basis=Auto
//   - Flex(g, s, basis) -> grow=g, shrink=s, basis=basis
func (s Style) Flex(grow int, rest ...any) Style {
	s.flex.flex = Flex(grow, rest...)
	s.flex.set |= flexItem
	return s
}

// OrderOpt returns the optional value of Order.
func (s Style) OrderOpt() Optional[int] {
	if s.flex.set&flexOrder == 0 {
		return Optional[int]{}
	}
	return Some(s.flex.order)
}

// Order sets the Order property.
func (s Style) Order(v int) Style {
	s.flex.order = v
	s.flex.set |= flexOrder
	return s
}

// GridTemplateColumnsOpt returns the optional value of GridTemplateColumns.
func (s Style) GridTemplateColumnsOpt() Optional[[]GridTrackSize] {
	if s.grid == nil || s.grid.set&gridCols == 0 {
		return Optional[[]GridTrackSize]{}
	}
	return Some(s.grid.cols)
}

// GridTemplateColumns sets the column track sizing functions.
// It expects variadic GridTrackSize values.
func (s Style) GridTemplateColumns(v ...GridTrackSize) Style {
	if s.grid != nil && s.grid.set&gridCols != 0 && slices.Equal(s.grid.cols, v) {
		return s
	}
	g := cloneGrid(s.grid)
	g.cols = v
	g.set |= gridCols
	s.grid = g
	return s
}

// GridTemplateRowsOpt returns the optional value of GridTemplateRows.
func (s Style) GridTemplateRowsOpt() Optional[[]GridTrackSize] {
	if s.grid == nil || s.grid.set&gridRows == 0 {
		return Optional[[]GridTrackSize]{}
	}
	return Some(s.grid.rows)
}

// GridTemplateRows sets the row track sizing functions.
// It expects variadic GridTrackSize values.
func (s Style) GridTemplateRows(v ...GridTrackSize) Style {
	if s.grid != nil && s.grid.set&gridRows != 0 && slices.Equal(s.grid.rows, v) {
		return s
	}
	g := cloneGrid(s.grid)
	g.rows = v
	g.set |= gridRows
	s.grid = g
	return s
}

// GridColumnGapOpt returns the optional value of GridColumnGap.
func (s Style) GridColumnGapOpt() Optional[int] {
	if s.grid == nil || s.grid.set&gridColGap == 0 {
		return Optional[int]{}
	}
	return Some(s.grid.colGap)
}

// GridColumnGap sets the GridColumnGap property.
func (s Style) GridColumnGap(v int) Style {
	if s.grid != nil && s.grid.set&gridColGap != 0 && s.grid.colGap == v {
		return s
	}
	g := cloneGrid(s.grid)
	g.colGap = v
	g.set |= gridColGap
	s.grid = g
	return s
}

// GridRowGapOpt returns the optional value of GridRowGap.
func (s Style) GridRowGapOpt() Optional[int] {
	if s.grid == nil || s.grid.set&gridRowGap == 0 {
		return Optional[int]{}
	}
	return Some(s.grid.rowGap)
}

// GridRowGap sets the GridRowGap property.
func (s Style) GridRowGap(v int) Style {
	if s.grid != nil && s.grid.set&gridRowGap != 0 && s.grid.rowGap == v {
		return s
	}
	g := cloneGrid(s.grid)
	g.rowGap = v
	g.set |= gridRowGap
	s.grid = g
	return s
}

// GridColumnOpt returns the optional value of GridColumn.
func (s Style) GridColumnOpt() Optional[GridPlacement] {
	if s.grid == nil || s.grid.set&gridCol == 0 {
		return Optional[GridPlacement]{}
	}
	return Some(s.grid.col)
}

// GridColumn sets the GridColumn property.
func (s Style) GridColumn(v GridPlacement) Style {
	if s.grid != nil && s.grid.set&gridCol != 0 && s.grid.col == v {
		return s
	}
	g := cloneGrid(s.grid)
	g.col = v
	g.set |= gridCol
	s.grid = g
	return s
}

// GridRowOpt returns the optional value of GridRow.
func (s Style) GridRowOpt() Optional[GridPlacement] {
	if s.grid == nil || s.grid.set&gridRow == 0 {
		return Optional[GridPlacement]{}
	}
	return Some(s.grid.row)
}

// GridRow sets the GridRow property.
func (s Style) GridRow(v GridPlacement) Style {
	if s.grid != nil && s.grid.set&gridRow != 0 && s.grid.row == v {
		return s
	}
	g := cloneGrid(s.grid)
	g.row = v
	g.set |= gridRow
	s.grid = g
	return s
}

// WidthOpt returns the optional value of Width.
func (s Style) WidthOpt() Optional[Dimension] {
	if s.box.set&boxWidth == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.width)
}

// Width sets the Width property.
func (s Style) Width(v Dimension) Style {
	s.box.width = v
	s.box.set |= boxWidth
	return s
}

// HeightOpt returns the optional value of Height.
func (s Style) HeightOpt() Optional[Dimension] {
	if s.box.set&boxHeight == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.height)
}

// Height sets the Height property.
func (s Style) Height(v Dimension) Style {
	s.box.height = v
	s.box.set |= boxHeight
	return s
}

// MinWidthOpt returns the optional value of MinWidth.
func (s Style) MinWidthOpt() Optional[Dimension] {
	if s.box.set&boxMinWidth == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.minWidth)
}

// MinWidth sets the MinWidth property.
func (s Style) MinWidth(v Dimension) Style {
	s.box.minWidth = v
	s.box.set |= boxMinWidth
	return s
}

// MaxWidthOpt returns the optional value of MaxWidth.
func (s Style) MaxWidthOpt() Optional[Dimension] {
	if s.box.set&boxMaxWidth == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.maxWidth)
}

// MaxWidth sets the MaxWidth property.
func (s Style) MaxWidth(v Dimension) Style {
	s.box.maxWidth = v
	s.box.set |= boxMaxWidth
	return s
}

// MinHeightOpt returns the optional value of MinHeight.
func (s Style) MinHeightOpt() Optional[Dimension] {
	if s.box.set&boxMinHeight == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.minHeight)
}

// MinHeight sets the MinHeight property.
func (s Style) MinHeight(v Dimension) Style {
	s.box.minHeight = v
	s.box.set |= boxMinHeight
	return s
}

// MaxHeightOpt returns the optional value of MaxHeight.
func (s Style) MaxHeightOpt() Optional[Dimension] {
	if s.box.set&boxMaxHeight == 0 {
		return Optional[Dimension]{}
	}
	return Some(s.box.maxHeight)
}

// MaxHeight sets the MaxHeight property.
func (s Style) MaxHeight(v Dimension) Style {
	s.box.maxHeight = v
	s.box.set |= boxMaxHeight
	return s
}

// PaddingOpt returns the optional value of Padding.
func (s Style) PaddingOpt() Optional[EdgeValues[int]] {
	if s.box.set&boxPadding == 0 {
		return Optional[EdgeValues[int]]{}
	}
	return Some(s.box.padding)
}

// Padding sets the inner spacing between the element's content and its border.
// It expects 1, 2, or 4 int values (CSS shorthand):
//
//   - Padding(all)             -> all four sides equal
//   - Padding(vert, horiz)     -> top/bottom = vert, left/right = horiz
//   - Padding(top, right, bot, left)
func (s Style) Padding(values ...int) Style {
	s.box.padding = Edges(values...)
	s.box.set |= boxPadding
	return s
}

// PaddingTop sets the top padding.
func (s Style) PaddingTop(v int) Style {
	s.box.padding.Top = v
	s.box.set |= boxPadding
	return s
}

// PaddingRight sets the right padding.
func (s Style) PaddingRight(v int) Style {
	s.box.padding.Right = v
	s.box.set |= boxPadding
	return s
}

// PaddingBottom sets the bottom padding.
func (s Style) PaddingBottom(v int) Style {
	s.box.padding.Bottom = v
	s.box.set |= boxPadding
	return s
}

// PaddingLeft sets the left padding.
func (s Style) PaddingLeft(v int) Style {
	s.box.padding.Left = v
	s.box.set |= boxPadding
	return s
}

// PaddingHorizontal sets the left and right paddings.
func (s Style) PaddingHorizontal(v int) Style {
	s.box.padding.Left = v
	s.box.padding.Right = v
	s.box.set |= boxPadding
	return s
}

// PaddingVertical sets the top and bottom paddings.
func (s Style) PaddingVertical(v int) Style {
	s.box.padding.Top = v
	s.box.padding.Bottom = v
	s.box.set |= boxPadding
	return s
}

// MarginOpt returns the optional value of Margin.
func (s Style) MarginOpt() Optional[EdgeValues[int]] {
	if s.box.set&boxMargin == 0 {
		return Optional[EdgeValues[int]]{}
	}
	return Some(s.box.margin)
}

// Margin sets the outer spacing between the element's border and its siblings.
// It expects 1, 2, or 4 int values (CSS shorthand):
//
//   - Margin(all)             -> all four sides equal
//   - Margin(vert, horiz)     -> top/bottom = vert, left/right = horiz
//   - Margin(top, right, bot, left)
func (s Style) Margin(values ...int) Style {
	s.box.margin = Edges(values...)
	s.box.set |= boxMargin
	return s
}

// MarginTop sets the top margin.
func (s Style) MarginTop(v int) Style {
	s.box.margin.Top = v
	s.box.set |= boxMargin
	return s
}

// MarginRight sets the right margin.
func (s Style) MarginRight(v int) Style {
	s.box.margin.Right = v
	s.box.set |= boxMargin
	return s
}

// MarginBottom sets the bottom margin.
func (s Style) MarginBottom(v int) Style {
	s.box.margin.Bottom = v
	s.box.set |= boxMargin
	return s
}

// MarginLeft sets the left margin.
func (s Style) MarginLeft(v int) Style {
	s.box.margin.Left = v
	s.box.set |= boxMargin
	return s
}

// MarginHorizontal sets the left and right margins.
func (s Style) MarginHorizontal(v int) Style {
	s.box.margin.Left = v
	s.box.margin.Right = v
	s.box.set |= boxMargin
	return s
}

// MarginVertical sets the top and bottom margins.
func (s Style) MarginVertical(v int) Style {
	s.box.margin.Top = v
	s.box.margin.Bottom = v
	s.box.set |= boxMargin
	return s
}

// BorderOpt returns the optional value of Border.
func (s Style) BorderOpt() Optional[Border] {
	if s.border == nil {
		return Optional[Border]{}
	}
	return Some(*s.border)
}

// BorderCollapseOpt returns the optional value of BorderCollapse.
func (s Style) BorderCollapseOpt() Optional[BorderCollapseMode] {
	if s.box.set&boxBorderCollapse == 0 {
		return Optional[BorderCollapseMode]{}
	}
	return Some(s.box.borderCollapse)
}

// BorderCollapse sets whether table and cell borders are separated or collapsed.
func (s Style) BorderCollapse(v BorderCollapseMode) Style {
	s.box.borderCollapse = v
	s.box.set |= boxBorderCollapse
	return s
}

// Border sets the border properties. It accepts variadic arguments of types:
//   - bool: toggles all edges on/off
//   - BorderStyle: sets the style for all edges
//   - color.Color: sets the color for all edges
//   - BorderGlyphs: sets the glyphs for the entire border and switches to BorderCustom
//   - Border: replaces the entire border definition
func (s Style) Border(args ...any) Style {
	b := cloneBorder(s.border)
	hasStyle := false
	for _, arg := range args {
		switch v := arg.(type) {
		case bool:
			b.Edges = EdgeAll(v)
		case BorderStyle:
			b.Styles = EdgeAll(v)
			hasStyle = true
		case BorderGlyphs:
			b.Glyphs = v
			b.Styles = EdgeAll(BorderCustom)
			hasStyle = true
		case color.Color:
			b.Colors = EdgeAll(v)
		case Border:
			b = v
			hasStyle = true
		}
	}
	if !hasStyle {
		applyDefaultStyleIfVisible(&b, "all")
	}
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderTop toggles the visibility of the top border edge and optionally sets its style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color:
//
//   - BorderTop(true)                 -> enables top edge with BorderSingle
//   - BorderTop(true, BorderDouble)    -> enables top edge with BorderDouble
//   - BorderTop(true, BorderDouble, c) -> enables top edge with BorderDouble and color c
func (s Style) BorderTop(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Top = visible
	applyBorderSideArgs(&b, "top", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderRight toggles the visibility of the right border edge and optionally sets its style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color.
func (s Style) BorderRight(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Right = visible
	applyBorderSideArgs(&b, "right", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderBottom toggles the visibility of the bottom border edge and optionally sets its style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color.
func (s Style) BorderBottom(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Bottom = visible
	applyBorderSideArgs(&b, "bottom", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderLeft toggles the visibility of the left border edge and optionally sets its style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color.
func (s Style) BorderLeft(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Left = visible
	applyBorderSideArgs(&b, "left", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderHorizontal toggles the visibility of the left and right border edges and optionally sets their style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color.
func (s Style) BorderHorizontal(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Left = visible
	b.Edges.Right = visible
	applyBorderSideArgs(&b, "horizontal", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// BorderVertical toggles the visibility of the top and bottom border edges and optionally sets their style and color.
// It accepts optional arguments of types BorderStyle, BorderGlyphs, or color.Color.
func (s Style) BorderVertical(visible bool, args ...any) Style {
	b := cloneBorder(s.border)
	b.Edges.Top = visible
	b.Edges.Bottom = visible
	applyBorderSideArgs(&b, "vertical", args...)
	if s.border != nil && equalBorder(*s.border, b) {
		return s
	}
	cp := b
	s.border = &cp
	return s
}

// ForegroundOpt returns the optional value of Foreground.
func (s Style) ForegroundOpt() Optional[color.Color] {
	if s.visual.set&visForeground == 0 {
		return Optional[color.Color]{}
	}
	return Some(s.visual.foreground)
}

// Foreground sets the Foreground property.
func (s Style) Foreground(v color.Color) Style {
	s.visual.foreground = v
	s.visual.set |= visForeground
	return s
}

// BackgroundOpt returns the optional value of Background.
func (s Style) BackgroundOpt() Optional[color.Color] {
	if s.visual.set&visBackground == 0 {
		return Optional[color.Color]{}
	}
	return Some(s.visual.background)
}

// Background sets the Background property.
func (s Style) Background(v color.Color) Style {
	s.visual.background = v
	s.visual.set |= visBackground
	return s
}

// BackgroundClipOpt returns the optional background painting area.
func (s Style) BackgroundClipOpt() Optional[BackgroundClip] {
	if s.visual.set&visBackgroundClip == 0 {
		return Optional[BackgroundClip]{}
	}
	return Some(s.visual.backgroundClip)
}

// BackgroundClip sets the background painting area without clipping children.
func (s Style) BackgroundClip(v BackgroundClip) Style {
	s.visual.backgroundClip = v
	s.visual.set |= visBackgroundClip
	return s
}

// VisibilityOpt returns the optional visibility.
func (s Style) VisibilityOpt() Optional[Visibility] { return s.visual.visibilityOpt() }

// Visibility sets whether the box paints itself and takes focus and hits.
// Layout is unaffected, and descendants may set VisibilityVisible again.
func (s Style) Visibility(v Visibility) Style {
	s.visual.setVisibility(v)

	return s
}

// PointerEventsOpt returns the optional pointer-events mode.
func (s Style) PointerEventsOpt() Optional[PointerEvents] { return s.visual.pointerEventsOpt() }

// PointerEvents sets whether the box is a pointer hit-test target.
func (s Style) PointerEvents(v PointerEvents) Style {
	s.visual.setPointerEvents(v)

	return s
}

// UserSelectOpt returns the optional user-select mode.
func (s Style) UserSelectOpt() Optional[UserSelect] { return s.visual.userSelectOpt() }

// UserSelect sets whether the user can select the box's text.
func (s Style) UserSelect(v UserSelect) Style {
	s.visual.setUserSelect(v)

	return s
}

// BoldOpt returns the optional value of Bold.
func (s Style) BoldOpt() Optional[bool] { return s.visual.attrOpt(visBold, attrBold) }

// Bold sets the Bold property.
func (s Style) Bold(v bool) Style {
	s.visual.setAttr(visBold, attrBold, v)
	return s
}

// ItalicOpt returns the optional value of Italic.
func (s Style) ItalicOpt() Optional[bool] { return s.visual.attrOpt(visItalic, attrItalic) }

// Italic sets the Italic property.
func (s Style) Italic(v bool) Style {
	s.visual.setAttr(visItalic, attrItalic, v)
	return s
}

// UnderlineOpt returns the optional value of Underline.
func (s Style) UnderlineOpt() Optional[bool] { return s.visual.attrOpt(visUnderline, attrUnderline) }

// Underline sets the Underline property.
func (s Style) Underline(v bool) Style {
	s.visual.setAttr(visUnderline, attrUnderline, v)
	return s
}

// StrikethroughOpt returns the optional value of Strikethrough.
func (s Style) StrikethroughOpt() Optional[bool] {
	return s.visual.attrOpt(visStrikethrough, attrStrikethrough)
}

// Strikethrough sets the Strikethrough property.
func (s Style) Strikethrough(v bool) Style {
	s.visual.setAttr(visStrikethrough, attrStrikethrough, v)
	return s
}

// ReverseOpt returns the optional value of Reverse.
func (s Style) ReverseOpt() Optional[bool] { return s.visual.attrOpt(visReverse, attrReverse) }

// Reverse sets the Reverse property.
func (s Style) Reverse(v bool) Style {
	s.visual.setAttr(visReverse, attrReverse, v)
	return s
}

// OpacityOpt returns the optional value of Opacity.
func (s Style) OpacityOpt() Optional[float32] {
	if s.visual.set&visOpacity == 0 {
		return Optional[float32]{}
	}
	return Some(s.visual.opacity)
}

// Opacity sets the painting alpha multiplier in [0, 1], where 0 is fully
// transparent and 1 is fully opaque.
func (s Style) Opacity(v float32) Style {
	s.visual.opacity = v
	s.visual.set |= visOpacity
	return s
}

// MixBlendModeOpt returns the optional value of MixBlendMode.
func (s Style) MixBlendModeOpt() Optional[MixBlendMode] {
	if s.effects == nil || s.effects.set&effMixBlendMode == 0 {
		return Optional[MixBlendMode]{}
	}
	return Some(s.effects.mixBlendMode)
}

// MixBlendMode sets how the element's cells composite against the backdrop.
func (s Style) MixBlendMode(v MixBlendMode) Style {
	if s.effects != nil && s.effects.set&effMixBlendMode != 0 && s.effects.mixBlendMode == v {
		return s
	}
	e := cloneEffects(s.effects)
	e.mixBlendMode = v
	e.set |= effMixBlendMode
	s.effects = e
	return s
}

// BackdropFilterOpt returns the optional value of BackdropFilter.
func (s Style) BackdropFilterOpt() Optional[BackdropFilter] {
	if s.effects == nil || s.effects.set&effBackdropFilter == 0 {
		return Optional[BackdropFilter]{}
	}
	return Some(s.effects.backdropFilter)
}

// BackdropFilter sets the color-space filters applied to the backdrop behind
// the element.
func (s Style) BackdropFilter(v BackdropFilter) Style {
	if s.effects != nil && s.effects.set&effBackdropFilter != 0 && s.effects.backdropFilter.Equal(v) {
		return s
	}
	e := cloneEffects(s.effects)
	e.backdropFilter = v
	e.set |= effBackdropFilter
	s.effects = e
	return s
}

// TransformOpt returns the optional paint-time transform.
func (s Style) TransformOpt() Optional[Transform] {
	if s.effects == nil || s.effects.set&effTransform == 0 {
		return Optional[Transform]{}
	}
	return Some(s.effects.transform)
}

// Transform sets a paint-time geometric offset that does not affect layout.
func (s Style) Transform(v Transform) Style {
	if s.effects != nil && s.effects.set&effTransform != 0 && s.effects.transform == v {
		return s
	}
	e := cloneEffects(s.effects)
	e.transform = v
	e.set |= effTransform
	s.effects = e
	return s
}

// Translate sets both paint-time translation axes without affecting layout.
func (s Style) Translate(x, y Dimension) Style {
	tr := Translate(x, y)
	if s.effects != nil && s.effects.set&effTransform != 0 && s.effects.transform == tr {
		return s
	}
	e := cloneEffects(s.effects)
	e.transform = tr
	e.set |= effTransform
	s.effects = e
	return s
}

// TranslateX sets the horizontal paint-time translation axis while preserving TranslateY.
func (s Style) TranslateX(x Dimension) Style {
	if s.effects != nil && s.effects.set&effTransform != 0 && s.effects.transform.TranslateX == x {
		return s
	}
	e := cloneEffects(s.effects)
	e.transform.TranslateX = x
	e.set |= effTransform
	s.effects = e
	return s
}

// TranslateY sets the vertical paint-time translation axis while preserving TranslateX.
func (s Style) TranslateY(y Dimension) Style {
	if s.effects != nil && s.effects.set&effTransform != 0 && s.effects.transform.TranslateY == y {
		return s
	}
	e := cloneEffects(s.effects)
	e.transform.TranslateY = y
	e.set |= effTransform
	s.effects = e
	return s
}

// AnimationOpt returns the optional declarative paint-only animation.
func (s Style) AnimationOpt() Optional[*Animation] {
	if s.effects == nil || s.effects.set&effAnimation == 0 {
		return Optional[*Animation]{}
	}
	return Some(s.effects.animation)
}

// Animation sets a declarative paint-only style animation evaluated while the
// element is visible in the viewport.
func (s Style) Animation(v *Animation) Style {
	if s.effects != nil && s.effects.set&effAnimation != 0 && s.effects.animation == v {
		return s
	}
	e := cloneEffects(s.effects)
	e.animation = v
	e.set |= effAnimation
	s.effects = e
	return s
}

// TextAlignOpt returns the optional value of TextAlign.
func (s Style) TextAlignOpt() Optional[TextAlign] {
	if s.visual.set&visTextAlign == 0 {
		return Optional[TextAlign]{}
	}
	return Some(s.visual.textAlign)
}

// TextAlign sets the TextAlign property.
func (s Style) TextAlign(v TextAlign) Style {
	s.visual.textAlign = v
	s.visual.set |= visTextAlign
	return s
}

// TextWrapOpt returns the optional value of TextWrap.
func (s Style) TextWrapOpt() Optional[TextWrap] {
	if s.visual.set&visTextWrap == 0 {
		return Optional[TextWrap]{}
	}
	return Some(s.visual.textWrap)
}

// TextWrap sets the TextWrap property.
func (s Style) TextWrap(v TextWrap) Style {
	s.visual.textWrap = v
	s.visual.set |= visTextWrap
	return s
}

// TextOverflowOpt returns the optional value of TextOverflow.
func (s Style) TextOverflowOpt() Optional[TextOverflow] {
	if s.visual.set&visTextOverflow == 0 {
		return Optional[TextOverflow]{}
	}
	return Some(s.visual.textOverflow)
}

// TextOverflow sets the TextOverflow property.
func (s Style) TextOverflow(v TextOverflow) Style {
	s.visual.textOverflow = v
	s.visual.set |= visTextOverflow
	return s
}

// WhiteSpaceOpt returns the optional value of WhiteSpace.
func (s Style) WhiteSpaceOpt() Optional[WhiteSpace] {
	if s.visual.set&visWhiteSpace == 0 {
		return Optional[WhiteSpace]{}
	}
	return Some(s.visual.whiteSpace)
}

// WhiteSpace sets the WhiteSpace property.
func (s Style) WhiteSpace(v WhiteSpace) Style {
	s.visual.whiteSpace = v
	s.visual.set |= visWhiteSpace
	return s
}

// WordBreakOpt returns the optional value of WordBreak.
func (s Style) WordBreakOpt() Optional[WordBreak] {
	if s.visual.set&visWordBreak == 0 {
		return Optional[WordBreak]{}
	}
	return Some(s.visual.wordBreak)
}

// WordBreak sets the WordBreak property.
func (s Style) WordBreak(v WordBreak) Style {
	s.visual.wordBreak = v
	s.visual.set |= visWordBreak
	return s
}

// OverflowWrapOpt returns the optional value of OverflowWrap.
func (s Style) OverflowWrapOpt() Optional[OverflowWrap] {
	if s.visual.set&visOverflowWrap == 0 {
		return Optional[OverflowWrap]{}
	}
	return Some(s.visual.overflowWrap)
}

// OverflowWrap sets the OverflowWrap property.
func (s Style) OverflowWrap(v OverflowWrap) Style {
	s.visual.overflowWrap = v
	s.visual.set |= visOverflowWrap
	return s
}

// OverflowXOpt returns the optional value of OverflowX.
func (s Style) OverflowXOpt() Optional[Overflow] {
	if s.box.set&boxOverflowX == 0 {
		return Optional[Overflow]{}
	}
	return Some(s.box.overflowX)
}

// OverflowX sets the OverflowX property.
func (s Style) OverflowX(v Overflow) Style {
	s.box.overflowX = v
	s.box.set |= boxOverflowX
	return s
}

// OverflowYOpt returns the optional value of OverflowY.
func (s Style) OverflowYOpt() Optional[Overflow] {
	if s.box.set&boxOverflowY == 0 {
		return Optional[Overflow]{}
	}
	return Some(s.box.overflowY)
}

// OverflowY sets the OverflowY property.
func (s Style) OverflowY(v Overflow) Style {
	s.box.overflowY = v
	s.box.set |= boxOverflowY
	return s
}

// ScrollbarOpt returns the optional value of Scrollbar.
func (s Style) ScrollbarOpt() Optional[Scrollbar] {
	if s.scrollbar == nil {
		return Optional[Scrollbar]{}
	}
	return Some(*s.scrollbar)
}

// Scrollbar sets the Scrollbar property.
func (s Style) Scrollbar(v Scrollbar) Style {
	if s.scrollbar != nil && equalScrollbar(*s.scrollbar, v) {
		return s
	}
	cp := v
	s.scrollbar = &cp
	return s
}

// CursorOpt returns the optional value of Cursor.
func (s Style) CursorOpt() Optional[Cursor] {
	if s.cursor == nil {
		return Optional[Cursor]{}
	}
	return Some(*s.cursor)
}

// Cursor sets the Cursor property.
func (s Style) Cursor(v Cursor) Style {
	if s.cursor != nil && equalCursor(*s.cursor, v) {
		return s
	}
	cp := v
	s.cursor = &cp
	return s
}

// --- Border helpers ---------------------------------------------------------

// applyBorderSideArgs updates the border properties for a specific side or group of sides.
func applyBorderSideArgs(b *Border, side string, args ...any) {
	hasStyle := false
	for _, arg := range args {
		switch v := arg.(type) {
		case BorderStyle:
			hasStyle = true
			setSideStyle(b, side, v)
		case BorderGlyphs:
			hasStyle = true
			b.Glyphs = v
			setSideStyle(b, side, BorderCustom)
		case color.Color:
			setSideColor(b, side, v)
		}
	}

	// Default to BorderSingle if visible and no style was specified and current style is BorderNone
	if !hasStyle {
		applyDefaultStyleIfVisible(b, side)
	}
}

func setSideStyle(b *Border, side string, v BorderStyle) {
	switch side {
	case "top":
		b.Styles.Top = v
	case "right":
		b.Styles.Right = v
	case "bottom":
		b.Styles.Bottom = v
	case "left":
		b.Styles.Left = v
	case "horizontal":
		b.Styles.Left, b.Styles.Right = v, v
	case "vertical":
		b.Styles.Top, b.Styles.Bottom = v, v
	case "all":
		b.Styles = EdgeAll(v)
	}
}

func setSideColor(b *Border, side string, v color.Color) {
	switch side {
	case "top":
		b.Colors.Top = v
	case "right":
		b.Colors.Right = v
	case "bottom":
		b.Colors.Bottom = v
	case "left":
		b.Colors.Left = v
	case "horizontal":
		b.Colors.Left, b.Colors.Right = v, v
	case "vertical":
		b.Colors.Top, b.Colors.Bottom = v, v
	case "all":
		b.Colors = EdgeAll(v)
	}
}

func applyDefaultStyleIfVisible(b *Border, side string) {
	if side == "top" || side == "vertical" || side == "all" {
		if b.Edges.Top && b.Styles.Top == BorderNone {
			b.Styles.Top = BorderSingle
		}
	}
	if side == "right" || side == "horizontal" || side == "all" {
		if b.Edges.Right && b.Styles.Right == BorderNone {
			b.Styles.Right = BorderSingle
		}
	}
	if side == "bottom" || side == "vertical" || side == "all" {
		if b.Edges.Bottom && b.Styles.Bottom == BorderNone {
			b.Styles.Bottom = BorderSingle
		}
	}
	if side == "left" || side == "horizontal" || side == "all" {
		if b.Edges.Left && b.Styles.Left == BorderNone {
			b.Styles.Left = BorderSingle
		}
	}
}

// --- Pseudo-States -----------------------------------------------------------

// PseudoState is a bitmask representing interactive/semantic element states
// used to evaluate conditional pseudo-rules in the style cascade.
type PseudoState uint16

const (
	// PseudoNone represents an element with no active pseudo-states.
	PseudoNone PseudoState = 0
)

const (
	// PseudoHover matches when the pointer is hovering over the element.
	PseudoHover PseudoState = 1 << iota
	// PseudoFocus matches when the element holds keyboard focus.
	PseudoFocus
	// PseudoActive matches while the element is being activated (e.g. primary mouse down).
	PseudoActive
	// PseudoDisabled matches when a disableable element is disabled.
	PseudoDisabled
	// PseudoSelection matches the portion of the element covered by a text
	// selection. Unlike the other states it is range-scoped: the rule is not
	// evaluated by the main cascade but resolved into the computed
	// SelectionForeground/SelectionBackground pair used to paint highlights
	// (ADR-036).
	PseudoSelection
	// PseudoFocusVisible matches when the element is focused via keyboard navigation.
	PseudoFocusVisible
	// PseudoFocusWithin matches when the element or any descendant holds focus.
	PseudoFocusWithin
	// PseudoChecked matches when a toggleable control (checkbox, radio, switch) is checked.
	PseudoChecked
	// PseudoIndeterminate matches when a control is in an indeterminate state.
	PseudoIndeterminate
	// PseudoPopoverOpen matches when a popover is showing.
	PseudoPopoverOpen
	// PseudoModal matches when an element is in the top layer as a modal.
	PseudoModal
	// PseudoOpen matches when a dialog or details-like element is open.
	PseudoOpen
	// PseudoValid matches when a control satisfies its constraints.
	PseudoValid
	// PseudoInvalid matches when a control violates its constraints.
	PseudoInvalid
	// PseudoUserInvalid matches when a control is invalid after user
	// interaction.
	PseudoUserInvalid
)

var pseudoStateNames = [...]struct {
	flag PseudoState
	name string
}{
	{PseudoHover, "hover"},
	{PseudoFocus, "focus"},
	{PseudoFocusVisible, "focus-visible"},
	{PseudoFocusWithin, "focus-within"},
	{PseudoActive, "active"},
	{PseudoChecked, "checked"},
	{PseudoIndeterminate, "indeterminate"},
	{PseudoDisabled, "disabled"},
	{PseudoPopoverOpen, "popover-open"},
	{PseudoModal, "modal"},
	{PseudoOpen, "open"},
	{PseudoValid, "valid"},
	{PseudoInvalid, "invalid"},
	{PseudoUserInvalid, "user-invalid"},
}

// Names returns the canonical lowercase names of all element-scoped pseudo-state
// flags set in p.
func (p PseudoState) Names() []string {
	var names []string
	for _, entry := range pseudoStateNames {
		if p&entry.flag != 0 {
			names = append(names, entry.name)
		}
	}
	return names
}

func (p PseudoState) selector() string {
	if p == PseudoSelection {
		return "::selection"
	}
	var b strings.Builder
	for _, entry := range pseudoStateNames {
		if p&entry.flag != 0 {
			b.WriteByte(':')
			b.WriteString(entry.name)
		}
	}
	if p&PseudoSelection != 0 {
		b.WriteString("::selection")
	}
	return b.String()
}

// ParsePseudoState parses a pseudo-state name (with or without a leading ":")
// case-insensitively into its corresponding PseudoState flag.
func ParsePseudoState(name string) (PseudoState, bool) {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.TrimPrefix(s, ":")
	for _, entry := range pseudoStateNames {
		if s == entry.name {
			return entry.flag, true
		}
	}
	return PseudoNone, false
}

// PseudoRule associates a [PseudoState] bitmask with an overriding [Style].
type PseudoRule struct {
	State PseudoState
	Style Style
}

// Pseudo registers a conditional pseudo-state rule on the style. If all flags
// in state are active on the element, ruleStyle is merged on top of this style.
func (s Style) Pseudo(state PseudoState, ruleStyle Style) Style {
	s.pseudoRules = append(slices.Clip(s.pseudoRules), PseudoRule{State: state, Style: ruleStyle})
	return s
}

// Hover registers a style override applied when [PseudoHover] is active.
func (s Style) Hover(ruleStyle Style) Style {
	return s.Pseudo(PseudoHover, ruleStyle)
}

// Focus registers a style override applied when [PseudoFocus] is active.
func (s Style) Focus(ruleStyle Style) Style {
	return s.Pseudo(PseudoFocus, ruleStyle)
}

// FocusVisible registers a style override applied when [PseudoFocusVisible] is active.
func (s Style) FocusVisible(ruleStyle Style) Style {
	return s.Pseudo(PseudoFocusVisible, ruleStyle)
}

// FocusWithin registers a style override applied when [PseudoFocusWithin] is active.
func (s Style) FocusWithin(ruleStyle Style) Style {
	return s.Pseudo(PseudoFocusWithin, ruleStyle)
}

// Active registers a style override applied when [PseudoActive] is active.
func (s Style) Active(ruleStyle Style) Style {
	return s.Pseudo(PseudoActive, ruleStyle)
}

// Checked registers a style override applied when [PseudoChecked] is active.
func (s Style) Checked(ruleStyle Style) Style {
	return s.Pseudo(PseudoChecked, ruleStyle)
}

// Indeterminate registers a style override applied when [PseudoIndeterminate] is active.
func (s Style) Indeterminate(ruleStyle Style) Style {
	return s.Pseudo(PseudoIndeterminate, ruleStyle)
}

// Disabled registers a style override applied when [PseudoDisabled] is active.
func (s Style) Disabled(ruleStyle Style) Style {
	return s.Pseudo(PseudoDisabled, ruleStyle)
}

// PopoverOpen registers a style override applied when [PseudoPopoverOpen] is active.
func (s Style) PopoverOpen(ruleStyle Style) Style {
	return s.Pseudo(PseudoPopoverOpen, ruleStyle)
}

// Modal registers a style override applied when [PseudoModal] is active.
func (s Style) Modal(ruleStyle Style) Style {
	return s.Pseudo(PseudoModal, ruleStyle)
}

// Open registers a style override applied when [PseudoOpen] is active.
func (s Style) Open(ruleStyle Style) Style {
	return s.Pseudo(PseudoOpen, ruleStyle)
}

// Valid registers a style override applied when [PseudoValid] is active.
func (s Style) Valid(ruleStyle Style) Style {
	return s.Pseudo(PseudoValid, ruleStyle)
}

// Invalid registers a style override applied when [PseudoInvalid] is active.
func (s Style) Invalid(ruleStyle Style) Style {
	return s.Pseudo(PseudoInvalid, ruleStyle)
}

// UserInvalid registers a style override applied when [PseudoUserInvalid] is active.
func (s Style) UserInvalid(ruleStyle Style) Style {
	return s.Pseudo(PseudoUserInvalid, ruleStyle)
}

// Selection registers a style override applied to the portion of the element
// covered by a text selection, mirroring CSS ::selection. Only Foreground and
// Background are honored: they resolve into the computed selection colors used
// to paint highlights (ADR-036). The rule applies to the element it is
// declared on and inherits to descendants.
func (s Style) Selection(ruleStyle Style) Style {
	return s.Pseudo(PseudoSelection, ruleStyle)
}

// SelectionRuleOpt returns the merged rule style registered for
// [PseudoSelection], if any.
func (s Style) SelectionRuleOpt() Optional[Style] {
	if len(s.pseudoRules) == 0 {
		return Optional[Style]{}
	}
	var merged Style
	found := false
	for _, r := range s.pseudoRules {
		if r.State == PseudoSelection {
			merged = merged.Merge(r.Style)
			found = true
		}
	}
	if !found {
		return Optional[Style]{}
	}
	return Some(merged)
}

// HasPseudoRules returns true if the style contains conditional pseudo-state rules.
func (s Style) HasPseudoRules() bool {
	return len(s.pseudoRules) > 0
}

// EvaluatePseudo matches all registered pseudo-rules against active, merges
// matching rule styles in declaration order, and returns the resolved style
// with pseudo-rules cleared. PseudoSelection rules are range-scoped and never
// evaluated here; style specs resolve them into the computed selection colors
// via SelectionRuleOpt (ADR-036).
func (s Style) EvaluatePseudo(active PseudoState) Style {
	if len(s.pseudoRules) == 0 {
		return s
	}
	res := s
	res.pseudoRules = nil

	for _, rule := range s.pseudoRules {
		if rule.State == PseudoSelection {
			continue
		}
		if active&rule.State == rule.State {
			res = res.Merge(rule.Style)
		}
	}
	res.pseudoRules = nil
	return res
}

// Equal reports whether s and other are equal.
func (s Style) Equal(other Style) bool {
	if !s.box.equal(other.box) {
		return false
	}
	if !s.flex.equal(other.flex) {
		return false
	}
	if !s.visual.equal(other.visual) {
		return false
	}
	if !equalBorderPtr(s.border, other.border) {
		return false
	}
	if !equalGridPtr(s.grid, other.grid) {
		return false
	}
	if !equalEffectsPtr(s.effects, other.effects) {
		return false
	}
	if !equalScrollbarPtr(s.scrollbar, other.scrollbar) {
		return false
	}
	if !equalCursorPtr(s.cursor, other.cursor) {
		return false
	}
	if !equalMediaRules(s.mediaRules, other.mediaRules) {
		return false
	}
	if !equalPseudoRules(s.pseudoRules, other.pseudoRules) {
		return false
	}
	return true
}

func equalBorder(a, b Border) bool {
	return a.Edges == b.Edges &&
		a.Styles == b.Styles &&
		equalEdgeColors(a.Colors, b.Colors) &&
		equalBorderGlyphs(a.Glyphs, b.Glyphs)
}

func equalEdgeColors(a, b EdgeValues[color.Color]) bool {
	return equalColor(a.Top, b.Top) &&
		equalColor(a.Right, b.Right) &&
		equalColor(a.Bottom, b.Bottom) &&
		equalColor(a.Left, b.Left)
}

func equalBorderGlyphs(a, b BorderGlyphs) bool {
	return a.H == b.H &&
		a.V == b.V &&
		a.TL == b.TL &&
		a.TR == b.TR &&
		a.BL == b.BL &&
		a.BR == b.BR &&
		a.OverrideTL == b.OverrideTL &&
		a.OverrideTR == b.OverrideTR &&
		a.OverrideBL == b.OverrideBL &&
		a.OverrideBR == b.OverrideBR
}

func equalColor(a, b color.Color) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if IsTerminalDefault(a) != IsTerminalDefault(b) {
		return false
	}
	r1, g1, b1, a1 := a.RGBA()
	r2, g2, b2, a2 := b.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

func equalOptionalColor(a, b Optional[color.Color]) bool {
	if a.set != b.set {
		return false
	}
	if !a.set {
		return true
	}
	return equalColor(a.value, b.value)
}

func equalScrollbar(a, b Scrollbar) bool {
	return a.X == b.X &&
		a.Y == b.Y &&
		a.TrackGlyph == b.TrackGlyph &&
		a.ThumbGlyph == b.ThumbGlyph &&
		equalOptionalColor(a.TrackColor, b.TrackColor) &&
		equalOptionalColor(a.ThumbColor, b.ThumbColor) &&
		equalOptionalColor(a.ThumbHoverColor, b.ThumbHoverColor) &&
		equalOptionalColor(a.ThumbActiveColor, b.ThumbActiveColor)
}

func equalCursor(a, b Cursor) bool {
	return a.Shape == b.Shape &&
		a.Blink == b.Blink &&
		equalOptionalColor(a.Color, b.Color)
}

func equalPseudoRules(a, b []PseudoRule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].State != b[i].State {
			return false
		}
		if !a[i].Style.Equal(b[i].Style) {
			return false
		}
	}
	return true
}

// MarshalJSON serializes only the explicitly set properties of Style.
func (s Style) MarshalJSON() ([]byte, error) {
	m := make(map[string]any)
	if s.box.set != 0 {
		s.box.marshalJSON(m)
	}
	if s.flex.set != 0 {
		s.flex.marshalJSON(m)
	}
	if s.visual.set != 0 {
		s.visual.marshalJSON(m)
	}
	if s.border != nil {
		m["Border"] = *s.border
	}
	if s.grid != nil {
		s.grid.marshalJSON(m)
	}
	if s.effects != nil {
		s.effects.marshalJSON(m)
	}
	if s.scrollbar != nil {
		m["Scrollbar"] = *s.scrollbar
	}
	if s.cursor != nil {
		m["Cursor"] = *s.cursor
	}
	if len(s.pseudoRules) > 0 {
		pseudo := make(map[string]Style, len(s.pseudoRules))
		for _, rule := range s.pseudoRules {
			sel := rule.State.selector()
			if sel == "" {
				continue
			}
			if prev, ok := pseudo[sel]; ok {
				pseudo[sel] = prev.Merge(rule.Style)
			} else {
				pseudo[sel] = rule.Style
			}
		}
		if len(pseudo) > 0 {
			m["Pseudo"] = pseudo
		}
	}
	if len(s.mediaRules) > 0 {
		m["Media"] = s.mediaRules
	}
	return json.Marshal(m)
}

type StyledElement interface {
	RawStyle() Style
	DefaultStyle() Style
	IntrinsicStyle() Style
}

func (s Style) EqualValue(other any) bool {
	value, ok := other.(Style)
	return ok && s.Equal(value)
}
