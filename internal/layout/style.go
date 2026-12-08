package layout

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
	kind   DimensionKind
	length Unit
	factor float32
}

// Kind identifies which value, if any, the dimension carries.
func (d Dimension) Kind() DimensionKind { return d.kind }

// LengthValue returns the fixed length of a KindLength dimension in layout units.
func (d Dimension) LengthValue() Unit { return d.length }

// PercentValue returns the percentage of a KindPercent dimension (50 means half).
func (d Dimension) PercentValue() float32 { return d.factor }

// FrValue returns the share of free space requested by a KindFr grid track.
func (d Dimension) FrValue() float32 { return d.factor }

// Length specifies a fixed number of layout units.
func Length(u Unit) Dimension { return Dimension{kind: KindLength, length: u} }

// Percent specifies a percentage of the reference size for the property.
func Percent(p float32) Dimension { return Dimension{kind: KindPercent, factor: p} }

// Fr specifies a grid track's weight when sharing the remaining space.
func Fr(f float32) Dimension { return Dimension{kind: KindFr, factor: f} }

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
	ReserveScrollbarX, ReserveScrollbarY bool
	AutoScrollbarX, AutoScrollbarY       bool
	ScrollbarWidth, ScrollbarHeight      Unit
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
	s.Width, s.Height = width, Auto()
	return s
}
