package layout

import (
	"cmp"
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// FlexAlgorithm implements the CSS Flexbox formatting context layout.
type FlexAlgorithm struct{}

// AnonymousBlock represents an anonymous box created to wrap contiguous runs of inline content.
type AnonymousBlock struct {
	parent      Node
	children    []Node
	cachedSpace ConstraintSpace
	cachedStyle Style
	hasStyle    bool
}

var _ Node = (*AnonymousBlock)(nil)

func (a *AnonymousBlock) LayoutStyle() *Style {
	if !a.hasStyle {
		a.cachedStyle = anonymousStyle(a.parent, DisplayBlock, Content())
		a.hasStyle = true
	}
	return &a.cachedStyle
}

func (a *AnonymousBlock) FirstLayoutChild() Node {
	if len(a.children) == 0 {
		return nil
	}
	return a.children[0]
}

func (a *AnonymousBlock) NextLayoutSibling(child Node) Node {
	for i, c := range a.children {
		if c == child {
			if i+1 < len(a.children) {
				return a.children[i+1]
			}
			break
		}
	}
	return nil
}

func (a *AnonymousBlock) LogicalNode() dom.Node    { return nil }
func (a *AnonymousBlock) IsDirtyLayout() bool      { return true }
func (a *AnonymousBlock) IsDirtyPaint() bool       { return true }
func (a *AnonymousBlock) HasChildNeedsPaint() bool { return true }
func (a *AnonymousBlock) ClearDirtyLayout()        {}
func (a *AnonymousBlock) Fragment() *Fragment      { return nil }

func (a *AnonymousBlock) CachedLayout(space ConstraintSpace) *Fragment {
	return nil
}

func (a *AnonymousBlock) Layout(ctx *Context) *Fragment {
	// AnonymousBlock uses BlockAlgorithm to layout its IFC.
	return blockAlgo.Layout(ctx, a, a.cachedSpace)
}

func (a *AnonymousBlock) SetCachedLayout(space ConstraintSpace, frag *Fragment) {
	a.cachedSpace = space
}

func (a *AnonymousBlock) CachedMinMaxSizes(metrics LayoutMetrics) (MinMaxSizes, bool) {
	return MinMaxSizes{}, false
}

func (a *AnonymousBlock) SetCachedMinMaxSizes(metrics LayoutMetrics, sizes MinMaxSizes) {}

func (a *AnonymousBlock) CachedBlockSize(metrics LayoutMetrics, width Unit) (Unit, bool) {
	return 0, false
}
func (a *AnonymousBlock) SetCachedBlockSize(metrics LayoutMetrics, width, height Unit) {}

func (a *AnonymousBlock) SetOffset(p Point) {}

func (a *AnonymousBlock) IsAnonymous() bool {
	return true
}

func (a *AnonymousBlock) ComputeMinMaxSizes(ctx *Context) MinMaxSizes {
	// BlockAlgorithm's ComputeMinMaxSizes logic for IFC:
	inlineBuilder := AcquireInlineItemsBuilder(ctx.shaper(), a)
	defer ReleaseInlineItemsBuilder(inlineBuilder)
	for child := a.FirstLayoutChild(); child != nil; child = a.NextLayoutSibling(child) {
		inlineBuilder.collect(child)
	}
	return ComputeInlineMinMaxSizes(ctx, inlineBuilder.items)
}

// ComputeMinMaxSizes calculates the intrinsic minimum and maximum sizes of the node.
func (a *FlexAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	if sizes, ok := node.CachedMinMaxSizes(ctx.metrics()); ok {
		return sizes
	}
	defer ctx.Begin("Layout(Flex):ComputeMinMaxSizes")()

	comp := node.LayoutStyle()
	hasScrollbarX, hasScrollbarY := ShouldReserveScrollbar(comp)
	decor := ctx.metrics().ResolveDecorations(node, hasScrollbarX, hasScrollbarY)

	gap := comp.Gap

	if comp.Width.Kind() == KindLength {
		val := comp.Width.LengthValue()
		result := MinMaxSizes{Min: val, Max: val}
		node.SetCachedMinMaxSizes(ctx.metrics(), result)
		return result
	}

	var result MinMaxSizes
	isRow := comp.FlexDirection == FlexRow || comp.FlexDirection == FlexRowReverse
	geom := flexGeometry{direction: comp.FlexDirection}

	builder := AcquireFlexLineBuilder(geom, 0, 0)
	defer ReleaseFlexLineBuilder(builder)
	a.collectItems(ctx, node, ConstraintSpace{}, builder)
	items := builder.items

	if isRow {
		// Row: Max = sum(child.max) + gaps.
		// Min depends on wrapping: if wrapping is on, Min is max(child.min).
		// If wrapping is off, Min is sum(child.min) + gaps.
		var totalMin Unit
		var maxChildMin Unit
		var totalMax Unit
		count := 0
		for _, item := range items {
			childMinMax := IntrinsicMinMaxSizes(ctx, item.Node)
			childMargin := item.Node.LayoutStyle().Margin
			childMin := childMinMax.Min + childMargin.Left + childMargin.Right
			childMax := childMinMax.Max + childMargin.Left + childMargin.Right

			totalMin += childMin
			maxChildMin = max(maxChildMin, childMin)
			totalMax += childMax
			count++
		}
		if count > 1 {
			totalMin += gapExtent(gap.Column, count-1)
			totalMax += gapExtent(gap.Column, count-1)
		}

		if comp.FlexWrap == FlexWrapOn {
			result = MinMaxSizes{Min: maxChildMin, Max: totalMax}
		} else {
			result = MinMaxSizes{Min: totalMin, Max: totalMax}
		}
	} else {
		// Column: Min = max(child.min), Max = max(child.max)
		var maxMin Unit
		var maxMax Unit
		for _, item := range items {
			childMinMax := IntrinsicMinMaxSizes(ctx, item.Node)
			childMargin := item.Node.LayoutStyle().Margin
			maxMin = max(maxMin, childMinMax.Min+childMargin.Left+childMargin.Right)
			maxMax = max(maxMax, childMinMax.Max+childMargin.Left+childMargin.Right)
		}
		result = MinMaxSizes{Min: maxMin, Max: maxMax}
	}

	result = result.Add(decor.Insets.Left + decor.Insets.Right)
	if comp.OverflowX != OverflowVisible {
		result.Min = decor.Insets.Left + decor.Insets.Right
	}
	result = clampMinMaxWidth(comp, result)
	node.SetCachedMinMaxSizes(ctx.metrics(), result)
	return result
}

// Layout executes the flex layout algorithm and returns an immutable Fragment.
func (a *FlexAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	comp := node.LayoutStyle()
	cacheSpace := space
	if space.IsFixedBlockSize && (comp.FlexDirection == FlexRow || comp.FlexDirection == FlexRowReverse) &&
		comp.MinHeight.Kind() != KindPercent && comp.MaxHeight.Kind() != KindPercent {
		cacheSpace.ContainerSpace.Height = 0
		cacheSpace.ContainingSpace.Height = 0
	}
	if cached := ctx.cachedLayout(node, cacheSpace); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(Flex)")()

	// 1. Initial Scrollbar Decision
	hasScrollbarX, hasScrollbarY := ShouldReserveScrollbar(comp)

	frag, contentSize := a.layoutInternal(ctx, node, space, hasScrollbarX, hasScrollbarY)

	// 2. Check for Auto() Scrollbars
	decor := ctx.metrics().ResolveDecorations(node, hasScrollbarX, hasScrollbarY)
	viewport := decor.ViewportSize(frag.Size)

	needY := !hasScrollbarY && comp.AutoScrollbarY && contentSize.Height > viewport.Height
	needX := !hasScrollbarX && comp.AutoScrollbarX && contentSize.Width > viewport.Width

	if needY || needX {
		frag, _ = a.layoutInternal(ctx, node, space, hasScrollbarX || needX, hasScrollbarY || needY)
	}

	ctx.storeLayout(node, cacheSpace, frag)
	return frag
}

func (a *FlexAlgorithm) layoutInternal(ctx *Context, node Node, space ConstraintSpace, hasScrollbarX, hasScrollbarY bool) (*Fragment, Size) {
	comp := node.LayoutStyle()
	geom := flexGeometry{direction: comp.FlexDirection}
	decor := ctx.metrics().ResolveDecorations(node, hasScrollbarX, hasScrollbarY)

	// 1. Resolve Container Main/Cross Sizes
	var minMax MinMaxSizes
	if !space.IsFixedInlineSize {
		minMax = a.ComputeMinMaxSizes(ctx, node)
	}

	resolvedWidth := space.AvailableSize.Width
	if !space.IsFixedInlineSize {
		switch comp.Width.Kind() {
		case KindPercent:
			resolvedWidth = space.ContainerSpace.Width.RoundedPercent(comp.Width.PercentValue())
		case KindLength:
			resolvedWidth = comp.Width.LengthValue()
		case KindContent:
			resolvedWidth = min(minMax.Max, space.AvailableSize.Width)
		case KindAuto:
			if comp.Display == DisplayInlineFlex {
				resolvedWidth = min(minMax.Max, space.AvailableSize.Width)
			} else {
				resolvedWidth = space.AvailableSize.Width
			}
		}
		resolvedWidth = ClampWidth(node, resolvedWidth, space)
	}
	resolvedWidth = max(resolvedWidth, decor.Insets.Left+decor.Insets.Right)

	resolvedHeight := space.AvailableSize.Height
	if !space.IsFixedBlockSize {
		switch comp.Height.Kind() {
		case KindPercent:
			if space.ContainerSpace.Height < InfiniteBlockSize {
				resolvedHeight = space.ContainerSpace.Height.RoundedPercent(comp.Height.PercentValue())
			}
		case KindLength:
			resolvedHeight = comp.Height.LengthValue()
		case KindAuto:
			// Resolve this later from lines if it's auto.
		case KindContent:
			// TODO: Resolve from content
		}
		resolvedHeight = ClampHeight(node, resolvedHeight, space)
	}

	contentWidth := max(0, resolvedWidth-decor.Insets.Left-decor.Insets.Right)
	contentHeight := max(0, resolvedHeight-decor.Insets.Top-decor.Insets.Bottom)

	contentMainSize := contentWidth
	contentCrossSizeForItems := contentHeight
	if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
		contentMainSize = contentHeight
		contentCrossSizeForItems = contentWidth
	}

	// 2. Prepare Items & Instantiate Builder
	mainGap := comp.Gap.Column
	crossGap := comp.Gap.Row
	if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
		mainGap = comp.Gap.Row
		crossGap = comp.Gap.Column
	}

	builder := AcquireFlexLineBuilder(geom, mainGap, crossGap)
	defer ReleaseFlexLineBuilder(builder)

	a.collectItems(ctx, node, space, builder)

	for i := range builder.items {
		item := &builder.items[i]
		childStyle := item.Node.LayoutStyle()
		childMargin := childStyle.Margin

		var baseSize, minSize, maxSize Unit

		// 1. Resolve Flex Basis (Main Size)
		basis := childStyle.Flex.Basis

		resolveAutoHeight := func() {
			if childStyle.Height.Kind() == KindLength {
				baseSize = childStyle.Height.LengthValue()
			} else if childStyle.Height.Kind() == KindPercent &&
				contentMainSize < InfiniteBlockSize {
				baseSize = contentMainSize.RoundedPercent(childStyle.Height.PercentValue())
			} else {
				probeWidth := contentCrossSizeForItems
				if comp.AlignItems != AlignStretch && childStyle.Width.Kind() == KindAuto {
					intrinsic := IntrinsicMinMaxSizes(ctx, item.Node).Max
					probeWidth = min(intrinsic, contentCrossSizeForItems)
				}
				baseSize = IntrinsicBlockSize(ctx, item.Node, probeWidth)
			}
		}

		resolveAutoWidth := func() {
			if childStyle.Width.Kind() == KindLength {
				baseSize = childStyle.Width.LengthValue()
			} else if childStyle.Width.Kind() == KindPercent &&
				contentMainSize < InfiniteBlockSize {
				baseSize = contentMainSize.RoundedPercent(childStyle.Width.PercentValue())
			} else {
				baseSize = IntrinsicMinMaxSizes(ctx, item.Node).Max
			}
		}

		switch {
		case basis.Kind() == KindLength:
			baseSize = basis.LengthValue()
		case basis.Kind() == KindPercent && contentMainSize < InfiniteBlockSize:
			baseSize = contentMainSize.RoundedPercent(basis.PercentValue())
		case basis.Kind() == KindContent:
			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				baseSize = IntrinsicMinMaxSizes(ctx, item.Node).Max
			} else {
				baseSize = IntrinsicBlockSize(ctx, item.Node, contentCrossSizeForItems)
			}
		default:
			// Auto(): Use width/height property
			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				resolveAutoWidth()
			} else {
				resolveAutoHeight()
			}
		}

		// 2. Resolve Min/Max Main Sizes

		applyColumnConstraints := func() {
			baseSize += childMargin.Top + childMargin.Bottom

			// Default min-size is min-content (CSS flexbox spec: min-height: auto)
			if childStyle.MinHeight.Kind() == KindAuto {
				if childStyle.OverflowY != OverflowVisible {
					minSize = childMargin.Top + childMargin.Bottom
				} else {
					blockSize := IntrinsicBlockSize(ctx, item.Node, contentCrossSizeForItems)
					minSize = blockSize + childMargin.Top + childMargin.Bottom
				}
			} else if childStyle.MinHeight.Kind() == KindLength {
				minSize = childStyle.MinHeight.LengthValue() + childMargin.Top + childMargin.Bottom
			}

			if childStyle.MaxHeight.Kind() == KindLength {
				maxSize = childStyle.MaxHeight.LengthValue() + childMargin.Top + childMargin.Bottom
			}
		}

		applyRowConstraints := func() {
			baseSize += childMargin.Left + childMargin.Right

			// Default min-size is min-content (CSS flexbox spec: min-width: auto)
			if childStyle.MinWidth.Kind() == KindAuto {
				if childStyle.OverflowX != OverflowVisible {
					minSize = childMargin.Left + childMargin.Right
				} else {
					minSize = IntrinsicMinMaxSizes(ctx, item.Node).Min + childMargin.Left + childMargin.Right
				}
			} else if childStyle.MinWidth.Kind() == KindLength {
				minSize = childStyle.MinWidth.LengthValue() + childMargin.Left + childMargin.Right
			}

			if childStyle.MaxWidth.Kind() == KindLength {
				maxSize = childStyle.MaxWidth.LengthValue() + childMargin.Left + childMargin.Right
			}
		}

		if geom.direction == FlexRow || geom.direction == FlexRowReverse {
			applyRowConstraints()
		} else {
			applyColumnConstraints()
		}

		childAlign := comp.AlignItems
		if childStyle.AlignSelf != AlignAuto {
			childAlign = childStyle.AlignSelf
		}
		item.setSizes(baseSize, minSize, maxSize)
		item.AlignSelf = childAlign
	}

	// 3. Line Breaking
	wrap := comp.FlexWrap == FlexWrapOn
	builder.ComputeLines(contentMainSize, wrap)

	// 4. Resolve Main Sizes (Grow/Shrink)
	isMainDefinite := true
	if geom.direction == FlexRow || geom.direction == FlexRowReverse {
		if !space.IsFixedInlineSize {
			inlineAuto := comp.Width.Kind() == KindAuto && comp.Display == DisplayInlineFlex
			isContentOrInlineFlexAuto := comp.Width.Kind() == KindContent || inlineAuto
			if isContentOrInlineFlexAuto {
				isMainDefinite = false
			}
		}
	} else if !space.IsFixedBlockSize {
		isAutoOrContent := comp.Height.Kind() == KindAuto || comp.Height.Kind() == KindContent
		isIndefinitePercent := comp.Height.Kind() == KindPercent &&
			space.ContainerSpace.Height >= InfiniteBlockSize
		if isAutoOrContent || isIndefinitePercent {
			isMainDefinite = false
		}
	}

	if isMainDefinite && contentMainSize < InfiniteBlockSize {
		for i := range builder.Lines() {
			builder.ResolveFlexibleLengths(i, contentMainSize)
		}
	} else {
		for _, line := range builder.Lines() {
			for i := range line.Items {
				line.Items[i].MainSize = line.Items[i].HypotheticalMainSize
			}
		}
	}

	// 5. Measure Final Dimensions
	var totalMaxLineMain Unit
	var totalSumLineCross Unit
	lines := builder.Lines()

	for i := range lines {
		line := &lines[i]
		var lineCrossSize Unit
		var lineMainSize Unit
		for j := range line.Items {
			item := &line.Items[j]
			childStyle := item.Node.LayoutStyle()
			childMargin := childStyle.Margin
			childMainSize := item.MainSize
			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				childMainSize -= childMargin.Left + childMargin.Right
			} else {
				childMainSize -= childMargin.Top + childMargin.Bottom
			}

			measureCrossSize := contentCrossSizeForItems
			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				if measureCrossSize < InfiniteBlockSize {
					measureCrossSize = max(0, measureCrossSize-childMargin.Top-childMargin.Bottom)
				}
			} else {
				measureCrossSize = max(0, measureCrossSize-childMargin.Left-childMargin.Right)
			}
			var childSpace ConstraintSpace
			flexContainingSpace := Size{Width: resolvedWidth, Height: resolvedHeight}
			flexContainerSpace := Size{Width: contentWidth, Height: contentHeight}

			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				isFixedInline := true
				isFixedBlock := false

				if !wrap && item.AlignSelf == AlignStretch && childStyle.Height.Kind() == KindAuto && space.IsFixedBlockSize {
					isFixedBlock = true
				}

				childSpace = ConstraintSpace{
					AvailableSize:     Size{Width: childMainSize, Height: measureCrossSize},
					ContainingSpace:   flexContainingSpace,
					ContainerSpace:    flexContainerSpace,
					IsFixedInlineSize: isFixedInline,
					IsFixedBlockSize:  isFixedBlock,
				}
			} else {
				isFixedInline := false
				isFixedBlock := true

				if !wrap && item.AlignSelf == AlignStretch && childStyle.Width.Kind() == KindAuto {
					isFixedInline = true
				} else if item.AlignSelf != AlignStretch && childStyle.Width.Kind() == KindAuto {
					measureCrossSize = min(IntrinsicMinMaxSizes(ctx, item.Node).Max, measureCrossSize)
				}

				childSpace = ConstraintSpace{
					AvailableSize:     Size{Width: measureCrossSize, Height: childMainSize},
					ContainingSpace:   flexContainingSpace,
					ContainerSpace:    flexContainerSpace,
					IsFixedInlineSize: isFixedInline,
					IsFixedBlockSize:  isFixedBlock,
				}
			}

			childAlgo := GetAlgorithm(item.Node)
			item.Fragment = childAlgo.Layout(ctx, item.Node, childSpace)

			item.MainSize = geom.MainSize(item.Fragment.Size)
			if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
				item.MainSize += childMargin.Top + childMargin.Bottom
			} else {
				item.MainSize += childMargin.Left + childMargin.Right
			}

			itemCrossSize := geom.CrossSize(item.Fragment.Size)
			if geom.direction == FlexRow || geom.direction == FlexRowReverse {
				itemCrossSize += childMargin.Top + childMargin.Bottom
			} else {
				itemCrossSize += childMargin.Left + childMargin.Right
			}
			item.CrossSize = itemCrossSize
			lineCrossSize = max(lineCrossSize, item.CrossSize)

			lineMainSize += item.MainSize
			if j > 0 {
				lineMainSize += mainGap
			}
		}
		line.CrossSize = lineCrossSize
		line.MainSize = lineMainSize

		totalSumLineCross += line.CrossSize
		if i > 0 {
			totalSumLineCross += crossGap
		}
		totalMaxLineMain = max(totalMaxLineMain, line.MainSize)
	}

	// Resolve the final physical dimensions.
	if !space.IsFixedInlineSize {
		auto := comp.Width.Kind() == KindAuto
		if comp.Width.Kind() == KindContent || (auto && comp.Display == DisplayInlineFlex) {
			logicalWidth := totalMaxLineMain
			if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
				logicalWidth = totalSumLineCross
			}
			outerWidth := logicalWidth + decor.Insets.Left + decor.Insets.Right
			resolvedWidth = min(outerWidth, space.AvailableSize.Width)
		} else if auto {
			resolvedWidth = space.AvailableSize.Width
		}
	}

	if !space.IsFixedBlockSize {
		isIndefinitePercent := comp.Height.Kind() == KindPercent && space.ContainerSpace.Height >= InfiniteBlockSize
		if comp.Height.Kind() == KindAuto || comp.Height.Kind() == KindContent || isIndefinitePercent {
			var logicalHeight Unit
			if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
				logicalHeight = totalMaxLineMain
			} else {
				logicalHeight = totalSumLineCross
			}
			resolvedHeight = logicalHeight + decor.Insets.Top + decor.Insets.Bottom
		}
	}

	if !space.IsFixedInlineSize {
		resolvedWidth = ClampWidth(node, resolvedWidth, space)
	}
	if !space.IsFixedBlockSize {
		resolvedHeight = ClampHeight(node, resolvedHeight, space)
	}

	containerSize := Size{Width: resolvedWidth, Height: resolvedHeight}
	contentCrossSizeForItems = geom.CrossSize(containerSize) - (decor.Insets.Top + decor.Insets.Bottom)
	if geom.direction == FlexColumn || geom.direction == FlexColumnReverse {
		contentCrossSizeForItems = geom.CrossSize(containerSize) - (decor.Insets.Left + decor.Insets.Right)
	}

	// 6. Alignment & Positioning
	builder.AlignCrossAxis(contentCrossSizeForItems, comp.AlignContent, comp.AlignItems)

	// Second pass for stretching items in wrapping containers or when line cross size changed
	flexContainingSpace := Size{Width: resolvedWidth, Height: resolvedHeight}
	flexContainerSpace := Size{Width: contentWidth, Height: contentHeight}

	hasStretch := false
	for _, line := range builder.Lines() {
		for i := range line.Items {
			item := &line.Items[i]
			childStyle := item.Node.LayoutStyle()

			stretchItem := func() {
				isRow := geom.direction == FlexRow || geom.direction == FlexRowReverse
				isAuto := (isRow && childStyle.Height.Kind() == KindAuto) ||
					(!isRow && childStyle.Width.Kind() == KindAuto)
				if isAuto {
					childMargin := childStyle.Margin
					targetCross := line.CrossSize
					if isRow {
						targetCross -= childMargin.Top + childMargin.Bottom
					} else {
						targetCross -= childMargin.Left + childMargin.Right
					}

					if geom.CrossSize(item.Fragment.Size) != targetCross {
						hasStretch = true
						measureMain := geom.MainSize(item.Fragment.Size)
						childSpace := ConstraintSpace{
							AvailableSize:     geom.MakeSize(measureMain, targetCross),
							ContainingSpace:   flexContainingSpace,
							ContainerSpace:    flexContainerSpace,
							IsFixedInlineSize: true,
							IsFixedBlockSize:  true,
						}
						item.Fragment = GetAlgorithm(item.Node).Layout(ctx, item.Node, childSpace)
					}
				}
			}

			if item.AlignSelf == AlignStretch {
				stretchItem()
			}
		}
	}

	if hasStretch {
		builder.AlignCrossAxis(contentCrossSizeForItems, comp.AlignContent, comp.AlignItems)
	}

	isReverse := geom.direction == FlexRowReverse || geom.direction == FlexColumnReverse
	for i := range builder.Lines() {
		builder.AlignLine(i, contentMainSize, comp.JustifyContent, isReverse)
	}

	// Support block fragmentation
	var breakToken *BreakToken
	extraCross := contentCrossSizeForItems - totalSumLineCross

	if extraCross < 0 && space.IsFixedBlockSize && space.IsFragmenting {
		var currentTotalCross Unit
		breakLineIndex := -1
		itemsToSkip := 0
		if space.BreakToken != nil {
			itemsToSkip = space.BreakToken.ChildIndex
		}

		for i, line := range lines {
			lineHeightWithGap := line.CrossSize
			if i > 0 {
				lineHeightWithGap += crossGap
			}

			if currentTotalCross+lineHeightWithGap > contentCrossSizeForItems {
				breakLineIndex = i
				break
			}
			currentTotalCross += lineHeightWithGap
			itemsToSkip += len(line.Items)
		}

		if breakLineIndex != -1 && breakLineIndex > 0 {
			breakToken = &BreakToken{
				Node:       node,
				ChildIndex: itemsToSkip,
			}
			lines = lines[:breakLineIndex]
		}
	}

	fragBuilder := AcquireBoxFragmentBuilder(node, space)
	fragBuilder.SetInlineSize(resolvedWidth)
	fragBuilder.SetBlockSize(resolvedHeight)
	fragBuilder.SetBreakToken(breakToken)
	fragBuilder.SetHasScrollbarX(hasScrollbarX)
	fragBuilder.SetHasScrollbarY(hasScrollbarY)

	// Add children to fragment builder using resolved offsets
	for _, line := range lines {
		for _, item := range line.Items {
			offset := Point{
				X: decor.Insets.Left + item.Offset.X,
				Y: decor.Insets.Top + item.Offset.Y,
			}
			fragBuilder.AddChild(item.Fragment, offset)
		}
	}

	contentSize := geom.MakeSize(totalMaxLineMain, totalSumLineCross)
	return fragBuilder.ToFragment(), contentSize
}

func (a *FlexAlgorithm) isInlineLevel(node Node) bool {
	_, ok := node.(InlineLever)
	return ok
}

func (a *FlexAlgorithm) collectItems(ctx *Context, node Node, space ConstraintSpace, builder *FlexLineBuilder) {
	allItems := builder.items[:0]
	previousOrder := math.MinInt
	ordered := true
	appendItem := func(item flexLayoutItem) {
		if item.Order < previousOrder {
			ordered = false
		}
		previousOrder = item.Order
		allItems = append(allItems, item)
	}

	// Refactored to avoid iter.Pull and closures, reusing context buffer
	var bufferedInlines []Node
	if ctx != nil {
		bufferedInlines = ctx.InlineBuffer[:0]
	}

	processInlines := func() {
		if len(bufferedInlines) == 0 {
			return
		}
		anon := &AnonymousBlock{
			parent:   node,
			children: slices.Clone(bufferedInlines),
		}
		bufferedInlines = bufferedInlines[:0]
		if ctx != nil {
			ctx.InlineBuffer = bufferedInlines
		}

		childStyle := anon.LayoutStyle()
		item := flexLayoutItem{
			Node:   anon,
			Grow:   childStyle.Flex.Grow,
			Shrink: childStyle.Flex.Shrink,
		}
		appendItem(item)
	}

	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		if child.LayoutStyle().Display == DisplayNone {
			continue
		}

		if a.isInlineLevel(child) {
			bufferedInlines = append(bufferedInlines, child)
			if ctx != nil {
				ctx.InlineBuffer = bufferedInlines
			}
			continue
		}

		processInlines()

		childStyle := child.LayoutStyle()
		item := flexLayoutItem{
			Node:   child,
			Grow:   childStyle.Flex.Grow,
			Shrink: childStyle.Flex.Shrink,
			Order:  childStyle.Order,
		}
		appendItem(item)
	}

	processInlines()

	if !ordered {
		allItems = sortFlexOrders(allItems)
	}

	// Handle reverse directions
	if builder.geom.direction == FlexRowReverse || builder.geom.direction == FlexColumnReverse {
		slices.Reverse(allItems)
	}

	if space.BreakToken != nil {
		allItems = slices.Delete(allItems, 0, min(space.BreakToken.ChildIndex, len(allItems)))
	}
	builder.items = allItems
}

func sortFlexOrders(items []flexLayoutItem) []flexLayoutItem {
	if len(items) <= 16 {
		slices.SortStableFunc(items, func(a, b flexLayoutItem) int {
			return cmp.Compare(a.Order, b.Order)
		})
		return items
	}

	lo, hi := items[0].Order, items[0].Order
	for i := range items {
		lo = min(lo, items[i].Order)
		hi = max(hi, items[i].Order)
	}
	n := len(items)
	items = slices.Grow(items, n)
	scratch := items[n : n+n]
	src, dst := items, scratch
	for shift, span := uint(0), uint(hi)-uint(lo); span != 0; shift, span = shift+8, span>>8 {
		var offsets [256]int
		digit := func(order int) byte { return byte((uint(order) - uint(lo)) >> shift) }
		for i := range src {
			offsets[digit(src[i].Order)]++
		}
		pos := 0
		for k, count := range offsets {
			offsets[k] = pos
			pos += count
		}
		for i := range src {
			k := digit(src[i].Order)
			dst[offsets[k]] = src[i]
			offsets[k]++
		}
		src, dst = dst, src
	}
	copy(items, src)
	clear(scratch)
	return items
}
