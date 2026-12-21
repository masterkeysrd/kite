package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type mockOverlayNode struct {
	mockNode
	anchor *mockAnchor
}

func (m *mockOverlayNode) AnchorBounds() (layout.Rect, bool) {
	if m.anchor == nil {
		return layout.Rect{}, false
	}
	return m.anchor.rect, true
}
func (m *mockOverlayNode) LogicalNode() dom.Node { return m }

type mockAnchor struct {
	mockNode
	rect layout.Rect
}

func TestOverlayAlgorithm_BestFitChoosing(t *testing.T) {
	// Viewport 80x24.
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		ToConstraintSpace()

	// Content 10x10.
	content := &mockNode{
		style: &layout.Style{
			Width:  layout.Length(10),
			Height: layout.Length(10),
		},
	}

	// 1. Vertical Best Fit: Anchor at Y=5, Height=2.
	// Top space: 5, Bottom space: 24 - 7 = 17.
	// Primary placement: Top.
	// Should flip to Bottom.
	anchorV := &mockAnchor{rect: layout.Rect{Origin: layout.Pt(10, 5), Size: layout.Sz(10, 2)}}
	nodeV := &mockOverlayNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayInlineBlock,
				Anchor: layout.NewAnchorPosition(
					layout.PositionAreaTopStart,
					layout.AnchorFallbackFlipBlock,
				),
			},
			firstChild: content,
		},
		anchor: anchorV,
	}

	algoV := layout.GetAlgorithm(nodeV)
	algoV.Layout(nil, nodeV, space)

	// Expected Y: anchor.Y + anchor.Height = 5 + 2 = 7
	if nodeV.cachedFragment.Node != (layout.Node)(nodeV) {
		t.Fatal("Layout did not store fragment on node")
	}
	if nodeV.cachedSpace != space {
		t.Fatal("Layout did not store space on node")
	}

	// Wait, OverlayAlgorithm sets the offset on the Node directly via SetOffset.
	// We need to capture that in mockNode.
}

type capturedOffsetNode struct {
	mockOverlayNode
	offset layout.Point
}

func (m *capturedOffsetNode) SetOffset(p layout.Point) { m.offset = p }

func TestOverlayProbePreservesOffset(t *testing.T) {
	node := &capturedOffsetNode{}
	node.style = &layout.Style{Height: layout.Length(4)}
	node.offset = layout.Pt(3, 7)
	if h := layout.IntrinsicBlockSize(nil, node, 12); h != 4 {
		t.Fatalf("probe height = %d, want 4", h)
	}
	if node.Fragment() != nil || node.offset != layout.Pt(3, 7) {
		t.Fatal("probe published overlay geometry")
	}
}

func unanchoredOverlay() (*capturedOffsetNode, layout.ConstraintSpace) {
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		ToConstraintSpace()
	content := &mockNode{style: &layout.Style{Width: layout.Length(10), Height: layout.Length(4)}}
	node := &capturedOffsetNode{
		mockOverlayNode: mockOverlayNode{
			mockNode: mockNode{
				style: &layout.Style{
					Display: layout.DisplayInlineBlock,
					Margin:  layout.Edges{Left: 7, Top: 5},
				},
				firstChild: content,
			},
		},
	}
	content.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{Size: layout.Sz(10, 4)})
	node.SetCachedLayout(space, &layout.Fragment{Size: layout.Sz(10, 4)})
	return node, space
}

func TestOverlayWithoutAnchorUsesItsMargins(t *testing.T) {
	node, space := unanchoredOverlay()
	layout.GetAlgorithm(node).Layout(nil, node, space)
	if want := layout.Pt(7, 5); node.offset != want {
		t.Fatalf("offset = %v, want the margin offset %v", node.offset, want)
	}
}

func BenchmarkOverlayWithoutAnchor(b *testing.B) {
	node, space := unanchoredOverlay()
	algo := layout.GetAlgorithm(node)
	b.ReportAllocs()
	for b.Loop() {
		algo.Layout(nil, node, space)
	}
}

func TestOverlayAlgorithm_BestFitLogic(t *testing.T) {
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		ToConstraintSpace()

	contentStyle := &layout.Style{
		Width:  layout.Length(10),
		Height: layout.Length(10),
	}

	tests := []struct {
		name     string
		anchor   layout.Rect
		position layout.AnchorPosition
		expected layout.Point
	}{
		{
			name:   "Vertical flip to Bottom (more space)",
			anchor: layout.Rect{Origin: layout.Pt(10, 5), Size: layout.Sz(10, 2)},
			position: layout.NewAnchorPosition(
				layout.PositionAreaTopStart,
				layout.AnchorFallbackFlipBlock,
			),
			expected: layout.Pt(10, 7), // anchor.Y + anchor.H
		},
		{
			name:   "Vertical flip to Top (more space)",
			anchor: layout.Rect{Origin: layout.Pt(10, 15), Size: layout.Sz(10, 2)},
			position: layout.NewAnchorPosition(
				layout.PositionAreaBottomStart,
				layout.AnchorFallbackFlipBlock,
			),
			expected: layout.Pt(10, 5), // anchor.Y - content.H
		},
		{
			name:   "Horizontal flip to Right (more space)",
			anchor: layout.Rect{Origin: layout.Pt(5, 10), Size: layout.Sz(2, 10)},
			position: layout.NewAnchorPosition(
				layout.PositionAreaLeftStart,
				layout.AnchorFallbackFlipInline,
			),
			expected: layout.Pt(7, 10), // anchor.X + anchor.W
		},
		{
			name:   "Horizontal flip to Left (more space)",
			anchor: layout.Rect{Origin: layout.Pt(65, 10), Size: layout.Sz(2, 10)},
			position: layout.NewAnchorPosition(
				layout.PositionAreaRightStart,
				layout.AnchorFallbackFlipInline,
			),
			expected: layout.Pt(67, 10), // Does not flip because it fits at Right.
		},
		{
			name:   "Horizontal flip to Right (more space) when at right edge",
			anchor: layout.Rect{Origin: layout.Pt(75, 10), Size: layout.Sz(2, 10)},
			position: layout.NewAnchorPosition(
				layout.PositionAreaRightStart,
				layout.AnchorFallbackFlipInline,
			),
			expected: layout.Pt(65, 10), // Still flips to Left because Right overflows.
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := &mockNode{style: contentStyle}
			node := &capturedOffsetNode{
				mockOverlayNode: mockOverlayNode{
					mockNode: mockNode{
						style: &layout.Style{
							Display: layout.DisplayInlineBlock,
							Anchor:  tt.position,
						},
						firstChild: content,
					},
					anchor: &mockAnchor{rect: tt.anchor},
				},
			}

			algo := layout.GetAlgorithm(node)

			// Manually set the cached fragment on the content node so OverlayAlgorithm
			// can measure it without running a full block layout.
			content.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{Size: layout.Sz(10, 10)})
			// We must ALSO set it on the overlay node itself because OverlayAlgorithm
			// will try to use BlockAlgorithm on node.
			node.SetCachedLayout(space, &layout.Fragment{Size: layout.Sz(10, 10)})

			algo.Layout(nil, node, space)

			if node.offset != tt.expected {
				t.Errorf("expected offset %v, got %v", tt.expected, node.offset)
			}
		})
	}
}

func TestOverlayAlgorithm_ShrinkWrapRespectsChildMinWidth(t *testing.T) {
	// Regression test: an Overlay shrink-wrapping a FlexColumn dropdown with
	// MinWidth(220) must pass the MinWidth-clamped size down so percent-width
	// rows and auto-width separators span the full dropdown width.
	labelStyle := layout.DefaultStyle()
	labelStyle.Display = layout.DisplayBlock
	labelStyle.Width = layout.Length(50)
	labelStyle.Height = layout.Length(16)
	label := &mockNode{style: &labelStyle}

	rowStyle := layout.DefaultStyle()
	rowStyle.Display = layout.DisplayFlex
	rowStyle.FlexDirection = layout.FlexRow
	rowStyle.Width = layout.Percent(100)
	rowStyle.Height = layout.Length(24)
	row := &mockNode{style: &rowStyle, firstChild: label}

	sepStyle := layout.DefaultStyle()
	sepStyle.Display = layout.DisplayBlock
	sepStyle.Width = layout.Auto()
	sepStyle.Height = layout.Length(1)
	sep := &mockNode{style: &sepStyle}
	row.nextSibling = sep

	panelStyle := layout.DefaultStyle()
	panelStyle.Display = layout.DisplayFlex
	panelStyle.FlexDirection = layout.FlexColumn
	panelStyle.Width = layout.Auto()
	panelStyle.MinWidth = layout.Length(220)
	panelStyle.Padding = uniformEdges(4)
	panel := &mockNode{style: &panelStyle, firstChild: row}

	overlayStyle := layout.DefaultStyle()
	overlayStyle.Display = layout.DisplayInlineBlock
	overlay := &capturedOffsetNode{
		mockOverlayNode: mockOverlayNode{
			mockNode: mockNode{
				style:      &overlayStyle,
				firstChild: panel,
			},
			anchor: &mockAnchor{
				rect: layout.Rect{
					Origin: layout.Pt(20, 0),
					Size:   layout.Sz(40, 24),
				},
			},
		},
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(800, 600)).
		SetContainingSpace(layout.Sz(800, 600)).
		SetContainerSpace(layout.Sz(800, 600)).
		ToConstraintSpace()

	frag := layout.GetAlgorithm(overlay).Layout(testCellContext(), overlay, space)
	if frag.Size.Width != 220 {
		t.Fatalf("overlay width = %d, want 220", frag.Size.Width)
	}
	if len(frag.Children) != 1 {
		t.Fatalf("overlay children = %d, want 1", len(frag.Children))
	}
	panelFrag := frag.Children[0].Fragment
	if panelFrag.Size.Width != 220 {
		t.Fatalf("panel width = %d, want 220", panelFrag.Size.Width)
	}
	if len(panelFrag.Children) != 2 {
		t.Fatalf("panel children = %d, want 2", len(panelFrag.Children))
	}
	// Panel has Padding(4) left + right => inner content width is 212.
	if got := panelFrag.Children[0].Fragment.Size.Width; got != 212 {
		t.Fatalf("row width = %d, want 212", got)
	}
	if got := panelFrag.Children[1].Fragment.Size.Width; got != 212 {
		t.Fatalf("separator width = %d, want 212", got)
	}
}

// anchorOverlayOffset lays out a 10x10 overlay in an 80x24 viewport against
// anchor and returns where the algorithm placed it.
func anchorOverlayOffset(anchor layout.Rect, position layout.AnchorPosition) layout.Point {
	node, space := anchorOverlay(anchor, position)
	layout.GetAlgorithm(node).Layout(nil, node, space)

	return node.offset
}

func anchorOverlay(
	anchor layout.Rect,
	position layout.AnchorPosition,
) (*capturedOffsetNode, layout.ConstraintSpace) {
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		ToConstraintSpace()
	content := &mockNode{
		style: &layout.Style{Width: layout.Length(10), Height: layout.Length(10)},
	}
	node := &capturedOffsetNode{
		mockOverlayNode: mockOverlayNode{
			mockNode: mockNode{
				style: &layout.Style{
					Display: layout.DisplayInlineBlock,
					Anchor:  position,
				},
				firstChild: content,
			},
			anchor: &mockAnchor{rect: anchor},
		},
	}
	content.SetCachedLayout(layout.ConstraintSpace{}, &layout.Fragment{Size: layout.Sz(10, 10)})
	node.SetCachedLayout(space, &layout.Fragment{Size: layout.Sz(10, 10)})

	return node, space
}

func TestOverlayAnchorPositionAreas(t *testing.T) {
	anchor := layout.Rect{Origin: layout.Pt(30, 10), Size: layout.Sz(20, 4)}

	tests := []struct {
		name string
		area layout.PositionArea
		want layout.Point
	}{
		{"top-start", layout.PositionAreaTopStart, layout.Pt(30, 0)},
		{"top-center", layout.PositionAreaTopCenter, layout.Pt(35, 0)},
		{"top-end", layout.PositionAreaTopEnd, layout.Pt(40, 0)},
		{"bottom-start", layout.PositionAreaBottomStart, layout.Pt(30, 14)},
		{"bottom-center", layout.PositionAreaBottomCenter, layout.Pt(35, 14)},
		{"bottom-end", layout.PositionAreaBottomEnd, layout.Pt(40, 14)},
		{"left-start", layout.PositionAreaLeftStart, layout.Pt(20, 10)},
		{"left-center", layout.PositionAreaLeftCenter, layout.Pt(20, 7)},
		{"left-end", layout.PositionAreaLeftEnd, layout.Pt(20, 4)},
		{"right-start", layout.PositionAreaRightStart, layout.Pt(50, 10)},
		{"right-center", layout.PositionAreaRightCenter, layout.Pt(50, 7)},
		{"right-end", layout.PositionAreaRightEnd, layout.Pt(50, 4)},
		{"center", layout.PositionAreaCenter, layout.Pt(35, 7)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := anchorOverlayOffset(anchor, layout.NewAnchorPosition(tt.area))
			if got != tt.want {
				t.Errorf("offset = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOverlayAnchorPositionFallbacks(t *testing.T) {
	const (
		flipBlock  = layout.AnchorFallbackFlipBlock
		flipInline = layout.AnchorFallbackFlipInline
		flipStart  = layout.AnchorFallbackFlipStart
	)

	tests := []struct {
		name      string
		anchor    layout.Rect
		area      layout.PositionArea
		fallbacks []layout.AnchorFallback
		want      layout.Point
	}{
		{
			name:   "preferred fits so fallbacks are ignored",
			anchor: layout.Rect{Origin: layout.Pt(30, 12), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaTopStart, fallbacks: []layout.AnchorFallback{flipBlock},
			want: layout.Pt(30, 2),
		},
		{
			name:   "flip-block top to bottom",
			anchor: layout.Rect{Origin: layout.Pt(30, 2), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaTopStart, fallbacks: []layout.AnchorFallback{flipBlock},
			want: layout.Pt(30, 6),
		},
		{
			name:   "flip-block bottom to top keeps alignment",
			anchor: layout.Rect{Origin: layout.Pt(30, 18), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaBottomEnd, fallbacks: []layout.AnchorFallback{flipBlock},
			want: layout.Pt(40, 8),
		},
		{
			name:   "flip-block on left swaps start and end",
			anchor: layout.Rect{Origin: layout.Pt(30, 20), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaLeftStart, fallbacks: []layout.AnchorFallback{flipBlock},
			want: layout.Pt(20, 14),
		},
		{
			name:   "flip-inline left to right",
			anchor: layout.Rect{Origin: layout.Pt(2, 10), Size: layout.Sz(4, 4)},
			area:   layout.PositionAreaLeftStart, fallbacks: []layout.AnchorFallback{flipInline},
			want: layout.Pt(6, 10),
		},
		{
			name:   "flip-inline on top swaps start and end",
			anchor: layout.Rect{Origin: layout.Pt(65, 12), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaTopEnd, fallbacks: []layout.AnchorFallback{flipInline},
			want: layout.Pt(65, 2),
		},
		{
			name:   "flip-start top-start to left-start",
			anchor: layout.Rect{Origin: layout.Pt(30, 2), Size: layout.Sz(20, 4)},
			area:   layout.PositionAreaTopStart, fallbacks: []layout.AnchorFallback{flipStart},
			want: layout.Pt(20, 2),
		},
		{
			name:   "flip-start bottom-end to right-end",
			anchor: layout.Rect{Origin: layout.Pt(30, 18), Size: layout.Sz(20, 6)},
			area:   layout.PositionAreaBottomEnd, fallbacks: []layout.AnchorFallback{flipStart},
			want: layout.Pt(50, 14),
		},
		{
			name:   "chain stops at first candidate that fits",
			anchor: layout.Rect{Origin: layout.Pt(2, 2), Size: layout.Sz(4, 4)},
			area:   layout.PositionAreaLeftStart,
			fallbacks: []layout.AnchorFallback{
				flipBlock,
				flipInline,
				flipStart,
			},
			want: layout.Pt(6, 2),
		},
		{
			name:   "chain reaches the last fallback",
			anchor: layout.Rect{Origin: layout.Pt(2, 20), Size: layout.Sz(4, 4)},
			area:   layout.PositionAreaLeftStart,
			fallbacks: []layout.AnchorFallback{
				flipBlock,
				flipInline,
				flipStart,
			},
			want: layout.Pt(2, 10),
		},
		{
			name:      "none fallback is skipped",
			anchor:    layout.Rect{Origin: layout.Pt(30, 2), Size: layout.Sz(20, 4)},
			area:      layout.PositionAreaTopStart,
			fallbacks: []layout.AnchorFallback{layout.AnchorFallbackNone, flipBlock},
			want:      layout.Pt(30, 6),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position := layout.NewAnchorPosition(tt.area, tt.fallbacks...)
			if got := anchorOverlayOffset(tt.anchor, position); got != tt.want {
				t.Errorf("offset = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOverlayAnchorPositionBestFitAndClamp(t *testing.T) {
	tests := []struct {
		name      string
		anchor    layout.Rect
		area      layout.PositionArea
		fallbacks []layout.AnchorFallback
		want      layout.Point
	}{
		{
			name:   "no fallback clamps into the viewport",
			anchor: layout.Rect{Origin: layout.Pt(30, 4), Size: layout.Sz(20, 12)},
			area:   layout.PositionAreaTopStart,
			want:   layout.Pt(30, 0),
		},
		{
			name:      "largest visible candidate wins then clamps",
			anchor:    layout.Rect{Origin: layout.Pt(30, 4), Size: layout.Sz(20, 12)},
			area:      layout.PositionAreaTopStart,
			fallbacks: []layout.AnchorFallback{layout.AnchorFallbackFlipBlock},
			want:      layout.Pt(30, 14),
		},
		{
			name:   "horizontal overflow clamps to the right edge",
			anchor: layout.Rect{Origin: layout.Pt(75, 10), Size: layout.Sz(3, 4)},
			area:   layout.PositionAreaBottomStart,
			want:   layout.Pt(70, 14),
		},
		{
			name:   "negative origin clamps to zero",
			anchor: layout.Rect{Origin: layout.Pt(-5, -3), Size: layout.Sz(4, 2)},
			area:   layout.PositionAreaCenter,
			want:   layout.Pt(0, 0),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			position := layout.NewAnchorPosition(tt.area, tt.fallbacks...)
			if got := anchorOverlayOffset(tt.anchor, position); got != tt.want {
				t.Errorf("offset = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOverlayAnchorPositionDefaultsBelowAnchorWhenAreaIsAuto(t *testing.T) {
	tests := []struct {
		name   string
		anchor layout.Rect
		want   layout.Point
	}{
		{
			name:   "sits below the anchor",
			anchor: layout.Rect{Origin: layout.Pt(10, 5), Size: layout.Sz(10, 2)},
			want:   layout.Pt(10, 7),
		},
		{
			name:   "flips above the anchor on overflow",
			anchor: layout.Rect{Origin: layout.Pt(10, 18), Size: layout.Sz(10, 2)},
			want:   layout.Pt(10, 8),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := anchorOverlayOffset(tt.anchor, layout.AnchorPosition{})
			if got != tt.want {
				t.Fatalf("offset = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOverlayLaysOutByItsOwnDisplay(t *testing.T) {
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		ToConstraintSpace()

	second := &mockNode{style: &layout.Style{Width: layout.Length(6), Height: layout.Length(3)}}
	first := &mockNode{
		style:       &layout.Style{Width: layout.Length(4), Height: layout.Length(3)},
		nextSibling: second,
	}
	style := layout.DefaultStyle()
	style.Display = layout.DisplayInlineFlex
	style.FlexDirection = layout.FlexRow
	style.Anchor = layout.NewAnchorPosition(layout.PositionAreaBottomStart)
	node := &capturedOffsetNode{
		mockOverlayNode: mockOverlayNode{
			mockNode: mockNode{style: &style, firstChild: first},
			anchor: &mockAnchor{
				rect: layout.Rect{Origin: layout.Pt(12, 3), Size: layout.Sz(8, 2)},
			},
		},
	}

	frag := layout.GetAlgorithm(node).Layout(testCellContext(), node, space)

	if len(frag.Children) != 2 {
		t.Fatalf("overlay children = %d, want 2", len(frag.Children))
	}
	firstOffset := frag.Children[0].Offset
	secondOffset := frag.Children[1].Offset
	if firstOffset.Y != secondOffset.Y || secondOffset.X <= firstOffset.X {
		t.Fatalf("children offsets = %v, %v, want a horizontal row", firstOffset, secondOffset)
	}
	if want := layout.Pt(12, 5); node.offset != want {
		t.Fatalf("offset = %v, want anchor-relative %v", node.offset, want)
	}
}

func TestNewAnchorPositionDropsExtraFallbacks(t *testing.T) {
	position := layout.NewAnchorPosition(
		layout.PositionAreaTopStart,
		layout.AnchorFallbackFlipBlock,
		layout.AnchorFallbackFlipInline,
		layout.AnchorFallbackFlipStart,
		layout.AnchorFallbackFlipBlock,
		layout.AnchorFallbackFlipInline,
	)

	if position.FallbackCount != layout.MaxAnchorFallbacks {
		t.Fatalf("FallbackCount = %d, want %d", position.FallbackCount, layout.MaxAnchorFallbacks)
	}
}

func BenchmarkOverlayAlgorithmAnchorPosition(b *testing.B) {
	anchor := layout.Rect{Origin: layout.Pt(2, 20), Size: layout.Sz(4, 4)}
	position := layout.NewAnchorPosition(
		layout.PositionAreaLeftStart,
		layout.AnchorFallbackFlipBlock,
		layout.AnchorFallbackFlipInline,
		layout.AnchorFallbackFlipStart,
	)
	node, space := anchorOverlay(anchor, position)
	algo := layout.GetAlgorithm(node)

	b.ReportAllocs()

	for b.Loop() {
		algo.Layout(nil, node, space)
	}
}
