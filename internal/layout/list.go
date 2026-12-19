package layout

import (
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
)

// StyleSource supplies sibling styles from the current pipeline.
type StyleSource interface {
	GetLayoutStyle(dom.Node) *Style
}

var decimalMarkerCache [101]string

func init() {
	for i := 1; i <= 100; i++ {
		decimalMarkerCache[i] = fmt.Sprintf("%d. ", i)
	}
}

// ListAlgorithm implements the layout for list items with markers.
// It formats the list item as a two-column row: Column 1 is the marker,
// and Column 2 contains the children laid out using Block layout rules.
type ListAlgorithm struct{}

func (a *ListAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	// 1. Cache Check
	if cached := ctx.cachedLayout(node, space); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(List)")()

	comp := node.LayoutStyle()
	border := comp.BorderWidth
	padding := comp.Padding

	// 2. Resolve inline size
	var minMax MinMaxSizes
	if !space.IsFixedInlineSize {
		minMax = a.ComputeMinMaxSizes(ctx, node)
	}

	var resolvedInlineSize Unit
	if space.IsFixedInlineSize {
		resolvedInlineSize = space.AvailableSize.Width
	} else {
		switch comp.Width.Kind() {
		case KindPercent:
			resolvedInlineSize = space.ContainerSpace.Width.Percent(comp.Width.PercentValue())
		case KindLength:
			resolvedInlineSize = comp.Width.LengthValue()
		case KindAuto:
			resolvedInlineSize = space.AvailableSize.Width
		case KindContent:
			resolvedInlineSize = min(minMax.Max, space.AvailableSize.Width)
		default:
			resolvedInlineSize = space.AvailableSize.Width
		}
	}

	builder := AcquireBoxFragmentBuilder(node, space)
	builder.SetInlineSize(resolvedInlineSize)

	parentDecorX := border.Left + border.Right + padding.Left + padding.Right
	parentDecorY := border.Top + border.Bottom + padding.Top + padding.Bottom
	contentWidth := max(0, resolvedInlineSize-parentDecorX)

	// 3. Synthesize Marker
	markerText := a.getMarkerText(ctx, node)
	var markerFrag *Fragment
	var markerWidth Unit
	if markerText != "" {
		// Use shaper to create marker fragment
		run, width := shapeMarker(ctx, node, markerText)
		_, height := runMetrics(run)
		markerFrag = &Fragment{
			Size: Size{
				Width:  width,
				Height: height,
			},
			Text:       run.Clusters,
			TextShape:  ctx.shapeFragment(run.Clusters, node, run.TextShape),
			ParentNode: node,
		}
		markerWidth = markerFrag.Size.Width
	}

	// 4. Layout Children (Block Layout in Column 2)
	insetX := border.Left + padding.Left
	column2X := insetX + markerWidth
	column2Width := max(0, contentWidth-markerWidth)

	if markerFrag != nil {
		builder.AddChild(markerFrag, Point{X: insetX, Y: border.Top + padding.Top})
	}

	// Mimic BlockAlgorithm's child iteration but constrained to Column 2
	var inlineBuilder *InlineItemsBuilder
	defer func() {
		if inlineBuilder != nil {
			ReleaseInlineItemsBuilder(inlineBuilder)
		}
	}()
	var bufferedInlines []Node
	if ctx != nil {
		bufferedInlines = ctx.InlineBuffer[:0]
	}

	processInlines := func() {
		if len(bufferedInlines) == 0 {
			return
		}
		if inlineBuilder == nil {
			inlineBuilder = AcquireInlineItemsBuilder(ctx.shaper(), node)
		}
		inlineBuilder.Reset()
		for _, child := range bufferedInlines {
			inlineBuilder.collect(child)
		}
		bufferedInlines = bufferedInlines[:0]
		if ctx != nil {
			ctx.InlineBuffer = bufferedInlines
		}

		items := inlineBuilder.items
		breaker := AcquireLineBreaker(items, column2Width, comp.TextAlign, comp.AlignItems, comp.TextOverflow)
		for {
			line, ok := breaker.NextLine(ctx)
			if !ok {
				break
			}
			lineFrag := line.ToFragment()
			offset := Point{
				X: column2X,
				Y: builder.CurrentBlockOffset(),
			}
			builder.AddChild(lineFrag, offset)
			builder.AdvanceBlockOffset(lineFrag.Size.Height)
		}
		ReleaseLineBreaker(breaker)
	}

	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		if child.LayoutStyle().Display == DisplayNone {
			continue
		}

		if IsInlineLevel(child) {
			bufferedInlines = append(bufferedInlines, child)
			if ctx != nil {
				ctx.InlineBuffer = bufferedInlines
			}
			continue
		}

		processInlines()

		childMargin := child.LayoutStyle().Margin
		containingSpace := Size{Width: resolvedInlineSize, Height: space.AvailableSize.Height}
		containerSpace := Size{Width: column2Width, Height: max(0, space.AvailableSize.Height-parentDecorY)}
		adjustedContainer := Size{
			Width:  containerSpace.Width,
			Height: max(0, containerSpace.Height-builder.CurrentBlockOffset()),
		}
		childSpace := BuildChildSpace(child, adjustedContainer, containingSpace, space)
		childAlgo := GetAlgorithm(child)
		childFrag := childAlgo.Layout(ctx, child, childSpace)

		offset := Point{
			X: column2X + childMargin.Left,
			Y: builder.CurrentBlockOffset() + childMargin.Top,
		}
		builder.AddChild(childFrag, offset)
		builder.AdvanceBlockOffset(childMargin.Top + childFrag.Size.Height + childMargin.Bottom)
	}

	processInlines()

	builder.AdvanceBlockOffset(border.Bottom + padding.Bottom)

	if space.IsFixedBlockSize {
		builder.SetBlockSize(space.AvailableSize.Height)
	} else {
		resolvedHeight := builder.CurrentBlockOffset()
		if markerFrag != nil {
			resolvedHeight = max(resolvedHeight, border.Top+padding.Top+markerFrag.Size.Height+padding.Bottom+border.Bottom)
		}
		if comp.Height.Kind() == KindLength {
			resolvedHeight = max(resolvedHeight, comp.Height.LengthValue())
		}
		builder.SetBlockSize(resolvedHeight)
	}

	frag := builder.ToFragment()
	ctx.storeLayout(node, space, frag)
	return frag
}

func (a *ListAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	if sizes, ok := node.CachedMinMaxSizes(ctx.metrics()); ok {
		return sizes
	}
	defer ctx.Begin("Layout(List):ComputeMinMaxSizes")()

	comp := node.LayoutStyle()
	border := comp.BorderWidth
	parentDecorX := border.Left + border.Right + comp.Padding.Left + comp.Padding.Right

	markerText := a.getMarkerText(ctx, node)
	var markerWidth Unit
	if markerText != "" {
		_, markerWidth = shapeMarker(ctx, node, markerText)
	}

	sizes := MinMaxSizes{Min: markerWidth, Max: markerWidth}

	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		childSizes := IntrinsicMinMaxSizes(ctx, child)
		childMargin := child.LayoutStyle().Margin
		childDecorX := childMargin.Left + childMargin.Right

		sizes.Min = max(sizes.Min, markerWidth+childSizes.Min+childDecorX)
		sizes.Max = max(sizes.Max, markerWidth+childSizes.Max+childDecorX)
	}

	sizes.Min += parentDecorX
	sizes.Max += parentDecorX

	node.SetCachedMinMaxSizes(ctx.metrics(), sizes)
	return sizes
}

func (a *ListAlgorithm) getMarkerText(ctx *Context, node Node) string {
	comp := node.LayoutStyle()
	switch comp.ListStyleType {
	case ListStyleNone:
		return ""
	case ListStyleDisc:
		return "• "
	case ListStyleCircle:
		return "○ "
	case ListStyleSquare:
		return "■ "
	case ListStyleDecimal:
		ordinal := a.computeOrdinal(ctx, node)
		if ordinal >= 1 && ordinal <= 100 {
			return decimalMarkerCache[ordinal]
		}
		return strconv.Itoa(ordinal) + ". "
	default:
		return "• "
	}
}

func (a *ListAlgorithm) computeOrdinal(ctx *Context, node Node) int {
	ordinal := 1
	logical := node.LogicalNode()
	if logical == nil || logical.OwnerDocument() == nil {
		return ordinal
	}

	var layout StyleSource
	if ctx != nil {
		layout = ctx.Styles
	}

	curr := logical
	for {
		prev := curr.PreviousSibling()
		if prev == nil {
			break
		}
		curr = prev

		if layout != nil {
			cs := layout.GetLayoutStyle(curr)
			if cs != nil && cs.Display != DisplayListItem {
				// Non-list-item sibling resets the count.
				break
			}
		}
		ordinal++
	}
	return ordinal
}

func shapeMarker(ctx *Context, node Node, marker string) (ShapedRun, Unit) {
	run := shapeNode(ctx.shaper(), marker, node)
	glyphs := run.Clusters
	if n := len(glyphs); n > 0 && string(glyphs[n-1].Bytes) == " " {
		glyphs = glyphs[:n-1]
	}
	return run, runWidth(glyphs) + ctx.metrics().ListMarkerGap
}
