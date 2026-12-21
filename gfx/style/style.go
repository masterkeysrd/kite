package style

import (
	"slices"
	"strings"
)

// StyledElement supplies the element-specific layers of the GFX style cascade.
type StyledElement interface {
	// RawStyle returns the author style, including any interaction-state overrides.
	RawStyle() Style
	// DefaultStyle returns the element's defaults, applied before the author style.
	DefaultStyle() Style
	// IntrinsicStyle returns element-mandated properties that override author styles.
	IntrinsicStyle() Style
}

// Style is a sparse set of GFX style declarations. Its zero value leaves
// every property unset, which differs from explicitly setting a zero value.
// Fluent setters return a modified Style without changing the receiver. Opt
// methods return the stored declaration, not the resolved property value.
type Style struct {
	mediaRules []MediaRule
	grid       *gridStyle
	effects    *effectsStyle
	scrollbar  *Scrollbar
	pseudo     *pseudoStyles
	text       textStyle
	flex       flexStyle
	box        boxStyle
	visual     visualStyle
}

// S returns a Style with no properties set, ready for fluent construction.
func S() Style {
	return Style{}
}

func (s Style) cloneGrid() gridStyle {
	if s.grid == nil {
		return gridStyle{}
	}
	return *s.grid
}

func (s Style) cloneEffects() effectsStyle {
	if s.effects == nil {
		return effectsStyle{}
	}
	return *s.effects
}

func (s Style) cloneScrollbar() Scrollbar {
	if s.scrollbar == nil {
		return Scrollbar{}
	}
	return *s.scrollbar
}

func (s Style) clonePseudo() pseudoStyles {
	if s.pseudo == nil {
		return pseudoStyles{}
	}
	return *s.pseudo
}

// Display sets the layout mode, including whether the element is laid out at all.
func (s Style) Display(v Display) Style {
	s.box.display = v
	s.box.set |= boxDisplay
	return s
}

// DisplayOpt returns the optional layout mode.
func (s Style) DisplayOpt() Optional[Display] {
	if s.box.set&boxDisplay == 0 {
		return None[Display]()
	}
	return Some(s.box.display)
}

// ListStyleType sets the kind of marker generated for a list item.
func (s Style) ListStyleType(v ListStyleType) Style {
	s.box.listStyleType = v
	s.box.set |= boxListStyleType
	return s
}

// ListStyleTypeOpt returns the optional list marker type.
func (s Style) ListStyleTypeOpt() Optional[ListStyleType] {
	if s.box.set&boxListStyleType == 0 {
		return None[ListStyleType]()
	}
	return Some(s.box.listStyleType)
}

// FlexDirection sets the main axis and placement direction of flex items.
func (s Style) FlexDirection(v FlexDirection) Style {
	s.flex.direction = v
	s.flex.set |= flexDirectionBit
	return s
}

// FlexDirectionOpt returns the optional flex direction.
func (s Style) FlexDirectionOpt() Optional[FlexDirection] {
	if s.flex.set&flexDirectionBit == 0 {
		return None[FlexDirection]()
	}
	return Some(s.flex.direction)
}

// FlexWrap sets whether flex items may form additional lines.
func (s Style) FlexWrap(v FlexWrap) Style {
	s.flex.wrap = v
	s.flex.set |= flexWrapBit
	return s
}

// FlexWrapOpt returns the optional flex line wrapping mode.
func (s Style) FlexWrapOpt() Optional[FlexWrap] {
	if s.flex.set&flexWrapBit == 0 {
		return None[FlexWrap]()
	}
	return Some(s.flex.wrap)
}

// JustifyContent sets how free space is distributed along the flex main axis.
func (s Style) JustifyContent(v Justify) Style {
	s.flex.justify = v
	s.flex.set |= flexJustifyBit
	return s
}

// JustifyContentOpt returns the optional main-axis distribution mode.
func (s Style) JustifyContentOpt() Optional[Justify] {
	if s.flex.set&flexJustifyBit == 0 {
		return None[Justify]()
	}
	return Some(s.flex.justify)
}

// AlignItems sets the default cross-axis alignment of items within a flex line.
func (s Style) AlignItems(v Align) Style {
	s.flex.alignItems = v
	s.flex.set |= flexAlignItemsBit
	return s
}

// AlignItemsOpt returns the optional default item alignment.
func (s Style) AlignItemsOpt() Optional[Align] {
	if s.flex.set&flexAlignItemsBit == 0 {
		return None[Align]()
	}
	return Some(s.flex.alignItems)
}

// AlignContent sets how flex lines are distributed along the cross axis.
func (s Style) AlignContent(v Align) Style {
	s.flex.alignContent = v
	s.flex.set |= flexAlignContentBit
	return s
}

// AlignContentOpt returns the optional flex line alignment.
func (s Style) AlignContentOpt() Optional[Align] {
	if s.flex.set&flexAlignContentBit == 0 {
		return None[Align]()
	}
	return Some(s.flex.alignContent)
}

// AlignSelf sets an individual flex item's cross-axis alignment. AlignAuto
// defers to the container's AlignItems setting.
func (s Style) AlignSelf(v Align) Style {
	s.flex.alignSelf = v
	s.flex.set |= flexAlignSelfBit
	return s
}

// AlignSelfOpt returns the optional alignment override for the item.
func (s Style) AlignSelfOpt() Optional[Align] {
	if s.flex.set&flexAlignSelfBit == 0 {
		return None[Align]()
	}
	return Some(s.flex.alignSelf)
}

// Gap sets row and column spacing for flex layout using CSS shorthand:
//
//   - Gap(all)      -> row = all, column = all
//   - Gap(row, col) -> row = row, column = col
func (s Style) Gap(values ...float32) Style {
	s.flex.gap = parseGap(values...)
	s.flex.set |= flexGapBit
	return s
}

// RowGap sets the vertical spacing between flex lines without overwriting ColumnGap.
func (s Style) RowGap(v float32) Style {
	s.flex.gap.Row = v
	s.flex.set |= flexGapBit
	return s
}

// ColumnGap sets the horizontal spacing between flex items without overwriting RowGap.
func (s Style) ColumnGap(v float32) Style {
	s.flex.gap.Column = v
	s.flex.set |= flexGapBit
	return s
}

// GapOpt returns the optional flex spacing.
func (s Style) GapOpt() Optional[Gap] {
	if s.flex.set&flexGapBit == 0 {
		return None[Gap]()
	}
	return Some(s.flex.gap)
}

// GridGap sets spacing between adjacent grid rows and columns using CSS shorthand:
//
//   - GridGap(all)      -> row = all, column = all
//   - GridGap(row, col) -> row = row, column = col
func (s Style) GridGap(values ...float32) Style {
	gap := parseGap(values...)
	if s.grid != nil && s.grid.set&gridGapBit != 0 && s.grid.gap == gap {
		return s
	}
	g := s.cloneGrid()
	g.gap = gap
	g.set |= gridGapBit
	s.grid = &g
	return s
}

// GridRowGap sets the spacing between adjacent grid rows without overwriting GridColumnGap.
func (s Style) GridRowGap(v float32) Style {
	if s.grid != nil && s.grid.set&gridGapBit != 0 && s.grid.gap.Row == v {
		return s
	}
	g := s.cloneGrid()
	g.gap.Row = v
	g.set |= gridGapBit
	s.grid = &g
	return s
}

// GridColumnGap sets the spacing between adjacent grid columns without overwriting GridRowGap.
func (s Style) GridColumnGap(v float32) Style {
	if s.grid != nil && s.grid.set&gridGapBit != 0 && s.grid.gap.Column == v {
		return s
	}
	g := s.cloneGrid()
	g.gap.Column = v
	g.set |= gridGapBit
	s.grid = &g
	return s
}

// GridGapOpt returns the optional grid track spacing.
func (s Style) GridGapOpt() Optional[Gap] {
	if s.grid == nil || s.grid.set&gridGapBit == 0 {
		return None[Gap]()
	}
	return Some(s.grid.gap)
}

// Flex sets the grow factor, shrink factor, and basis of a flex item:
//
//   - Flex(g)           -> grow=g, shrink=1, basis=Auto
//   - Flex(g, s)        -> grow=g, shrink=s (int, float32, or float64), basis=Auto
//   - Flex(g, basis)    -> grow=g, shrink=1, basis=basis (Dimension)
//   - Flex(g, s, basis) -> grow=g, shrink=s, basis=basis
func (s Style) Flex(grow float32, rest ...any) Style {
	s.flex.flex = parseFlex(grow, rest...)
	s.flex.set |= flexItemBit
	return s
}

func parseFlex(grow float32, rest ...any) FlexItem {
	item := FlexItem{Grow: grow, Shrink: 1, Basis: Auto}
	switch len(rest) {
	case 0:
	case 1:
		if basis, ok := rest[0].(Dimension); ok {
			item.Basis = basis
		} else {
			item.Shrink = toFlexFloat32(rest[0])
		}
	case 2:
		item.Shrink = toFlexFloat32(rest[0])
		basis, ok := rest[1].(Dimension)
		if !ok {
			panic("style.Flex: basis must be style.Dimension")
		}
		item.Basis = basis
	default:
		panic("style.Flex: expected 1, 2, or 3 arguments")
	}
	return item
}

func toFlexFloat32(v any) float32 {
	switch n := v.(type) {
	case float32:
		return n
	case float64:
		return float32(n)
	case int:
		return float32(n)
	default:
		panic("style.Flex: shrink must be int, float32, or float64")
	}
}

// FlexOpt returns the optional flex sizing parameters.
func (s Style) FlexOpt() Optional[FlexItem] {
	if s.flex.set&flexItemBit == 0 {
		return None[FlexItem]()
	}
	return Some(s.flex.flex)
}

// Order sets the item's layout order in a flex container. Lower values sort first.
func (s Style) Order(v int) Style {
	s.flex.order = v
	s.flex.set |= flexOrderBit
	return s
}

// OrderOpt returns the optional flex layout order.
func (s Style) OrderOpt() Optional[int] {
	if s.flex.set&flexOrderBit == 0 {
		return None[int]()
	}
	return Some(s.flex.order)
}

// GridTemplateColumns sets the explicit grid column sizes without copying v.
func (s Style) GridTemplateColumns(v ...GridTrackSize) Style {
	if s.grid != nil && s.grid.set&gridCols != 0 && slices.Equal(s.grid.cols, v) {
		return s
	}
	g := s.cloneGrid()
	g.cols = v
	g.set |= gridCols
	s.grid = &g
	return s
}

// GridTemplateColumnsOpt returns the optional column sizes without copying the slice.
func (s Style) GridTemplateColumnsOpt() Optional[[]GridTrackSize] {
	if s.grid == nil || s.grid.set&gridCols == 0 {
		return None[[]GridTrackSize]()
	}
	return Some(s.grid.cols)
}

// GridTemplateRows sets the explicit grid row sizes without copying v.
func (s Style) GridTemplateRows(v ...GridTrackSize) Style {
	if s.grid != nil && s.grid.set&gridRows != 0 && slices.Equal(s.grid.rows, v) {
		return s
	}
	g := s.cloneGrid()
	g.rows = v
	g.set |= gridRows
	s.grid = &g
	return s
}

// GridTemplateRowsOpt returns the optional row sizes without copying the slice.
func (s Style) GridTemplateRowsOpt() Optional[[]GridTrackSize] {
	if s.grid == nil || s.grid.set&gridRows == 0 {
		return None[[]GridTrackSize]()
	}
	return Some(s.grid.rows)
}

// GridColumn sets the column placement of a grid item, including its span.
func (s Style) GridColumn(v GridPlacement) Style {
	if s.grid != nil && s.grid.set&gridColumn != 0 && s.grid.column == v {
		return s
	}
	g := s.cloneGrid()
	g.column = v
	g.set |= gridColumn
	s.grid = &g
	return s
}

// GridColumnOpt returns the optional grid column placement.
func (s Style) GridColumnOpt() Optional[GridPlacement] {
	if s.grid == nil || s.grid.set&gridColumn == 0 {
		return None[GridPlacement]()
	}
	return Some(s.grid.column)
}

// GridRow sets the row placement of a grid item, including its span.
func (s Style) GridRow(v GridPlacement) Style {
	if s.grid != nil && s.grid.set&gridRow != 0 && s.grid.row == v {
		return s
	}
	g := s.cloneGrid()
	g.row = v
	g.set |= gridRow
	s.grid = &g
	return s
}

// GridRowOpt returns the optional grid row placement.
func (s Style) GridRowOpt() Optional[GridPlacement] {
	if s.grid == nil || s.grid.set&gridRow == 0 {
		return None[GridPlacement]()
	}
	return Some(s.grid.row)
}

// Width sets the preferred width of the box.
func (s Style) Width(v Dimension) Style {
	s.box.width = v
	s.box.set |= boxWidth
	return s
}

// WidthOpt returns the optional preferred width.
func (s Style) WidthOpt() Optional[Dimension] {
	if s.box.set&boxWidth == 0 {
		return None[Dimension]()
	}
	return Some(s.box.width)
}

// Height sets the preferred height of the box.
func (s Style) Height(v Dimension) Style {
	s.box.height = v
	s.box.set |= boxHeight
	return s
}

// HeightOpt returns the optional preferred height.
func (s Style) HeightOpt() Optional[Dimension] {
	if s.box.set&boxHeight == 0 {
		return None[Dimension]()
	}
	return Some(s.box.height)
}

// MinWidth sets the lower bound on the box's width.
func (s Style) MinWidth(v Dimension) Style {
	s.box.minWidth = v
	s.box.set |= boxMinWidth
	return s
}

// MinWidthOpt returns the optional minimum width.
func (s Style) MinWidthOpt() Optional[Dimension] {
	if s.box.set&boxMinWidth == 0 {
		return None[Dimension]()
	}
	return Some(s.box.minWidth)
}

// MaxWidth sets the upper bound on the box's width.
func (s Style) MaxWidth(v Dimension) Style {
	s.box.maxWidth = v
	s.box.set |= boxMaxWidth
	return s
}

// MaxWidthOpt returns the optional maximum width.
func (s Style) MaxWidthOpt() Optional[Dimension] {
	if s.box.set&boxMaxWidth == 0 {
		return None[Dimension]()
	}
	return Some(s.box.maxWidth)
}

// MinHeight sets the lower bound on the box's height.
func (s Style) MinHeight(v Dimension) Style {
	s.box.minHeight = v
	s.box.set |= boxMinHeight
	return s
}

// MinHeightOpt returns the optional minimum height.
func (s Style) MinHeightOpt() Optional[Dimension] {
	if s.box.set&boxMinHeight == 0 {
		return None[Dimension]()
	}
	return Some(s.box.minHeight)
}

// MaxHeight sets the upper bound on the box's height.
func (s Style) MaxHeight(v Dimension) Style {
	s.box.maxHeight = v
	s.box.set |= boxMaxHeight
	return s
}

// MaxHeightOpt returns the optional maximum height.
func (s Style) MaxHeightOpt() Optional[Dimension] {
	if s.box.set&boxMaxHeight == 0 {
		return None[Dimension]()
	}
	return Some(s.box.maxHeight)
}

// Padding sets the insets between the content and border using CSS shorthand:
//
//   - Padding(all)                    -> all four sides equal
//   - Padding(vert, horiz)            -> top/bottom = vert, left/right = horiz
//   - Padding(top, horiz, bottom)     -> top, left/right = horiz, bottom
//   - Padding(top, right, bot, left)  -> clockwise from top
func (s Style) Padding(values ...float32) Style {
	s.box.padding = parseEdges(values...)
	s.box.set |= boxPadding
	return s
}

// PaddingTop sets the top padding.
func (s Style) PaddingTop(v float32) Style {
	s.box.padding.Top = v
	s.box.set |= boxPadding
	return s
}

// PaddingRight sets the right padding.
func (s Style) PaddingRight(v float32) Style {
	s.box.padding.Right = v
	s.box.set |= boxPadding
	return s
}

// PaddingBottom sets the bottom padding.
func (s Style) PaddingBottom(v float32) Style {
	s.box.padding.Bottom = v
	s.box.set |= boxPadding
	return s
}

// PaddingLeft sets the left padding.
func (s Style) PaddingLeft(v float32) Style {
	s.box.padding.Left = v
	s.box.set |= boxPadding
	return s
}

// PaddingHorizontal sets the left and right paddings.
func (s Style) PaddingHorizontal(v float32) Style {
	s.box.padding.Left = v
	s.box.padding.Right = v
	s.box.set |= boxPadding
	return s
}

// PaddingVertical sets the top and bottom paddings.
func (s Style) PaddingVertical(v float32) Style {
	s.box.padding.Top = v
	s.box.padding.Bottom = v
	s.box.set |= boxPadding
	return s
}

// PaddingOpt returns the optional padding edges.
func (s Style) PaddingOpt() Optional[Edges] {
	if s.box.set&boxPadding == 0 {
		return None[Edges]()
	}
	return Some(s.box.padding)
}

// Margin sets the spacing outside the border using CSS shorthand:
//
//   - Margin(all)                    -> all four sides equal
//   - Margin(vert, horiz)            -> top/bottom = vert, left/right = horiz
//   - Margin(top, horiz, bottom)     -> top, left/right = horiz, bottom
//   - Margin(top, right, bot, left)  -> clockwise from top
func (s Style) Margin(values ...float32) Style {
	s.box.margin = parseEdges(values...)
	s.box.set |= boxMargin
	return s
}

// MarginTop sets the top margin.
func (s Style) MarginTop(v float32) Style {
	s.box.margin.Top = v
	s.box.set |= boxMargin
	return s
}

// MarginRight sets the right margin.
func (s Style) MarginRight(v float32) Style {
	s.box.margin.Right = v
	s.box.set |= boxMargin
	return s
}

// MarginBottom sets the bottom margin.
func (s Style) MarginBottom(v float32) Style {
	s.box.margin.Bottom = v
	s.box.set |= boxMargin
	return s
}

// MarginLeft sets the left margin.
func (s Style) MarginLeft(v float32) Style {
	s.box.margin.Left = v
	s.box.set |= boxMargin
	return s
}

// MarginHorizontal sets the left and right margins.
func (s Style) MarginHorizontal(v float32) Style {
	s.box.margin.Left = v
	s.box.margin.Right = v
	s.box.set |= boxMargin
	return s
}

// MarginVertical sets the top and bottom margins.
func (s Style) MarginVertical(v float32) Style {
	s.box.margin.Top = v
	s.box.margin.Bottom = v
	s.box.set |= boxMargin
	return s
}

// MarginOpt returns the optional margin edges.
func (s Style) MarginOpt() Optional[Edges] {
	if s.box.set&boxMargin == 0 {
		return None[Edges]()
	}
	return Some(s.box.margin)
}

// TextAlign sets the horizontal alignment of inline content within each line.
func (s Style) TextAlign(v TextAlign) Style {
	s.text.align = v
	s.text.set |= textAlignBit
	return s
}

// TextAlignOpt returns the optional inline content alignment.
func (s Style) TextAlignOpt() Optional[TextAlign] {
	if s.text.set&textAlignBit == 0 {
		return None[TextAlign]()
	}
	return Some(s.text.align)
}

// TextWrap sets the preferred soft-wrapping mode: by word, by character, or none.
func (s Style) TextWrap(v TextWrap) Style {
	s.text.wrap = v
	s.text.set |= textWrapBit
	return s
}

// TextWrapOpt returns the optional text wrapping mode.
func (s Style) TextWrapOpt() Optional[TextWrap] {
	if s.text.set&textWrapBit == 0 {
		return None[TextWrap]()
	}
	return Some(s.text.wrap)
}

// TextOverflow sets whether text that does not fit is clipped or marked with an ellipsis.
func (s Style) TextOverflow(v TextOverflow) Style {
	s.text.overflow = v
	s.text.set |= textOverflowBit
	return s
}

// TextOverflowOpt returns the optional text overflow mode.
func (s Style) TextOverflowOpt() Optional[TextOverflow] {
	if s.text.set&textOverflowBit == 0 {
		return None[TextOverflow]()
	}
	return Some(s.text.overflow)
}

// WhiteSpace sets whether whitespace is collapsed or preserved and whether
// soft line wrapping is allowed.
func (s Style) WhiteSpace(v WhiteSpace) Style {
	s.text.whiteSpace = v
	s.text.set |= textWhiteSpace
	return s
}

// WhiteSpaceOpt returns the optional whitespace handling mode.
func (s Style) WhiteSpaceOpt() Optional[WhiteSpace] {
	if s.text.set&textWhiteSpace == 0 {
		return None[WhiteSpace]()
	}
	return Some(s.text.whiteSpace)
}

// WordBreak sets the rules for allowing line breaks within words.
func (s Style) WordBreak(v WordBreak) Style {
	s.text.wordBreak = v
	s.text.set |= textWordBreak
	return s
}

// WordBreakOpt returns the optional word breaking mode.
func (s Style) WordBreakOpt() Optional[WordBreak] {
	if s.text.set&textWordBreak == 0 {
		return None[WordBreak]()
	}
	return Some(s.text.wordBreak)
}

// OverflowWrap sets whether otherwise unbreakable text may break to avoid overflow.
func (s Style) OverflowWrap(v OverflowWrap) Style {
	s.text.overflowWrap = v
	s.text.set |= textOverflowWrap
	return s
}

// OverflowWrapOpt returns the optional fallback wrapping mode.
func (s Style) OverflowWrapOpt() Optional[OverflowWrap] {
	if s.text.set&textOverflowWrap == 0 {
		return None[OverflowWrap]()
	}
	return Some(s.text.overflowWrap)
}

// OverflowX sets how the box handles content that exceeds its horizontal bounds.
func (s Style) OverflowX(v Overflow) Style {
	s.box.overflowX = v
	s.box.set |= boxOverflowX
	return s
}

// OverflowXOpt returns the optional horizontal overflow mode.
func (s Style) OverflowXOpt() Optional[Overflow] {
	if s.box.set&boxOverflowX == 0 {
		return None[Overflow]()
	}
	return Some(s.box.overflowX)
}

// OverflowY sets how the box handles content that exceeds its vertical bounds.
func (s Style) OverflowY(v Overflow) Style {
	s.box.overflowY = v
	s.box.set |= boxOverflowY
	return s
}

// OverflowYOpt returns the optional vertical overflow mode.
func (s Style) OverflowYOpt() Optional[Overflow] {
	if s.box.set&boxOverflowY == 0 {
		return None[Overflow]()
	}
	return Some(s.box.overflowY)
}

// Scrollbar sets the scrollbar visibility, layout mode, and visual styling.
func (s Style) Scrollbar(v Scrollbar) Style {
	if s.scrollbar != nil && *s.scrollbar == v {
		return s
	}
	cp := v
	s.scrollbar = &cp
	return s
}

// ScrollbarOpt returns the optional scrollbar configuration.
func (s Style) ScrollbarOpt() Optional[Scrollbar] {
	if s.scrollbar == nil {
		return None[Scrollbar]()
	}
	return Some(*s.scrollbar)
}

// ScrollbarMode sets how scrollbars interact with container layout (Classic or Overlay).
func (s Style) ScrollbarMode(v ScrollbarMode) Style {
	if s.scrollbar != nil && s.scrollbar.Mode == Some(v) {
		return s
	}
	sb := s.cloneScrollbar()
	sb.Mode = Some(v)
	s.scrollbar = &sb
	return s
}

// ScrollbarWidth sets the scrollbar lane thickness in logical pixels.
func (s Style) ScrollbarWidth(v float32) Style {
	if s.scrollbar != nil && s.scrollbar.Width == Some(v) {
		return s
	}
	sb := s.cloneScrollbar()
	sb.Width = Some(v)
	s.scrollbar = &sb
	return s
}

// ScrollbarColor sets the scrollbar thumb and track colors, deriving hover and
// active thumb tints when they are not already explicitly set.
func (s Style) ScrollbarColor(thumb, track Color) Style {
	if s.scrollbar != nil &&
		s.scrollbar.ThumbColor == Some(thumb) &&
		s.scrollbar.TrackColor == Some(track) &&
		s.scrollbar.ThumbHoverColor.IsSet() &&
		s.scrollbar.ThumbActiveColor.IsSet() {
		return s
	}
	sb := s.cloneScrollbar()
	sb.ThumbColor = Some(thumb)
	sb.TrackColor = Some(track)
	if !sb.ThumbHoverColor.IsSet() {
		sb.ThumbHoverColor = Some(deriveThumbHover(thumb))
	}
	if !sb.ThumbActiveColor.IsSet() {
		sb.ThumbActiveColor = Some(deriveThumbActive(thumb))
	}
	s.scrollbar = &sb
	return s
}

// ScrollbarX sets whether the horizontal overflow mode may show a scrollbar.
func (s Style) ScrollbarX(v bool) Style {
	if s.scrollbar != nil && s.scrollbar.X == Some(v) {
		return s
	}
	sb := s.cloneScrollbar()
	sb.X = Some(v)
	s.scrollbar = &sb
	return s
}

// ScrollbarXOpt returns the optional horizontal scrollbar setting.
func (s Style) ScrollbarXOpt() Optional[bool] {
	if s.scrollbar == nil {
		return None[bool]()
	}
	return s.scrollbar.X
}

// ScrollbarY sets whether the vertical overflow mode may show a scrollbar.
func (s Style) ScrollbarY(v bool) Style {
	if s.scrollbar != nil && s.scrollbar.Y == Some(v) {
		return s
	}
	sb := s.cloneScrollbar()
	sb.Y = Some(v)
	s.scrollbar = &sb
	return s
}

// ScrollbarYOpt returns the optional vertical scrollbar setting.
func (s Style) ScrollbarYOpt() Optional[bool] {
	if s.scrollbar == nil {
		return None[bool]()
	}
	return s.scrollbar.Y
}

// FontFamily sets the name of the font family used for text.
func (s Style) FontFamily(v string) Style {
	s.text.fontFamily = v
	s.text.set |= textFontFamily
	return s
}

// FontFamilyOpt returns the optional font family name.
func (s Style) FontFamilyOpt() Optional[string] {
	if s.text.set&textFontFamily == 0 {
		return None[string]()
	}
	return Some(s.text.fontFamily)
}

// FontSize sets the text size in GFX pixels.
func (s Style) FontSize(v float32) Style {
	s.text.fontSize = v
	s.text.set |= textFontSize
	return s
}

// FontSizeOpt returns the optional font size in GFX pixels.
func (s Style) FontSizeOpt() Optional[float32] {
	if s.text.set&textFontSize == 0 {
		return None[float32]()
	}
	return Some(s.text.fontSize)
}

// LineHeight sets the height of a line of text in GFX pixels.
// Nonpositive values use the font's metrics.
func (s Style) LineHeight(v float32) Style {
	s.text.lineHeight = v
	s.text.set |= textLineHeight
	return s
}

// LineHeightOpt returns the optional line height in GFX pixels.
func (s Style) LineHeightOpt() Optional[float32] {
	if s.text.set&textLineHeight == 0 {
		return None[float32]()
	}
	return Some(s.text.lineHeight)
}

// FontWeight sets the weight of the font used for text.
func (s Style) FontWeight(v FontWeight) Style {
	s.text.fontWeight = v
	s.text.set |= textFontWeight
	return s
}

// FontWeightOpt returns the optional font weight.
func (s Style) FontWeightOpt() Optional[FontWeight] {
	if s.text.set&textFontWeight == 0 {
		return None[FontWeight]()
	}
	return Some(s.text.fontWeight)
}

// FontStyle sets the font slant, such as normal or italic.
func (s Style) FontStyle(v FontStyle) Style {
	s.text.fontStyle = v
	s.text.set |= textFontStyle
	return s
}

// FontStyleOpt returns the optional font slant.
func (s Style) FontStyleOpt() Optional[FontStyle] {
	if s.text.set&textFontStyle == 0 {
		return None[FontStyle]()
	}
	return Some(s.text.fontStyle)
}

// Color sets the foreground color used for text.
func (s Style) Color(v Color) Style {
	s.visual.color = v
	s.visual.set |= visualColor
	return s
}

// ColorOpt returns the optional foreground color.
func (s Style) ColorOpt() Optional[Color] {
	if s.visual.set&visualColor == 0 {
		return None[Color]()
	}
	return Some(s.visual.color)
}

// Background sets the box's background fill color.
func (s Style) Background(v Color) Style {
	s.visual.background = v
	s.visual.set |= visualBackground
	return s
}

// BackgroundOpt returns the optional background color.
func (s Style) BackgroundOpt() Optional[Color] {
	if s.visual.set&visualBackground == 0 {
		return None[Color]()
	}
	return Some(s.visual.background)
}

// BackgroundClip sets the background painting area without clipping children.
func (s Style) BackgroundClip(v BackgroundClip) Style {
	s.visual.backgroundClip = v
	s.visual.set |= visualBackgroundClip
	return s
}

// BackgroundClipOpt returns the optional background painting area.
func (s Style) BackgroundClipOpt() Optional[BackgroundClip] {
	if s.visual.set&visualBackgroundClip == 0 {
		return None[BackgroundClip]()
	}
	return Some(s.visual.backgroundClip)
}

// Visibility sets whether the box paints itself and takes focus and hits.
// Layout is unaffected, and descendants may set VisibilityVisible again.
func (s Style) Visibility(v Visibility) Style {
	s.visual.visibility = v
	s.visual.set |= visualVisibility

	return s
}

// VisibilityOpt returns the optional visibility.
func (s Style) VisibilityOpt() Optional[Visibility] {
	if s.visual.set&visualVisibility == 0 {
		return None[Visibility]()
	}

	return Some(s.visual.visibility)
}

// PointerEvents sets whether the box is a pointer hit-test target.
func (s Style) PointerEvents(v PointerEvents) Style {
	s.visual.pointerEvents = v
	s.visual.set |= visualPointerEvents

	return s
}

// PointerEventsOpt returns the optional pointer-events mode.
func (s Style) PointerEventsOpt() Optional[PointerEvents] {
	if s.visual.set&visualPointerEvents == 0 {
		return None[PointerEvents]()
	}

	return Some(s.visual.pointerEvents)
}

// UserSelect sets whether the user can select the box's text.
func (s Style) UserSelect(v UserSelect) Style {
	s.visual.userSelect = v
	s.visual.set |= visualUserSelect

	return s
}

// UserSelectOpt returns the optional user-select mode.
func (s Style) UserSelectOpt() Optional[UserSelect] {
	if s.visual.set&visualUserSelect == 0 {
		return None[UserSelect]()
	}

	return Some(s.visual.userSelect)
}

// Border sets the box's border widths, color, and corner radii.
func (s Style) Border(v Border) Style {
	s.visual.border = v
	s.visual.set |= visualBorder
	return s
}

// BorderOpt returns the optional border specification.
func (s Style) BorderOpt() Optional[Border] {
	if s.visual.set&visualBorder == 0 {
		return None[Border]()
	}
	return Some(s.visual.border)
}

// BorderCollapse sets whether table and cell borders are separated or collapsed.
func (s Style) BorderCollapse(v BorderCollapseMode) Style {
	s.box.borderCollapse = v
	s.box.set |= boxBorderCollapse
	return s
}

// BorderCollapseOpt returns the optional table border collapse mode.
func (s Style) BorderCollapseOpt() Optional[BorderCollapseMode] {
	if s.box.set&boxBorderCollapse == 0 {
		return None[BorderCollapseMode]()
	}
	return Some(s.box.borderCollapse)
}

// BoxShadow sets the shadow drawn for the box.
func (s Style) BoxShadow(v BoxShadow) Style {
	if s.effects != nil && s.effects.set&effectsBoxShadow != 0 && s.effects.boxShadow == v {
		return s
	}
	e := s.cloneEffects()
	e.boxShadow = v
	e.set |= effectsBoxShadow
	s.effects = &e
	return s
}

// BoxShadowOpt returns the optional box shadow specification.
func (s Style) BoxShadowOpt() Optional[BoxShadow] {
	if s.effects == nil || s.effects.set&effectsBoxShadow == 0 {
		return None[BoxShadow]()
	}
	return Some(s.effects.boxShadow)
}

// Outline sets a ring drawn outside the border edge. Unlike a border it takes
// no layout space, which makes it the right way to show focus.
func (s Style) Outline(v Outline) Style {
	if s.effects != nil && s.effects.set&effectsOutline != 0 && s.effects.outline == v {
		return s
	}
	e := s.cloneEffects()
	e.outline = v
	e.set |= effectsOutline
	s.effects = &e
	return s
}

// OutlineOpt returns the optional outline specification.
func (s Style) OutlineOpt() Optional[Outline] {
	if s.effects == nil || s.effects.set&effectsOutline == 0 {
		return None[Outline]()
	}
	return Some(s.effects.outline)
}

// Transform sets a paint-time geometric offset that does not affect layout.
func (s Style) Transform(v Transform) Style {
	if s.effects != nil && s.effects.set&effectsTransform != 0 && s.effects.transform == v {
		return s
	}
	e := s.cloneEffects()
	e.transform = v
	e.set |= effectsTransform
	s.effects = &e
	return s
}

// Translate sets both paint-time translation axes without affecting layout.
func (s Style) Translate(x, y Dimension) Style {
	tr := Translate(x, y)
	if s.effects != nil && s.effects.set&effectsTransform != 0 && s.effects.transform == tr {
		return s
	}
	e := s.cloneEffects()
	e.transform = tr
	e.set |= effectsTransform
	s.effects = &e
	return s
}

// TranslateX sets the horizontal paint-time translation axis while preserving TranslateY.
func (s Style) TranslateX(x Dimension) Style {
	if s.effects != nil && s.effects.set&effectsTransform != 0 && s.effects.transform.TranslateX == x {
		return s
	}
	e := s.cloneEffects()
	e.transform.TranslateX = x
	e.set |= effectsTransform
	s.effects = &e
	return s
}

// TranslateY sets the vertical paint-time translation axis while preserving TranslateX.
func (s Style) TranslateY(y Dimension) Style {
	if s.effects != nil && s.effects.set&effectsTransform != 0 && s.effects.transform.TranslateY == y {
		return s
	}
	e := s.cloneEffects()
	e.transform.TranslateY = y
	e.set |= effectsTransform
	s.effects = &e
	return s
}

// TransformOpt returns the optional paint-time transform.
func (s Style) TransformOpt() Optional[Transform] {
	if s.effects == nil || s.effects.set&effectsTransform == 0 {
		return None[Transform]()
	}
	return Some(s.effects.transform)
}

// Animation sets a declarative paint-only style animation evaluated while the
// element is visible. A nil v clears any inherited or default animation.
func (s Style) Animation(v *Animation) Style {
	if s.effects != nil && s.effects.set&effectsAnimation != 0 && s.effects.animation == v {
		return s
	}
	e := s.cloneEffects()
	e.animation = v
	e.set |= effectsAnimation
	s.effects = &e
	return s
}

// AnimationOpt returns the optional paint-only animation.
func (s Style) AnimationOpt() Optional[*Animation] {
	if s.effects == nil || s.effects.set&effectsAnimation == 0 {
		return None[*Animation]()
	}
	return Some(s.effects.animation)
}

// Opacity sets the painting alpha multiplier, with 0 transparent and 1 unchanged.
func (s Style) Opacity(v float32) Style {
	s.visual.opacity = v
	s.visual.set |= visualOpacity
	return s
}

// OpacityOpt returns the optional painting alpha multiplier.
func (s Style) OpacityOpt() Optional[float32] {
	if s.visual.set&visualOpacity == 0 {
		return None[float32]()
	}
	return Some(s.visual.opacity)
}

// Cursor sets the mouse pointer shape for the element.
func (s Style) Cursor(v CursorShape) Style {
	s.box.cursor = v
	s.box.set |= boxCursor
	return s
}

// CursorOpt returns the optional mouse pointer shape.
func (s Style) CursorOpt() Optional[CursorShape] {
	if s.box.set&boxCursor == 0 {
		return None[CursorShape]()
	}
	return Some(s.box.cursor)
}

// MixBlendMode sets the CSS separable blend mode used to composite the element
// onto its backdrop (non-inherited).
func (s Style) MixBlendMode(v MixBlendMode) Style {
	if s.effects != nil && s.effects.set&effectsMixBlendMode != 0 && s.effects.mixBlendMode == v {
		return s
	}
	e := s.cloneEffects()
	e.mixBlendMode = v
	e.set |= effectsMixBlendMode
	s.effects = &e
	return s
}

// MixBlendModeOpt returns the optional mix-blend-mode declaration.
func (s Style) MixBlendModeOpt() Optional[MixBlendMode] {
	if s.effects == nil || s.effects.set&effectsMixBlendMode == 0 {
		return None[MixBlendMode]()
	}
	return Some(s.effects.mixBlendMode)
}

// BackdropFilter sets the CSS backdrop filter applied behind the element before
// its own background and borders are painted (non-inherited).
func (s Style) BackdropFilter(v BackdropFilter) Style {
	if s.effects != nil && s.effects.set&effectsBackdropFilter != 0 && s.effects.backdropFilter.Equal(v) {
		return s
	}
	e := s.cloneEffects()
	e.backdropFilter = v
	e.set |= effectsBackdropFilter
	s.effects = &e
	return s
}

// BackdropFilterOpt returns the optional backdrop-filter declaration.
func (s Style) BackdropFilterOpt() Optional[BackdropFilter] {
	if s.effects == nil || s.effects.set&effectsBackdropFilter == 0 {
		return None[BackdropFilter]()
	}
	return Some(s.effects.backdropFilter)
}

// Hover sets the style override for the hovered state. A nil v records an
// explicitly absent override.
func (s Style) Hover(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoHover != 0 && s.pseudo.hover == v {
		return s
	}
	p := s.clonePseudo()
	p.hover = v
	p.set |= pseudoHover
	s.pseudo = &p
	return s
}

// HoverOpt returns the optional hover override, which may be set to nil.
func (s Style) HoverOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoHover == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.hover)
}

// Focus sets the style override for the focused state. A nil v records an
// explicitly absent override.
func (s Style) Focus(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoFocus != 0 && s.pseudo.focus == v {
		return s
	}
	p := s.clonePseudo()
	p.focus = v
	p.set |= pseudoFocus
	s.pseudo = &p
	return s
}

// FocusOpt returns the optional focus override, which may be set to nil.
func (s Style) FocusOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoFocus == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.focus)
}

// FocusVisible sets the style override for the keyboard-focused state. It
// applies only while the element is focused through the keyboard (Tab or
// arrow-key navigation), never after a mouse click or a programmatic Focus
// call, matching CSS :focus-visible. It is applied after Focus, so it wins
// when both set the same property. A nil v records an explicitly absent
// override.
func (s Style) FocusVisible(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoFocusVisible != 0 && s.pseudo.focusVisible == v {
		return s
	}
	p := s.clonePseudo()
	p.focusVisible = v
	p.set |= pseudoFocusVisible
	s.pseudo = &p
	return s
}

// FocusVisibleOpt returns the optional focus-visible override, which may be
// set to nil.
func (s Style) FocusVisibleOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoFocusVisible == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.focusVisible)
}

// FocusWithin sets the style override applied while the element or any of its
// descendants holds focus, matching CSS :focus-within. A nil v records an
// explicitly absent override.
func (s Style) FocusWithin(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoFocusWithin != 0 && s.pseudo.focusWithin == v {
		return s
	}
	p := s.clonePseudo()
	p.focusWithin = v
	p.set |= pseudoFocusWithin
	s.pseudo = &p
	return s
}

// FocusWithinOpt returns the optional focus-within override, which may be set
// to nil.
func (s Style) FocusWithinOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoFocusWithin == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.focusWithin)
}

// Active sets the style override for the active state. A nil v records an
// explicitly absent override.
func (s Style) Active(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoActive != 0 && s.pseudo.active == v {
		return s
	}
	p := s.clonePseudo()
	p.active = v
	p.set |= pseudoActive
	s.pseudo = &p
	return s
}

// ActiveOpt returns the optional active override, which may be set to nil.
func (s Style) ActiveOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoActive == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.active)
}

// Checked sets the style override applied while a toggleable control is
// checked, matching CSS :checked. A nil v records an explicitly absent
// override.
func (s Style) Checked(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoChecked != 0 && s.pseudo.checked == v {
		return s
	}
	p := s.clonePseudo()
	p.checked = v
	p.set |= pseudoChecked
	s.pseudo = &p
	return s
}

// CheckedOpt returns the optional checked override, which may be set to nil.
func (s Style) CheckedOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoChecked == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.checked)
}

// Indeterminate sets the style override applied while a control is in an
// indeterminate state, matching CSS :indeterminate. A nil v records an
// explicitly absent override.
func (s Style) Indeterminate(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoIndeterminate != 0 && s.pseudo.indeterminate == v {
		return s
	}
	p := s.clonePseudo()
	p.indeterminate = v
	p.set |= pseudoIndeterminate
	s.pseudo = &p
	return s
}

// IndeterminateOpt returns the optional indeterminate override, which may be
// set to nil.
func (s Style) IndeterminateOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoIndeterminate == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.indeterminate)
}

// Disabled sets the style override for the disabled state. A nil v records an
// explicitly absent override.
func (s Style) Disabled(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoDisabled != 0 && s.pseudo.disabled == v {
		return s
	}
	p := s.clonePseudo()
	p.disabled = v
	p.set |= pseudoDisabled
	s.pseudo = &p
	return s
}

// DisabledOpt returns the optional disabled override, which may be set to nil.
func (s Style) DisabledOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoDisabled == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.disabled)
}

// PopoverOpen sets the style override applied while an element is a showing popover, matching
// CSS :popover-open. A nil v records an explicitly absent override.
func (s Style) PopoverOpen(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoPopoverOpen != 0 && s.pseudo.popoverOpen == v {
		return s
	}

	p := s.clonePseudo()
	p.popoverOpen = v
	p.set |= pseudoPopoverOpen
	s.pseudo = &p

	return s
}

// PopoverOpenOpt returns the optional popover-open override, which may be set to nil.
func (s Style) PopoverOpenOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoPopoverOpen == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.popoverOpen)
}

// Modal sets the style override applied while an element is a modal top-layer element, matching
// CSS :modal. A nil v records an explicitly absent override.
func (s Style) Modal(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoModal != 0 && s.pseudo.modal == v {
		return s
	}

	p := s.clonePseudo()
	p.modal = v
	p.set |= pseudoModal
	s.pseudo = &p

	return s
}

// ModalOpt returns the optional modal override, which may be set to nil.
func (s Style) ModalOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoModal == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.modal)
}

// Open sets the style override applied while an element is open, matching
// CSS :open. A nil v records an explicitly absent override.
func (s Style) Open(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoOpen != 0 && s.pseudo.open == v {
		return s
	}

	p := s.clonePseudo()
	p.open = v
	p.set |= pseudoOpen
	s.pseudo = &p

	return s
}

// OpenOpt returns the optional open override, which may be set to nil.
func (s Style) OpenOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoOpen == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.open)
}

// Valid sets the style override applied while a form control satisfies its constraints, matching
// CSS :valid. A nil v records an explicitly absent override.
func (s Style) Valid(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoValid != 0 && s.pseudo.valid == v {
		return s
	}

	p := s.clonePseudo()
	p.valid = v
	p.set |= pseudoValid
	s.pseudo = &p

	return s
}

// ValidOpt returns the optional valid override, which may be set to nil.
func (s Style) ValidOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoValid == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.valid)
}

// Invalid sets the style override applied while a form control violates its constraints, matching
// CSS :invalid. A nil v records an explicitly absent override.
func (s Style) Invalid(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoInvalid != 0 && s.pseudo.invalid == v {
		return s
	}

	p := s.clonePseudo()
	p.invalid = v
	p.set |= pseudoInvalid
	s.pseudo = &p

	return s
}

// InvalidOpt returns the optional invalid override, which may be set to nil.
func (s Style) InvalidOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoInvalid == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.invalid)
}

// UserInvalid sets the style override applied while a form control the user
// touched violates its constraints, matching CSS :user-invalid. A nil v
// records an explicitly absent override.
func (s Style) UserInvalid(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoUserInvalid != 0 && s.pseudo.userInvalid == v {
		return s
	}

	p := s.clonePseudo()
	p.userInvalid = v
	p.set |= pseudoUserInvalid
	s.pseudo = &p

	return s
}

// UserInvalidOpt returns the optional user-invalid override, which may be set to nil.
func (s Style) UserInvalidOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoUserInvalid == 0 {
		return None[*Style]()
	}

	return Some(s.pseudo.userInvalid)
}

// Selection sets the style override for selected content, mirroring CSS
// ::selection. Only Color and Background are honored: they resolve into the
// computed selection colors used to paint highlights (ADR-036). A nil v
// records an explicitly absent override.
func (s Style) Selection(v *Style) Style {
	if s.pseudo != nil && s.pseudo.set&pseudoSelection != 0 && s.pseudo.selection == v {
		return s
	}
	p := s.clonePseudo()
	p.selection = v
	p.set |= pseudoSelection
	s.pseudo = &p
	return s
}

// SelectionOpt returns the optional selection override, which may be set to nil.
func (s Style) SelectionOpt() Optional[*Style] {
	if s.pseudo == nil || s.pseudo.set&pseudoSelection == 0 {
		return None[*Style]()
	}
	return Some(s.pseudo.selection)
}

// Merge returns a Style in which each explicitly set property of other overrides
// the corresponding property of s. Unset properties of other leave s unchanged.
// State overrides are replaced as a whole, not merged recursively.
func (s Style) Merge(other Style) Style {
	if other.box.set != 0 {
		s.box.merge(other.box)
	}
	if other.flex.set != 0 {
		s.flex.merge(other.flex)
	}
	if other.text.set != 0 {
		s.text.merge(other.text)
	}
	if other.visual.set != 0 {
		s.visual.merge(other.visual)
	}
	if other.grid != nil {
		s.grid = mergeGridPtr(s.grid, other.grid)
	}
	if other.effects != nil {
		s.effects = mergeEffectsPtr(s.effects, other.effects)
	}
	if other.scrollbar != nil {
		s.scrollbar = mergeScrollbarPtr(s.scrollbar, other.scrollbar)
	}
	if other.pseudo != nil {
		s.pseudo = mergePseudoPtr(s.pseudo, other.pseudo)
	}
	if len(other.mediaRules) > 0 {
		s.mediaRules = mergeMediaRules(s.mediaRules, other.mediaRules)
	}
	return s
}

// PseudoState is a bitmask representing interactive and semantic element states
// for GFX style resolution and DevTools state inspection/forcing.
type PseudoState uint16

const (
	// PseudoNone represents an element with no active pseudo-states.
	PseudoNone PseudoState = 0
)

const (
	// PseudoHover matches when the pointer is hovering over the element.
	PseudoHover PseudoState = 1 << iota
	// PseudoFocus matches when the element holds focus.
	PseudoFocus
	// PseudoFocusVisible matches when the element holds keyboard-initiated focus.
	PseudoFocusVisible
	// PseudoFocusWithin matches when the element or a descendant holds focus.
	PseudoFocusWithin
	// PseudoActive matches while the element is being activated.
	PseudoActive
	// PseudoChecked matches when a toggleable control is checked.
	PseudoChecked
	// PseudoIndeterminate matches when a control is in an indeterminate state.
	PseudoIndeterminate
	// PseudoDisabled matches when a disableable element is disabled.
	PseudoDisabled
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

// Names returns the canonical lowercase names of all pseudo-state flags set in p.
func (p PseudoState) Names() []string {
	var names []string
	for _, entry := range pseudoStateNames {
		if p&entry.flag != 0 {
			names = append(names, entry.name)
		}
	}
	return names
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

// Apply overlays explicitly set properties on base and returns the result.
// Unset properties keep their base values. Interaction-state overrides are
// not applied; the style resolver selects those separately.
func (s Style) Apply(base Computed) Computed {
	if s.box.set != 0 {
		s.box.apply(&base)
	}
	if s.flex.set != 0 {
		s.flex.apply(&base)
	}
	if s.text.set != 0 {
		s.text.apply(&base)
	}
	if s.visual.set != 0 {
		s.visual.apply(&base)
	}
	if s.grid != nil && s.grid.set != 0 {
		s.grid.apply(&base)
	}
	if s.effects != nil && s.effects.set != 0 {
		s.effects.apply(&base)
	}
	if s.scrollbar != nil {
		applyScrollbar(s.scrollbar, &base)
	}
	return base
}

// Equal reports whether s and other have identical declared properties.
func (s Style) Equal(other Style) bool {
	return s.box.equal(other.box) &&
		s.flex.equal(other.flex) &&
		s.text.equal(other.text) &&
		s.visual.equal(other.visual) &&
		equalGrid(s.grid, other.grid) &&
		equalEffects(s.effects, other.effects) &&
		equalScrollbarPtr(s.scrollbar, other.scrollbar) &&
		equalPseudo(s.pseudo, other.pseudo) &&
		equalMediaRules(s.mediaRules, other.mediaRules)
}
