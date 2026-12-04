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
