package layout

import (
	"math"
	"math/bits"
	"slices"
	"sort"
	"sync"
)

// flexGeometry provides logical axis helpers.
type flexGeometry struct {
	direction FlexDirection
}

func (g flexGeometry) MainSize(s Size) Unit {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return s.Height
	}
	return s.Width
}

func (g flexGeometry) CrossSize(s Size) Unit {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return s.Width
	}
	return s.Height
}

func (g flexGeometry) MakeSize(main, cross Unit) Size {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return Size{Width: cross, Height: main}
	}
	return Size{Width: main, Height: cross}
}

func (g flexGeometry) MainAxis(p Point) Unit {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return p.Y
	}
	return p.X
}

func (g flexGeometry) CrossAxis(p Point) Unit {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return p.X
	}
	return p.Y
}

func (g flexGeometry) MakePoint(main, cross Unit) Point {
	if g.direction == FlexColumn || g.direction == FlexColumnReverse {
		return Point{X: cross, Y: main}
	}
	return Point{X: main, Y: cross}
}

// flexLayoutItem represents a transient layout state for a flex child.
type flexLayoutItem struct {
	Node Node

	// Flex base size (initial main size before growing/shrinking).
	BaseSize Unit

	// Hypothetical main size (base size clamped by min/max constraints).
	HypotheticalMainSize Unit

	// Final resolved sizes.
	MainSize  Unit
	CrossSize Unit

	// Frozen indicates the item's main size has been fixed.
	Frozen bool

	// Style shortcuts.
	Grow   int
	Shrink int
	Order  int

	// Min/Max constraints in main axis.
	MinMainSize Unit
	MaxMainSize Unit

	// Cached measurement result.
	Fragment *Fragment

	// AlignSelf override for this item.
	AlignSelf Align

	// Physical offset relative to container content box.
	Offset Point
}

func (item *flexLayoutItem) shrinkWeight() int64 { return int64(item.Shrink) * int64(item.BaseSize) }

// FlexLine represents a group of flex items that fit on a single line.
type FlexLine struct {
	Items     []flexLayoutItem
	MainSize  Unit
	CrossSize Unit
}

var flexBuilderPool = sync.Pool{
	New: func() any {
		return &FlexLineBuilder{
			items: make([]flexLayoutItem, 0, 16),
			lines: make([]FlexLine, 0, 4),
		}
	},
}

// AcquireFlexLineBuilder gets a builder from the pool and initializes it.
func AcquireFlexLineBuilder(geom flexGeometry, mainGap, crossGap Unit) *FlexLineBuilder {
	b := flexBuilderPool.Get().(*FlexLineBuilder)
	b.geom = geom
	b.mainGap = mainGap
	b.crossGap = crossGap
	b.items = b.items[:0]
	b.lines = b.lines[:0]
	return b
}

// ReleaseFlexLineBuilder returns a builder to the pool.
func ReleaseFlexLineBuilder(b *FlexLineBuilder) {
	clear(b.items)
	b.items = b.items[:0]
	clear(b.lines)
	b.lines = b.lines[:0]
	flexBuilderPool.Put(b)
}

// FlexLineBuilder encapsulates the mutable state required for resolving flex lines.
// It acts as the state machine for the flex layout algorithm, handling item collection,
// line breaking, space distribution (growing/shrinking), and alignment.
type FlexLineBuilder struct {
	geom     flexGeometry
	mainGap  Unit
	crossGap Unit
	items    orderedFlexItems
	lines    []FlexLine
}

func NewFlexLineBuilder(geom flexGeometry, mainGap, crossGap Unit) *FlexLineBuilder {
	return AcquireFlexLineBuilder(geom, mainGap, crossGap)
}

func (b *FlexLineBuilder) AddItem(node Node, baseSize, minSize, maxSize Unit, grow, shrink, order int) {
	item := flexLayoutItem{Node: node, Grow: grow, Shrink: shrink, Order: order}
	item.setSizes(baseSize, minSize, maxSize)
	b.items = append(b.items, item)
}

func (item *flexLayoutItem) setSizes(baseSize, minSize, maxSize Unit) {
	item.BaseSize = baseSize
	item.MinMainSize = minSize
	item.MaxMainSize = maxSize
	hypothetical := baseSize
	if minSize > 0 && hypothetical < minSize {
		hypothetical = minSize
	}
	if maxSize > 0 && hypothetical > maxSize {
		hypothetical = maxSize
	}
	item.HypotheticalMainSize = hypothetical
}

type orderedFlexItems []flexLayoutItem

var _ sort.Interface = orderedFlexItems(nil)

func (items orderedFlexItems) Len() int           { return len(items) }
func (items orderedFlexItems) Less(i, j int) bool { return items[i].Order < items[j].Order }
func (items orderedFlexItems) Swap(i, j int)      { items[i], items[j] = items[j], items[i] }

// SortItems sorts items by their Order property.
func (b *FlexLineBuilder) SortItems() {
	sort.Stable(&b.items)
}

// ReverseItems reverses the order of items (used for row-reverse/column-reverse).
func (b *FlexLineBuilder) ReverseItems() {
	slices.Reverse(b.items)
}

// ComputeLines groups the items into lines based on the available main size.
func (b *FlexLineBuilder) ComputeLines(availableMainSize Unit, wrap bool) {
	if len(b.items) == 0 {
		return
	}

	start := 0
	var mainSize Unit
	for i := range b.items {
		size := b.items[i].HypotheticalMainSize
		if i > start {
			if wrap && mainSize+b.mainGap+size > availableMainSize {
				b.lines = append(b.lines, FlexLine{Items: b.items[start:i:i], MainSize: mainSize})
				start = i
				mainSize = 0
			} else {
				mainSize += b.mainGap
			}
		}
		mainSize += size
	}
	end := len(b.items)
	b.lines = append(b.lines, FlexLine{Items: b.items[start:end:end], MainSize: mainSize})
}

// ResolveFlexibleLengths distributes free space among items in a line.
func (b *FlexLineBuilder) ResolveFlexibleLengths(lineIndex int, availableMain Unit) {
	line := b.lines[lineIndex]

	// 1. Determine used flex factor.
	var totalHypotheticalMainSize Unit
	for i := range line.Items {
		item := &line.Items[i]
		totalHypotheticalMainSize += item.HypotheticalMainSize
	}
	// Add gaps to the total hypothetical main size.
	if len(line.Items) > 1 {
		totalHypotheticalMainSize += gapExtent(b.mainGap, len(line.Items)-1)
	}

	freeSpace := availableMain - totalHypotheticalMainSize
	useGrow := freeSpace > 0

	// 2. Size inflexible items.
	for i := range line.Items {
		item := &line.Items[i]
		item.Frozen = false
		if (useGrow && item.Grow == 0) || (!useGrow && item.Shrink == 0) {
			item.MainSize = item.HypotheticalMainSize
			item.Frozen = true
		}
	}

	// 3. Loop until all items are frozen.
	for {
		totalFlexFactor := 0
		var totalBaseSizeFactor int64 // for shrinking
		remainingFreeSpace := availableMain
		if len(line.Items) > 1 {
			remainingFreeSpace -= gapExtent(b.mainGap, len(line.Items)-1)
		}

		for i := range line.Items {
			item := &line.Items[i]
			if item.Frozen {
				remainingFreeSpace -= item.MainSize
			} else {
				remainingFreeSpace -= item.BaseSize
				if useGrow {
					totalFlexFactor += item.Grow
				} else {
					totalFlexFactor += item.Shrink
					totalBaseSizeFactor += item.shrinkWeight()
				}
			}
		}

		if totalFlexFactor == 0 {
			for i := range line.Items {
				item := &line.Items[i]
				if !item.Frozen {
					item.MainSize = item.HypotheticalMainSize
					item.Frozen = true
				}
			}
			break
		}

		// Distribute free space.
		var violationCount int
		remainingToDistribute := remainingFreeSpace

		for i := range line.Items {
			item := &line.Items[i]
			if item.Frozen {
				continue
			}

			var amount Unit
			if useGrow {
				amount = proportionalShare(remainingToDistribute, int64(item.Grow), int64(totalFlexFactor))
			} else if totalBaseSizeFactor > 0 {
				amount = proportionalShare(remainingToDistribute, item.shrinkWeight(), totalBaseSizeFactor)
			}

			item.MainSize = item.BaseSize + amount

			// Respect min/max bounds
			if item.MainSize < item.MinMainSize {
				item.MainSize = item.MinMainSize
				item.Frozen = true
				violationCount++
			} else if item.MaxMainSize > 0 && item.MainSize > item.MaxMainSize {
				item.MainSize = item.MaxMainSize
				item.Frozen = true
				violationCount++
			}

			if !item.Frozen {
				remainingToDistribute -= amount
				if useGrow {
					totalFlexFactor -= item.Grow
				} else {
					totalBaseSizeFactor -= item.shrinkWeight()
				}
			}
		}

		distributeRemainder := func() {
			// If there's still some space left due to rounding and no violations,
			// we just give it to the last unfrozen item, respecting its min/max bounds.
			if remainingToDistribute != 0 {
				for i := len(line.Items) - 1; i >= 0; i-- {
					item := &line.Items[i]
					if !item.Frozen {
						newSize := item.MainSize + remainingToDistribute
						if newSize < item.MinMainSize {
							newSize = item.MinMainSize
						} else if item.MaxMainSize > 0 && newSize > item.MaxMainSize {
							newSize = item.MaxMainSize
						}
						item.MainSize = newSize
						break
					}
				}
			}
		}

		if violationCount == 0 {
			distributeRemainder()
			break
		}
	}
}

// Lines returns the computed lines.
func (b *FlexLineBuilder) Lines() []FlexLine {
	return b.lines
}

// AlignLine handles main-axis alignment (justify-content) for a single line.
func (b *FlexLineBuilder) AlignLine(lineIndex int, containerMainSize Unit, justifyContent Justify, isReverse bool) {
	line := b.lines[lineIndex]
	remainingMain := containerMainSize - line.MainSize
	var startMainOffset Unit
	var itemSpacing = b.mainGap

	switch justifyContent {
	case JustifyStart:
		if isReverse {
			startMainOffset = remainingMain
		} else {
			startMainOffset = 0
		}
	case JustifyEnd:
		if isReverse {
			startMainOffset = 0
		} else {
			startMainOffset = remainingMain
		}
	case JustifyCenter:
		startMainOffset = remainingMain / 2
	case JustifyBetween:
		if remainingMain < 0 {
			startMainOffset = 0
			itemSpacing = b.mainGap
		} else if len(line.Items) > 1 {
			itemSpacing = b.mainGap + remainingMain/Unit(len(line.Items)-1)
		}
	case JustifyAround:
		if remainingMain < 0 {
			startMainOffset = 0
			itemSpacing = b.mainGap
		} else if len(line.Items) > 0 {
			itemSpacing = b.mainGap + remainingMain/Unit(len(line.Items))
			startMainOffset = (itemSpacing - b.mainGap) / 2
		}
	case JustifyEvenly:
		if remainingMain < 0 {
			startMainOffset = 0
			itemSpacing = b.mainGap
		} else if len(line.Items) > 0 {
			itemSpacing = b.mainGap + remainingMain/Unit(len(line.Items)+1)
			startMainOffset = itemSpacing - b.mainGap
		}
	}

	currentMainOffset := startMainOffset
	for i := range line.Items {
		item := &line.Items[i]
		childStyle := item.Node.LayoutStyle()
		childMargin := childStyle.Margin

		// Add the "before" margin on the main axis.
		if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
			currentMainOffset += childMargin.Left
		} else {
			currentMainOffset += childMargin.Top
		}

		// Store main-axis offset in item.Offset
		if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
			item.Offset.X = currentMainOffset
		} else {
			item.Offset.Y = currentMainOffset
		}

		currentMainOffset += b.geom.MainSize(item.Fragment.Size)

		// Add the "after" margin on the main axis.
		if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
			currentMainOffset += childMargin.Right
		} else {
			currentMainOffset += childMargin.Bottom
		}

		if i < len(line.Items)-1 {
			currentMainOffset += itemSpacing
		}
	}
}

// AlignCrossAxis handles cross-axis alignment (align-content and align-items).
func (b *FlexLineBuilder) AlignCrossAxis(containerCrossSize Unit, alignContent Align, alignItems Align) {
	// 1. Calculate totalSumLineCross
	var totalSumLineCross Unit
	for i, line := range b.lines {
		totalSumLineCross += line.CrossSize
		if i > 0 {
			totalSumLineCross += b.crossGap
		}
	}

	// 2. align-content: stretch
	extraCross := containerCrossSize - totalSumLineCross
	var currentCrossOffset Unit

	if extraCross > 0 && len(b.lines) > 0 {
		switch alignContent {
		case AlignStretch:
			perLineExtra := extraCross / Unit(len(b.lines))
			for i := range b.lines {
				b.lines[i].CrossSize += perLineExtra
			}
		case AlignCenter:
			currentCrossOffset = extraCross / 2
		case AlignEnd:
			currentCrossOffset = extraCross
		}
	}

	for _, line := range b.lines {
		for i := range line.Items {
			item := &line.Items[i]
			childMargin := item.Node.LayoutStyle().Margin

			// align-items math
			itemAvailableCross := line.CrossSize
			if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
				itemAvailableCross -= childMargin.Top + childMargin.Bottom
			} else {
				itemAvailableCross -= childMargin.Left + childMargin.Right
			}

			itemActualCross := b.geom.CrossSize(item.Fragment.Size)
			var crossOffset Unit
			switch item.AlignSelf {
			case AlignStart:
				crossOffset = 0
			case AlignEnd:
				crossOffset = itemAvailableCross - itemActualCross
			case AlignCenter:
				crossOffset = (itemAvailableCross - itemActualCross) / 2
			case AlignStretch:
				crossOffset = 0
			}

			// Add the "before" margin on the cross axis.
			if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
				crossOffset += childMargin.Top
			} else {
				crossOffset += childMargin.Left
			}

			// Store cross-axis offset in item.Offset
			if b.geom.direction == FlexRow || b.geom.direction == FlexRowReverse {
				item.Offset.Y = currentCrossOffset + crossOffset
			} else {
				item.Offset.X = currentCrossOffset + crossOffset
			}
		}
		currentCrossOffset += line.CrossSize + b.crossGap
	}
}

func proportionalShare(space Unit, weight, totalWeight int64) Unit {
	if weight <= math.MaxInt32 {
		return Unit(int64(space) * weight / totalWeight)
	}
	magnitude := int64(space)
	if magnitude < 0 {
		magnitude = -magnitude
	}
	hi, lo := bits.Mul64(uint64(magnitude), uint64(weight))
	share, _ := bits.Div64(hi, lo, uint64(totalWeight))
	if space < 0 {
		return -Unit(share)
	}
	return Unit(share)
}
