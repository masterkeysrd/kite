package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func TestGridAlgorithm_Layout(t *testing.T) {
	newNode := func(width, height int) *mockNode {
		return &mockNode{
			style: &layout.Style{
				Width:  layout.Length(layout.Unit(width)),
				Height: layout.Length(layout.Unit(height)),
			},
		}
	}

	t.Run("2x2 1fr tracks", func(t *testing.T) {
		c4 := newNode(5, 1)
		c3 := newNode(5, 1)
		c2 := newNode(5, 1)
		c1 := newNode(5, 1)

		c1.nextSibling = c2
		c2.nextSibling = c3
		c3.nextSibling = c4

		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: repeatTracks(2, layout.Fr(1)),
				GridTemplateRows:    repeatTracks(2, layout.Fr(1)),
				Width:               layout.Length(20),
				Height:              layout.Length(10),
			},
			firstChild: c1,
		}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).
			SetContainingSpace(layout.Sz(20, 10)).
			SetContainerSpace(layout.Sz(20, 10)).
			SetIsFixedInlineSize(true).
			SetIsFixedBlockSize(true).
			ToConstraintSpace()

		algo := layout.GetAlgorithm(parent)
		ctx := &layout.Context{}
		frag := algo.Layout(ctx, parent, space)

		if frag.Size.Width != 20 || frag.Size.Height != 10 {
			t.Errorf("expected parent size 20x10, got %dx%d", frag.Size.Width, frag.Size.Height)
		}

		if len(frag.Children) != 4 {
			t.Fatalf("expected 4 children, got %d", len(frag.Children))
		}

		// Each child should be 10x5 (20/2 x 10/2)
		for i, child := range frag.Children {
			if child.Fragment.Size.Width != 10 || child.Fragment.Size.Height != 5 {
				t.Errorf("child %d: expected size 10x5, got %dx%d", i, child.Fragment.Size.Width, child.Fragment.Size.Height)
			}
		}

		// Check offsets
		expectedOffsets := []layout.Point{
			{X: 0, Y: 0}, {X: 10, Y: 0},
			{X: 0, Y: 5}, {X: 10, Y: 5},
		}
		for i, child := range frag.Children {
			if child.Offset != expectedOffsets[i] {
				t.Errorf("child %d: expected offset %v, got %v", i, expectedOffsets[i], child.Offset)
			}
		}
	})

	t.Run("auto track expansion", func(t *testing.T) {
		c1 := newNode(15, 2)
		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: []layout.GridTrackSize{layout.Auto()},
				Width:               layout.Content(),
				Height:              layout.Auto(),
			},
			firstChild: c1,
		}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).
			SetContainerSpace(layout.Sz(100, 100)).
			ToConstraintSpace()

		algo := layout.GetAlgorithm(parent)
		ctx := &layout.Context{}
		frag := algo.Layout(ctx, parent, space)

		// Parent should expand to fit c1 (15x2)
		if frag.Size.Width != 15 || frag.Size.Height != 2 {
			t.Errorf("expected parent size 15x2, got %dx%d", frag.Size.Width, frag.Size.Height)
		}
	})

	t.Run("gaps", func(t *testing.T) {
		c1 := newNode(5, 5)
		c2 := newNode(5, 5)
		c1.nextSibling = c2

		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: repeatTracks(2, layout.Length(5)),
				GridColumnGap:       2,
				Width:               layout.Content(), // Use Content to test shrink-wrap
				Height:              layout.Auto(),
			},
			firstChild: c1,
		}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).
			SetContainerSpace(layout.Sz(100, 100)).
			ToConstraintSpace()

		algo := layout.GetAlgorithm(parent)
		ctx := &layout.Context{}
		frag := algo.Layout(ctx, parent, space)

		// Width should be 5 + 2 + 5 = 12
		if frag.Size.Width != 12 {
			t.Errorf("expected parent width 12, got %d", frag.Size.Width)
		}

		if frag.Children[1].Offset.X != 7 {
			t.Errorf("expected second child offset X=7, got %d", frag.Children[1].Offset.X)
		}
	})

	t.Run("Width:Auto fills available width", func(t *testing.T) {
		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: []layout.GridTrackSize{layout.Fr(1)},
				Width:               layout.Auto(),
			},
		}
		space := layout.NewConstraintSpaceBuilder(layout.Sz(85, 54)).
			SetContainerSpace(layout.Sz(85, 54)).
			ToConstraintSpace()
		algo := layout.GetAlgorithm(parent)
		frag := algo.Layout(&layout.Context{}, parent, space)
		if frag.Size.Width != 85 {
			t.Errorf("expected width 85 (fill available), got %d", frag.Size.Width)
		}
	})

	t.Run("Indefinite height with 100% height child", func(t *testing.T) {
		// Child with 100% height
		c1 := &mockNode{
			style: &layout.Style{
				Display: layout.DisplayBlock,
				Height:  layout.Percent(100),
				Width:   layout.Percent(100),
			},
		}
		// Content of child (in reality another node, but we use IntrinsicBlockSize)
		// We'll give it a mockable intrinsic size if we can,
		// but mockNode doesn't support setting IntrinsicBlockSize easily without code changes.
		// Wait, IntrinsicBlockSize calls Layout on the node.
		// Our mockNode returns its cached fragment.

		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateRows:    []layout.GridTrackSize{layout.Auto()},
				GridTemplateColumns: []layout.GridTrackSize{layout.Fr(1)},
				Height:              layout.Auto(),
			},
			firstChild: c1,
		}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
		algo := layout.GetAlgorithm(parent)

		// This should NOT panic or hang even if the child wants 100% of an indefinite height.
		frag := algo.Layout(&layout.Context{}, parent, space)

		// Size should be at least 0.
		if frag.Size.Height < 0 {
			t.Errorf("expected non-negative height, got %d", frag.Size.Height)
		}
	})

	t.Run("Mixed tracks: Fixed, Auto, Fr", func(t *testing.T) {
		// c1 in Fixed(10)
		c1 := newNode(5, 1)
		// c2 in Auto (should expand to 15)
		c2 := newNode(15, 1)
		// c3 in Fr(1) (should take remaining)
		c3 := newNode(5, 1)

		c1.nextSibling = c2
		c2.nextSibling = c3

		parent := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: []layout.GridTrackSize{layout.Length(10), layout.Auto(), layout.Fr(1)},
				Width:               layout.Length(40),
			},
			firstChild: c1,
		}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(40, 10)).ToConstraintSpace()
		algo := layout.GetAlgorithm(parent)
		frag := algo.Layout(&layout.Context{}, parent, space)

		// colWidths:
		// 1: Fixed 10
		// 2: Auto (min-content 15) -> 15
		// 3: Fr(1) -> remaining (40 - 10 - 15 = 15)

		if len(frag.Children) != 3 {
			t.Fatalf("expected 3 children, got %d", len(frag.Children))
		}

		widths := []layout.Unit{10, 15, 15}
		offsets := []layout.Unit{0, 10, 25}

		for i, child := range frag.Children {
			if child.Fragment.Size.Width != widths[i] {
				t.Errorf("child %d: expected width %d, got %d", i, widths[i], child.Fragment.Size.Width)
			}
			if child.Offset.X != offsets[i] {
				t.Errorf("child %d: expected offset X %d, got %d", i, offsets[i], child.Offset.X)
			}
		}
	})
}

func TestGridAlgorithm_ComputeMinMaxSizes(t *testing.T) {
	newNode := func(width, height int) *mockNode {
		return &mockNode{
			style: &layout.Style{
				Width:  layout.Length(layout.Unit(width)),
				Height: layout.Length(layout.Unit(height)),
			},
		}
	}

	c1 := newNode(10, 1)
	c2 := newNode(20, 1)
	c1.nextSibling = c2

	parent := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: []layout.GridTrackSize{layout.Auto(), layout.Auto()},
			GridColumnGap:       5,
		},
		firstChild: c1,
	}

	algo := &layout.GridAlgorithm{}
	ctx := &layout.Context{}
	sizes := algo.ComputeMinMaxSizes(ctx, parent)

	// Max should be 10 + 5 + 20 = 35
	if sizes.Max != 35 {
		t.Errorf("expected max-content 35, got %d", sizes.Max)
	}
}

func TestGridAlgorithm_Rendering(t *testing.T) {
	// Simulate a box with text "A" inside a grid
	c1 := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Percent(100),
			Height:  layout.Percent(100),
		},
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: []layout.GridTrackSize{layout.Length(10)},
			GridTemplateRows:    []layout.GridTrackSize{layout.Length(5)},
			Padding:             uniformEdges(1),
		},
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	ctx := &layout.Context{}
	frag := algo.Layout(ctx, parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0]
	// Insets = 1 (padding) + 0 (no border) = 1
	if childFrag.Offset.X != 1 || childFrag.Offset.Y != 1 {
		t.Errorf("expected child offset (1, 1), got %v", childFrag.Offset)
	}

	// Track is 10. Item is 100%. So child size should be 10.
	if childFrag.Fragment.Size.Width != 10 || childFrag.Fragment.Size.Height != 5 {
		t.Errorf("expected child size 10x5, got %dx%d", childFrag.Fragment.Size.Width, childFrag.Fragment.Size.Height)
	}
}

func TestGridAlgorithm_ExplicitPlacement(t *testing.T) {
	newNode := func(_ string) *mockNode {
		return &mockNode{
			style: &layout.Style{
				Display: layout.DisplayBlock,
			},
		}
	}

	// c1 at (2, 2) - 1-based coordinates in CSS
	c1 := newNode("c1")
	c1.style.GridColumn = layout.GridPlacement{Start: 2}
	c1.style.GridRow = layout.GridPlacement{Start: 2}

	parent := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: []layout.GridTrackSize{layout.Length(10), layout.Length(10)},
			GridTemplateRows:    []layout.GridTrackSize{layout.Length(5), layout.Length(5)},
			GridColumnGap:       2,
			GridRowGap:          1,
		},
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(30, 20)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	ctx := &layout.Context{}
	frag := algo.Layout(ctx, parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0]
	// Offset should be:
	// X = colWidths[0] + colGap = 10 + 2 = 12
	// Y = rowHeights[0] + rowGap = 5 + 1 = 6
	if childFrag.Offset.X != 12 || childFrag.Offset.Y != 6 {
		t.Errorf("expected child offset (12, 6), got %v", childFrag.Offset)
	}
}

func BenchmarkGridLayout_10x10(b *testing.B) {
	// Create a 10x10 grid with 100 items
	var items []layout.Node
	for range 100 {
		items = append(items, &mockNode{
			style: &layout.Style{
				Display: layout.DisplayBlock,
				Width:   layout.Percent(100),
				Height:  layout.Percent(100),
			},
		})
	}

	// Link siblings
	for i := 0; i < len(items)-1; i++ {
		items[i].(*mockNode).nextSibling = items[i+1]
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: repeatTracks(10, layout.Fr(1)),
			Width:               layout.Length(100),
			Height:              layout.Auto(),
		},
		firstChild: items[0],
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	ctx := &layout.Context{}

	b.ResetTimer()
	for b.Loop() {
		// Clear cache manually to benchmark pure layout time
		for _, item := range items {
			mn := item.(*mockNode)
			mn.cachedFragment = nil
		}
		parent.cachedFragment = nil

		algo := layout.GetAlgorithm(parent)
		_ = algo.Layout(ctx, parent, space)
	}
}

func BenchmarkGridLayout_Complex(b *testing.B) {
	// Create a complex grid with spanning items
	var items []layout.Node
	for i := range 20 {
		item := &mockNode{
			style: &layout.Style{
				Display: layout.DisplayBlock,
				Width:   layout.Percent(100),
				Height:  layout.Percent(100),
			},
		}
		if i%5 == 0 {
			item.style.GridColumn = layout.GridPlacement{Span: 2}
		}
		items = append(items, item)
	}

	// Link siblings
	for i := 0; i < len(items)-1; i++ {
		items[i].(*mockNode).nextSibling = items[i+1]
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: repeatTracks(4, layout.Fr(1)),
			GridColumnGap:       1,
			GridRowGap:          1,
			Width:               layout.Length(100),
			Height:              layout.Auto(),
		},
		firstChild: items[0],
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	ctx := &layout.Context{}

	b.ResetTimer()
	for b.Loop() {
		for _, item := range items {
			mn := item.(*mockNode)
			mn.cachedFragment = nil
		}
		parent.cachedFragment = nil

		algo := layout.GetAlgorithm(parent)
		_ = algo.Layout(ctx, parent, space)
	}
}

func repeatTracks(count int, track layout.GridTrackSize) []layout.GridTrackSize {
	tracks := make([]layout.GridTrackSize, count)
	for i := range tracks {
		tracks[i] = track
	}
	return tracks
}

func TestGridAlgorithm_ClippedInputDoesNotExpandFrTrack(t *testing.T) {
	// Simulates a TextInput (Width: 100%, OverflowX: Clip) containing wide unwrapped
	// text inside a FlexColumn card in a 1fr 1fr CSS Grid.
	wideContent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(400),
			Height:  layout.Length(20),
		},
	}
	input := &mockNode{
		style: &layout.Style{
			Display:   layout.DisplayBlock,
			Width:     layout.Percent(100),
			OverflowX: layout.OverflowClip,
		},
		firstChild: wideContent,
	}
	card1 := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayFlex,
			FlexDirection: layout.FlexColumn,
		},
		firstChild: input,
	}
	card2 := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayFlex,
			FlexDirection: layout.FlexColumn,
		},
	}
	card1.nextSibling = card2

	grid := &mockNode{
		style: &layout.Style{
			Display:             layout.DisplayGrid,
			GridTemplateColumns: []layout.GridTrackSize{layout.Fr(1), layout.Fr(1)},
			GridColumnGap:       10,
		},
		firstChild: card1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(210, 100)).ToConstraintSpace()
	frag := layout.GetAlgorithm(grid).Layout(testCellContext(), grid, space)
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 grid children, got %d", len(frag.Children))
	}
	if frag.Children[0].Fragment.Size.Width != 100 || frag.Children[1].Fragment.Size.Width != 100 {
		t.Fatalf("1fr tracks expanded past 100px: col0=%d col1=%d",
			frag.Children[0].Fragment.Size.Width, frag.Children[1].Fragment.Size.Width)
	}
}

func TestGridAlgorithm_FrTrackCSSMinWidthAndEqualShares(t *testing.T) {
	t.Run("explicit min-width 0 overrides automatic min-content floor", func(t *testing.T) {
		wide := &mockNode{style: &layout.Style{Display: layout.DisplayBlock, Width: layout.Length(300), Height: layout.Length(10)}}
		c1 := &mockNode{
			style:      &layout.Style{Display: layout.DisplayBlock, MinWidth: layout.Length(0), OverflowX: layout.OverflowVisible},
			firstChild: wide,
		}
		c2 := &mockNode{style: &layout.Style{Display: layout.DisplayBlock}}
		c1.nextSibling = c2

		grid := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: []layout.GridTrackSize{layout.Fr(1), layout.Fr(1)},
				GridColumnGap:       10,
			},
			firstChild: c1,
		}
		frag := layout.GetAlgorithm(grid).Layout(testCellContext(), grid, layout.NewConstraintSpaceBuilder(layout.Sz(210, 50)).ToConstraintSpace())
		if frag.Children[0].Fragment.Size.Width != 100 || frag.Children[1].Fragment.Size.Width != 100 {
			t.Fatalf("expected equal 100/100 1fr tracks with min-width:0, got %d/%d",
				frag.Children[0].Fragment.Size.Width, frag.Children[1].Fragment.Size.Width)
		}
	})

	t.Run("unequal min-content below fr share still yields equal 1fr tracks", func(t *testing.T) {
		c1 := &mockNode{
			style:      &layout.Style{Display: layout.DisplayBlock},
			firstChild: &mockNode{style: &layout.Style{Display: layout.DisplayBlock, Width: layout.Length(80), Height: layout.Length(10)}},
		}
		c2 := &mockNode{
			style:      &layout.Style{Display: layout.DisplayBlock},
			firstChild: &mockNode{style: &layout.Style{Display: layout.DisplayBlock, Width: layout.Length(20), Height: layout.Length(10)}},
		}
		c1.nextSibling = c2

		grid := &mockNode{
			style: &layout.Style{
				Display:             layout.DisplayGrid,
				GridTemplateColumns: []layout.GridTrackSize{layout.Fr(1), layout.Fr(1)},
			},
			firstChild: c1,
		}
		frag := layout.GetAlgorithm(grid).Layout(testCellContext(), grid, layout.NewConstraintSpaceBuilder(layout.Sz(200, 50)).ToConstraintSpace())
		if frag.Children[0].Fragment.Size.Width != 100 || frag.Children[1].Fragment.Size.Width != 100 {
			t.Fatalf("expected equal 100/100 1fr tracks (CSS Grid §11.7.1), got %d/%d",
				frag.Children[0].Fragment.Size.Width, frag.Children[1].Fragment.Size.Width)
		}
	})
}
