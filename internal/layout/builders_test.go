package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func TestBoxFragmentBuilderOwnsLinks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"empty", 0},
		{"single", 1},
		{"multiple", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := &mockNode{style: &layout.Style{}}
			child := &layout.Fragment{}
			build := func(f *layout.Fragment) *layout.Fragment {
				builder := layout.AcquireBoxFragmentBuilder(node, layout.ConstraintSpace{})
				for i := range tc.count {
					builder.AddChild(f, layout.Point{X: layout.Unit(i + 1)})
				}
				return builder.ToFragment()
			}
			first := build(child)
			build(&layout.Fragment{})
			if len(first.Children) != tc.count {
				t.Fatalf("got %d child links, want %d", len(first.Children), tc.count)
			}
			for i, link := range first.Children {
				if link.Fragment != child || link.Offset.X != layout.Unit(i+1) {
					t.Errorf("link %d changed after builder reuse: %v", i, link)
				}
			}
		})
	}
}

func BenchmarkBoxFragmentBuilderSingleChild(b *testing.B) {
	node := &mockNode{style: &layout.Style{}}
	child := &layout.Fragment{}
	b.ReportAllocs()
	for b.Loop() {
		builder := layout.AcquireBoxFragmentBuilder(node, layout.ConstraintSpace{})
		builder.AddChild(child, layout.Point{})
		builder.ToFragment()
	}
}
