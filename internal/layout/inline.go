package layout

import (
	"slices"
	"sync"
)

var inlineBuilderPool = sync.Pool{
	New: func() any {
		return &InlineItemsBuilder{
			items:       make([]InlineItem, 0, 32),
			parentStack: make([]Node, 0, 8),
		}
	},
}

// AcquireInlineItemsBuilder gets a builder from the pool and initializes it.
func AcquireInlineItemsBuilder(shaper TextShaper, block Node) *InlineItemsBuilder {
	b := inlineBuilderPool.Get().(*InlineItemsBuilder)
	b.shaper = shaper
	b.blockContainer = block
	b.Reset()
	return b
}

// ReleaseInlineItemsBuilder returns a builder to the pool.
func ReleaseInlineItemsBuilder(b *InlineItemsBuilder) {
	b.shaper = nil
	b.blockContainer = nil
	clear(b.items[:cap(b.items)])
	b.items = b.items[:0]
	for i := range b.parentStack {
		b.parentStack[i] = nil
	}
	b.parentStack = b.parentStack[:0]
	inlineBuilderPool.Put(b)
}

// LineBox represents a single horizontal line of positioned inline fragments.
type LineBox struct {
	Size     Size
	Children []FragmentLink
	single   *fragmentWithOneLink
}

type singleTextLine struct {
	line fragmentWithOneLink
	text Fragment
}

var lineBoxPool = sync.Pool{
	New: func() any {
		return &LineBox{
			Children: make([]FragmentLink, 0, 16),
		}
	},
}

// ToFragment returns an immutable line and releases the pooled line box.
func (lb *LineBox) ToFragment() *Fragment {
	var frag *Fragment
	var children []FragmentLink
	if len(lb.Children) == 1 {
		box := lb.single
		if box == nil {
			box = new(fragmentWithOneLink)
		}
		box.links[0] = lb.Children[0]
		frag, children = &box.fragment, box.links[:]
	} else {
		frag = new(Fragment)
		if len(lb.Children) > 0 {
			children = slices.Clone(lb.Children)
		}
	}
	*frag = Fragment{
		IsLineBox: true,
		Size:      lb.Size,
		Children:  children,
	}
	lb.single = nil
	clear(lb.Children)
	lb.Children = lb.Children[:0]
	lineBoxPool.Put(lb)
	return frag
}

func isSpaceCluster(c ShapedCluster) bool {
	if len(c.Bytes) != 1 {
		return false
	}
	b := c.Bytes[0]
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
}

// InlineItemType identifies the role of an item in the inline flow.
type InlineItemType uint8

const (
	// InlineText represents a contiguous run of shaped text.
	InlineText InlineItemType = iota
	// InlineAtomic represents an opaque block element (inline-block).
	InlineAtomic
	// InlineOpenTag marks the start of a styled range.
	InlineOpenTag
	// InlineCloseTag marks the end of a styled range.
	InlineCloseTag
	// InlineBr represents a <br> element that forces a mandatory line break.
	// It contributes zero bytes and zero visual width but terminates the
	// current line immediately, similar to a \n cluster with BreakMandatory.
	InlineBr
	// InlineBrPlaceholder represents a trailing placeholder <br> that forces
	// a line break (so the textarea always has height for an empty last line)
	// but contributes ZERO bytes to the cursor byte-offset model. This maps
	// to the browser model where the placeholder break is not part of the
	// buffer value.
	InlineBrPlaceholder
)

// InlineItem is the atomic unit of the flattened inline representation.
type InlineItem struct {
	Type InlineItemType

	// Text contains the shaped clusters for InlineText items.
	Text           []ShapedCluster
	textShape      any
	ascent, height Unit

	// Node is the layout node that generated this item.
	// For InlineAtomic, this is the element itself.
	// For Tags, this is the element providing the styles.
	Node Node

	// ParentNode is the containing inline element for text items.
	ParentNode Node
}

// InlineItemsBuilder flattens a tree of layout nodes into a 1D array of InlineItems.
type InlineItemsBuilder struct {
	shaper TextShaper
	items  []InlineItem

	// Current state for whitespace collapsing
	lastWasSpace bool

	// Stack of inline parents to associate text with correct styles
	parentStack []Node

	// The block container that established this IFC
	blockContainer Node
}

func NewInlineItemsBuilder(shaper TextShaper, block Node) *InlineItemsBuilder {
	return &InlineItemsBuilder{
		shaper:         shaper,
		blockContainer: block,
		items:          make([]InlineItem, 0, 32),
		parentStack:    make([]Node, 0, 8),
	}
}

type textSource interface {
	Data() string
}

// brElement is implemented by elements that represent a mandatory line break
// (e.g. <br>). The IFC builder emits an InlineBr item for such elements.
type brElement interface {
	IsBr() bool
}

// brPlaceholderElement is implemented by elements that represent a trailing
// placeholder line break. Like brElement it forces a new line so the textarea
// always has height for an empty last line, but it emits NO byte to the cursor
// offset model — matching the browser's <br id="placeholder"> convention.
type brPlaceholderElement interface {
	IsPlaceholderBr() bool
}

func (b *InlineItemsBuilder) currentParent() Node {
	if len(b.parentStack) == 0 {
		return nil
	}
	return b.parentStack[len(b.parentStack)-1]
}

func (b *InlineItemsBuilder) Reset() {
	b.items = b.items[:0]
	b.lastWasSpace = true
	b.parentStack = b.parentStack[:0]
}

func (b *InlineItemsBuilder) Build(root Node) []InlineItem {
	b.Reset()
	b.collect(root)
	return b.items
}

func (b *InlineItemsBuilder) collect(node Node) {
	// If it's a text node, handle it.
	if ts, ok := node.LogicalNode().(textSource); ok {
		b.collectText(ts.Data(), node)
		return
	}

	// If it's a placeholder <br>, emit a zero-byte placeholder break item.
	if br, ok := node.LogicalNode().(brPlaceholderElement); ok && br.IsPlaceholderBr() {
		b.items = append(b.items, InlineItem{Type: InlineBrPlaceholder})
		return
	}

	// If it's a content <br>, emit a mandatory line-break item with a '\n' byte.
	if br, ok := node.LogicalNode().(brElement); ok && br.IsBr() {
		b.items = append(b.items, InlineItem{
			Type:       InlineBr,
			Node:       node,
			ParentNode: b.currentParent(),
		})
		return
	}

	comp := node.LayoutStyle()
	if comp == nil {
		return
	}

	// Determine if it's an atomic inline or a container.
	if comp.Display == DisplayInlineBlock || comp.Display == DisplayInlineFlex {
		b.items = append(b.items, InlineItem{
			Type:       InlineAtomic,
			Node:       node,
			ParentNode: b.currentParent(), // Back to actual inline parent
		})
		b.lastWasSpace = false
		return
	}

	// For DisplayInline, it's a container.
	b.items = append(b.items, InlineItem{
		Type: InlineOpenTag,
		Node: node,
	})
	b.parentStack = append(b.parentStack, node)

	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		b.collect(child)
	}

	b.parentStack = b.parentStack[:len(b.parentStack)-1]
	b.items = append(b.items, InlineItem{
		Type: InlineCloseTag,
		Node: node,
	})
}

func (b *InlineItemsBuilder) collectText(data string, node Node) {
	comp := node.LayoutStyle()
	ws := WhiteSpaceNormal
	if comp != nil {
		ws = comp.WhiteSpace
	}

	run := shapeNode(b.shaper, data, node)
	clusters := run.Clusters
	if len(clusters) == 0 {
		return
	}
	if ws == WhiteSpacePre || ws == WhiteSpacePreWrap {
		b.lastWasSpace = isSpaceCluster(clusters[len(clusters)-1])
	} else {
		var changed bool
		clusters, changed = b.collapseSpaces(clusters)
		if changed {
			run.TextShape = nil
		}
	}
	ascent, height := runMetrics(run)
	b.items = append(b.items, InlineItem{
		Type: InlineText, Node: node, ParentNode: b.currentParent(),
		Text: clusters, textShape: run.TextShape, ascent: ascent, height: height,
	})
}

// collapseSpaces preserves original byte offsets and never mutates shared shaper output.
func (b *InlineItemsBuilder) collapseSpaces(clusters []ShapedCluster) ([]ShapedCluster, bool) {
	changedAdvance := false
	crossItemBreak := b.lastWasSpace && len(b.items) != 0
	copied := false
	for i, cluster := range clusters {
		space := isSpaceCluster(cluster)
		collapse := space && b.lastWasSpace && cluster.Advance != 0
		promote := !space && crossItemBreak && cluster.BreakClass == BreakNone
		if collapse || promote {
			if !copied {
				clusters = slices.Clone(clusters)
				copied = true
			}
			if collapse {
				changedAdvance = true
				clusters[i].Advance = 0
			} else {
				clusters[i].BreakClass = BreakSoft
			}
		}
		if !space {
			crossItemBreak = false
		}
		b.lastWasSpace = space
	}
	return clusters, changedAdvance
}

// suppressLeadingSpaces hides spaces after a wrap without losing cursor offsets.
func suppressLeadingSpaces(comp *Style, clusters []ShapedCluster) []ShapedCluster {
	if comp != nil && comp.WhiteSpace != WhiteSpaceNormal && comp.WhiteSpace != WhiteSpaceNoWrap {
		return clusters
	}
	copied := false
	for i, cluster := range clusters {
		if !isSpaceCluster(cluster) {
			break
		}
		if cluster.Advance == 0 {
			continue
		}
		if !copied {
			clusters = slices.Clone(clusters)
			copied = true
		}
		clusters[i].Advance = 0
	}
	return clusters
}

type lineItem struct {
	node      Node
	parent    Node // To inherit styles for text
	text      []ShapedCluster
	textShape any
	frag      *Fragment
	width     Unit
	height    Unit
	ascent    Unit
	isBr      bool
}

func (item InlineItem) textLine(clusters []ShapedCluster, width Unit) lineItem {
	li := lineItem{node: item.Node, parent: item.ParentNode, text: clusters, width: width, height: item.height, ascent: item.ascent}
	if len(clusters) != 0 && len(clusters) == len(item.Text) && &clusters[0] == &item.Text[0] {
		li.textShape = item.textShape
	}
	return li
}

// LineBreaker packs InlineItems into physical lines.
type LineBreaker struct {
	items         []InlineItem
	width         Unit // Available inline size
	textAlign     TextAlign
	verticalAlign Align
	textOverflow  TextOverflow

	currentIndex int // current item index
	clusterIndex int // current cluster index within InlineText

	hadForcedBreakAtEnd bool
	lineItems           []lineItem
}

var lineBreakerPool = sync.Pool{
	New: func() any {
		return &LineBreaker{
			lineItems: make([]lineItem, 0, 16),
		}
	},
}

func AcquireLineBreaker(items []InlineItem, width Unit, textAlign TextAlign, verticalAlign Align, textOverflow TextOverflow) *LineBreaker {
	l := lineBreakerPool.Get().(*LineBreaker)
	l.items = items
	l.width = width
	l.textAlign = textAlign
	l.verticalAlign = verticalAlign
	l.textOverflow = textOverflow
	l.currentIndex = 0
	l.clusterIndex = 0
	l.hadForcedBreakAtEnd = false
	l.lineItems = l.lineItems[:0]
	return l
}

func ReleaseLineBreaker(l *LineBreaker) {
	l.items = nil
	for i := range l.lineItems {
		l.lineItems[i] = lineItem{}
	}
	l.lineItems = l.lineItems[:0]
	lineBreakerPool.Put(l)
}

func (l *LineBreaker) NextLine(ctx *Context) (*LineBox, bool) {
	if l.currentIndex >= len(l.items) {
		if l.hadForcedBreakAtEnd {
			l.hadForcedBreakAtEnd = false
			line := lineBoxPool.Get().(*LineBox)
			line.Size = Size{Width: 0, Height: ctx.metrics().DefaultLineHeight}
			line.Children = line.Children[:0]
			return line, true
		}
		return nil, false
	}
	defer ctx.Begin("Layout(IFC):NextLine")()

	line := lineBoxPool.Get().(*LineBox)
	line.Size = Size{}
	line.Children = line.Children[:0]
	var currentX Unit

	// Clear the pre-allocated slice from previous run to avoid leaking
	for i := range l.lineItems {
		l.lineItems[i] = lineItem{}
	}
	l.lineItems = l.lineItems[:0]

	for l.currentIndex < len(l.items) {
		item := l.items[l.currentIndex]

		switch item.Type {
		case InlineOpenTag, InlineCloseTag:
			l.currentIndex++
			continue

		case InlineBr:
			// Content <br>: forces an immediate line break and emits a virtual
			// '\n' cluster so cursor.FromTextFragment counts the byte.
			l.lineItems = append(l.lineItems, lineItem{
				text: []ShapedCluster{{
					Bytes:      []byte{'\n'},
					BreakClass: BreakMandatory,
				}},
				isBr: true,
			})
			l.currentIndex++
			goto lineEnded

		case InlineBrPlaceholder:
			// Placeholder <br>: creates exactly one empty trailing line for
			// cursor height without contributing any bytes. It always appears
			// as the last item. Emit the current (empty) line directly via
			// lineEnded; no hadForcedBreakAtEnd is needed.
			l.currentIndex++
			goto lineEnded

		case InlineAtomic:
			childSpace := ConstraintSpace{
				AvailableSize:   Size{Width: l.width, Height: InfiniteBlockSize},
				ContainerSpace:  Size{Width: l.width, Height: InfiniteBlockSize},
				ContainingSpace: Size{Width: l.width, Height: InfiniteBlockSize},
			}
			childAlgo := GetAlgorithm(item.Node)
			frag := childAlgo.Layout(ctx, item.Node, childSpace)
			itemWidth := frag.Size.Width
			itemHeight := frag.Size.Height

			if currentX > 0 && currentX+itemWidth > l.width {
				goto lineEnded
			}

			l.lineItems = append(l.lineItems, lineItem{
				node:   item.Node,
				parent: item.ParentNode,
				frag:   frag,
				width:  itemWidth,
				height: itemHeight,
				ascent: itemHeight,
			})
			currentX += itemWidth
			l.currentIndex++

		case InlineText:
			remainingClusters := item.Text[l.clusterIndex:]

			if currentX == 0 {
				remainingClusters = suppressLeadingSpaces(item.Node.LayoutStyle(), remainingClusters)
			}

			count, tookWidth, forceBreak := l.findFittingClusters(item, remainingClusters, l.width-currentX)

			if count > 0 {
				l.lineItems = append(l.lineItems, item.textLine(remainingClusters[:count], tookWidth))
				currentX += tookWidth
				l.clusterIndex += count

				if l.clusterIndex >= len(item.Text) {
					l.currentIndex++
					l.clusterIndex = 0
				}

				if forceBreak {
					if l.currentIndex >= len(l.items) && l.clusterIndex == 0 {
						l.hadForcedBreakAtEnd = true
					}
					goto lineEnded
				}
			} else {
				if currentX > 0 {
					goto lineEnded
				} else {
					// Even the first cluster doesn't fit in l.width.
					// If OverflowWrap allows it, take one cluster anyway to ensure forward progress.
					ow := OverflowWrapNormal
					if item.Node.LayoutStyle() != nil {
						ow = item.Node.LayoutStyle().OverflowWrap
					}

					if len(remainingClusters) > 0 && (ow == OverflowWrapBreakWord || ow == OverflowWrapAnywhere) {
						cWidth := remainingClusters[0].Advance
						l.lineItems = append(l.lineItems, item.textLine(remainingClusters[:1], cWidth))
						currentX += cWidth
						l.clusterIndex++
						if l.clusterIndex >= len(item.Text) {
							l.currentIndex++
							l.clusterIndex = 0
						}
						goto lineEnded
					}

					// OverflowWrapNormal or no clusters: take everything and overflow.
					var tookWidth Unit
					for _, c := range remainingClusters {
						tookWidth += c.Advance
					}
					l.lineItems = append(l.lineItems, item.textLine(remainingClusters, tookWidth))
					currentX += tookWidth
					l.currentIndex++
					l.clusterIndex = 0
					goto lineEnded
				}
			}
		}
	}

lineEnded:
	// Apply text-overflow ellipsis if the line overflows and ellipsis is enabled.
	if l.textOverflow == TextOverflowEllipsis && currentX > l.width && l.width > 0 {
		last := l.lineItems[len(l.lineItems)-1]
		run := shapeNode(ctx.shaper(), "…", last.node)
		ellipsis := run.Clusters
		ellipsisWidth := runWidth(ellipsis)
		ascent, height := runMetrics(run)
		targetWidth := l.width - ellipsisWidth
		var accumulatedWidth Unit
		truncatedIdx := -1
		var truncatedText []ShapedCluster
		var truncatedWidth Unit

		for i, li := range l.lineItems {
			if accumulatedWidth+li.width <= targetWidth {
				accumulatedWidth += li.width
			} else {
				truncatedIdx = i
				if li.text != nil {
					var itemClusters []ShapedCluster
					var itemWidth Unit
					for _, c := range li.text {
						if accumulatedWidth+itemWidth+c.Advance <= targetWidth {
							itemClusters = append(itemClusters, c)
							itemWidth += c.Advance
						} else {
							break
						}
					}
					truncatedText = itemClusters
					truncatedWidth = itemWidth
				}
				break
			}
		}

		if truncatedIdx >= 0 {
			// Truncate at the target item and discard subsequent items.
			clear(l.lineItems[truncatedIdx+1:])
			l.lineItems = l.lineItems[:truncatedIdx+1]

			li := &l.lineItems[truncatedIdx]
			if li.text != nil {
				li.textShape = nil
				li.text = truncatedText
				li.width = truncatedWidth
			} else {
				// Discard atomic item if it doesn't fit
				l.lineItems = l.lineItems[:truncatedIdx]
			}

			l.lineItems = append(l.lineItems, lineItem{node: last.node, parent: last.parent, text: ellipsis, width: ellipsisWidth, ascent: ascent, height: height})
		}

		// Recompute line width
		currentX = 0
		for _, li := range l.lineItems {
			currentX += li.width
		}
	}

	var lineAscent, lineDescent Unit
	for _, li := range l.lineItems {
		lineAscent = max(lineAscent, li.ascent)
		lineDescent = max(lineDescent, li.height-li.ascent)
	}
	lineHeight := lineAscent + lineDescent
	if lineHeight == 0 {
		lineHeight = ctx.metrics().DefaultLineHeight
	}
	line.Size = Size{Width: currentX, Height: lineHeight}

	// Horizontal Alignment (text-align)
	var startX Unit
	remainingSpace := l.width - currentX
	switch l.textAlign {
	case TextAlignRight:
		startX = remainingSpace
	case TextAlignCenter:
		startX = remainingSpace / 2
	default:
		startX = 0
	}

	offsetX := startX
	for _, li := range l.lineItems {
		var frag *Fragment
		if li.frag != nil {
			frag = li.frag
		} else {
			styleNode := li.parent
			if styleNode == nil {
				styleNode = li.node
			}
			if len(l.lineItems) == 1 {
				packed := new(singleTextLine)
				line.single = &packed.line
				frag = &packed.text
			} else {
				frag = new(Fragment)
			}
			*frag = Fragment{
				Size:       Size{Width: li.width, Height: li.height},
				Node:       li.node,
				Text:       li.text,
				TextShape:  ctx.shapeFragment(li.text, styleNode, li.textShape),
				ParentNode: li.parent,
			}
		}

		// Vertical Alignment (vertical-align)
		// We use the container's verticalAlign unless the item has AlignSelf.
		var offsetY Unit
		if !li.isBr {
			itemAlign := l.verticalAlign

			// Check the item itself, then its parent inline (for text fragments)
			if li.node != nil && li.node.LayoutStyle() != nil && li.node.LayoutStyle().AlignSelf != AlignAuto {
				itemAlign = li.node.LayoutStyle().AlignSelf
			} else if li.parent != nil && li.parent.LayoutStyle() != nil && li.parent.LayoutStyle().AlignSelf != AlignAuto {
				itemAlign = li.parent.LayoutStyle().AlignSelf
			}

			switch itemAlign {
			case AlignCenter, AlignStretch:
				offsetY = (lineHeight - li.height) / 2
			case AlignEnd:
				offsetY = lineHeight - li.height
			default:
				offsetY = lineAscent - li.ascent
			}
		}

		line.Children = append(line.Children, FragmentLink{
			Offset:   Point{X: offsetX, Y: offsetY},
			Fragment: frag,
		})
		offsetX += li.width
	}

	return line, true
}

func (l *LineBreaker) findFittingClusters(item InlineItem, clusters []ShapedCluster, availableWidth Unit) (count int, width Unit, forceBreak bool) {
	comp := item.Node.LayoutStyle()
	ws := WhiteSpaceNormal
	if comp != nil {
		ws = comp.WhiteSpace
	}

	canWrap := ws == WhiteSpaceNormal || ws == WhiteSpacePreWrap

	var currentWidth Unit
	lastBreakOp := -1
	var lastBreakWidth Unit

	if canWrap {
		for i, c := range clusters {
			if c.BreakClass == BreakSoft || c.BreakClass == BreakAnywhere {
				lastBreakOp = i
				lastBreakWidth = currentWidth
			}

			if currentWidth+c.Advance > availableWidth {
				if lastBreakOp > 0 || (lastBreakOp == 0 && availableWidth < l.width) {
					return lastBreakOp, lastBreakWidth, false
				}

				// No break opportunity found, check OverflowWrap.
				ow := OverflowWrapNormal
				if comp != nil {
					ow = comp.OverflowWrap
				}

				if ow == OverflowWrapBreakWord || ow == OverflowWrapAnywhere {
					// Emergency break: if we've already taken some clusters, break here.
					if i > 0 {
						return i, currentWidth, false
					}

					// Even the first cluster doesn't fit in availableWidth.
					// If we are at the START of the line, we MUST take one cluster
					// to make progress.
					if availableWidth >= l.width {
						return 1, c.Advance, false
					}

					// Not at start of line: return 0 to trigger line-end and retry
					// at start of next line.
					return 0, 0, false
				}

				// OverflowWrapNormal: never emergency-break. Continue until next
				// break opportunity (mandatory or end of run).
			}

			currentWidth += c.Advance

			if c.BreakClass == BreakMandatory {
				return i + 1, currentWidth, true
			}
		}
	} else {
		for i, c := range clusters {
			currentWidth += c.Advance

			if c.BreakClass == BreakMandatory {
				return i + 1, currentWidth, true
			}
		}
	}

	return len(clusters), currentWidth, false
}

func ComputeInlineMinMaxSizes(ctx *Context, items []InlineItem) MinMaxSizes {
	var result MinMaxSizes
	var currentLineMax Unit

	for _, item := range items {
		switch item.Type {
		case InlineText:
			comp := item.Node.LayoutStyle()
			ws := WhiteSpaceNormal
			if comp != nil {
				ws = comp.WhiteSpace
			}
			canWrap := ws == WhiteSpaceNormal || ws == WhiteSpacePreWrap

			// For max-content, we just sum everything up (ignoring soft wraps).
			// For min-content, we find the longest unbreakable run.
			var unbreakableRun Unit
			if canWrap {
				if comp != nil && comp.OverflowWrap == OverflowWrapAnywhere {
					var maxAdvance Unit
					for _, c := range item.Text {
						maxAdvance = max(maxAdvance, c.Advance)
						if c.BreakClass != BreakMandatory {
							currentLineMax += c.Advance
						} else {
							result.Max = max(result.Max, currentLineMax)
							currentLineMax = 0
						}
					}
					result.Min = max(result.Min, maxAdvance)
				} else {
					for _, c := range item.Text {
						if c.BreakClass == BreakSoft || c.BreakClass == BreakMandatory || c.BreakClass == BreakAnywhere {
							result.Min = max(result.Min, unbreakableRun)
							unbreakableRun = 0
						}
						if c.BreakClass != BreakMandatory {
							unbreakableRun += c.Advance
							currentLineMax += c.Advance
						} else {
							result.Max = max(result.Max, currentLineMax)
							currentLineMax = 0
						}
					}
					result.Min = max(result.Min, unbreakableRun)
				}
			} else {
				for _, c := range item.Text {
					if c.BreakClass != BreakMandatory {
						unbreakableRun += c.Advance
						currentLineMax += c.Advance
					} else {
						result.Max = max(result.Max, currentLineMax)
						currentLineMax = 0
						result.Min = max(result.Min, unbreakableRun)
						unbreakableRun = 0
					}
				}
				result.Min = max(result.Min, unbreakableRun)
			}

		case InlineAtomic:
			// Call intrinsic helper on the atomic node.
			childMinMax := IntrinsicMinMaxSizes(ctx, item.Node)
			result.Min = max(result.Min, childMinMax.Min)
			currentLineMax += childMinMax.Max

		case InlineBr:
			// <br> forces a mandatory break: end the current line.
			result.Max = max(result.Max, currentLineMax)
			currentLineMax = 0

		case InlineBrPlaceholder:
			// Placeholder <br>: same line-reset as a content br for sizing
			// purposes, but contributes no bytes.
			result.Max = max(result.Max, currentLineMax)
			currentLineMax = 0
		}
	}

	result.Max = max(result.Max, currentLineMax)
	return result
}
