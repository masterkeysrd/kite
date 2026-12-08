package style

import (
	"slices"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/render"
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

// ComputedFor returns the node's resolved GFX style. It looks first on the
// render object, then in the owning document's default view. If neither
// provides a computed style, it returns the zero value and false.
func ComputedFor(n dom.Node) (Computed, bool) {
	if holder, ok := n.(interface{ RenderObject() render.Object }); ok {
		if ro := holder.RenderObject(); ro != nil {
			if c, ok := ro.Computed().(*Computed); ok && c != nil {
				return *c, true
			}
		}
	}
	if n != nil && n.OwnerDocument() != nil {
		view, ok := n.OwnerDocument().DefaultView().(interface {
			GetComputedStyle(dom.Node) *Computed
		})
		if ok {
			if c := view.GetComputedStyle(n); c != nil {
				return *c, true
			}
		}
	}
	return Computed{}, false
}

// Style is a sparse set of GFX style declarations. Its zero value leaves
// every property unset, which differs from explicitly setting a zero value.
// Fluent setters return a modified Style without changing the receiver. Opt
// methods return the stored declaration, not the resolved property value.
type Style struct {
	display             Optional[Display]
	listStyleType       Optional[ListStyleType]
	flexDirection       Optional[FlexDirection]
	flexWrap            Optional[FlexWrap]
	justifyContent      Optional[Justify]
	alignItems          Optional[Align]
	alignContent        Optional[Align]
	alignSelf           Optional[Align]
	gap                 Optional[Gap]
	gridGap             Optional[Gap]
	flex                Optional[FlexItem]
	order               Optional[int]
	gridTemplateColumns Optional[[]GridTrackSize]
	gridTemplateRows    Optional[[]GridTrackSize]
	gridColumn          Optional[GridPlacement]
	gridRow             Optional[GridPlacement]
	width               Optional[Dimension]
	height              Optional[Dimension]
	minWidth            Optional[Dimension]
	maxWidth            Optional[Dimension]
	minHeight           Optional[Dimension]
	maxHeight           Optional[Dimension]
	padding             Optional[Edges]
	margin              Optional[Edges]
	textAlign           Optional[TextAlign]
	textWrap            Optional[TextWrap]
	textOverflow        Optional[TextOverflow]
	whiteSpace          Optional[WhiteSpace]
	wordBreak           Optional[WordBreak]
	overflowWrap        Optional[OverflowWrap]
	overflowX           Optional[Overflow]
	overflowY           Optional[Overflow]
	scrollbar           Optional[Scrollbar]
	fontFamily          Optional[string]
	fontSize            Optional[float32]
	lineHeight          Optional[float32]
	fontWeight          Optional[FontWeight]
	fontStyle           Optional[FontStyle]
	color               Optional[Color]
	background          Optional[Color]
	border              Optional[Border]
	borderCollapse      Optional[BorderCollapseMode]
	boxShadow           Optional[BoxShadow]
	outline             Optional[Outline]
	transform           Optional[Transform]
	animation           Optional[*Animation]
	opacity             Optional[float32]
	cursor              Optional[CursorShape]
	mixBlendMode        Optional[MixBlendMode]
	backdropFilter      Optional[BackdropFilter]
	hover               Optional[*Style]
	focus               Optional[*Style]
	focusVisible        Optional[*Style]
	focusWithin         Optional[*Style]
	active              Optional[*Style]
	checked             Optional[*Style]
	indeterminate       Optional[*Style]
	disabled            Optional[*Style]
	selection           Optional[*Style]
}

// S returns a Style with no properties set, ready for fluent construction.
func S() Style {
	return Style{}
}

// Display sets the layout mode, including whether the element is laid out at all.
func (s Style) Display(v Display) Style {
	s.display = Some(v)
	return s
}

// DisplayOpt returns the optional layout mode.
func (s Style) DisplayOpt() Optional[Display] {
	return s.display
}

// ListStyleType sets the kind of marker generated for a list item.
func (s Style) ListStyleType(v ListStyleType) Style {
	s.listStyleType = Some(v)
	return s
}

// ListStyleTypeOpt returns the optional list marker type.
func (s Style) ListStyleTypeOpt() Optional[ListStyleType] {
	return s.listStyleType
}

// FlexDirection sets the main axis and placement direction of flex items.
func (s Style) FlexDirection(v FlexDirection) Style {
	s.flexDirection = Some(v)
	return s
}

// FlexDirectionOpt returns the optional flex direction.
func (s Style) FlexDirectionOpt() Optional[FlexDirection] {
	return s.flexDirection
}

// FlexWrap sets whether flex items may form additional lines.
func (s Style) FlexWrap(v FlexWrap) Style {
	s.flexWrap = Some(v)
	return s
}

// FlexWrapOpt returns the optional flex line wrapping mode.
func (s Style) FlexWrapOpt() Optional[FlexWrap] {
	return s.flexWrap
}

// JustifyContent sets how free space is distributed along the flex main axis.
func (s Style) JustifyContent(v Justify) Style {
	s.justifyContent = Some(v)
	return s
}

// JustifyContentOpt returns the optional main-axis distribution mode.
func (s Style) JustifyContentOpt() Optional[Justify] {
	return s.justifyContent
}

// AlignItems sets the default cross-axis alignment of items within a flex line.
func (s Style) AlignItems(v Align) Style {
	s.alignItems = Some(v)
	return s
}

// AlignItemsOpt returns the optional default item alignment.
func (s Style) AlignItemsOpt() Optional[Align] {
	return s.alignItems
}

// AlignContent sets how flex lines are distributed along the cross axis.
func (s Style) AlignContent(v Align) Style {
	s.alignContent = Some(v)
	return s
}

// AlignContentOpt returns the optional flex line alignment.
func (s Style) AlignContentOpt() Optional[Align] {
	return s.alignContent
}

// AlignSelf sets an individual flex item's cross-axis alignment. AlignAuto
// defers to the container's AlignItems setting.
func (s Style) AlignSelf(v Align) Style {
	s.alignSelf = Some(v)
	return s
}

// AlignSelfOpt returns the optional alignment override for the item.
func (s Style) AlignSelfOpt() Optional[Align] {
	return s.alignSelf
}

// Gap sets row and column spacing for flex layout using CSS shorthand:
//
//   - Gap(all)      -> row = all, column = all
//   - Gap(row, col) -> row = row, column = col
func (s Style) Gap(values ...float32) Style {
	s.gap = Some(parseGap(values...))
	return s
}

// RowGap sets the vertical spacing between flex lines without overwriting ColumnGap.
func (s Style) RowGap(v float32) Style {
	g, _ := s.gap.Get()
	g.Row = v
	s.gap = Some(g)
	return s
}

// ColumnGap sets the horizontal spacing between flex items without overwriting RowGap.
func (s Style) ColumnGap(v float32) Style {
	g, _ := s.gap.Get()
	g.Column = v
	s.gap = Some(g)
	return s
}

// GapOpt returns the optional flex spacing.
func (s Style) GapOpt() Optional[Gap] {
	return s.gap
}

// GridGap sets spacing between adjacent grid rows and columns using CSS shorthand:
//
//   - GridGap(all)      -> row = all, column = all
//   - GridGap(row, col) -> row = row, column = col
func (s Style) GridGap(values ...float32) Style {
	s.gridGap = Some(parseGap(values...))
	return s
}

// GridRowGap sets the spacing between adjacent grid rows without overwriting GridColumnGap.
func (s Style) GridRowGap(v float32) Style {
	g, _ := s.gridGap.Get()
	g.Row = v
	s.gridGap = Some(g)
	return s
}

// GridColumnGap sets the spacing between adjacent grid columns without overwriting GridRowGap.
func (s Style) GridColumnGap(v float32) Style {
	g, _ := s.gridGap.Get()
	g.Column = v
	s.gridGap = Some(g)
	return s
}

// GridGapOpt returns the optional grid track spacing.
func (s Style) GridGapOpt() Optional[Gap] {
	return s.gridGap
}

// Flex sets the grow factor, shrink factor, and basis of a flex item:
//
//   - Flex(g)           -> grow=g, shrink=1, basis=Auto()
//   - Flex(g, s)        -> grow=g, shrink=s (int, float32, or float64), basis=Auto()
//   - Flex(g, basis)    -> grow=g, shrink=1, basis=basis (Dimension)
//   - Flex(g, s, basis) -> grow=g, shrink=s, basis=basis
func (s Style) Flex(grow float32, rest ...any) Style {
	s.flex = Some(parseFlex(grow, rest...))
	return s
}

func parseFlex(grow float32, rest ...any) FlexItem {
	item := FlexItem{Grow: grow, Shrink: 1, Basis: Auto()}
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
	return s.flex
}

// Order sets the item's layout order in a flex container. Lower values sort first.
func (s Style) Order(v int) Style {
	s.order = Some(v)
	return s
}

// OrderOpt returns the optional flex layout order.
func (s Style) OrderOpt() Optional[int] {
	return s.order
}

// GridTemplateColumns sets the explicit grid column sizes without copying v.
func (s Style) GridTemplateColumns(v ...GridTrackSize) Style {
	s.gridTemplateColumns = Some(v)
	return s
}

// GridTemplateColumnsOpt returns the optional column sizes without copying the slice.
func (s Style) GridTemplateColumnsOpt() Optional[[]GridTrackSize] {
	return s.gridTemplateColumns
}

// GridTemplateRows sets the explicit grid row sizes without copying v.
func (s Style) GridTemplateRows(v ...GridTrackSize) Style {
	s.gridTemplateRows = Some(v)
	return s
}

// GridTemplateRowsOpt returns the optional row sizes without copying the slice.
func (s Style) GridTemplateRowsOpt() Optional[[]GridTrackSize] {
	return s.gridTemplateRows
}

// GridColumn sets the column placement of a grid item, including its span.
func (s Style) GridColumn(v GridPlacement) Style {
	s.gridColumn = Some(v)
	return s
}

// GridColumnOpt returns the optional grid column placement.
func (s Style) GridColumnOpt() Optional[GridPlacement] {
	return s.gridColumn
}

// GridRow sets the row placement of a grid item, including its span.
func (s Style) GridRow(v GridPlacement) Style {
	s.gridRow = Some(v)
	return s
}

// GridRowOpt returns the optional grid row placement.
func (s Style) GridRowOpt() Optional[GridPlacement] {
	return s.gridRow
}

// Width sets the preferred width of the box.
func (s Style) Width(v Dimension) Style {
	s.width = Some(v)
	return s
}

// WidthOpt returns the optional preferred width.
func (s Style) WidthOpt() Optional[Dimension] {
	return s.width
}

// Height sets the preferred height of the box.
func (s Style) Height(v Dimension) Style {
	s.height = Some(v)
	return s
}

// HeightOpt returns the optional preferred height.
func (s Style) HeightOpt() Optional[Dimension] {
	return s.height
}

// MinWidth sets the lower bound on the box's width.
func (s Style) MinWidth(v Dimension) Style {
	s.minWidth = Some(v)
	return s
}

// MinWidthOpt returns the optional minimum width.
func (s Style) MinWidthOpt() Optional[Dimension] {
	return s.minWidth
}

// MaxWidth sets the upper bound on the box's width.
func (s Style) MaxWidth(v Dimension) Style {
	s.maxWidth = Some(v)
	return s
}

// MaxWidthOpt returns the optional maximum width.
func (s Style) MaxWidthOpt() Optional[Dimension] {
	return s.maxWidth
}

// MinHeight sets the lower bound on the box's height.
func (s Style) MinHeight(v Dimension) Style {
	s.minHeight = Some(v)
	return s
}

// MinHeightOpt returns the optional minimum height.
func (s Style) MinHeightOpt() Optional[Dimension] {
	return s.minHeight
}

// MaxHeight sets the upper bound on the box's height.
func (s Style) MaxHeight(v Dimension) Style {
	s.maxHeight = Some(v)
	return s
}

// MaxHeightOpt returns the optional maximum height.
func (s Style) MaxHeightOpt() Optional[Dimension] {
	return s.maxHeight
}

// Padding sets the insets between the content and border using CSS shorthand:
//
//   - Padding(all)                    -> all four sides equal
//   - Padding(vert, horiz)            -> top/bottom = vert, left/right = horiz
//   - Padding(top, horiz, bottom)     -> top, left/right = horiz, bottom
//   - Padding(top, right, bot, left)  -> clockwise from top
func (s Style) Padding(values ...float32) Style {
	s.padding = Some(parseEdges(values...))
	return s
}

// PaddingTop sets the top padding.
func (s Style) PaddingTop(v float32) Style {
	p, _ := s.padding.Get()
	p.Top = v
	s.padding = Some(p)
	return s
}

// PaddingRight sets the right padding.
func (s Style) PaddingRight(v float32) Style {
	p, _ := s.padding.Get()
	p.Right = v
	s.padding = Some(p)
	return s
}

// PaddingBottom sets the bottom padding.
func (s Style) PaddingBottom(v float32) Style {
	p, _ := s.padding.Get()
	p.Bottom = v
	s.padding = Some(p)
	return s
}

// PaddingLeft sets the left padding.
func (s Style) PaddingLeft(v float32) Style {
	p, _ := s.padding.Get()
	p.Left = v
	s.padding = Some(p)
	return s
}

// PaddingHorizontal sets the left and right paddings.
func (s Style) PaddingHorizontal(v float32) Style {
	p, _ := s.padding.Get()
	p.Left = v
	p.Right = v
	s.padding = Some(p)
	return s
}

// PaddingVertical sets the top and bottom paddings.
func (s Style) PaddingVertical(v float32) Style {
	p, _ := s.padding.Get()
	p.Top = v
	p.Bottom = v
	s.padding = Some(p)
	return s
}

// PaddingOpt returns the optional padding edges.
func (s Style) PaddingOpt() Optional[Edges] {
	return s.padding
}

// Margin sets the spacing outside the border using CSS shorthand:
//
//   - Margin(all)                    -> all four sides equal
//   - Margin(vert, horiz)            -> top/bottom = vert, left/right = horiz
//   - Margin(top, horiz, bottom)     -> top, left/right = horiz, bottom
//   - Margin(top, right, bot, left)  -> clockwise from top
func (s Style) Margin(values ...float32) Style {
	s.margin = Some(parseEdges(values...))
	return s
}

// MarginTop sets the top margin.
func (s Style) MarginTop(v float32) Style {
	m, _ := s.margin.Get()
	m.Top = v
	s.margin = Some(m)
	return s
}

// MarginRight sets the right margin.
func (s Style) MarginRight(v float32) Style {
	m, _ := s.margin.Get()
	m.Right = v
	s.margin = Some(m)
	return s
}

// MarginBottom sets the bottom margin.
func (s Style) MarginBottom(v float32) Style {
	m, _ := s.margin.Get()
	m.Bottom = v
	s.margin = Some(m)
	return s
}

// MarginLeft sets the left margin.
func (s Style) MarginLeft(v float32) Style {
	m, _ := s.margin.Get()
	m.Left = v
	s.margin = Some(m)
	return s
}

// MarginHorizontal sets the left and right margins.
func (s Style) MarginHorizontal(v float32) Style {
	m, _ := s.margin.Get()
	m.Left = v
	m.Right = v
	s.margin = Some(m)
	return s
}

// MarginVertical sets the top and bottom margins.
func (s Style) MarginVertical(v float32) Style {
	m, _ := s.margin.Get()
	m.Top = v
	m.Bottom = v
	s.margin = Some(m)
	return s
}

// MarginOpt returns the optional margin edges.
func (s Style) MarginOpt() Optional[Edges] {
	return s.margin
}

// TextAlign sets the horizontal alignment of inline content within each line.
func (s Style) TextAlign(v TextAlign) Style {
	s.textAlign = Some(v)
	return s
}

// TextAlignOpt returns the optional inline content alignment.
func (s Style) TextAlignOpt() Optional[TextAlign] {
	return s.textAlign
}

// TextWrap sets the preferred soft-wrapping mode: by word, by character, or none.
func (s Style) TextWrap(v TextWrap) Style {
	s.textWrap = Some(v)
	return s
}

// TextWrapOpt returns the optional text wrapping mode.
func (s Style) TextWrapOpt() Optional[TextWrap] {
	return s.textWrap
}

// TextOverflow sets whether text that does not fit is clipped or marked with an ellipsis.
func (s Style) TextOverflow(v TextOverflow) Style {
	s.textOverflow = Some(v)
	return s
}

// TextOverflowOpt returns the optional text overflow mode.
func (s Style) TextOverflowOpt() Optional[TextOverflow] {
	return s.textOverflow
}

// WhiteSpace sets whether whitespace is collapsed or preserved and whether
// soft line wrapping is allowed.
func (s Style) WhiteSpace(v WhiteSpace) Style {
	s.whiteSpace = Some(v)
	return s
}

// WhiteSpaceOpt returns the optional whitespace handling mode.
func (s Style) WhiteSpaceOpt() Optional[WhiteSpace] {
	return s.whiteSpace
}

// WordBreak sets the rules for allowing line breaks within words.
func (s Style) WordBreak(v WordBreak) Style {
	s.wordBreak = Some(v)
	return s
}

// WordBreakOpt returns the optional word breaking mode.
func (s Style) WordBreakOpt() Optional[WordBreak] {
	return s.wordBreak
}

// OverflowWrap sets whether otherwise unbreakable text may break to avoid overflow.
func (s Style) OverflowWrap(v OverflowWrap) Style {
	s.overflowWrap = Some(v)
	return s
}

// OverflowWrapOpt returns the optional fallback wrapping mode.
func (s Style) OverflowWrapOpt() Optional[OverflowWrap] {
	return s.overflowWrap
}

// OverflowX sets how the box handles content that exceeds its horizontal bounds.
func (s Style) OverflowX(v Overflow) Style {
	s.overflowX = Some(v)
	return s
}

// OverflowXOpt returns the optional horizontal overflow mode.
func (s Style) OverflowXOpt() Optional[Overflow] {
	return s.overflowX
}

// OverflowY sets how the box handles content that exceeds its vertical bounds.
func (s Style) OverflowY(v Overflow) Style {
	s.overflowY = Some(v)
	return s
}

// OverflowYOpt returns the optional vertical overflow mode.
func (s Style) OverflowYOpt() Optional[Overflow] {
	return s.overflowY
}

// Scrollbar sets the scrollbar visibility, layout mode, and visual styling.
func (s Style) Scrollbar(v Scrollbar) Style {
	s.scrollbar = Some(v)
	return s
}

// ScrollbarOpt returns the optional scrollbar configuration.
func (s Style) ScrollbarOpt() Optional[Scrollbar] {
	return s.scrollbar
}

// ScrollbarMode sets how scrollbars interact with container layout (Classic or Overlay).
func (s Style) ScrollbarMode(v ScrollbarMode) Style {
	sb, _ := s.scrollbar.Get()
	sb.Mode = Some(v)
	s.scrollbar = Some(sb)
	return s
}

// ScrollbarWidth sets the scrollbar lane thickness in logical pixels.
func (s Style) ScrollbarWidth(v float32) Style {
	sb, _ := s.scrollbar.Get()
	sb.Width = Some(v)
	s.scrollbar = Some(sb)
	return s
}

// ScrollbarColor sets the scrollbar thumb and track colors, deriving hover and
// active thumb tints when they are not already explicitly set.
func (s Style) ScrollbarColor(thumb, track Color) Style {
	sb, _ := s.scrollbar.Get()
	sb.ThumbColor = Some(thumb)
	sb.TrackColor = Some(track)
	if !sb.ThumbHoverColor.IsSet() {
		sb.ThumbHoverColor = Some(deriveThumbHover(thumb))
	}
	if !sb.ThumbActiveColor.IsSet() {
		sb.ThumbActiveColor = Some(deriveThumbActive(thumb))
	}
	s.scrollbar = Some(sb)
	return s
}

// ScrollbarX sets whether the horizontal overflow mode may show a scrollbar.
func (s Style) ScrollbarX(v bool) Style {
	sb, _ := s.scrollbar.Get()
	sb.X = Some(v)
	s.scrollbar = Some(sb)
	return s
}

// ScrollbarXOpt returns the optional horizontal scrollbar setting.
func (s Style) ScrollbarXOpt() Optional[bool] {
	return s.scrollbar.Value().X
}

// ScrollbarY sets whether the vertical overflow mode may show a scrollbar.
func (s Style) ScrollbarY(v bool) Style {
	sb, _ := s.scrollbar.Get()
	sb.Y = Some(v)
	s.scrollbar = Some(sb)
	return s
}

// ScrollbarYOpt returns the optional vertical scrollbar setting.
func (s Style) ScrollbarYOpt() Optional[bool] {
	return s.scrollbar.Value().Y
}

// FontFamily sets the name of the font family used for text.
func (s Style) FontFamily(v string) Style {
	s.fontFamily = Some(v)
	return s
}

// FontFamilyOpt returns the optional font family name.
func (s Style) FontFamilyOpt() Optional[string] {
	return s.fontFamily
}

// FontSize sets the text size in GFX pixels.
func (s Style) FontSize(v float32) Style {
	s.fontSize = Some(v)
	return s
}

// FontSizeOpt returns the optional font size in GFX pixels.
func (s Style) FontSizeOpt() Optional[float32] {
	return s.fontSize
}

// LineHeight sets the height of a line of text in GFX pixels.
// Nonpositive values use the font's metrics.
func (s Style) LineHeight(v float32) Style {
	s.lineHeight = Some(v)
	return s
}

// LineHeightOpt returns the optional line height in GFX pixels.
func (s Style) LineHeightOpt() Optional[float32] {
	return s.lineHeight
}

// FontWeight sets the weight of the font used for text.
func (s Style) FontWeight(v FontWeight) Style {
	s.fontWeight = Some(v)
	return s
}

// FontWeightOpt returns the optional font weight.
func (s Style) FontWeightOpt() Optional[FontWeight] {
	return s.fontWeight
}

// FontStyle sets the font slant, such as normal or italic.
func (s Style) FontStyle(v FontStyle) Style {
	s.fontStyle = Some(v)
	return s
}

// FontStyleOpt returns the optional font slant.
func (s Style) FontStyleOpt() Optional[FontStyle] {
	return s.fontStyle
}

// Color sets the foreground color used for text.
func (s Style) Color(v Color) Style {
	s.color = Some(v)
	return s
}

// ColorOpt returns the optional foreground color.
func (s Style) ColorOpt() Optional[Color] {
	return s.color
}

// Background sets the box's background fill color.
func (s Style) Background(v Color) Style {
	s.background = Some(v)
	return s
}

// BackgroundOpt returns the optional background color.
func (s Style) BackgroundOpt() Optional[Color] {
	return s.background
}

// Border sets the box's border widths, color, and corner radii.
func (s Style) Border(v Border) Style {
	s.border = Some(v)
	return s
}

// BorderOpt returns the optional border specification.
func (s Style) BorderOpt() Optional[Border] {
	return s.border
}

// BorderCollapse sets whether table and cell borders are separated or collapsed.
func (s Style) BorderCollapse(v BorderCollapseMode) Style {
	s.borderCollapse = Some(v)
	return s
}

// BorderCollapseOpt returns the optional table border collapse mode.
func (s Style) BorderCollapseOpt() Optional[BorderCollapseMode] {
	return s.borderCollapse
}

// BoxShadow sets the shadow drawn for the box.
func (s Style) BoxShadow(v BoxShadow) Style {
	s.boxShadow = Some(v)
	return s
}

// BoxShadowOpt returns the optional box shadow specification.
func (s Style) BoxShadowOpt() Optional[BoxShadow] {
	return s.boxShadow
}

// Outline sets a ring drawn outside the border edge. Unlike a border it takes
// no layout space, which makes it the right way to show focus.
func (s Style) Outline(v Outline) Style {
	s.outline = Some(v)
	return s
}

// OutlineOpt returns the optional outline specification.
func (s Style) OutlineOpt() Optional[Outline] {
	return s.outline
}

// Transform sets a paint-time geometric offset that does not affect layout.
func (s Style) Transform(v Transform) Style {
	s.transform = Some(v)
	return s
}

// TransformOpt returns the optional paint-time transform.
func (s Style) TransformOpt() Optional[Transform] {
	return s.transform
}

// Animation sets a declarative paint-only style animation evaluated while the
// element is visible. A nil v clears any inherited or default animation.
func (s Style) Animation(v *Animation) Style {
	s.animation = Some(v)
	return s
}

// AnimationOpt returns the optional paint-only animation.
func (s Style) AnimationOpt() Optional[*Animation] {
	return s.animation
}

// Opacity sets the painting alpha multiplier, with 0 transparent and 1 unchanged.
func (s Style) Opacity(v float32) Style {
	s.opacity = Some(v)
	return s
}

// OpacityOpt returns the optional painting alpha multiplier.
func (s Style) OpacityOpt() Optional[float32] {
	return s.opacity
}

// Cursor sets the mouse pointer shape for the element.
func (s Style) Cursor(v CursorShape) Style {
	s.cursor = Some(v)
	return s
}

// CursorOpt returns the optional mouse pointer shape.
func (s Style) CursorOpt() Optional[CursorShape] {
	return s.cursor
}

// MixBlendMode sets the CSS separable blend mode used to composite the element
// onto its backdrop (non-inherited).
func (s Style) MixBlendMode(v MixBlendMode) Style {
	s.mixBlendMode = Some(v)
	return s
}

// MixBlendModeOpt returns the optional mix-blend-mode declaration.
func (s Style) MixBlendModeOpt() Optional[MixBlendMode] {
	return s.mixBlendMode
}

// BackdropFilter sets the CSS backdrop filter applied behind the element before
// its own background and borders are painted (non-inherited).
func (s Style) BackdropFilter(v BackdropFilter) Style {
	s.backdropFilter = Some(v)
	return s
}

// BackdropFilterOpt returns the optional backdrop-filter declaration.
func (s Style) BackdropFilterOpt() Optional[BackdropFilter] {
	return s.backdropFilter
}

// Hover sets the style override for the hovered state. A nil v records an
// explicitly absent override.
func (s Style) Hover(v *Style) Style {
	s.hover = Some(v)
	return s
}

// HoverOpt returns the optional hover override, which may be set to nil.
func (s Style) HoverOpt() Optional[*Style] {
	return s.hover
}

// Focus sets the style override for the focused state. A nil v records an
// explicitly absent override.
func (s Style) Focus(v *Style) Style {
	s.focus = Some(v)
	return s
}

// FocusOpt returns the optional focus override, which may be set to nil.
func (s Style) FocusOpt() Optional[*Style] {
	return s.focus
}

// FocusVisible sets the style override for the keyboard-focused state. It
// applies only while the element is focused through the keyboard (Tab or
// arrow-key navigation), never after a mouse click or a programmatic Focus
// call, matching CSS :focus-visible. It is applied after Focus, so it wins
// when both set the same property. A nil v records an explicitly absent
// override.
func (s Style) FocusVisible(v *Style) Style {
	s.focusVisible = Some(v)
	return s
}

// FocusVisibleOpt returns the optional focus-visible override, which may be
// set to nil.
func (s Style) FocusVisibleOpt() Optional[*Style] {
	return s.focusVisible
}

// FocusWithin sets the style override applied while the element or any of its
// descendants holds focus, matching CSS :focus-within. A nil v records an
// explicitly absent override.
func (s Style) FocusWithin(v *Style) Style {
	s.focusWithin = Some(v)
	return s
}

// FocusWithinOpt returns the optional focus-within override, which may be set
// to nil.
func (s Style) FocusWithinOpt() Optional[*Style] {
	return s.focusWithin
}

// Active sets the style override for the active state. A nil v records an
// explicitly absent override.
func (s Style) Active(v *Style) Style {
	s.active = Some(v)
	return s
}

// ActiveOpt returns the optional active override, which may be set to nil.
func (s Style) ActiveOpt() Optional[*Style] {
	return s.active
}

// Checked sets the style override applied while a toggleable control is
// checked, matching CSS :checked. A nil v records an explicitly absent
// override.
func (s Style) Checked(v *Style) Style {
	s.checked = Some(v)
	return s
}

// CheckedOpt returns the optional checked override, which may be set to nil.
func (s Style) CheckedOpt() Optional[*Style] {
	return s.checked
}

// Indeterminate sets the style override applied while a control is in an
// indeterminate state, matching CSS :indeterminate. A nil v records an
// explicitly absent override.
func (s Style) Indeterminate(v *Style) Style {
	s.indeterminate = Some(v)
	return s
}

// IndeterminateOpt returns the optional indeterminate override, which may be
// set to nil.
func (s Style) IndeterminateOpt() Optional[*Style] {
	return s.indeterminate
}

// Disabled sets the style override for the disabled state. A nil v records an
// explicitly absent override.
func (s Style) Disabled(v *Style) Style {
	s.disabled = Some(v)
	return s
}

// DisabledOpt returns the optional disabled override, which may be set to nil.
func (s Style) DisabledOpt() Optional[*Style] {
	return s.disabled
}

// Selection sets the style override for selected content, mirroring CSS
// ::selection. Only Color and Background are honored: they resolve into the
// computed selection colors used to paint highlights (ADR-036). A nil v
// records an explicitly absent override.
func (s Style) Selection(v *Style) Style {
	s.selection = Some(v)
	return s
}

// SelectionOpt returns the optional selection override, which may be set to nil.
func (s Style) SelectionOpt() Optional[*Style] {
	return s.selection
}

// Merge returns a Style in which each explicitly set property of other overrides
// the corresponding property of s. Unset properties of other leave s unchanged.
// State overrides are replaced as a whole, not merged recursively.
func (s Style) Merge(other Style) Style {
	s.display = s.display.Merge(other.display)
	s.listStyleType = s.listStyleType.Merge(other.listStyleType)
	s.flexDirection = s.flexDirection.Merge(other.flexDirection)
	s.flexWrap = s.flexWrap.Merge(other.flexWrap)
	s.justifyContent = s.justifyContent.Merge(other.justifyContent)
	s.alignItems = s.alignItems.Merge(other.alignItems)
	s.alignContent = s.alignContent.Merge(other.alignContent)
	s.alignSelf = s.alignSelf.Merge(other.alignSelf)
	s.gap = s.gap.Merge(other.gap)
	s.gridGap = s.gridGap.Merge(other.gridGap)
	s.flex = s.flex.Merge(other.flex)
	s.order = s.order.Merge(other.order)
	s.gridTemplateColumns = s.gridTemplateColumns.Merge(other.gridTemplateColumns)
	s.gridTemplateRows = s.gridTemplateRows.Merge(other.gridTemplateRows)
	s.gridColumn = s.gridColumn.Merge(other.gridColumn)
	s.gridRow = s.gridRow.Merge(other.gridRow)
	s.width = s.width.Merge(other.width)
	s.height = s.height.Merge(other.height)
	s.minWidth = s.minWidth.Merge(other.minWidth)
	s.maxWidth = s.maxWidth.Merge(other.maxWidth)
	s.minHeight = s.minHeight.Merge(other.minHeight)
	s.maxHeight = s.maxHeight.Merge(other.maxHeight)
	s.padding = s.padding.Merge(other.padding)
	s.margin = s.margin.Merge(other.margin)
	s.textAlign = s.textAlign.Merge(other.textAlign)
	s.textWrap = s.textWrap.Merge(other.textWrap)
	s.textOverflow = s.textOverflow.Merge(other.textOverflow)
	s.whiteSpace = s.whiteSpace.Merge(other.whiteSpace)
	s.wordBreak = s.wordBreak.Merge(other.wordBreak)
	s.overflowWrap = s.overflowWrap.Merge(other.overflowWrap)
	s.overflowX = s.overflowX.Merge(other.overflowX)
	s.overflowY = s.overflowY.Merge(other.overflowY)
	s.scrollbar = mergeOptionalScrollbar(s.scrollbar, other.scrollbar)
	s.fontFamily = s.fontFamily.Merge(other.fontFamily)
	s.fontSize = s.fontSize.Merge(other.fontSize)
	s.lineHeight = s.lineHeight.Merge(other.lineHeight)
	s.fontWeight = s.fontWeight.Merge(other.fontWeight)
	s.fontStyle = s.fontStyle.Merge(other.fontStyle)
	s.color = s.color.Merge(other.color)
	s.background = s.background.Merge(other.background)
	s.border = s.border.Merge(other.border)
	s.borderCollapse = s.borderCollapse.Merge(other.borderCollapse)
	s.boxShadow = s.boxShadow.Merge(other.boxShadow)
	s.outline = s.outline.Merge(other.outline)
	s.transform = s.transform.Merge(other.transform)
	s.animation = s.animation.Merge(other.animation)
	s.opacity = s.opacity.Merge(other.opacity)
	s.cursor = s.cursor.Merge(other.cursor)
	s.mixBlendMode = s.mixBlendMode.Merge(other.mixBlendMode)
	s.backdropFilter = s.backdropFilter.Merge(other.backdropFilter)
	s.hover = s.hover.Merge(other.hover)
	s.focus = s.focus.Merge(other.focus)
	s.focusVisible = s.focusVisible.Merge(other.focusVisible)
	s.focusWithin = s.focusWithin.Merge(other.focusWithin)
	s.active = s.active.Merge(other.active)
	s.checked = s.checked.Merge(other.checked)
	s.indeterminate = s.indeterminate.Merge(other.indeterminate)
	s.disabled = s.disabled.Merge(other.disabled)
	s.selection = s.selection.Merge(other.selection)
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
	base.Display = s.display.UnwrapOr(base.Display)
	base.ListStyleType = s.listStyleType.UnwrapOr(base.ListStyleType)
	base.FlexDirection = s.flexDirection.UnwrapOr(base.FlexDirection)
	base.FlexWrap = s.flexWrap.UnwrapOr(base.FlexWrap)
	base.JustifyContent = s.justifyContent.UnwrapOr(base.JustifyContent)
	base.AlignItems = s.alignItems.UnwrapOr(base.AlignItems)
	base.AlignContent = s.alignContent.UnwrapOr(base.AlignContent)
	base.AlignSelf = s.alignSelf.UnwrapOr(base.AlignSelf)
	base.Gap = s.gap.UnwrapOr(base.Gap)
	base.GridGap = s.gridGap.UnwrapOr(base.GridGap)
	base.Flex = s.flex.UnwrapOr(base.Flex)
	base.Order = s.order.UnwrapOr(base.Order)
	base.GridTemplateColumns = s.gridTemplateColumns.UnwrapOr(base.GridTemplateColumns)
	base.GridTemplateRows = s.gridTemplateRows.UnwrapOr(base.GridTemplateRows)
	base.GridColumn = s.gridColumn.UnwrapOr(base.GridColumn)
	base.GridRow = s.gridRow.UnwrapOr(base.GridRow)
	base.Width = s.width.UnwrapOr(base.Width)
	base.Height = s.height.UnwrapOr(base.Height)
	base.MinWidth = s.minWidth.UnwrapOr(base.MinWidth)
	base.MaxWidth = s.maxWidth.UnwrapOr(base.MaxWidth)
	base.MinHeight = s.minHeight.UnwrapOr(base.MinHeight)
	base.MaxHeight = s.maxHeight.UnwrapOr(base.MaxHeight)
	base.Padding = s.padding.UnwrapOr(base.Padding)
	base.Margin = s.margin.UnwrapOr(base.Margin)
	base.TextAlign = s.textAlign.UnwrapOr(base.TextAlign)
	base.TextWrap = s.textWrap.UnwrapOr(base.TextWrap)
	base.TextOverflow = s.textOverflow.UnwrapOr(base.TextOverflow)
	base.WhiteSpace = s.whiteSpace.UnwrapOr(base.WhiteSpace)
	base.WordBreak = s.wordBreak.UnwrapOr(base.WordBreak)
	base.OverflowWrap = s.overflowWrap.UnwrapOr(base.OverflowWrap)
	base.OverflowX = s.overflowX.UnwrapOr(base.OverflowX)
	base.OverflowY = s.overflowY.UnwrapOr(base.OverflowY)
	if sb, ok := s.scrollbar.Get(); ok {
		base.ScrollbarX = sb.X.UnwrapOr(base.ScrollbarX)
		base.ScrollbarY = sb.Y.UnwrapOr(base.ScrollbarY)
		if sb.hasVisualOverrides() {
			cur := base.ScrollbarStyle()
			cur.Mode = sb.Mode.UnwrapOr(cur.Mode)
			cur.Width = sb.Width.UnwrapOr(cur.Width)
			cur.Radius = sb.Radius.UnwrapOr(cur.Radius)
			cur.Inset = sb.Inset.UnwrapOr(cur.Inset)
			cur.TrackColor = sb.TrackColor.UnwrapOr(cur.TrackColor)
			cur.TrackBorderColor = sb.TrackBorderColor.UnwrapOr(cur.TrackBorderColor)
			cur.ThumbColor = sb.ThumbColor.UnwrapOr(cur.ThumbColor)
			if sb.ThumbHoverColor.IsSet() {
				cur.ThumbHoverColor = sb.ThumbHoverColor.Value()
			} else if sb.ThumbColor.IsSet() {
				cur.ThumbHoverColor = deriveThumbHover(cur.ThumbColor)
			}
			if sb.ThumbActiveColor.IsSet() {
				cur.ThumbActiveColor = sb.ThumbActiveColor.Value()
			} else if sb.ThumbColor.IsSet() {
				cur.ThumbActiveColor = deriveThumbActive(cur.ThumbColor)
			}
			base.Scrollbar = &cur
		}
	}
	base.FontFamily = s.fontFamily.UnwrapOr(base.FontFamily)
	base.FontSize = s.fontSize.UnwrapOr(base.FontSize)
	base.LineHeight = s.lineHeight.UnwrapOr(base.LineHeight)
	base.FontWeight = s.fontWeight.UnwrapOr(base.FontWeight)
	base.FontStyle = s.fontStyle.UnwrapOr(base.FontStyle)
	base.Color = s.color.UnwrapOr(base.Color)
	base.Background = s.background.UnwrapOr(base.Background)
	base.Border = s.border.UnwrapOr(base.Border)
	base.BorderCollapse = s.borderCollapse.UnwrapOr(base.BorderCollapse)
	base.BoxShadow = s.boxShadow.UnwrapOr(base.BoxShadow)
	base.Outline = s.outline.UnwrapOr(base.Outline)
	base.Transform = s.transform.UnwrapOr(base.Transform)
	base.Animation = s.animation.UnwrapOr(base.Animation)
	base.Opacity = s.opacity.UnwrapOr(base.Opacity)
	base.Cursor = s.cursor.UnwrapOr(base.Cursor)
	base.MixBlendMode = s.mixBlendMode.UnwrapOr(base.MixBlendMode)
	if bf, ok := s.backdropFilter.Get(); ok {
		if bf.IsZero() {
			base.BackdropFilter = nil
		} else {
			copied := bf
			base.BackdropFilter = &copied
		}
	}
	return base
}

// Equal reports whether s and other have identical declared properties.
func (s Style) Equal(other Style) bool {
	return s.display == other.display &&
		s.listStyleType == other.listStyleType &&
		s.flexDirection == other.flexDirection &&
		s.flexWrap == other.flexWrap &&
		s.justifyContent == other.justifyContent &&
		s.alignItems == other.alignItems &&
		s.alignContent == other.alignContent &&
		s.alignSelf == other.alignSelf &&
		s.gap == other.gap &&
		s.gridGap == other.gridGap &&
		s.flex == other.flex &&
		s.order == other.order &&
		equalOptionalTracks(s.gridTemplateColumns, other.gridTemplateColumns) &&
		equalOptionalTracks(s.gridTemplateRows, other.gridTemplateRows) &&
		s.gridColumn == other.gridColumn &&
		s.gridRow == other.gridRow &&
		s.width == other.width &&
		s.height == other.height &&
		s.minWidth == other.minWidth &&
		s.maxWidth == other.maxWidth &&
		s.minHeight == other.minHeight &&
		s.maxHeight == other.maxHeight &&
		s.padding == other.padding &&
		s.margin == other.margin &&
		s.textAlign == other.textAlign &&
		s.textWrap == other.textWrap &&
		s.textOverflow == other.textOverflow &&
		s.whiteSpace == other.whiteSpace &&
		s.wordBreak == other.wordBreak &&
		s.overflowWrap == other.overflowWrap &&
		s.overflowX == other.overflowX &&
		s.overflowY == other.overflowY &&
		equalOptionalScrollbar(s.scrollbar, other.scrollbar) &&
		s.fontFamily == other.fontFamily &&
		s.fontSize == other.fontSize &&
		s.lineHeight == other.lineHeight &&
		s.fontWeight == other.fontWeight &&
		s.fontStyle == other.fontStyle &&
		s.color == other.color &&
		s.background == other.background &&
		s.border == other.border &&
		s.borderCollapse == other.borderCollapse &&
		s.boxShadow == other.boxShadow &&
		s.outline == other.outline &&
		s.transform == other.transform &&
		s.animation == other.animation &&
		s.opacity == other.opacity &&
		s.cursor == other.cursor &&
		s.mixBlendMode == other.mixBlendMode &&
		equalOptionalBackdropFilter(s.backdropFilter, other.backdropFilter) &&
		equalOptionalStylePtr(s.hover, other.hover) &&
		equalOptionalStylePtr(s.focus, other.focus) &&
		equalOptionalStylePtr(s.focusVisible, other.focusVisible) &&
		equalOptionalStylePtr(s.focusWithin, other.focusWithin) &&
		equalOptionalStylePtr(s.active, other.active) &&
		equalOptionalStylePtr(s.checked, other.checked) &&
		equalOptionalStylePtr(s.indeterminate, other.indeterminate) &&
		equalOptionalStylePtr(s.disabled, other.disabled) &&
		equalOptionalStylePtr(s.selection, other.selection)
}

func equalOptionalTracks(a, b Optional[[]GridTrackSize]) bool {
	if a.set != b.set {
		return false
	}
	if !a.set {
		return true
	}
	return slices.Equal(a.value, b.value)
}

func equalOptionalBackdropFilter(a, b Optional[BackdropFilter]) bool {
	if a.set != b.set {
		return false
	}
	if !a.set {
		return true
	}
	return a.value.Equal(b.value)
}

func equalOptionalStylePtr(a, b Optional[*Style]) bool {
	if a.set != b.set {
		return false
	}
	if !a.set {
		return true
	}
	if a.value == b.value {
		return true
	}
	if a.value == nil || b.value == nil {
		return false
	}
	return a.value.Equal(*b.value)
}
