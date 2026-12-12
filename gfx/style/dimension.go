package style

// Display determines how an element participates in layout and lays out its contents.
type Display uint8

const (
	DisplayBlock            Display = iota // Block-level box.
	DisplayFlex                            // Block-level flex container.
	DisplayInline                          // Content flows within a line.
	DisplayInlineBlock                     // Block box placed as a single inline item.
	DisplayInlineFlex                      // Flex container placed as a single inline item.
	DisplayNone                            // Omitted from layout.
	DisplayListItem                        // List item with an optional marker.
	DisplayTable                           // Table container.
	DisplayGrid                            // Grid container.
	DisplayTableHeaderGroup                // Group of table header rows.
	DisplayTableRowGroup                   // Group of table body rows.
	DisplayTableFooterGroup                // Group of table footer rows.
	DisplayTableRow                        // Row of table cells.
	DisplayTableCell                       // Cell within a table row.
)

// FlexDirection selects the main axis and the direction in which items are placed.
type FlexDirection uint8

const (
	FlexRow           FlexDirection = iota // Horizontal, left to right.
	FlexColumn                             // Vertical, top to bottom.
	FlexRowReverse                         // Horizontal, right to left.
	FlexColumnReverse                      // Vertical, bottom to top.
)

// FlexWrap controls whether items can form additional flex lines.
type FlexWrap uint8

const (
	FlexNoWrap FlexWrap = iota // Keep all items on one line.
	FlexWrapOn                 // Allow items to form multiple lines.
)

// Justify distributes free space along the main axis.
type Justify uint8

const (
	JustifyStart   Justify = iota // Pack items at the start.
	JustifyEnd                    // Pack items at the end.
	JustifyCenter                 // Center items as a group.
	JustifyBetween                // Divide free space between items only.
	JustifyAround                 // Add half as much free space at each end as between items.
	JustifyEvenly                 // Add equal free space between items and at both ends.
)

// Align controls item and line alignment.
type Align uint8

const (
	AlignAuto     Align = iota // As AlignSelf, use the container's AlignItems value.
	AlignStart                 // Align at the start.
	AlignEnd                   // Align at the end.
	AlignCenter                // Center in the available space.
	AlignStretch               // Expand to fill the available space.
	AlignBaseline              // Align by text baseline.
)

// TextAlign positions inline content within a line that has space left over.
type TextAlign uint8

const (
	TextAlignLeft   TextAlign = iota // Align to the left edge.
	TextAlignCenter                  // Center on the line.
	TextAlignRight                   // Align to the right edge.
)

// TextWrap describes a requested soft-wrapping mode. GFX layout currently
// uses WhiteSpace and OverflowWrap instead of this setting.
type TextWrap uint8

const (
	TextWrapWord TextWrap = iota // Wrap at word boundaries.
	TextWrapChar                 // Wrap at character boundaries.
	TextWrapNone                 // Do not add soft line breaks.
)

// TextOverflow selects how to indicate text that does not fit on a line.
type TextOverflow uint8

const (
	TextOverflowClip     TextOverflow = iota // No overflow marker.
	TextOverflowEllipsis                     // Mark truncated text with an ellipsis.
)

// WhiteSpace controls whether whitespace is preserved and whether lines may wrap.
type WhiteSpace uint8

const (
	WhiteSpaceNormal  WhiteSpace = iota // Collapse whitespace and allow wrapping.
	WhiteSpacePre                       // Preserve whitespace without soft wrapping.
	WhiteSpacePreWrap                   // Preserve whitespace and allow wrapping.
	WhiteSpaceNoWrap                    // Collapse whitespace without soft wrapping.
)

// WordBreak describes which boundaries within a word are eligible for a line break.
// GFX layout does not currently apply this setting.
type WordBreak uint8

const (
	WordBreakNormal   WordBreak = iota // Use standard break opportunities.
	WordBreakBreakAll                  // Allow breaks within words.
	WordBreakKeepAll                   // Suppress breaks within CJK text that normally allows them.
)

// OverflowWrap controls fallback breaks when an otherwise unbreakable run is too wide.
type OverflowWrap uint8

const (
	OverflowWrapNormal    OverflowWrap = iota // Use only normal break opportunities.
	OverflowWrapAnywhere                      // Allow fallback breaks and count them in minimum intrinsic sizing.
	OverflowWrapBreakWord                     // Allow fallback breaks only when laying out lines, not in intrinsic sizing.
)

// BackgroundClip selects the box painted by the background color.
type BackgroundClip uint8

const (
	// BackgroundClipBorderBox extends the background under the border.
	BackgroundClipBorderBox BackgroundClip = iota
	// BackgroundClipPaddingBox excludes the border.
	BackgroundClipPaddingBox
	// BackgroundClipContentBox excludes the border and padding.
	BackgroundClipContentBox
)

// String returns the CSS background-clip keyword.
func (c BackgroundClip) String() string {
	switch c {
	case BackgroundClipPaddingBox:
		return "padding-box"
	case BackgroundClipContentBox:
		return "content-box"
	default:
		return "border-box"
	}
}

// Overflow describes how a box handles content outside its bounds on one axis.
type Overflow uint8

const (
	OverflowVisible Overflow = iota // Let content extend beyond the box.
	OverflowHidden                  // Clip overflow without enabling scrolling.
	OverflowScroll                  // Enable scrolling and reserve space for an enabled scrollbar.
	OverflowClip                    // Clip overflow without enabling scrolling.
	OverflowAuto                    // Enable scrolling when content overflows.
)

// ListStyleType selects the marker generated for a list item.
type ListStyleType uint8

const (
	ListStyleInherit ListStyleType = iota // Default marker, rendered as a filled circle.
	ListStyleNone                         // No marker.
	ListStyleDisc                         // Filled circle.
	ListStyleCircle                       // Hollow circle.
	ListStyleSquare                       // Filled square.
	ListStyleDecimal                      // Decimal item number.
)

// DimensionKind identifies the sizing rule carried by a Dimension.
type DimensionKind uint8

const (
	KindAuto       DimensionKind = iota // Size chosen by layout.
	KindPx                              // Fixed length in pixels.
	KindPercent                         // Percentage of a reference size.
	KindContent                         // Content-based size.
	KindFr                              // Relative share of remaining grid space.
	KindMaxContent                      // Intrinsic size without soft line breaks.
)

// Dimension is a sizing rule that layout resolves to a length.
// Its zero value is equivalent to Auto().
type Dimension struct {
	kind  DimensionKind
	value float32
}

// Kind identifies the rule and how to interpret the stored value, if any.
func (d Dimension) Kind() DimensionKind {
	return d.kind
}

// PxValue returns the fixed length in pixels for a KindPx dimension.
// Check Kind before interpreting the value.
func (d Dimension) PxValue() float32 {
	return d.value
}

// PercentValue returns the percentage for a KindPercent dimension (50 means half).
// Check Kind before interpreting the value.
func (d Dimension) PercentValue() float32 {
	return d.value
}

// FrValue returns the grid track weight for a KindFr dimension.
// Check Kind before interpreting the value.
func (d Dimension) FrValue() float32 {
	return d.value
}

// Px specifies a fixed length in pixels.
func Px(v float32) Dimension {
	return Dimension{KindPx, v}
}

// Pct specifies a percentage of the property's reference size (50 means half).
func Pct(v float32) Dimension {
	return Dimension{KindPercent, v}
}

// Fr specifies a grid track's weight when sharing remaining space.
func Fr(v float32) Dimension {
	return Dimension{KindFr, v}
}

var (
	// Auto leaves the size to the layout algorithm.
	Auto = Dimension{}

	// Content requests content-based sizing rather than a fixed length.
	Content = Dimension{kind: KindContent}

	// MaxContent requests the intrinsic size without soft line breaks.
	MaxContent = Dimension{kind: KindMaxContent}
)

// FlexItem controls how a flex item is sized along the main axis.
type FlexItem struct {
	Grow, Shrink float32   // Factors for distributing extra space or absorbing a deficit, respectively.
	Basis        Dimension // Starting size before growing or shrinking.
}

// GridPlacement places an item on one grid axis.
type GridPlacement struct {
	// Span counts tracks and defaults to one if nonpositive. Start and End
	// are one-based grid lines; zero leaves a line unspecified. When both lines
	// are set, they determine the span.
	Span, Start, End int32
}

// GridTrackSize describes the size of a grid row or column.
type GridTrackSize = Dimension

// Repeat generates a slice of GridTrackSize by repeating sizes count times.
func Repeat(count int, sizes ...GridTrackSize) []GridTrackSize {
	if count <= 0 || len(sizes) == 0 {
		return nil
	}
	result := make([]GridTrackSize, 0, count*len(sizes))
	for range count {
		result = append(result, sizes...)
	}
	return result
}

// Span creates a GridPlacement that spans n tracks.
func Span(n int) GridPlacement {
	return GridPlacement{Span: int32(n)}
}

// GridLine creates a GridPlacement anchored at the 1-based track line start.
func GridLine(start int) GridPlacement {
	return GridPlacement{Start: int32(start)}
}

// GridArea creates a GridPlacement spanning from 1-based line start to end.
func GridArea(start, end int) GridPlacement {
	return GridPlacement{Start: int32(start), End: int32(end)}
}

// CursorShape selects the mouse pointer shown over an element.
type CursorShape uint8

const (
	CursorDefault    CursorShape = iota // Default arrow.
	CursorPointer                       // Pointing hand.
	CursorText                          // Text selection I-beam.
	CursorNotAllowed                    // Indicates an unavailable action.
	CursorGrab                          // Open hand for a draggable item.
	CursorResizeEW                      // Horizontal resize.
	CursorResizeNS                      // Vertical resize.
)

// BorderCollapseMode controls whether table and cell borders are separated or collapsed.
type BorderCollapseMode uint8

const (
	// BorderSeparate draws each cell's borders independently (CSS default).
	BorderSeparate BorderCollapseMode = iota
	// BorderCollapse collapses touching table, row, and cell borders into shared seams.
	BorderCollapse
)
