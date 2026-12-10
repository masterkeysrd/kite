package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type mockOverlayNode struct {
	mockNode
	anchor    *mockAnchor
	placement geom.Placement
	flip      bool
}

func (m *mockOverlayNode) AnchorBounds() (layout.Rect, bool) {
	if m.anchor == nil {
		return layout.Rect{}, false
	}
	return m.anchor.rect, true
}
func (m *mockOverlayNode) Placement() geom.Placement { return m.placement }
func (m *mockOverlayNode) Flip() bool                { return m.flip }
func (m *mockOverlayNode) LogicalNode() dom.Node     { return m }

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
			},
			firstChild: content,
		},
		anchor:    anchorV,
		placement: geom.PlacementTop,
		flip:      true,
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
		name      string
		anchor    layout.Rect
		placement geom.Placement
		expected  layout.Point
	}{
		{
			name:      "Vertical flip to Bottom (more space)",
			anchor:    layout.Rect{Origin: layout.Pt(10, 5), Size: layout.Sz(10, 2)},
			placement: geom.PlacementTop,
			expected:  layout.Pt(10, 7), // anchor.Y + anchor.H
		},
		{
			name:      "Vertical flip to Top (more space)",
			anchor:    layout.Rect{Origin: layout.Pt(10, 15), Size: layout.Sz(10, 2)},
			placement: geom.PlacementBottom,
			expected:  layout.Pt(10, 5), // anchor.Y - content.H
		},
		{
			name:      "Horizontal flip to Right (more space)",
			anchor:    layout.Rect{Origin: layout.Pt(5, 10), Size: layout.Sz(2, 10)},
			placement: geom.PlacementLeft,
			expected:  layout.Pt(7, 10), // anchor.X + anchor.W
		},
		{
			name:      "Horizontal flip to Left (more space)",
			anchor:    layout.Rect{Origin: layout.Pt(65, 10), Size: layout.Sz(2, 10)},
			placement: geom.PlacementRight,
			expected:  layout.Pt(67, 10), // Does not flip because it fits at Right.
		},
		{
			name:      "Horizontal flip to Right (more space) when at right edge",
			anchor:    layout.Rect{Origin: layout.Pt(75, 10), Size: layout.Sz(2, 10)},
			placement: geom.PlacementRight,
			expected:  layout.Pt(65, 10), // Still flips to Left because Right overflows.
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
						},
						firstChild: content,
					},
					anchor:    &mockAnchor{rect: tt.anchor},
					placement: tt.placement,
					flip:      true,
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
			anchor:    &mockAnchor{rect: layout.Rect{Origin: layout.Pt(20, 0), Size: layout.Sz(40, 24)}},
			placement: geom.PlacementBottom,
			flip:      true,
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
