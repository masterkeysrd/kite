package style

import (
	"image/color"
	"slices"
)

// --- boxStyle (hot inline group) ---------------------------------------------

const (
	boxWidth uint16 = 1 << iota
	boxHeight
	boxMinWidth
	boxMaxWidth
	boxMinHeight
	boxMaxHeight
	boxPadding
	boxMargin
	boxDisplay
	boxListStyleType
	boxOverflowX
	boxOverflowY
	boxBorderCollapse
)

const (
	boxSizeMask = boxWidth | boxHeight | boxMinWidth | boxMaxWidth | boxMinHeight | boxMaxHeight
	boxMetaMask = boxDisplay | boxListStyleType | boxOverflowX | boxOverflowY | boxBorderCollapse
)

type boxStyle struct {
	width          Dimension
	height         Dimension
	minWidth       Dimension
	maxWidth       Dimension
	minHeight      Dimension
	maxHeight      Dimension
	padding        EdgeValues[int]
	margin         EdgeValues[int]
	set            uint16
	display        Display
	listStyleType  ListStyleType
	overflowX      Overflow
	overflowY      Overflow
	borderCollapse BorderCollapseMode
}

func (b *boxStyle) merge(other boxStyle) {
	s := other.set
	if b.set == 0 {
		*b = other
		return
	}
	if s&boxSizeMask != 0 {
		b.mergeSizes(other)
	}
	if s&boxPadding != 0 {
		b.padding = other.padding
	}
	if s&boxMargin != 0 {
		b.margin = other.margin
	}
	if s&boxMetaMask != 0 {
		if s&boxDisplay != 0 {
			b.display = other.display
		}
		if s&boxListStyleType != 0 {
			b.listStyleType = other.listStyleType
		}
		if s&boxOverflowX != 0 {
			b.overflowX = other.overflowX
		}
		if s&boxOverflowY != 0 {
			b.overflowY = other.overflowY
		}
		if s&boxBorderCollapse != 0 {
			b.borderCollapse = other.borderCollapse
		}
	}
	b.set |= s
}

func (b boxStyle) apply(base *Computed) {
	s := b.set
	if s&boxSizeMask != 0 {
		b.applySizes(base)
	}
	if s&boxPadding != 0 {
		base.Padding = b.padding
	}
	if s&boxMargin != 0 {
		base.Margin = b.margin
	}
	if s&boxMetaMask != 0 {
		if s&boxDisplay != 0 {
			base.Display = b.display
		}
		if s&boxListStyleType != 0 {
			base.ListStyleType = b.listStyleType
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
	}
}

func (b boxStyle) equal(other boxStyle) bool {
	if b.set != other.set {
		return false
	}
	if b.set == 0 {
		return true
	}
	return b == other
}

func (b boxStyle) marshalJSON(m map[string]any) {
	s := b.set
	if s&boxDisplay != 0 {
		m["Display"] = b.display
	}
	if s&boxListStyleType != 0 {
		m["ListStyleType"] = b.listStyleType
	}
	if s&boxSizeMask != 0 {
		b.marshalSizes(m)
	}
	if s&boxPadding != 0 {
		m["Padding"] = b.padding
	}
	if s&boxMargin != 0 {
		m["Margin"] = b.margin
	}
	if s&boxBorderCollapse != 0 {
		m["BorderCollapse"] = b.borderCollapse
	}
	if s&boxOverflowX != 0 {
		m["OverflowX"] = b.overflowX
	}
	if s&boxOverflowY != 0 {
		m["OverflowY"] = b.overflowY
	}
}

// --- flexStyle (hot inline group) --------------------------------------------

const (
	flexItem uint16 = 1 << iota
	flexGap
	flexOrder
	flexDirection
	flexWrap
	flexJustify
	flexAlignItems
	flexAlignContent
	flexAlignSelf
)

const flexEnumMask = flexDirection | flexWrap | flexJustify | flexAlignItems | flexAlignContent | flexAlignSelf

type flexStyle struct {
	flex         FlexItemValue
	gap          GapValue
	order        int
	set          uint16
	direction    FlexDirection
	wrap         FlexWrap
	justify      Justify
	alignItems   Align
	alignContent Align
	alignSelf    Align
}

func (f *flexStyle) merge(other flexStyle) {
	s := other.set
	if f.set == 0 {
		*f = other
		return
	}
	if s&flexItem != 0 {
		f.flex = other.flex
	}
	if s&flexGap != 0 {
		f.gap = other.gap
	}
	if s&flexOrder != 0 {
		f.order = other.order
	}
	if s&flexEnumMask != 0 {
		f.mergeEnums(other)
	}
	f.set |= s
}

func (f flexStyle) apply(base *Computed) {
	s := f.set
	if s&flexItem != 0 {
		base.Flex = f.flex
	}
	if s&flexGap != 0 {
		base.Gap = f.gap
	}
	if s&flexOrder != 0 {
		base.Order = f.order
	}
	if s&flexEnumMask != 0 {
		f.applyEnums(base)
	}
}

func (f flexStyle) equal(other flexStyle) bool {
	if f.set != other.set {
		return false
	}
	if f.set == 0 {
		return true
	}
	return f == other
}

func (f flexStyle) marshalJSON(m map[string]any) {
	s := f.set
	if s&flexEnumMask != 0 {
		f.marshalEnums(m)
	}
	if s&flexGap != 0 {
		m["Gap"] = f.gap
	}
	if s&flexItem != 0 {
		m["Flex"] = f.flex
	}
	if s&flexOrder != 0 {
		m["Order"] = f.order
	}
}

// --- visualStyle (hot inline group) ------------------------------------------

const (
	visBold uint16 = 1 << iota
	visItalic
	visUnderline
	visStrikethrough
	visReverse
	visForeground
	visBackground
	visOpacity
	visTextAlign
	visTextWrap
	visTextOverflow
	visWhiteSpace
	visWordBreak
	visOverflowWrap
	visBackgroundClip
	visInteract
)

const (
	visAttrMask = visBold | visItalic | visUnderline | visStrikethrough | visReverse
	visTextMask = visTextAlign | visTextWrap | visTextOverflow | visWhiteSpace | visWordBreak | visOverflowWrap
)

// Bit layout of visualStyle.interact. Values come first, then one presence
// bit per property; visInteract in the mask is set whenever any is present.
const (
	interactVisibilityBit    uint8 = 1 << 0
	interactPointerEventsBit uint8 = 1 << 1
	interactUserSelectShift        = 2
	interactUserSelectMask   uint8 = 0b11 << interactUserSelectShift
	interactHasVisibility    uint8 = 1 << 4
	interactHasPointerEvents uint8 = 1 << 5
	interactHasUserSelect    uint8 = 1 << 6
)

const (
	attrBold uint8 = 1 << iota
	attrItalic
	attrUnderline
	attrStrikethrough
	attrReverse
)

// visualStyle stores hot paint declarations inline with a presence mask.
// interact packs the Visibility, PointerEvents and UserSelect declarations
// into the padding after attrs, so the group keeps its size; the interact*
// constants describe its bit layout.
type visualStyle struct {
	foreground     color.Color
	background     color.Color
	opacity        float32
	set            uint16
	attrs          uint8
	interact       uint8
	textAlign      TextAlign
	textWrap       TextWrap
	textOverflow   TextOverflow
	whiteSpace     WhiteSpace
	wordBreak      WordBreak
	overflowWrap   OverflowWrap
	backgroundClip BackgroundClip
}

func (v *visualStyle) setAttr(visBit uint16, attrBit uint8, val bool) {
	v.set |= visBit
	if val {
		v.attrs |= attrBit
	} else {
		v.attrs &^= attrBit
	}
}

func (v visualStyle) attrOpt(visBit uint16, attrBit uint8) Optional[bool] {
	if v.set&visBit == 0 {
		return Optional[bool]{}
	}
	return Some(v.attrs&attrBit != 0)
}

func (v *visualStyle) setVisibility(val Visibility) {
	v.interact &^= interactVisibilityBit
	if val == VisibilityHidden {
		v.interact |= interactVisibilityBit
	}
	v.interact |= interactHasVisibility
	v.set |= visInteract
}

func (v *visualStyle) setPointerEvents(val PointerEvents) {
	v.interact &^= interactPointerEventsBit
	if val == PointerEventsNone {
		v.interact |= interactPointerEventsBit
	}
	v.interact |= interactHasPointerEvents
	v.set |= visInteract
}

func (v *visualStyle) setUserSelect(val UserSelect) {
	v.interact &^= interactUserSelectMask
	v.interact |= (uint8(val) << interactUserSelectShift) & interactUserSelectMask
	v.interact |= interactHasUserSelect
	v.set |= visInteract
}

func (v visualStyle) visibilityOpt() Optional[Visibility] {
	if v.interact&interactHasVisibility == 0 {
		return Optional[Visibility]{}
	}
	if v.interact&interactVisibilityBit != 0 {
		return Some(VisibilityHidden)
	}

	return Some(VisibilityVisible)
}

func (v visualStyle) pointerEventsOpt() Optional[PointerEvents] {
	if v.interact&interactHasPointerEvents == 0 {
		return Optional[PointerEvents]{}
	}
	if v.interact&interactPointerEventsBit != 0 {
		return Some(PointerEventsNone)
	}

	return Some(PointerEventsAuto)
}

func (v visualStyle) userSelectOpt() Optional[UserSelect] {
	if v.interact&interactHasUserSelect == 0 {
		return Optional[UserSelect]{}
	}

	bits := (v.interact & interactUserSelectMask) >> interactUserSelectShift

	return Some(UserSelect(bits))
}

// mergeInteract overlays the properties present in other onto v.
func (v *visualStyle) mergeInteract(other visualStyle) {
	if other.interact&interactHasVisibility != 0 {
		v.interact &^= interactVisibilityBit
		v.interact |= other.interact & interactVisibilityBit
		v.interact |= interactHasVisibility
	}
	if other.interact&interactHasPointerEvents != 0 {
		v.interact &^= interactPointerEventsBit
		v.interact |= other.interact & interactPointerEventsBit
		v.interact |= interactHasPointerEvents
	}
	if other.interact&interactHasUserSelect != 0 {
		v.interact &^= interactUserSelectMask
		v.interact |= other.interact & interactUserSelectMask
		v.interact |= interactHasUserSelect
	}
}

func (v visualStyle) applyInteract(base *Computed) {
	if opt := v.visibilityOpt(); opt.IsSet() {
		base.Visibility = opt.Value()
	}
	if opt := v.pointerEventsOpt(); opt.IsSet() {
		base.PointerEvents = opt.Value()
	}
	if opt := v.userSelectOpt(); opt.IsSet() {
		base.UserSelect = opt.Value()
	}
}

func (v visualStyle) marshalInteract(m map[string]any) {
	if opt := v.visibilityOpt(); opt.IsSet() {
		m["Visibility"] = opt.Value()
	}
	if opt := v.pointerEventsOpt(); opt.IsSet() {
		m["PointerEvents"] = opt.Value()
	}
	if opt := v.userSelectOpt(); opt.IsSet() {
		m["UserSelect"] = opt.Value()
	}
}

func (v *visualStyle) merge(other visualStyle) {
	s := other.set
	if v.set == 0 {
		*v = other
		return
	}
	if s&visForeground != 0 {
		v.foreground = other.foreground
	}
	if s&visBackground != 0 {
		v.background = other.background
	}
	if s&visBackgroundClip != 0 {
		v.backgroundClip = other.backgroundClip
	}
	if s&visOpacity != 0 {
		v.opacity = other.opacity
	}
	if attrMask := uint8(s & visAttrMask); attrMask != 0 {
		v.attrs = (v.attrs &^ attrMask) | (other.attrs & attrMask)
	}
	if s&visTextMask != 0 {
		v.mergeText(other)
	}
	if s&visInteract != 0 {
		v.mergeInteract(other)
	}
	v.set |= s
}

func (v visualStyle) apply(base *Computed) {
	s := v.set
	if s&visForeground != 0 {
		base.Foreground = v.foreground
	}
	if s&visBackground != 0 {
		base.Background = v.background
	}
	if s&visBackgroundClip != 0 {
		base.BackgroundClip = v.backgroundClip
	}
	if s&visOpacity != 0 {
		base.Opacity = v.opacity
	}
	if s&visAttrMask != 0 {
		if s&visBold != 0 {
			base.Bold = v.attrs&attrBold != 0
		}
		if s&visItalic != 0 {
			base.Italic = v.attrs&attrItalic != 0
		}
		if s&visUnderline != 0 {
			base.Underline = v.attrs&attrUnderline != 0
		}
		if s&visStrikethrough != 0 {
			base.Strikethrough = v.attrs&attrStrikethrough != 0
		}
		if s&visReverse != 0 {
			base.Reverse = v.attrs&attrReverse != 0
		}
	}
	if s&visTextMask != 0 {
		v.applyText(base)
	}
	if s&visInteract != 0 {
		v.applyInteract(base)
	}
}

func (v visualStyle) equal(other visualStyle) bool {
	if v.set != other.set {
		return false
	}
	s := v.set
	if s == 0 {
		return true
	}
	if v.attrs != other.attrs || v.interact != other.interact {
		return false
	}
	if s&visForeground != 0 && !equalColor(v.foreground, other.foreground) {
		return false
	}
	if s&visBackground != 0 && !equalColor(v.background, other.background) {
		return false
	}
	if s&visBackgroundClip != 0 && v.backgroundClip != other.backgroundClip {
		return false
	}
	if s&visOpacity != 0 && v.opacity != other.opacity {
		return false
	}
	if s&visTextMask != 0 {
		if v.textAlign != other.textAlign ||
			v.textWrap != other.textWrap ||
			v.textOverflow != other.textOverflow ||
			v.whiteSpace != other.whiteSpace ||
			v.wordBreak != other.wordBreak ||
			v.overflowWrap != other.overflowWrap {
			return false
		}
	}
	return true
}

func (v visualStyle) marshalJSON(m map[string]any) {
	s := v.set
	if s&visForeground != 0 {
		m["Foreground"] = v.foreground
	}
	if s&visBackground != 0 {
		m["Background"] = v.background
	}
	if s&visBackgroundClip != 0 {
		m["BackgroundClip"] = v.backgroundClip
	}
	if s&visAttrMask != 0 {
		if s&visBold != 0 {
			m["Bold"] = v.attrs&attrBold != 0
		}
		if s&visItalic != 0 {
			m["Italic"] = v.attrs&attrItalic != 0
		}
		if s&visUnderline != 0 {
			m["Underline"] = v.attrs&attrUnderline != 0
		}
		if s&visStrikethrough != 0 {
			m["Strikethrough"] = v.attrs&attrStrikethrough != 0
		}
		if s&visReverse != 0 {
			m["Reverse"] = v.attrs&attrReverse != 0
		}
	}
	if s&visOpacity != 0 {
		m["Opacity"] = v.opacity
	}
	if s&visTextMask != 0 {
		v.marshalText(m)
	}
	if s&visInteract != 0 {
		v.marshalInteract(m)
	}
}

// --- gridStyle (cold pointer group) ------------------------------------------

const (
	gridCols uint8 = 1 << iota
	gridRows
	gridColGap
	gridRowGap
	gridCol
	gridRow
)

type gridStyle struct {
	cols   []GridTrackSize
	rows   []GridTrackSize
	col    GridPlacement
	row    GridPlacement
	colGap int
	rowGap int
	set    uint8
}

func cloneGrid(p *gridStyle) *gridStyle {
	if p == nil {
		return &gridStyle{}
	}
	cp := *p
	return &cp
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
	if s&gridColGap != 0 && a.colGap != b.colGap {
		return true
	}
	if s&gridRowGap != 0 && a.rowGap != b.rowGap {
		return true
	}
	if s&gridCol != 0 && a.col != b.col {
		return true
	}
	if s&gridRow != 0 && a.row != b.row {
		return true
	}
	return false
}

func mergeGrid(base, override *gridStyle) *gridStyle {
	if override == nil || override.set == 0 {
		return base
	}
	if base == nil || base.set == 0 {
		return override
	}
	if base == override {
		return base
	}
	if base.set&^override.set == 0 {
		return override
	}
	if !gridMergeChanges(base, override) {
		return base
	}
	cp := *base
	cp.merge(*override)
	return &cp
}

func (g *gridStyle) merge(other gridStyle) {
	s := other.set
	if s&gridCols != 0 {
		g.cols = other.cols
	}
	if s&gridRows != 0 {
		g.rows = other.rows
	}
	if s&gridColGap != 0 {
		g.colGap = other.colGap
	}
	if s&gridRowGap != 0 {
		g.rowGap = other.rowGap
	}
	if s&gridCol != 0 {
		g.col = other.col
	}
	if s&gridRow != 0 {
		g.row = other.row
	}
	g.set |= s
}

func (g *gridStyle) apply(base *Computed) {
	s := g.set
	if s&gridCols != 0 {
		base.GridTemplateColumns = NewGridTracks(g.cols)
	}
	if s&gridRows != 0 {
		base.GridTemplateRows = NewGridTracks(g.rows)
	}
	if s&gridColGap != 0 {
		base.GridColumnGap = g.colGap
	}
	if s&gridRowGap != 0 {
		base.GridRowGap = g.rowGap
	}
	if s&gridCol != 0 {
		base.GridColumn = g.col
	}
	if s&gridRow != 0 {
		base.GridRow = g.row
	}
}

func equalGridPtr(a, b *gridStyle) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.set != b.set {
		return false
	}
	s := a.set
	if s == 0 {
		return true
	}
	if s&gridCols != 0 && !slices.Equal(a.cols, b.cols) {
		return false
	}
	if s&gridRows != 0 && !slices.Equal(a.rows, b.rows) {
		return false
	}
	if s&gridColGap != 0 && a.colGap != b.colGap {
		return false
	}
	if s&gridRowGap != 0 && a.rowGap != b.rowGap {
		return false
	}
	if s&gridCol != 0 && a.col != b.col {
		return false
	}
	if s&gridRow != 0 && a.row != b.row {
		return false
	}
	return true
}

func (g *gridStyle) marshalJSON(m map[string]any) {
	s := g.set
	if s&gridCols != 0 {
		m["GridTemplateColumns"] = g.cols
	}
	if s&gridRows != 0 {
		m["GridTemplateRows"] = g.rows
	}
	if s&gridColGap != 0 {
		m["GridColumnGap"] = g.colGap
	}
	if s&gridRowGap != 0 {
		m["GridRowGap"] = g.rowGap
	}
	if s&gridCol != 0 {
		m["GridColumn"] = g.col
	}
	if s&gridRow != 0 {
		m["GridRow"] = g.row
	}
}

// --- effectsStyle (cold pointer group) ---------------------------------------

const (
	effBackdropFilter uint8 = 1 << iota
	effTransform
	effAnimation
	effMixBlendMode
	effAnchor
)

type effectsStyle struct {
	backdropFilter BackdropFilter
	animation      *Animation
	transform      Transform
	mixBlendMode   MixBlendMode
	anchor         anchorStyle
	set            uint8
}

func cloneEffects(p *effectsStyle) *effectsStyle {
	if p == nil {
		return &effectsStyle{}
	}
	cp := *p
	return &cp
}

func effectsMergeChanges(a, b *effectsStyle) bool {
	s := b.set
	if s&^a.set != 0 {
		return true
	}
	if s&effMixBlendMode != 0 && a.mixBlendMode != b.mixBlendMode {
		return true
	}
	if s&effBackdropFilter != 0 && !a.backdropFilter.Equal(b.backdropFilter) {
		return true
	}
	if s&effTransform != 0 && a.transform != b.transform {
		return true
	}
	if s&effAnimation != 0 && a.animation != b.animation {
		return true
	}
	if s&effAnchor != 0 && a.anchor.changes(&b.anchor) {
		return true
	}
	return false
}

func mergeEffects(base, override *effectsStyle) *effectsStyle {
	if override == nil || override.set == 0 {
		return base
	}
	if base == nil || base.set == 0 {
		return override
	}
	if base == override {
		return base
	}
	if base.set&^override.set == 0 && base.anchor.set&^override.anchor.set == 0 {
		return override
	}
	if !effectsMergeChanges(base, override) {
		return base
	}
	cp := *base
	cp.merge(*override)
	return &cp
}

func (e *effectsStyle) merge(other effectsStyle) {
	s := other.set
	if s&effBackdropFilter != 0 {
		e.backdropFilter = other.backdropFilter
	}
	if s&effTransform != 0 {
		e.transform = other.transform
	}
	if s&effAnimation != 0 {
		e.animation = other.animation
	}
	if s&effMixBlendMode != 0 {
		e.mixBlendMode = other.mixBlendMode
	}
	if s&effAnchor != 0 {
		e.anchor.mergeFrom(&other.anchor)
	}
	e.set |= s
}

func (e *effectsStyle) apply(base *Computed) {
	s := e.set
	if s&effMixBlendMode != 0 {
		base.MixBlendMode = e.mixBlendMode
	}
	if s&effBackdropFilter != 0 {
		base.BackdropFilter = NewBackdropFilterRef(e.backdropFilter)
	}
	if s&effTransform != 0 {
		base.Transform = e.transform
	}
	if s&effAnimation != 0 {
		base.Animation = e.animation
	}
	if s&effAnchor != 0 {
		e.anchor.applyTo(base)
	}
}

func equalEffectsPtr(a, b *effectsStyle) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.set != b.set {
		return false
	}
	s := a.set
	if s == 0 {
		return true
	}
	if s&effMixBlendMode != 0 && a.mixBlendMode != b.mixBlendMode {
		return false
	}
	if s&effBackdropFilter != 0 && !a.backdropFilter.Equal(b.backdropFilter) {
		return false
	}
	if s&effTransform != 0 && a.transform != b.transform {
		return false
	}
	if s&effAnimation != 0 && a.animation != b.animation {
		return false
	}
	if s&effAnchor != 0 &&
		(a.anchor.set != b.anchor.set || !a.anchor.equalOn(&b.anchor, a.anchor.set)) {
		return false
	}
	return true
}

func (e *effectsStyle) marshalJSON(m map[string]any) {
	s := e.set
	if s&effMixBlendMode != 0 {
		m["MixBlendMode"] = e.mixBlendMode
	}
	if s&effBackdropFilter != 0 {
		m["BackdropFilter"] = e.backdropFilter
	}
	if s&effTransform != 0 {
		m["Transform"] = e.transform
	}
	if s&effAnimation != 0 {
		m["Animation"] = e.animation
	}
	if s&effAnchor != 0 {
		e.anchor.marshalJSON(m)
	}
}

// --- Cold single-struct pointer helpers (Border, Scrollbar, Cursor) ----------

func cloneBorder(p *Border) Border {
	if p == nil {
		return Border{}
	}
	return *p
}

func equalBorderPtr(a, b *Border) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return equalBorder(*a, *b)
}

func cloneScrollbar(p *Scrollbar) *Scrollbar {
	if p == nil {
		return &Scrollbar{}
	}
	cp := *p
	return &cp
}

func scrollbarMask(sb *Scrollbar) uint8 {
	var m uint8
	if sb.X.IsSet() {
		m |= 1 << 0
	}
	if sb.Y.IsSet() {
		m |= 1 << 1
	}
	if sb.TrackGlyph.IsSet() {
		m |= 1 << 2
	}
	if sb.TrackColor.IsSet() {
		m |= 1 << 3
	}
	if sb.ThumbGlyph.IsSet() {
		m |= 1 << 4
	}
	if sb.ThumbColor.IsSet() {
		m |= 1 << 5
	}
	if sb.ThumbHoverColor.IsSet() {
		m |= 1 << 6
	}
	if sb.ThumbActiveColor.IsSet() {
		m |= 1 << 7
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
	if b.TrackGlyph.IsSet() && a.TrackGlyph != b.TrackGlyph {
		return true
	}
	if b.TrackColor.IsSet() && !equalOptionalColor(a.TrackColor, b.TrackColor) {
		return true
	}
	if b.ThumbGlyph.IsSet() && a.ThumbGlyph != b.ThumbGlyph {
		return true
	}
	if b.ThumbColor.IsSet() && !equalOptionalColor(a.ThumbColor, b.ThumbColor) {
		return true
	}
	if b.ThumbHoverColor.IsSet() && !equalOptionalColor(a.ThumbHoverColor, b.ThumbHoverColor) {
		return true
	}
	if b.ThumbActiveColor.IsSet() && !equalOptionalColor(a.ThumbActiveColor, b.ThumbActiveColor) {
		return true
	}
	return false
}

func mergeScrollbarPtr(base, override *Scrollbar) *Scrollbar {
	if override == nil {
		return base
	}
	if base == nil {
		return override
	}
	if base == override {
		return base
	}
	if scrollbarMask(base)&^scrollbarMask(override) == 0 {
		return override
	}
	if !scrollbarMergeChanges(base, override) {
		return base
	}
	merged := base.Merge(*override)
	return &merged
}

func equalScrollbarPtr(a, b *Scrollbar) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return equalScrollbar(*a, *b)
}

func cursorMask(c *Cursor) uint8 {
	var m uint8
	if c.Shape.IsSet() {
		m |= 1 << 0
	}
	if c.Blink.IsSet() {
		m |= 1 << 1
	}
	if c.Color.IsSet() {
		m |= 1 << 2
	}
	return m
}

func cursorMergeChanges(a, b *Cursor) bool {
	if b.Shape.IsSet() && a.Shape != b.Shape {
		return true
	}
	if b.Blink.IsSet() && a.Blink != b.Blink {
		return true
	}
	if b.Color.IsSet() && !equalOptionalColor(a.Color, b.Color) {
		return true
	}
	return false
}

func mergeCursorPtr(base, override *Cursor) *Cursor {
	if override == nil {
		return base
	}
	if base == nil {
		return override
	}
	if base == override {
		return base
	}
	if cursorMask(base)&^cursorMask(override) == 0 {
		return override
	}
	if !cursorMergeChanges(base, override) {
		return base
	}
	merged := base.Merge(*override)
	return &merged
}

func equalCursorPtr(a, b *Cursor) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return equalCursor(*a, *b)
}

func (b *boxStyle) mergeSizes(other boxStyle) {
	s := other.set
	if s&boxWidth != 0 {
		b.width = other.width
	}
	if s&boxHeight != 0 {
		b.height = other.height
	}
	if s&boxMinWidth != 0 {
		b.minWidth = other.minWidth
	}
	if s&boxMaxWidth != 0 {
		b.maxWidth = other.maxWidth
	}
	if s&boxMinHeight != 0 {
		b.minHeight = other.minHeight
	}
	if s&boxMaxHeight != 0 {
		b.maxHeight = other.maxHeight
	}
}

func (b boxStyle) applySizes(base *Computed) {
	s := b.set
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
}

func (b boxStyle) marshalSizes(m map[string]any) {
	s := b.set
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
}

func (f *flexStyle) mergeEnums(other flexStyle) {
	s := other.set
	if s&flexDirection != 0 {
		f.direction = other.direction
	}
	if s&flexWrap != 0 {
		f.wrap = other.wrap
	}
	if s&flexJustify != 0 {
		f.justify = other.justify
	}
	if s&flexAlignItems != 0 {
		f.alignItems = other.alignItems
	}
	if s&flexAlignContent != 0 {
		f.alignContent = other.alignContent
	}
	if s&flexAlignSelf != 0 {
		f.alignSelf = other.alignSelf
	}
}

func (f flexStyle) applyEnums(base *Computed) {
	s := f.set
	if s&flexDirection != 0 {
		base.FlexDirection = f.direction
	}
	if s&flexWrap != 0 {
		base.FlexWrap = f.wrap
	}
	if s&flexJustify != 0 {
		base.JustifyContent = f.justify
	}
	if s&flexAlignItems != 0 {
		base.AlignItems = f.alignItems
	}
	if s&flexAlignContent != 0 {
		base.AlignContent = f.alignContent
	}
	if s&flexAlignSelf != 0 {
		base.AlignSelf = f.alignSelf
	}
}

func (f flexStyle) marshalEnums(m map[string]any) {
	s := f.set
	if s&flexDirection != 0 {
		m["FlexDirection"] = f.direction
	}
	if s&flexWrap != 0 {
		m["FlexWrap"] = f.wrap
	}
	if s&flexJustify != 0 {
		m["JustifyContent"] = f.justify
	}
	if s&flexAlignItems != 0 {
		m["AlignItems"] = f.alignItems
	}
	if s&flexAlignContent != 0 {
		m["AlignContent"] = f.alignContent
	}
	if s&flexAlignSelf != 0 {
		m["AlignSelf"] = f.alignSelf
	}
}

func (v *visualStyle) mergeText(other visualStyle) {
	s := other.set
	if s&visTextAlign != 0 {
		v.textAlign = other.textAlign
	}
	if s&visTextWrap != 0 {
		v.textWrap = other.textWrap
	}
	if s&visTextOverflow != 0 {
		v.textOverflow = other.textOverflow
	}
	if s&visWhiteSpace != 0 {
		v.whiteSpace = other.whiteSpace
	}
	if s&visWordBreak != 0 {
		v.wordBreak = other.wordBreak
	}
	if s&visOverflowWrap != 0 {
		v.overflowWrap = other.overflowWrap
	}
}

func (v visualStyle) applyText(base *Computed) {
	s := v.set
	if s&visTextAlign != 0 {
		base.TextAlign = v.textAlign
	}
	if s&visTextWrap != 0 {
		base.TextWrap = v.textWrap
	}
	if s&visTextOverflow != 0 {
		base.TextOverflow = v.textOverflow
	}
	if s&visWhiteSpace != 0 {
		base.WhiteSpace = v.whiteSpace
	}
	if s&visWordBreak != 0 {
		base.WordBreak = v.wordBreak
	}
	if s&visOverflowWrap != 0 {
		base.OverflowWrap = v.overflowWrap
	}
}

func (v visualStyle) marshalText(m map[string]any) {
	s := v.set
	if s&visTextAlign != 0 {
		m["TextAlign"] = v.textAlign
	}
	if s&visTextWrap != 0 {
		m["TextWrap"] = v.textWrap
	}
	if s&visTextOverflow != 0 {
		m["TextOverflow"] = v.textOverflow
	}
	if s&visWhiteSpace != 0 {
		m["WhiteSpace"] = v.whiteSpace
	}
	if s&visWordBreak != 0 {
		m["WordBreak"] = v.wordBreak
	}
	if s&visOverflowWrap != 0 {
		m["OverflowWrap"] = v.overflowWrap
	}
}
