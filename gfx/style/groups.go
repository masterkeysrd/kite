package style

import "slices"

const (
	boxDisplay uint16 = 1 << iota
	boxListStyleType
	boxWidth
	boxHeight
	boxMinWidth
	boxMaxWidth
	boxMinHeight
	boxMaxHeight
	boxPadding
	boxMargin
	boxOverflowX
	boxOverflowY
	boxBorderCollapse
	boxCursor
)

// boxStyle stores hot box-model declarations inline with a 14-bit presence mask.
// Fields are ordered largest-alignment first (4 -> 2 -> 1) for zero padding.
type boxStyle struct {
	padding        Edges
	margin         Edges
	width          Dimension
	height         Dimension
	minWidth       Dimension
	maxWidth       Dimension
	minHeight      Dimension
	maxHeight      Dimension
	set            uint16
	display        Display
	listStyleType  ListStyleType
	overflowX      Overflow
	overflowY      Overflow
	borderCollapse BorderCollapseMode
	cursor         CursorShape
}

func (b *boxStyle) merge(o boxStyle) {
	if o.set == 0 {
		return
	}
	if b.set == 0 {
		*b = o
		return
	}
	s := o.set
	if s&boxDisplay != 0 {
		b.display = o.display
	}
	if s&boxListStyleType != 0 {
		b.listStyleType = o.listStyleType
	}
	if s&boxWidth != 0 {
		b.width = o.width
	}
	if s&boxHeight != 0 {
		b.height = o.height
	}
	if s&boxMinWidth != 0 {
		b.minWidth = o.minWidth
	}
	if s&boxMaxWidth != 0 {
		b.maxWidth = o.maxWidth
	}
	if s&boxMinHeight != 0 {
		b.minHeight = o.minHeight
	}
	if s&boxMaxHeight != 0 {
		b.maxHeight = o.maxHeight
	}
	if s&boxPadding != 0 {
		b.padding = o.padding
	}
	if s&boxMargin != 0 {
		b.margin = o.margin
	}
	if s&boxOverflowX != 0 {
		b.overflowX = o.overflowX
	}
	if s&boxOverflowY != 0 {
		b.overflowY = o.overflowY
	}
	if s&boxBorderCollapse != 0 {
		b.borderCollapse = o.borderCollapse
	}
	if s&boxCursor != 0 {
		b.cursor = o.cursor
	}
	b.set |= s
}

func (b *boxStyle) apply(base *Computed) {
	s := b.set
	if s&boxDisplay != 0 {
		base.Display = b.display
	}
	if s&boxListStyleType != 0 {
		base.ListStyleType = b.listStyleType
	}
	if s&boxWidth != 0 {
		base.Width = b.width
	}
	if s&boxHeight != 0 {
		base.Height = b.height
	}
	if s&boxMinWidth != 0 {
		base.MinWidth = b.minWidth
	}
	if s&boxMaxWidth != 0 {
		base.MaxWidth = b.maxWidth
	}
	if s&boxMinHeight != 0 {
		base.MinHeight = b.minHeight
	}
	if s&boxMaxHeight != 0 {
		base.MaxHeight = b.maxHeight
	}
	if s&boxPadding != 0 {
		base.Padding = b.padding
	}
	if s&boxMargin != 0 {
		base.Margin = b.margin
	}
	if s&boxOverflowX != 0 {
		base.OverflowX = b.overflowX
	}
	if s&boxOverflowY != 0 {
		base.OverflowY = b.overflowY
	}
	if s&boxBorderCollapse != 0 {
		base.BorderCollapse = b.borderCollapse
	}
	if s&boxCursor != 0 {
		base.Cursor = b.cursor
	}
}

func (b boxStyle) equal(o boxStyle) bool {
	if b.set != o.set {
		return false
	}
	s := b.set
	if s == 0 {
		return true
	}
	if s&boxDisplay != 0 && b.display != o.display {
		return false
	}
	if s&boxListStyleType != 0 && b.listStyleType != o.listStyleType {
		return false
	}
	if s&boxWidth != 0 && b.width != o.width {
		return false
	}
	if s&boxHeight != 0 && b.height != o.height {
		return false
	}
	if s&boxMinWidth != 0 && b.minWidth != o.minWidth {
		return false
	}
	if s&boxMaxWidth != 0 && b.maxWidth != o.maxWidth {
		return false
	}
	if s&boxMinHeight != 0 && b.minHeight != o.minHeight {
		return false
	}
	if s&boxMaxHeight != 0 && b.maxHeight != o.maxHeight {
		return false
	}
	if s&boxPadding != 0 && b.padding != o.padding {
		return false
	}
	if s&boxMargin != 0 && b.margin != o.margin {
		return false
	}
	if s&boxOverflowX != 0 && b.overflowX != o.overflowX {
		return false
	}
	if s&boxOverflowY != 0 && b.overflowY != o.overflowY {
		return false
	}
	if s&boxBorderCollapse != 0 && b.borderCollapse != o.borderCollapse {
		return false
	}
	if s&boxCursor != 0 && b.cursor != o.cursor {
		return false
	}
	return true
}

func (b *boxStyle) marshalJSON(m map[string]any) {
	s := b.set
	if s&boxDisplay != 0 {
		m["Display"] = b.display
	}
	if s&boxListStyleType != 0 {
		m["ListStyleType"] = b.listStyleType
	}
	if s&boxWidth != 0 {
		m["Width"] = b.width
	}
	if s&boxHeight != 0 {
		m["Height"] = b.height
	}
	if s&boxMinWidth != 0 {
		m["MinWidth"] = b.minWidth
	}
	if s&boxMaxWidth != 0 {
		m["MaxWidth"] = b.maxWidth
	}
	if s&boxMinHeight != 0 {
		m["MinHeight"] = b.minHeight
	}
	if s&boxMaxHeight != 0 {
		m["MaxHeight"] = b.maxHeight
	}
	if s&boxPadding != 0 {
		m["Padding"] = b.padding
	}
	if s&boxMargin != 0 {
		m["Margin"] = b.margin
	}
	if s&boxOverflowX != 0 {
		m["OverflowX"] = b.overflowX
	}
	if s&boxOverflowY != 0 {
		m["OverflowY"] = b.overflowY
	}
	if s&boxBorderCollapse != 0 {
		m["BorderCollapse"] = b.borderCollapse
	}
	if s&boxCursor != 0 {
		m["Cursor"] = b.cursor
	}
}

const (
	flexDirectionBit uint16 = 1 << iota
	flexWrapBit
	flexJustifyBit
	flexAlignItemsBit
	flexAlignContentBit
	flexAlignSelfBit
	flexGapBit
	flexItemBit
	flexOrderBit
)

// flexStyle stores hot flexbox declarations inline with a 9-bit presence mask.
// Fields are ordered largest-alignment first (8 -> 4 -> 2 -> 1) for zero padding.
type flexStyle struct {
	order        int
	flex         FlexItem
	gap          Gap
	set          uint16
	direction    FlexDirection
	wrap         FlexWrap
	justify      Justify
	alignItems   Align
	alignContent Align
	alignSelf    Align
}

func (f *flexStyle) merge(o flexStyle) {
	if o.set == 0 {
		return
	}
	if f.set == 0 {
		*f = o
		return
	}
	s := o.set
	if s&flexDirectionBit != 0 {
		f.direction = o.direction
	}
	if s&flexWrapBit != 0 {
		f.wrap = o.wrap
	}
	if s&flexJustifyBit != 0 {
		f.justify = o.justify
	}
	if s&flexAlignItemsBit != 0 {
		f.alignItems = o.alignItems
	}
	if s&flexAlignContentBit != 0 {
		f.alignContent = o.alignContent
	}
	if s&flexAlignSelfBit != 0 {
		f.alignSelf = o.alignSelf
	}
	if s&flexGapBit != 0 {
		f.gap = o.gap
	}
	if s&flexItemBit != 0 {
		f.flex = o.flex
	}
	if s&flexOrderBit != 0 {
		f.order = o.order
	}
	f.set |= s
}

func (f *flexStyle) apply(base *Computed) {
	s := f.set
	if s&flexDirectionBit != 0 {
		base.FlexDirection = f.direction
	}
	if s&flexWrapBit != 0 {
		base.FlexWrap = f.wrap
	}
	if s&flexJustifyBit != 0 {
		base.JustifyContent = f.justify
	}
	if s&flexAlignItemsBit != 0 {
		base.AlignItems = f.alignItems
	}
	if s&flexAlignContentBit != 0 {
		base.AlignContent = f.alignContent
	}
	if s&flexAlignSelfBit != 0 {
		base.AlignSelf = f.alignSelf
	}
	if s&flexGapBit != 0 {
		base.Gap = f.gap
	}
	if s&flexItemBit != 0 {
		base.Flex = f.flex
	}
	if s&flexOrderBit != 0 {
		base.Order = f.order
	}
}

func (f flexStyle) equal(o flexStyle) bool {
	if f.set != o.set {
		return false
	}
	s := f.set
	if s == 0 {
		return true
	}
	if s&flexDirectionBit != 0 && f.direction != o.direction {
		return false
	}
	if s&flexWrapBit != 0 && f.wrap != o.wrap {
		return false
	}
	if s&flexJustifyBit != 0 && f.justify != o.justify {
		return false
	}
	if s&flexAlignItemsBit != 0 && f.alignItems != o.alignItems {
		return false
	}
	if s&flexAlignContentBit != 0 && f.alignContent != o.alignContent {
		return false
	}
	if s&flexAlignSelfBit != 0 && f.alignSelf != o.alignSelf {
		return false
	}
	if s&flexGapBit != 0 && f.gap != o.gap {
		return false
	}
	if s&flexItemBit != 0 && f.flex != o.flex {
		return false
	}
	if s&flexOrderBit != 0 && f.order != o.order {
		return false
	}
	return true
}

func (f *flexStyle) marshalJSON(m map[string]any) {
	s := f.set
	if s&flexDirectionBit != 0 {
		m["FlexDirection"] = f.direction
	}
	if s&flexWrapBit != 0 {
		m["FlexWrap"] = f.wrap
	}
	if s&flexJustifyBit != 0 {
		m["JustifyContent"] = f.justify
	}
	if s&flexAlignItemsBit != 0 {
		m["AlignItems"] = f.alignItems
	}
	if s&flexAlignContentBit != 0 {
		m["AlignContent"] = f.alignContent
	}
	if s&flexAlignSelfBit != 0 {
		m["AlignSelf"] = f.alignSelf
	}
	if s&flexGapBit != 0 {
		m["Gap"] = f.gap
	}
	if s&flexItemBit != 0 {
		m["Flex"] = f.flex
	}
	if s&flexOrderBit != 0 {
		m["Order"] = f.order
	}
}

const (
	textFontFamily uint16 = 1 << iota
	textFontSize
	textLineHeight
	textFontWeight
	textFontStyle
	textAlignBit
	textWrapBit
	textOverflowBit
	textWhiteSpace
	textWordBreak
	textOverflowWrap
)

// textStyle stores hot typography declarations inline with an 11-bit presence mask.
// Fields are ordered largest-alignment first (8 -> 4 -> 2 -> 1), with fontFamily
// at offset 0 so Style's GC pointer prefix ends immediately after it.
type textStyle struct {
	fontFamily   string
	fontSize     float32
	lineHeight   float32
	set          uint16
	fontWeight   FontWeight
	fontStyle    FontStyle
	align        TextAlign
	wrap         TextWrap
	overflow     TextOverflow
	whiteSpace   WhiteSpace
	wordBreak    WordBreak
	overflowWrap OverflowWrap
}

func (t *textStyle) merge(o textStyle) {
	if o.set == 0 {
		return
	}
	if t.set == 0 {
		*t = o
		return
	}
	s := o.set
	if s&textFontFamily != 0 {
		t.fontFamily = o.fontFamily
	}
	if s&textFontSize != 0 {
		t.fontSize = o.fontSize
	}
	if s&textLineHeight != 0 {
		t.lineHeight = o.lineHeight
	}
	if s&textFontWeight != 0 {
		t.fontWeight = o.fontWeight
	}
	if s&textFontStyle != 0 {
		t.fontStyle = o.fontStyle
	}
	if s&textAlignBit != 0 {
		t.align = o.align
	}
	if s&textWrapBit != 0 {
		t.wrap = o.wrap
	}
	if s&textOverflowBit != 0 {
		t.overflow = o.overflow
	}
	if s&textWhiteSpace != 0 {
		t.whiteSpace = o.whiteSpace
	}
	if s&textWordBreak != 0 {
		t.wordBreak = o.wordBreak
	}
	if s&textOverflowWrap != 0 {
		t.overflowWrap = o.overflowWrap
	}
	t.set |= s
}

func (t *textStyle) apply(base *Computed) {
	s := t.set
	if s&textFontFamily != 0 {
		base.FontFamily = t.fontFamily
	}
	if s&textFontSize != 0 {
		base.FontSize = t.fontSize
	}
	if s&textLineHeight != 0 {
		base.LineHeight = t.lineHeight
	}
	if s&textFontWeight != 0 {
		base.FontWeight = t.fontWeight
	}
	if s&textFontStyle != 0 {
		base.FontStyle = t.fontStyle
	}
	if s&textAlignBit != 0 {
		base.TextAlign = t.align
	}
	if s&textWrapBit != 0 {
		base.TextWrap = t.wrap
	}
	if s&textOverflowBit != 0 {
		base.TextOverflow = t.overflow
	}
	if s&textWhiteSpace != 0 {
		base.WhiteSpace = t.whiteSpace
	}
	if s&textWordBreak != 0 {
		base.WordBreak = t.wordBreak
	}
	if s&textOverflowWrap != 0 {
		base.OverflowWrap = t.overflowWrap
	}
}

func (t textStyle) equal(o textStyle) bool {
	if t.set != o.set {
		return false
	}
	s := t.set
	if s == 0 {
		return true
	}
	if s&textFontFamily != 0 && t.fontFamily != o.fontFamily {
		return false
	}
	if s&textFontSize != 0 && t.fontSize != o.fontSize {
		return false
	}
	if s&textLineHeight != 0 && t.lineHeight != o.lineHeight {
		return false
	}
	if s&textFontWeight != 0 && t.fontWeight != o.fontWeight {
		return false
	}
	if s&textFontStyle != 0 && t.fontStyle != o.fontStyle {
		return false
	}
	if s&textAlignBit != 0 && t.align != o.align {
		return false
	}
	if s&textWrapBit != 0 && t.wrap != o.wrap {
		return false
	}
	if s&textOverflowBit != 0 && t.overflow != o.overflow {
		return false
	}
	if s&textWhiteSpace != 0 && t.whiteSpace != o.whiteSpace {
		return false
	}
	if s&textWordBreak != 0 && t.wordBreak != o.wordBreak {
		return false
	}
	if s&textOverflowWrap != 0 && t.overflowWrap != o.overflowWrap {
		return false
	}
	return true
}

func (t *textStyle) marshalJSON(m map[string]any) {
	s := t.set
	if s&textAlignBit != 0 {
		m["TextAlign"] = t.align
	}
	if s&textWrapBit != 0 {
		m["TextWrap"] = t.wrap
	}
	if s&textOverflowBit != 0 {
		m["TextOverflow"] = t.overflow
	}
	if s&textWhiteSpace != 0 {
		m["WhiteSpace"] = t.whiteSpace
	}
	if s&textWordBreak != 0 {
		m["WordBreak"] = t.wordBreak
	}
	if s&textOverflowWrap != 0 {
		m["OverflowWrap"] = t.overflowWrap
	}
	if s&textFontFamily != 0 {
		m["FontFamily"] = t.fontFamily
	}
	if s&textFontSize != 0 {
		m["FontSize"] = t.fontSize
	}
	if s&textLineHeight != 0 {
		m["LineHeight"] = t.lineHeight
	}
	if s&textFontWeight != 0 {
		m["FontWeight"] = t.fontWeight
	}
	if s&textFontStyle != 0 {
		m["FontStyle"] = t.fontStyle
	}
}

const (
	visualBorder uint8 = 1 << iota
	visualColor
	visualBackground
	visualOpacity
	visualBackgroundClip
	visualVisibility
	visualPointerEvents
	visualUserSelect
)

// visualStyle stores hot paint declarations inline with a presence mask.
// Fields are ordered largest-alignment first (4 -> 1). The three interaction
// enums sit in the padding that follows the mask.
type visualStyle struct {
	border         Border
	opacity        float32
	color          Color
	background     Color
	backgroundClip BackgroundClip
	set            uint8
	visibility     Visibility
	pointerEvents  PointerEvents
	userSelect     UserSelect
}

func (v *visualStyle) merge(o visualStyle) {
	if o.set == 0 {
		return
	}
	if v.set == 0 {
		*v = o
		return
	}
	s := o.set
	if s&visualBorder != 0 {
		v.border = o.border
	}
	if s&visualColor != 0 {
		v.color = o.color
	}
	if s&visualBackground != 0 {
		v.background = o.background
	}
	if s&visualBackgroundClip != 0 {
		v.backgroundClip = o.backgroundClip
	}
	if s&visualOpacity != 0 {
		v.opacity = o.opacity
	}
	if s&visualVisibility != 0 {
		v.visibility = o.visibility
	}
	if s&visualPointerEvents != 0 {
		v.pointerEvents = o.pointerEvents
	}
	if s&visualUserSelect != 0 {
		v.userSelect = o.userSelect
	}
	v.set |= s
}

func (v *visualStyle) apply(base *Computed) {
	s := v.set
	if s&visualColor != 0 {
		base.Color = v.color
	}
	if s&visualBackground != 0 {
		base.Background = v.background
	}
	if s&visualBackgroundClip != 0 {
		base.BackgroundClip = v.backgroundClip
	}
	if s&visualBorder != 0 {
		base.Border = v.border
	}
	if s&visualOpacity != 0 {
		base.Opacity = v.opacity
	}
	if s&visualVisibility != 0 {
		base.Visibility = v.visibility
	}
	if s&visualPointerEvents != 0 {
		base.PointerEvents = v.pointerEvents
	}
	if s&visualUserSelect != 0 {
		base.UserSelect = v.userSelect
	}
}

func (v visualStyle) equal(o visualStyle) bool {
	if v.set != o.set {
		return false
	}
	s := v.set
	if s == 0 {
		return true
	}
	if s&visualColor != 0 && v.color != o.color {
		return false
	}
	if s&visualBackground != 0 && v.background != o.background {
		return false
	}
	if s&visualBorder != 0 && v.border != o.border {
		return false
	}
	if s&visualBackgroundClip != 0 && v.backgroundClip != o.backgroundClip {
		return false
	}
	if s&visualOpacity != 0 && v.opacity != o.opacity {
		return false
	}
	if s&visualVisibility != 0 && v.visibility != o.visibility {
		return false
	}
	if s&visualPointerEvents != 0 && v.pointerEvents != o.pointerEvents {
		return false
	}
	if s&visualUserSelect != 0 && v.userSelect != o.userSelect {
		return false
	}
	return true
}

func (v *visualStyle) marshalJSON(m map[string]any) {
	s := v.set
	if s&visualColor != 0 {
		m["Color"] = v.color
	}
	if s&visualBackground != 0 {
		m["Background"] = v.background
	}
	if s&visualBackgroundClip != 0 {
		m["BackgroundClip"] = v.backgroundClip
	}
	if s&visualBorder != 0 {
		m["Border"] = v.border
	}
	if s&visualOpacity != 0 {
		m["Opacity"] = v.opacity
	}
	if s&visualVisibility != 0 {
		m["Visibility"] = v.visibility
	}
	if s&visualPointerEvents != 0 {
		m["PointerEvents"] = v.pointerEvents
	}
	if s&visualUserSelect != 0 {
		m["UserSelect"] = v.userSelect
	}
}

const (
	gridCols uint8 = 1 << iota
	gridRows
	gridGapBit
	gridColumn
	gridRow
)

// gridStyle is a cold, copy-on-write group for CSS Grid declarations.
type gridStyle struct {
	cols   []GridTrackSize
	rows   []GridTrackSize
	column GridPlacement
	row    GridPlacement
	gap    Gap
	set    uint8
}

func gridMergeChanges(a, b *gridStyle) bool {
	s := b.set
	if s&^a.set != 0 {
		return true
	}
	if s&gridCols != 0 && !slices.Equal(a.cols, b.cols) {
		return true
	}
	if s&gridRows != 0 && !slices.Equal(a.rows, b.rows) {
		return true
	}
	if s&gridGapBit != 0 && a.gap != b.gap {
		return true
	}
	if s&gridColumn != 0 && a.column != b.column {
		return true
	}
	if s&gridRow != 0 && a.row != b.row {
		return true
	}
	return false
}

func mergeGridPtr(a, b *gridStyle) *gridStyle {
	if b == nil || b.set == 0 {
		return a
	}
	if a == nil || a.set == 0 {
		return b
	}
	if a == b {
		return a
	}
	if a.set&^b.set == 0 {
		return b
	}
	if !gridMergeChanges(a, b) {
		return a
	}
	g := *a
	g.merge(b)
	return &g
}

func (g *gridStyle) merge(o *gridStyle) {
	s := o.set
	if s&gridCols != 0 {
		g.cols = o.cols
	}
	if s&gridRows != 0 {
		g.rows = o.rows
	}
	if s&gridGapBit != 0 {
		g.gap = o.gap
	}
	if s&gridColumn != 0 {
		g.column = o.column
	}
	if s&gridRow != 0 {
		g.row = o.row
	}
	g.set |= s
}

func (g *gridStyle) apply(base *Computed) {
	s := g.set
	if s&gridGapBit != 0 {
		base.GridGap = g.gap
	}
	if s&gridCols != 0 {
		base.GridTemplateColumns = NewGridTracks(g.cols)
	}
	if s&gridRows != 0 {
		base.GridTemplateRows = NewGridTracks(g.rows)
	}
	if s&gridColumn != 0 {
		base.GridColumn = g.column
	}
	if s&gridRow != 0 {
		base.GridRow = g.row
	}
}

func equalGrid(a, b *gridStyle) bool {
	if a == b {
		return true
	}
	if a == nil {
		return b.set == 0
	}
	if b == nil {
		return a.set == 0
	}
	if a.set != b.set {
		return false
	}
	s := a.set
	if s == 0 {
		return true
	}
	if s&gridGapBit != 0 && a.gap != b.gap {
		return false
	}
	if s&gridCols != 0 && !slices.Equal(a.cols, b.cols) {
		return false
	}
	if s&gridRows != 0 && !slices.Equal(a.rows, b.rows) {
		return false
	}
	if s&gridColumn != 0 && a.column != b.column {
		return false
	}
	if s&gridRow != 0 && a.row != b.row {
		return false
	}
	return true
}

func (g *gridStyle) marshalJSON(m map[string]any) {
	s := g.set
	if s&gridGapBit != 0 {
		m["GridGap"] = g.gap
	}
	if s&gridCols != 0 {
		m["GridTemplateColumns"] = g.cols
	}
	if s&gridRows != 0 {
		m["GridTemplateRows"] = g.rows
	}
	if s&gridColumn != 0 {
		m["GridColumn"] = g.column
	}
	if s&gridRow != 0 {
		m["GridRow"] = g.row
	}
}

const (
	effectsBoxShadow uint8 = 1 << iota
	effectsOutline
	effectsTransform
	effectsAnimation
	effectsBackdropFilter
	effectsMixBlendMode
	effectsAnchor
)

// effectsStyle is a cold, copy-on-write group for shadows, outlines, transforms,
// animations, blend modes, backdrop filters, and anchor positioning.
type effectsStyle struct {
	animation      *Animation
	backdropFilter BackdropFilter
	boxShadow      BoxShadow
	transform      Transform
	outline        Outline
	mixBlendMode   MixBlendMode
	anchor         anchorStyle
	set            uint8
}

func effectsMergeChanges(a, b *effectsStyle) bool {
	s := b.set
	if s&^a.set != 0 {
		return true
	}
	if s&effectsBoxShadow != 0 && a.boxShadow != b.boxShadow {
		return true
	}
	if s&effectsOutline != 0 && a.outline != b.outline {
		return true
	}
	if s&effectsTransform != 0 && a.transform != b.transform {
		return true
	}
	if s&effectsAnimation != 0 && a.animation != b.animation {
		return true
	}
	if s&effectsMixBlendMode != 0 && a.mixBlendMode != b.mixBlendMode {
		return true
	}
	if s&effectsBackdropFilter != 0 && !a.backdropFilter.Equal(b.backdropFilter) {
		return true
	}
	if s&effectsAnchor != 0 && a.anchor.changes(&b.anchor) {
		return true
	}
	return false
}

func mergeEffectsPtr(a, b *effectsStyle) *effectsStyle {
	if b == nil || b.set == 0 {
		return a
	}
	if a == nil || a.set == 0 {
		return b
	}
	if a == b {
		return a
	}
	if a.set&^b.set == 0 && a.anchor.set&^b.anchor.set == 0 {
		return b
	}
	if !effectsMergeChanges(a, b) {
		return a
	}
	e := *a
	e.merge(b)
	return &e
}

func (e *effectsStyle) merge(o *effectsStyle) {
	s := o.set
	if s&effectsBoxShadow != 0 {
		e.boxShadow = o.boxShadow
	}
	if s&effectsOutline != 0 {
		e.outline = o.outline
	}
	if s&effectsTransform != 0 {
		e.transform = o.transform
	}
	if s&effectsAnimation != 0 {
		e.animation = o.animation
	}
	if s&effectsBackdropFilter != 0 {
		e.backdropFilter = o.backdropFilter
	}
	if s&effectsMixBlendMode != 0 {
		e.mixBlendMode = o.mixBlendMode
	}
	if s&effectsAnchor != 0 {
		e.anchor.mergeFrom(&o.anchor)
	}
	e.set |= s
}

func (e *effectsStyle) apply(base *Computed) {
	s := e.set
	if s&effectsBoxShadow != 0 {
		base.BoxShadow = e.boxShadow
	}
	if s&effectsOutline != 0 {
		base.Outline = e.outline
	}
	if s&effectsTransform != 0 {
		base.Transform = e.transform
	}
	if s&effectsAnimation != 0 {
		base.Animation = e.animation
	}
	if s&effectsMixBlendMode != 0 {
		base.MixBlendMode = e.mixBlendMode
	}
	if s&effectsBackdropFilter != 0 {
		base.BackdropFilter = NewBackdropFilterRef(e.backdropFilter)
	}
	if s&effectsAnchor != 0 {
		e.anchor.applyTo(base)
	}
}

func equalEffects(a, b *effectsStyle) bool {
	if a == b {
		return true
	}
	if a == nil {
		return b.set == 0
	}
	if b == nil {
		return a.set == 0
	}
	if a.set != b.set {
		return false
	}
	s := a.set
	if s == 0 {
		return true
	}
	if s&effectsBoxShadow != 0 && a.boxShadow != b.boxShadow {
		return false
	}
	if s&effectsOutline != 0 && a.outline != b.outline {
		return false
	}
	if s&effectsTransform != 0 && a.transform != b.transform {
		return false
	}
	if s&effectsAnimation != 0 && a.animation != b.animation {
		return false
	}
	if s&effectsMixBlendMode != 0 && a.mixBlendMode != b.mixBlendMode {
		return false
	}
	if s&effectsBackdropFilter != 0 && !a.backdropFilter.Equal(b.backdropFilter) {
		return false
	}
	if s&effectsAnchor != 0 &&
		(a.anchor.set != b.anchor.set || !a.anchor.equalOn(&b.anchor, a.anchor.set)) {
		return false
	}
	return true
}

func (e *effectsStyle) marshalJSON(m map[string]any) {
	s := e.set
	if s&effectsBoxShadow != 0 {
		m["BoxShadow"] = e.boxShadow
	}
	if s&effectsOutline != 0 {
		m["Outline"] = e.outline
	}
	if s&effectsTransform != 0 {
		m["Transform"] = e.transform
	}
	if s&effectsAnimation != 0 {
		m["Animation"] = e.animation
	}
	if s&effectsMixBlendMode != 0 {
		m["MixBlendMode"] = e.mixBlendMode
	}
	if s&effectsBackdropFilter != 0 {
		m["BackdropFilter"] = e.backdropFilter
	}
	if s&effectsAnchor != 0 {
		e.anchor.marshalJSON(m)
	}
}

const (
	pseudoHover uint16 = 1 << iota
	pseudoFocus
	pseudoFocusVisible
	pseudoFocusWithin
	pseudoActive
	pseudoChecked
	pseudoIndeterminate
	pseudoDisabled
	pseudoSelection
	pseudoPopoverOpen
	pseudoModal
	pseudoOpen
	pseudoValid
	pseudoInvalid
	pseudoUserInvalid
)

// pseudoStyles is a cold, copy-on-write group for interaction and selection
// pseudo-state overrides. The 9-bit mask distinguishes an explicit nil override
// (e.g. Hover(nil)) from an unset declaration.
type pseudoStyles struct {
	hover         *Style
	focus         *Style
	focusVisible  *Style
	focusWithin   *Style
	active        *Style
	checked       *Style
	indeterminate *Style
	disabled      *Style
	selection     *Style
	popoverOpen   *Style
	modal         *Style
	open          *Style
	valid         *Style
	invalid       *Style
	userInvalid   *Style
	set           uint16
}

func pseudoMergeChanges(a, b *pseudoStyles) bool {
	s := b.set
	if s&^a.set != 0 {
		return true
	}
	if s&pseudoHover != 0 && a.hover != b.hover {
		return true
	}
	if s&pseudoFocus != 0 && a.focus != b.focus {
		return true
	}
	if s&pseudoFocusVisible != 0 && a.focusVisible != b.focusVisible {
		return true
	}
	if s&pseudoFocusWithin != 0 && a.focusWithin != b.focusWithin {
		return true
	}
	if s&pseudoActive != 0 && a.active != b.active {
		return true
	}
	if s&pseudoChecked != 0 && a.checked != b.checked {
		return true
	}
	if s&pseudoIndeterminate != 0 && a.indeterminate != b.indeterminate {
		return true
	}
	if s&pseudoDisabled != 0 && a.disabled != b.disabled {
		return true
	}
	if s&pseudoSelection != 0 && a.selection != b.selection {
		return true
	}
	if s&pseudoPopoverOpen != 0 && a.popoverOpen != b.popoverOpen {
		return true
	}
	if s&pseudoModal != 0 && a.modal != b.modal {
		return true
	}
	if s&pseudoOpen != 0 && a.open != b.open {
		return true
	}
	if s&pseudoValid != 0 && a.valid != b.valid {
		return true
	}
	if s&pseudoInvalid != 0 && a.invalid != b.invalid {
		return true
	}
	if s&pseudoUserInvalid != 0 && a.userInvalid != b.userInvalid {
		return true
	}
	return false
}

func mergePseudoPtr(a, b *pseudoStyles) *pseudoStyles {
	if b == nil || b.set == 0 {
		return a
	}
	if a == nil || a.set == 0 {
		return b
	}
	if a == b {
		return a
	}
	if a.set&^b.set == 0 {
		return b
	}
	if !pseudoMergeChanges(a, b) {
		return a
	}
	p := *a
	p.merge(b)
	return &p
}

func (p *pseudoStyles) merge(o *pseudoStyles) {
	s := o.set
	if s&pseudoHover != 0 {
		p.hover = o.hover
	}
	if s&pseudoFocus != 0 {
		p.focus = o.focus
	}
	if s&pseudoFocusVisible != 0 {
		p.focusVisible = o.focusVisible
	}
	if s&pseudoFocusWithin != 0 {
		p.focusWithin = o.focusWithin
	}
	if s&pseudoActive != 0 {
		p.active = o.active
	}
	if s&pseudoChecked != 0 {
		p.checked = o.checked
	}
	if s&pseudoIndeterminate != 0 {
		p.indeterminate = o.indeterminate
	}
	if s&pseudoDisabled != 0 {
		p.disabled = o.disabled
	}
	if s&pseudoSelection != 0 {
		p.selection = o.selection
	}
	if s&pseudoPopoverOpen != 0 {
		p.popoverOpen = o.popoverOpen
	}
	if s&pseudoModal != 0 {
		p.modal = o.modal
	}
	if s&pseudoOpen != 0 {
		p.open = o.open
	}
	if s&pseudoValid != 0 {
		p.valid = o.valid
	}
	if s&pseudoInvalid != 0 {
		p.invalid = o.invalid
	}
	if s&pseudoUserInvalid != 0 {
		p.userInvalid = o.userInvalid
	}
	p.set |= s
}

func equalPseudo(a, b *pseudoStyles) bool {
	if a == b {
		return true
	}
	if a == nil {
		return b.set == 0
	}
	if b == nil {
		return a.set == 0
	}
	if a.set != b.set {
		return false
	}
	s := a.set
	if s == 0 {
		return true
	}
	if s&pseudoHover != 0 && !equalStylePtr(a.hover, b.hover) {
		return false
	}
	if s&pseudoFocus != 0 && !equalStylePtr(a.focus, b.focus) {
		return false
	}
	if s&pseudoFocusVisible != 0 && !equalStylePtr(a.focusVisible, b.focusVisible) {
		return false
	}
	if s&pseudoFocusWithin != 0 && !equalStylePtr(a.focusWithin, b.focusWithin) {
		return false
	}
	if s&pseudoActive != 0 && !equalStylePtr(a.active, b.active) {
		return false
	}
	if s&pseudoChecked != 0 && !equalStylePtr(a.checked, b.checked) {
		return false
	}
	if s&pseudoIndeterminate != 0 && !equalStylePtr(a.indeterminate, b.indeterminate) {
		return false
	}
	if s&pseudoDisabled != 0 && !equalStylePtr(a.disabled, b.disabled) {
		return false
	}
	if s&pseudoSelection != 0 && !equalStylePtr(a.selection, b.selection) {
		return false
	}
	if s&pseudoPopoverOpen != 0 && !equalStylePtr(a.popoverOpen, b.popoverOpen) {
		return false
	}
	if s&pseudoModal != 0 && !equalStylePtr(a.modal, b.modal) {
		return false
	}
	if s&pseudoOpen != 0 && !equalStylePtr(a.open, b.open) {
		return false
	}
	if s&pseudoValid != 0 && !equalStylePtr(a.valid, b.valid) {
		return false
	}
	if s&pseudoInvalid != 0 && !equalStylePtr(a.invalid, b.invalid) {
		return false
	}
	if s&pseudoUserInvalid != 0 && !equalStylePtr(a.userInvalid, b.userInvalid) {
		return false
	}
	return true
}

func equalStylePtr(a, b *Style) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

func (p *pseudoStyles) marshalJSON(m map[string]any) {
	var pseudo map[string]*Style
	add := func(sel string, bit uint16, v *Style) {
		if p.set&bit != 0 && v != nil {
			if pseudo == nil {
				pseudo = make(map[string]*Style)
			}
			pseudo[sel] = v
		}
	}
	add(":hover", pseudoHover, p.hover)
	add(":focus", pseudoFocus, p.focus)
	add(":focus-visible", pseudoFocusVisible, p.focusVisible)
	add(":focus-within", pseudoFocusWithin, p.focusWithin)
	add(":active", pseudoActive, p.active)
	add(":checked", pseudoChecked, p.checked)
	add(":indeterminate", pseudoIndeterminate, p.indeterminate)
	add(":disabled", pseudoDisabled, p.disabled)
	add("::selection", pseudoSelection, p.selection)
	add(":popover-open", pseudoPopoverOpen, p.popoverOpen)
	add(":modal", pseudoModal, p.modal)
	add(":open", pseudoOpen, p.open)
	add(":valid", pseudoValid, p.valid)
	add(":invalid", pseudoInvalid, p.invalid)
	add(":user-invalid", pseudoUserInvalid, p.userInvalid)
	if len(pseudo) > 0 {
		m["Pseudo"] = pseudo
	}
}

func applyScrollbar(sb *Scrollbar, base *Computed) {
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
		base.Scrollbar = cur
	}
}

func scrollbarMask(sb *Scrollbar) uint16 {
	var m uint16
	if sb.X.IsSet() {
		m |= 1 << 0
	}
	if sb.Y.IsSet() {
		m |= 1 << 1
	}
	if sb.Mode.IsSet() {
		m |= 1 << 2
	}
	if sb.Width.IsSet() {
		m |= 1 << 3
	}
	if sb.Radius.IsSet() {
		m |= 1 << 4
	}
	if sb.Inset.IsSet() {
		m |= 1 << 5
	}
	if sb.TrackColor.IsSet() {
		m |= 1 << 6
	}
	if sb.TrackBorderColor.IsSet() {
		m |= 1 << 7
	}
	if sb.ThumbColor.IsSet() {
		m |= 1 << 8
	}
	if sb.ThumbHoverColor.IsSet() {
		m |= 1 << 9
	}
	if sb.ThumbActiveColor.IsSet() {
		m |= 1 << 10
	}
	return m
}

func scrollbarMergeChanges(a, b *Scrollbar) bool {
	if b.X.IsSet() && a.X != b.X {
		return true
	}
	if b.Y.IsSet() && a.Y != b.Y {
		return true
	}
	if b.Mode.IsSet() && a.Mode != b.Mode {
		return true
	}
	if b.Width.IsSet() && a.Width != b.Width {
		return true
	}
	if b.Radius.IsSet() && a.Radius != b.Radius {
		return true
	}
	if b.Inset.IsSet() && a.Inset != b.Inset {
		return true
	}
	if b.TrackColor.IsSet() && a.TrackColor != b.TrackColor {
		return true
	}
	if b.TrackBorderColor.IsSet() && a.TrackBorderColor != b.TrackBorderColor {
		return true
	}
	if b.ThumbColor.IsSet() && a.ThumbColor != b.ThumbColor {
		return true
	}
	if b.ThumbHoverColor.IsSet() && a.ThumbHoverColor != b.ThumbHoverColor {
		return true
	}
	if b.ThumbActiveColor.IsSet() && a.ThumbActiveColor != b.ThumbActiveColor {
		return true
	}
	return false
}

func mergeScrollbarPtr(a, b *Scrollbar) *Scrollbar {
	if b == nil {
		return a
	}
	if a == nil {
		return b
	}
	if a == b {
		return a
	}
	if scrollbarMask(a)&^scrollbarMask(b) == 0 {
		return b
	}
	if !scrollbarMergeChanges(a, b) {
		return a
	}
	merged := a.Merge(*b)
	return &merged
}

func equalScrollbarPtr(a, b *Scrollbar) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}
