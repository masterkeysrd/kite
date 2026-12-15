package layout_test

import (
	"reflect"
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
		{"pair", 2},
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
			if tc.count == 1 || tc.count == 2 {
				general := layout.AcquireBoxFragmentBuilder(node, layout.ConstraintSpace{})
				for i := range 3 {
					general.AddChild(child, layout.Point{X: layout.Unit(i + 1)})
				}
				want := *general.ToFragment()
				want.Children = want.Children[:tc.count]
				if !reflect.DeepEqual(first, &want) {
					t.Error("packed box differs from general path")
				}
			}
			for i, link := range first.Children {
				if link.Fragment != child || link.Offset.X != layout.Unit(i+1) {
					t.Errorf("link %d changed after builder reuse: %v", i, link)
				}
			}
		})
	}
}

// BenchmarkBoxFragmentBuilderTwoChildren measures link ownership for a pair of children.
func BenchmarkBoxFragmentBuilderTwoChildren(b *testing.B) {
	node := &mockNode{style: &layout.Style{}}
	first, second := new(layout.Fragment), new(layout.Fragment)
	b.ReportAllocs()
	for b.Loop() {
		builder := layout.AcquireBoxFragmentBuilder(node, layout.ConstraintSpace{})
		builder.AddChild(first, layout.Point{})
		builder.AddChild(second, layout.Point{X: 1})
		builder.ToFragment()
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
