package layout

import "math"

// Display specifies how a node participates in its parent's layout and how its
// children are laid out. The TUI adapter relies on these values matching its
// computed display modes when it projects them into layout.
type Display uint8

const (
	DisplayBlock Display = iota
	DisplayFlex
	DisplayInline
	DisplayInlineBlock
	DisplayInlineFlex
	DisplayNone
	DisplayListItem
	DisplayTable
	DisplayGrid
	DisplayTableHeaderGroup
	DisplayTableRowGroup
	DisplayTableFooterGroup
	DisplayTableRow
	DisplayTableCell
)

// FlexDirection selects the main axis and the direction in which items are placed.
type FlexDirection uint8

const (
	FlexRow FlexDirection = iota
	FlexColumn
	FlexRowReverse
	FlexColumnReverse
)

// FlexWrap controls whether items can form additional flex lines.
type FlexWrap uint8

const (
	FlexNoWrap FlexWrap = iota
	FlexWrapOn
)

// Justify distributes free space along the main axis.
type Justify uint8

const (
	JustifyStart Justify = iota
	JustifyEnd
	JustifyCenter
	JustifyBetween
	JustifyAround
	JustifyEvenly
)

// Align controls item and line alignment. AlignAuto on an item defers to
// the container's AlignItems setting.
type Align uint8

const (
	AlignAuto Align = iota
	AlignStart
	AlignEnd
	AlignCenter
	AlignStretch
	AlignBaseline
)

// TextAlign positions inline content within a line that has space left over.
type TextAlign uint8

const (
	TextAlignLeft TextAlign = iota
	TextAlignCenter
	TextAlignRight
)

// TextWrap selects word wrapping, character wrapping, or no soft wrapping.
type TextWrap uint8

const (
	TextWrapWord TextWrap = iota
	TextWrapChar
	TextWrapNone
)

// TextOverflow selects how to indicate text that does not fit on a line.
type TextOverflow uint8

const (
	TextOverflowClip TextOverflow = iota
	TextOverflowEllipsis
)

// WhiteSpace controls whether whitespace is preserved and whether lines may wrap.
type WhiteSpace uint8

const (
	WhiteSpaceNormal WhiteSpace = iota
	WhiteSpacePre
	WhiteSpacePreWrap
	WhiteSpaceNoWrap
)

// WordBreak controls which boundaries within a word are eligible for a line break.
type WordBreak uint8

const (
	WordBreakNormal WordBreak = iota
	WordBreakBreakAll
	WordBreakKeepAll
)

// OverflowWrap controls fallback breaks when an otherwise unbreakable run is too wide.
type OverflowWrap uint8

const (
	OverflowWrapNormal OverflowWrap = iota
	OverflowWrapAnywhere
	OverflowWrapBreakWord
)

// Overflow describes how a box handles content outside its bounds on one axis.
type Overflow uint8

const (
	OverflowVisible Overflow = iota
	OverflowHidden
	OverflowScroll
	OverflowClip
	OverflowAuto
)

// ListStyleType selects the marker generated for a list item.
type ListStyleType uint8

const (
	ListStyleInherit ListStyleType = iota
	ListStyleNone
	ListStyleDisc
	ListStyleCircle
	ListStyleSquare
	ListStyleDecimal
)

// BorderCollapseMode controls whether table and cell borders are separated or collapsed.
type BorderCollapseMode uint8

const (
	// BorderSeparate draws each cell's borders independently (CSS default).
	BorderSeparate BorderCollapseMode = iota
	// BorderCollapse collapses touching table, row, and cell borders into shared seams.
	BorderCollapse
)

// Visibility selects whether a box paints itself and is eligible for focus
// and hit testing. Hidden boxes keep their layout geometry.
type Visibility uint8

const (
	// VisibilityVisible paints the box and keeps it focusable and hittable.
	VisibilityVisible Visibility = iota
	// VisibilityHidden skips the box's own paint, focus and hit testing.
	VisibilityHidden
)

// PointerEvents selects whether a box is a pointer hit-test target.
type PointerEvents uint8

const (
	// PointerEventsAuto lets the box be hit.
	PointerEventsAuto PointerEvents = iota
	// PointerEventsNone skips the box as a hit target; descendants are still
	// visited.
	PointerEventsNone
)

// UserSelect selects whether a box's text can be selected by the user.
type UserSelect uint8

const (
	// UserSelectAuto defers to the nearest ancestor with a non-auto value.
	UserSelectAuto UserSelect = iota
	// UserSelectNone makes the box's text unselectable.
	UserSelectNone
	// UserSelectText makes the box's text selectable.
	UserSelectText
	// UserSelectAll selects the whole box on a click inside it.
	UserSelectAll
)

// PositionArea selects where an overlay sits relative to its anchor. The zero
// value, PositionAreaAuto, leaves placement to the overlay's own Placement.
type PositionArea uint8

const (
	// PositionAreaAuto applies no anchor-relative area.
	PositionAreaAuto PositionArea = iota
	PositionAreaTopStart
	PositionAreaTopCenter
	PositionAreaTopEnd
	PositionAreaBottomStart
	PositionAreaBottomCenter
	PositionAreaBottomEnd
	PositionAreaLeftStart
	PositionAreaLeftCenter
	PositionAreaLeftEnd
	PositionAreaRightStart
	PositionAreaRightCenter
	PositionAreaRightEnd
	PositionAreaCenter
)

// AnchorFallback is one position-try step tried when the preferred area does
// not fit inside the available space.
type AnchorFallback uint8

const (
	// AnchorFallbackNone is a no-op step.
	AnchorFallbackNone AnchorFallback = iota
	// AnchorFallbackFlipBlock mirrors the area across the block (vertical) axis.
	AnchorFallbackFlipBlock
	// AnchorFallbackFlipInline mirrors the area across the inline (horizontal) axis.
	AnchorFallbackFlipInline
	// AnchorFallbackFlipStart swaps the block and inline axes.
	AnchorFallbackFlipStart
)

// MaxAnchorFallbacks is the number of fallback steps an AnchorPosition keeps;
// extra steps are dropped so the type stays allocation free.
const MaxAnchorFallbacks = 4

// AnchorPosition is the CSS anchor-positioning request of an overlay. Its
// up to MaxAnchorFallbacks 2-bit fallback steps pack into one byte so the
// struct fits in 3 bytes of existing layout.Style tail padding.
type AnchorPosition struct {
	Area          PositionArea
	fallbacks     uint8
	FallbackCount uint8
}

// NewAnchorPosition builds an AnchorPosition, keeping at most
// MaxAnchorFallbacks fallback steps.
func NewAnchorPosition(area PositionArea, fallbacks ...AnchorFallback) AnchorPosition {
	p := AnchorPosition{Area: area}
	n := min(len(fallbacks), MaxAnchorFallbacks)
	p.FallbackCount = uint8(n)
	for i := range n {
		p.fallbacks |= (uint8(fallbacks[i]) & 0x3) << (uint(i) * 2)
	}

	return p
}

// FallbackAt returns the i-th fallback step, or AnchorFallbackNone if out of range.
func (p AnchorPosition) FallbackAt(i int) AnchorFallback {
	if i < 0 || i >= int(p.FallbackCount) || i >= MaxAnchorFallbacks {
		return AnchorFallbackNone
	}

	return AnchorFallback((p.fallbacks >> (uint(i) * 2)) & 0x3)
}

// BorderPrecedence holds per-edge border style tie-break ranks for CSS border-collapse
// conflict resolution (0=none, 1=dotted, 2=dashed, 3=solid/single/rounded, 4=thick,
// 5=double, 255=hidden).
type BorderPrecedence struct {
	Top, Right, Bottom, Left uint8
}

// DimensionKind identifies the sizing rule carried by a Dimension.
type DimensionKind uint8

const (
	KindAuto DimensionKind = iota
	KindLength
	KindPercent
	KindContent
	KindFr
	KindMaxContent
)

// Dimension describes a size before it is resolved against the available space
// or measured content. Its zero value is Auto().
type Dimension struct {
	raw  uint32 // Unit bits for KindLength, float32 bits for KindPercent/KindFr
	kind DimensionKind
}

// Kind identifies which value, if any, the dimension carries.
func (d Dimension) Kind() DimensionKind { return d.kind }

// LengthValue returns the fixed length of a KindLength dimension in layout units.
func (d Dimension) LengthValue() Unit {
	if d.kind != KindLength {
		return 0
	}
	return Unit(d.raw)
}

// PercentValue returns the percentage of a KindPercent dimension (50 means half).
func (d Dimension) PercentValue() float32 {
	if d.kind != KindPercent {
		return 0
	}
	return math.Float32frombits(d.raw)
}

// FrValue returns the share of free space requested by a KindFr grid track.
func (d Dimension) FrValue() float32 {
	if d.kind != KindFr {
		return 0
	}
	return math.Float32frombits(d.raw)
}

// Length specifies a fixed number of layout units.
func Length(u Unit) Dimension { return Dimension{kind: KindLength, raw: uint32(u)} }

// Percent specifies a percentage of the reference size for the property.
func Percent(p float32) Dimension {
	if p == 0 {
		p = 0
	}
	return Dimension{kind: KindPercent, raw: math.Float32bits(p)}
}

// Fr specifies a grid track's weight when sharing the remaining space.
func Fr(f float32) Dimension {
	if f == 0 {
		f = 0
	}
	return Dimension{kind: KindFr, raw: math.Float32bits(f)}
}

// Auto leaves the size to the layout algorithm.
func Auto() Dimension { return Dimension{} }

// Content requests content-based sizing rather than a definite length.
func Content() Dimension { return Dimension{kind: KindContent} }

// MaxContent requests the intrinsic size without soft line breaks.
func MaxContent() Dimension { return Dimension{kind: KindMaxContent} }

// Gap gives the spacing between adjacent rows and columns in layout units.
type Gap struct{ Row, Column Unit }

// FlexItem describes a flex child's starting main size and how it grows or shrinks.
type FlexItem struct {
	Grow, Shrink int
	Basis        Dimension
}

// GridTrackSize describes the size of a grid row or column.
type GridTrackSize = Dimension

// GridPlacement positions an item on one grid axis using one-based grid lines.
// Span is a number of tracks, not a line number.
type GridPlacement struct{ Span, Start, End int }

// Style holds the computed properties layout needs to size and position a node.
// Ports supply these values after the style cascade; paint-only properties do
// not belong here. Percentages and intrinsic sizes are resolved during layout.
type Style struct {
	Display                              Display
	ListStyleType                        ListStyleType
	FlexDirection                        FlexDirection
	FlexWrap                             FlexWrap
	JustifyContent                       Justify
	AlignItems                           Align
	AlignContent                         Align
	AlignSelf                            Align
	Gap                                  Gap
	Flex                                 FlexItem
	Order                                int
	GridTemplateColumns                  []GridTrackSize
	GridTemplateRows                     []GridTrackSize
	GridColumnGap                        Unit
	GridRowGap                           Unit
	GridColumn                           GridPlacement
	GridRow                              GridPlacement
	Width                                Dimension
	Height                               Dimension
	MinWidth                             Dimension
	MaxWidth                             Dimension
	MinHeight                            Dimension
	MaxHeight                            Dimension
	Padding                              Edges
	Margin                               Edges
	TextAlign                            TextAlign
	TextWrap                             TextWrap
	TextOverflow                         TextOverflow
	WhiteSpace                           WhiteSpace
	WordBreak                            WordBreak
	OverflowWrap                         OverflowWrap
	OverflowX                            Overflow
	OverflowY                            Overflow
	BorderWidth                          Edges
	ScrollbarWidth, ScrollbarHeight      Unit
	BorderCollapse                       BorderCollapseMode
	BorderPrecedence                     BorderPrecedence
	ReserveScrollbarX, ReserveScrollbarY bool
	AutoScrollbarX, AutoScrollbarY       bool
	Visibility                           Visibility
	PointerEvents                        PointerEvents
	UserSelect                           UserSelect
	Anchor                               AnchorPosition
}

// DefaultStyle returns the layout defaults, including stretch alignment and a
// flex shrink factor of one. A zero Style does not supply these defaults.
func DefaultStyle() Style {
	return Style{AlignItems: AlignStretch, AlignContent: AlignStretch, Flex: FlexItem{Shrink: 1}, MaxWidth: Content(), MaxHeight: Content()}
}

// IsScrollable reports whether the overflow mode permits scrolling, regardless
// of whether the content is currently large enough to overflow.
func (o Overflow) IsScrollable() bool { return o == OverflowAuto || o == OverflowScroll }

// anonymousStyle gives a generated box its parent's formatting without counting
// the parent's margin, padding, or border a second time.
func anonymousStyle(parent Node, display Display, width Dimension) Style {
	s := *parent.LayoutStyle()
	s.Display = display
	s.Margin, s.Padding, s.BorderWidth = Edges{}, Edges{}, Edges{}
	s.BorderPrecedence = BorderPrecedence{}
	s.Width, s.Height = width, Auto()
	return s
}
