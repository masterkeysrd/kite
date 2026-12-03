package layout_test

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
)

func TestResolveTrackSizes(t *testing.T) {
	tests := []struct {
		name      string
		templates []style.GridTrackSize
		available layout.Unit
		gap       layout.Unit
		want      []layout.Unit
	}{
		{
			name:      "Fixed sizes",
			templates: []style.GridTrackSize{style.Cells(10), style.Cells(20)},
			available: 100,
			gap:       0,
			want:      []layout.Unit{10, 20},
		},
		{
			name:      "Percentage sizes",
			templates: []style.GridTrackSize{style.Percent(50), style.Percent(25)},
			available: 100,
			gap:       0,
			want:      []layout.Unit{50, 25},
		},
		{
			name:      "Mixed with gap",
			templates: []style.GridTrackSize{style.Cells(10), style.Percent(50)},
			available: 100,
			gap:       5,
			// contentAvailable = 100 - 5 = 95
			// Percent(50) of 95 = 47
			want: []layout.Unit{10, 47},
		},
		{
			name:      "Auto and Fr reserved",
			templates: []style.GridTrackSize{style.Auto, style.Fr(1)},
			available: 100,
			gap:       0,
			want:      []layout.Unit{0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := layout.ResolveTrackSizes(tt.templates, tt.available, tt.gap)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ResolveTrackSizes() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGridBuilder_PlaceItems(t *testing.T) {
	// Helper to create nodes with specific grid styles
	newNode := func(col, row style.GridPlacement) *mockNode {
		return &mockNode{
			style: &style.Computed{
				GridColumn: col,
				GridRow:    row,
			},
		}
	}

	type placement struct {
		offset layout.Point
		size   layout.Size
	}
	tests := []struct {
		name     string
		tmplCols []style.GridTrackSize
		children []*mockNode
		want     []placement
	}{
		{
			name: "Fully explicit",
			children: []*mockNode{
				newNode(style.GridPlacement{Start: 1}, style.GridPlacement{Start: 1}),
				newNode(style.GridPlacement{Start: 2}, style.GridPlacement{Start: 2}),
			},
			want: []placement{
				{layout.Pt(0, 0), layout.Sz(0, 0)},
				{layout.Pt(1, 1), layout.Sz(0, 0)},
			},
		},
		{
			name: "Mixed explicit and implicit",
			children: []*mockNode{
				// Item 1: Explicitly at (1, 1)
				newNode(style.GridPlacement{Start: 1}, style.GridPlacement{Start: 1}),
				// Item 2: Auto
				newNode(style.GridPlacement{}, style.GridPlacement{}),
			},
			tmplCols: []style.GridTrackSize{style.Auto, style.Auto},
			want: []placement{
				{layout.Pt(0, 0), layout.Sz(0, 0)},
				{layout.Pt(1, 0), layout.Sz(0, 0)},
			},
		},
		{
			name: "Implicit with spans",
			children: []*mockNode{
				// Item 1: span 2 cols
				newNode(style.GridPlacement{Span: 2}, style.GridPlacement{}),
				// Item 2: auto
				newNode(style.GridPlacement{}, style.GridPlacement{}),
			},
			tmplCols: []style.GridTrackSize{style.Auto, style.Auto},
			want: []placement{
				{layout.Pt(0, 0), layout.Sz(1, 0)},
				{layout.Pt(0, 1), layout.Sz(0, 0)},
			},
		},
		{
			name: "Explicit overlaps / gaps",
			children: []*mockNode{
				// Item 1: (2, 1)
				newNode(style.GridPlacement{Start: 2}, style.GridPlacement{Start: 1}),
				// Item 2: Auto
				newNode(style.GridPlacement{}, style.GridPlacement{}),
			},
			want: []placement{
				{layout.Pt(1, 0), layout.Sz(0, 0)},
				{layout.Pt(0, 0), layout.Sz(0, 0)},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Link children
			var first *mockNode
			if len(tt.children) > 0 {
				first = tt.children[0]
				for i := 0; i < len(tt.children)-1; i++ {
					tt.children[i].nextSibling = tt.children[i+1]
				}
			}

			parent := &mockNode{
				style: &style.Computed{
					Display:             style.DisplayGrid,
					GridTemplateColumns: tt.tmplCols,
					GridColumnGap:       1,
					GridRowGap:          1,
				},
				firstChild: first,
			}

			space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 10)).ToConstraintSpace()
			frag := layout.GetAlgorithm(parent).Layout(&layout.Context{}, parent, space)
			if len(frag.Children) != len(tt.want) {
				t.Fatalf("expected %d items, got %d", len(tt.want), len(frag.Children))
			}
			for i, child := range frag.Children {
				if child.Fragment.Node != tt.children[i] {
					t.Errorf("item %d: unexpected child identity", i)
				}
				if got := (placement{child.Offset, child.Fragment.Size}); got != tt.want[i] {
					t.Errorf("item %d: got %+v, want %+v", i, got, tt.want[i])
				}
			}
		})
	}
}
