package layout

import (
	"github.com/masterkeysrd/kite/style"
)

// GridAlgorithm implements the CSS Grid formatting context layout.
type GridAlgorithm struct{}

// Layout executes the grid layout algorithm and returns an immutable Fragment.
func (a *GridAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	if cached := ctx.cachedLayout(node, space); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(Grid)")()

	comp := node.Style()
	decor := ctx.metrics().ResolveDecorations(node, false, false)

	builder := AcquireGridBuilder(node, space)
	builder.PlaceItems()
	defer ReleaseGridBuilder(builder)

	colGap := Unit(comp.GridColumnGap)
	rowGap := Unit(comp.GridRowGap)

	// 1. Determine resolved container size (border-box)
	var minMax MinMaxSizes
	if !space.IsFixedInlineSize || comp.Width.Kind() == style.KindMaxContent || comp.Width.Kind() == style.KindAuto || comp.Width.Kind() == style.KindContent {
		minMax = a.ComputeMinMaxSizes(ctx, node)
	}

	resolvedWidth := space.AvailableSize.Width
	if !space.IsFixedInlineSize || comp.Width.Kind() == style.KindMaxContent {
		switch comp.Width.Kind() {
		case style.KindPercent:
			resolvedWidth = space.ContainerSpace.Width.Percent(comp.Width.PercentValue())
		case style.KindCells:
			resolvedWidth = Unit(comp.Width.CellsValue())
		case style.KindAuto:
			// Block-level boxes take full available width by default.
			resolvedWidth = space.AvailableSize.Width
		case style.KindContent:
			resolvedWidth = min(minMax.Max, space.AvailableSize.Width)
		case style.KindMaxContent:
			resolvedWidth = minMax.Max
		}
	}
	resolvedWidth = max(resolvedWidth, decor.Insets.Left+decor.Insets.Right)
	viewportWidth := resolvedWidth - decor.Insets.Left - decor.Insets.Right

	// Resolve columns first to know widths for row height measurement
	colWidths := a.resolveTracks(ctx, builder.items, builder.colTemplate, builder.maxCol, viewportWidth, colGap, true, nil)

	// Resolve rows
	// Initial guess for viewport height if not fixed
	tempViewportHeight := space.AvailableSize.Height
	if !space.IsFixedBlockSize {
		tempViewportHeight = InfiniteBlockSize
	}
	rowHeights := a.resolveTracks(ctx, builder.items, builder.rowTemplate, builder.maxRow, tempViewportHeight, rowGap, false, colWidths)

	contentHeight := sum(rowHeights) + gapExtent(rowGap, max(0, len(rowHeights)-1))
	resolvedHeight := space.AvailableSize.Height
	if !space.IsFixedBlockSize {
		isIndefinitePercent := comp.Height.Kind() == style.KindPercent && space.ContainerSpace.Height >= InfiniteBlockSize
		if comp.Height.Kind() == style.KindAuto || comp.Height.Kind() == style.KindContent || isIndefinitePercent {
			resolvedHeight = contentHeight + decor.Insets.Top + decor.Insets.Bottom
		} else {
			switch comp.Height.Kind() {
			case style.KindPercent:
				resolvedHeight = space.ContainerSpace.Height.Percent(comp.Height.PercentValue())
			case style.KindCells:
				resolvedHeight = Unit(comp.Height.CellsValue())
			}
		}
	}
	resolvedHeight = max(resolvedHeight, decor.Insets.Top+decor.Insets.Bottom)

	// If height is fixed, we might need to re-resolve rows to distribute remaining space if there are FR tracks
	if space.IsFixedBlockSize || comp.Height.Kind() == style.KindCells || comp.Height.Kind() == style.KindPercent {
		viewportHeight := resolvedHeight - decor.Insets.Top - decor.Insets.Bottom
		rowHeights = a.resolveTracks(ctx, builder.items, builder.rowTemplate, builder.maxRow, viewportHeight, rowGap, false, colWidths)
	}

	// 3. Layout Pass
	boxBuilder := AcquireBoxFragmentBuilder(node, space)
	boxBuilder.SetInlineSize(resolvedWidth)
	boxBuilder.SetBlockSize(resolvedHeight)

	for i := range builder.items {
		item := &builder.items[i]
		// Calculate available size for the item based on spans
		var itemWidth Unit
		for j := 0; j < item.colSpan; j++ {
			c := item.colStart + j
			if c < len(colWidths) {
				itemWidth += colWidths[c]
			}
		}
		itemWidth += gapExtent(colGap, max(0, item.colSpan-1))

		var itemHeight Unit
		for j := 0; j < item.rowSpan; j++ {
			r := item.rowStart + j
			if r < len(rowHeights) {
				itemHeight += rowHeights[r]
			}
		}
		itemHeight += gapExtent(rowGap, max(0, item.rowSpan-1))

		childSpace := ConstraintSpace{
			AvailableSize:     Size{Width: itemWidth, Height: itemHeight},
			ContainingSpace:   Size{Width: itemWidth, Height: itemHeight},
			ContainerSpace:    Size{Width: itemWidth, Height: itemHeight},
			IsFixedInlineSize: true,
			IsFixedBlockSize:  true,
		}

		childAlgo := GetAlgorithm(item.node)
		frag := childAlgo.Layout(ctx, item.node, childSpace)

		// Offset relative to border-box
		offsetX := decor.Insets.Left
		for j := 0; j < item.colStart; j++ {
			if j < len(colWidths) {
				offsetX += colWidths[j] + colGap
			}
		}

		offsetY := decor.Insets.Top
		for j := 0; j < item.rowStart; j++ {
			if j < len(rowHeights) {
				offsetY += rowHeights[j] + rowGap
			}
		}

		boxBuilder.AddChild(frag, Point{X: offsetX, Y: offsetY})
	}

	fragment := boxBuilder.ToFragment()
	ctx.storeLayout(node, space, fragment)
	return fragment
}

func (a *GridAlgorithm) resolveTracks(ctx *Context, items []gridItem, template []style.GridTrackSize, count int, available Unit, gap Unit, isCol bool, colWidths []Unit) []Unit {
	var tracksBuf [16]style.GridTrackSize
	var tracks []style.GridTrackSize
	if count <= 16 {
		tracks = tracksBuf[:count]
	} else {
		tracks = make([]style.GridTrackSize, count)
	}

	for i := range count {
		if i < len(template) {
			tracks[i] = template[i]
		} else {
			tracks[i] = style.Auto
		}
	}

	resolved := ResolveTrackSizes(tracks, available, gap)

	// 1. Measure Pass (Auto AND Fr tracks)
	for i, t := range tracks {
		kind := t.Kind()
		if kind == style.KindAuto || kind == style.KindFr {
			var maxSize Unit
			// Find items that span ONLY this track (simplified auto resolution)
			for j := range items {
				item := &items[j]
				start, span := item.rowStart, item.rowSpan
				if isCol {
					start, span = item.colStart, item.colSpan
				}

				if start == i && span == 1 {
					if isCol {
						maxSize = max(maxSize, IntrinsicMinMaxSizes(ctx, item.node).Min)
					} else if colWidths != nil {
						// For rows, we need the resolved width of the item to measure its height
						var itemWidth Unit
						for k := 0; k < item.colSpan; k++ {
							c := item.colStart + k
							if c < len(colWidths) {
								itemWidth += colWidths[c]
							}
						}
						itemWidth += gapExtent(gap, max(0, item.colSpan-1))

						maxSize = max(maxSize, IntrinsicBlockSize(ctx, item.node, itemWidth))
					} else {
						// Fallback if colWidths not yet resolved
						maxSize = max(maxSize, IntrinsicBlockSize(ctx, item.node, available))
					}
				}
			}
			resolved[i] = maxSize
		}
	}

	// 2. Fractional Pass
	var totalNonFr Unit
	for _, w := range resolved {
		totalNonFr += w
	}
	totalGaps := gapExtent(gap, max(0, count-1))
	remaining := max(0, available-totalNonFr-totalGaps)

	totalFr := float32(0)
	for _, t := range tracks {
		if t.Kind() == style.KindFr {
			totalFr += t.FrValue()
		}
	}

	if totalFr > 0 && available < InfiniteBlockSize {
		var sumFr Unit
		lastFrIdx := -1
		for i, t := range tracks {
			if t.Kind() == style.KindFr {
				val := Unit(float64(remaining) * float64(t.FrValue()) / float64(totalFr))
				resolved[i] += val
				sumFr += val
				lastFrIdx = i
			}
		}
		// Distribute rounding remainder to the last fr track
		if lastFrIdx >= 0 && sumFr < remaining {
			resolved[lastFrIdx] += (remaining - sumFr)
		}
	}

	return resolved
}

func (a *GridAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	if sizes, ok := node.CachedMinMaxSizes(ctx.metrics()); ok {
		return sizes
	}

	builder := AcquireGridBuilder(node, ConstraintSpace{})
	builder.PlaceItems()
	defer ReleaseGridBuilder(builder)

	comp := node.Style()
	colGap := Unit(comp.GridColumnGap)

	// Resolve tracks with large available space to get intrinsic max
	colWidths := a.resolveTracks(ctx, builder.items, builder.colTemplate, builder.maxCol, InfiniteBlockSize, colGap, true, nil)

	totalMax := sum(colWidths) + gapExtent(colGap, max(0, len(colWidths)-1))

	sizes := MinMaxSizes{Min: 0, Max: totalMax}
	node.SetCachedMinMaxSizes(ctx.metrics(), sizes)
	return sizes
}

func sum(vals []Unit) Unit {
	var s Unit
	for _, v := range vals {
		s += v
	}
	return s
}
