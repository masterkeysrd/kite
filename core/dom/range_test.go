package dom

import (
	"errors"
	"testing"
)

type rangeNode struct {
	Node
	id int
}

func (n *rangeNode) IsSameNode(other Node) bool {
	o, ok := other.(*rangeNode)

	return ok && n.id == o.id
}

func TestNewStaticRangeErrors(t *testing.T) {
	n := &rangeNode{}
	for _, tc := range []struct {
		name string
		init StaticRangeInit
		want error
	}{
		{name: "nil start", init: StaticRangeInit{EndContainer: n}, want: TypeError},
		{name: "nil end", init: StaticRangeInit{StartContainer: n}, want: TypeError},
		{
			name: "negative start",
			init: StaticRangeInit{StartContainer: n, StartOffset: -1, EndContainer: n},
			want: IndexSizeError,
		},
		{
			name: "negative end",
			init: StaticRangeInit{StartContainer: n, EndContainer: n, EndOffset: -1},
			want: IndexSizeError,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewStaticRange(tc.init)
			if r != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got (%v, %v), want (nil, %v)", r, err, tc.want)
			}
		})
	}
}

func TestStaticRangeBoundaries(t *testing.T) {
	start := &rangeNode{id: 1}
	for _, tc := range []struct {
		name      string
		end       Node
		offset    int
		collapsed bool
	}{
		{name: "same node", end: start, offset: 3, collapsed: true},
		{name: "same identity", end: &rangeNode{id: 1}, offset: 3, collapsed: true},
		{name: "different node", end: &rangeNode{id: 2}, offset: 3},
		{name: "reversed offsets", end: start, offset: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			init := StaticRangeInit{
				StartContainer: start,
				StartOffset:    3,
				EndContainer:   tc.end,
				EndOffset:      tc.offset,
			}
			r, err := NewStaticRange(init)
			if err != nil {
				t.Fatal(err)
			}
			if _, mutable := r.(Range); mutable {
				t.Fatal("static range exposes live range operations")
			}

			if r.StartContainer() != start || r.EndContainer() != tc.end {
				t.Fatal("containers changed")
			}
			if r.StartOffset() != 3 || r.EndOffset() != tc.offset {
				t.Fatalf("unexpected offsets: %d, %d", r.StartOffset(), r.EndOffset())
			}
			if got := r.IsCollapsed(); got != tc.collapsed {
				t.Fatalf("IsCollapsed() = %t, want %t", got, tc.collapsed)
			}
		})
	}
}
