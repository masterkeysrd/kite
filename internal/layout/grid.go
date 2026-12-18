package layout

// GridAlgorithm implements the CSS Grid formatting context layout.
type GridAlgorithm struct{}

// Layout executes the grid layout algorithm and returns an immutable Fragment.
func (a *GridAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	if cached := ctx.cachedLayout(node, space); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(Grid)")()

	comp := node.LayoutStyle()
	decor := ctx.metrics().ResolveDecorations(node, false, false)

	builder := AcquireGridBuilder(node, space)
	builder.PlaceItems()
	defer ReleaseGridBuilder(builder)

	colGap := comp.GridColumnGap
	rowGap := comp.GridRowGap

	// 1. Determine resolved container size (border-box)
	var minMax MinMaxSizes
	if !space.IsFixedInlineSize || comp.Width.Kind() == KindMaxContent || comp.Width.Kind() == KindAuto || comp.Width.Kind() == KindContent {
		minMax = a.ComputeMinMaxSizes(ctx, node)
	}

	resolvedWidth := space.AvailableSize.Width
	if !space.IsFixedInlineSize || comp.Width.Kind() == KindMaxContent {
		switch comp.Width.Kind() {
		case KindPercent:
			resolvedWidth = space.ContainerSpace.Width.Percent(comp.Width.PercentValue())
		case KindLength:
			resolvedWidth = comp.Width.LengthValue()
		case KindAuto:
			// Block-level boxes take full available width by default.
			resolvedWidth = space.AvailableSize.Width
		case KindContent:
			resolvedWidth = min(minMax.Max, space.AvailableSize.Width)
		case KindMaxContent:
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
		isIndefinitePercent := comp.Height.Kind() == KindPercent && space.ContainerSpace.Height >= InfiniteBlockSize
		if comp.Height.Kind() == KindAuto || comp.Height.Kind() == KindContent || isIndefinitePercent {
			resolvedHeight = contentHeight + decor.Insets.Top + decor.Insets.Bottom
		} else {
			switch comp.Height.Kind() {
			case KindPercent:
				resolvedHeight = space.ContainerSpace.Height.Percent(comp.Height.PercentValue())
			case KindLength:
				resolvedHeight = comp.Height.LengthValue()
			}
		}
	}
	resolvedHeight = max(resolvedHeight, decor.Insets.Top+decor.Insets.Bottom)

	// If height is fixed, we might need to re-resolve rows to distribute remaining space if there are FR tracks
	if space.IsFixedBlockSize || comp.Height.Kind() == KindLength || comp.Height.Kind() == KindPercent {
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

func gridItemMinInlineSize(ctx *Context, node Node) Unit {
	st := node.LayoutStyle()
	if st.MinWidth.Kind() == KindLength {
		return st.MinWidth.LengthValue()
	}
	if st.OverflowX != OverflowVisible {
		hasScrollbarX, hasScrollbarY := ShouldReserveScrollbar(st)
		decor := ctx.metrics().ResolveDecorations(node, hasScrollbarX, hasScrollbarY)
		return decor.Insets.Left + decor.Insets.Right
	}
	return IntrinsicMinMaxSizes(ctx, node).Min
}

func (a *GridAlgorithm) resolveTracks(ctx *Context, items []gridItem, template []GridTrackSize, count int, available Unit, gap Unit, isCol bool, colWidths []Unit) []Unit {
	var tracksBuf [16]GridTrackSize
	var tracks []GridTrackSize
	if count <= 16 {
		tracks = tracksBuf[:count]
	} else {
		tracks = make([]GridTrackSize, count)
	}

	for i := range count {
		if i < len(template) {
			tracks[i] = template[i]
		} else {
			tracks[i] = Auto()
		}
	}

	resolved := ResolveTrackSizes(tracks, available, gap)

	// 1. Measure Pass (Auto() AND Fr tracks)
	for i, t := range tracks {
		kind := t.Kind()
		if kind != KindAuto && kind != KindFr {
			continue
		}
		var maxSize Unit
		// Find items that span ONLY this track (simplified auto resolution)
		for j := range items {
			item := &items[j]
			start, span := item.rowStart, item.rowSpan
			if isCol {
				start, span = item.colStart, item.colSpan
			}

			if start != i || span != 1 {
				continue
			}
			if isCol {
				if kind == KindFr {
					maxSize = max(maxSize, gridItemMinInlineSize(ctx, item.node))
				} else {
					maxSize = max(maxSize, IntrinsicMinMaxSizes(ctx, item.node).Min)
				}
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
		resolved[i] = maxSize
	}

	// 2. Fractional Pass (CSS Grid §11.7.1: freeze tracks whose base exceeds their fr share)

	distributeFractions := func() {
		var frozenBuf [16]bool
		var frozen []bool
		if count <= 16 {
			frozen = frozenBuf[:count]
		} else {
			frozen = make([]bool, count)
		}
		totalGaps := gapExtent(gap, max(0, count-1))
		var nonFrSum Unit
		var activeFr float32
		for i, t := range tracks {
			if t.Kind() == KindFr {
				activeFr += t.FrValue()
			} else {
				frozen[i] = true
				nonFrSum += resolved[i]
			}
		}
		if activeFr <= 0 {
			return
		}
		leftover := max(0, available-nonFrSum-totalGaps)
		for {
			var frSum float32
			for i, t := range tracks {
				if !frozen[i] && t.Kind() == KindFr {
					frSum += t.FrValue()
				}
			}
			if frSum <= 0 {
				break
			}
			hypotheticalFr := float64(leftover) / float64(frSum)
			anyFrozen := false
			for i, t := range tracks {
				if !frozen[i] && t.Kind() == KindFr {
					if float64(resolved[i]) > hypotheticalFr*float64(t.FrValue()) {
						frozen[i] = true
						leftover = max(0, leftover-resolved[i])
						anyFrozen = true
					}
				}
			}
			if !anyFrozen {
				var distributed Unit
				lastFrIdx := -1
				for i, t := range tracks {
					if !frozen[i] && t.Kind() == KindFr {
						val := Unit(hypotheticalFr * float64(t.FrValue()))
						resolved[i] = max(resolved[i], val)
						distributed += resolved[i]
						lastFrIdx = i
					}
				}
				if lastFrIdx >= 0 && distributed < leftover {
					resolved[lastFrIdx] += leftover - distributed
				}

				break
			}
		}
	}

	if available < InfiniteBlockSize {
		distributeFractions()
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

	comp := node.LayoutStyle()
	colGap := comp.GridColumnGap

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
