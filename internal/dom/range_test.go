package dom

import (
	"errors"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestNodeRangeAfterRemoval(t *testing.T) {
	d := NewDocument()
	body := d.Body()
	child := d.CreateElement("span")
	text := d.CreateTextNode("abc")
	child.AppendChild(text)
	body.AppendChild(child)

	live := d.CreateRange()
	checkRange(t, live, text, 1, text, 3)
	registered := len(d.ranges)
	fixed, err := dom.NewStaticRange(dom.StaticRangeInit{
		StartContainer: live.StartContainer(),
		StartOffset:    live.StartOffset(),
		EndContainer:   live.EndContainer(),
		EndOffset:      live.EndOffset(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.ranges) != registered {
		t.Fatal("static range changed the live range registry")
	}

	text.SetData("")
	child.Remove()
	for _, tc := range []struct {
		name      string
		r         dom.NodeRange
		container dom.Node
		start     int
		end       int
		collapsed bool
	}{
		{name: "live", r: live, container: body, collapsed: true},
		{name: "static", r: fixed, container: text, start: 1, end: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start, end := LayoutRangeContainers(tc.r)
			if start != tc.container || end != tc.container {
				t.Fatal("unexpected layout containers after removal")
			}
			if tc.r.StartContainer() != start || tc.r.EndContainer() != end {
				t.Fatal("public and layout containers differ for public nodes")
			}

			var bounds dom.AbstractRange = tc.r
			if bounds.StartOffset() != tc.start || bounds.EndOffset() != tc.end {
				t.Fatalf("unexpected offsets: %d, %d", bounds.StartOffset(), bounds.EndOffset())
			}
			if got := bounds.IsCollapsed(); got != tc.collapsed {
				t.Fatalf("IsCollapsed() = %t, want %t", got, tc.collapsed)
			}
		})
	}
}

func TestRangeBoundaries(t *testing.T) {
	d := NewDocument()
	r := d.CreateRange()
	if !r.IsCollapsed() || r.StartContainer() != d || r.StartOffset() != 0 {
		t.Fatal("new range is not collapsed at (document, 0)")
	}
	left := d.CreateTextNode("é")
	right := d.CreateTextNode("bc")
	span := d.CreateElement("span")
	span.AppendChild(right)
	d.Body().Append(left, span)
	detached := d.CreateTextNode("d")

	for _, tc := range []struct {
		name   string
		set    func(dom.Node, int) error
		node   dom.Node
		offset int
	}{
		{name: "later start", set: r.SetStart, node: right, offset: 2},
		{name: "earlier end", set: r.SetEnd, node: left},
		{name: "ancestor after", set: r.SetStart, node: d.Body(), offset: 2},
		{name: "ancestor before", set: r.SetEnd, node: d.Body()},
		{name: "new start root", set: r.SetStart, node: detached},
		{name: "new end root", set: r.SetEnd, node: detached},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRange(t, r, left, 1, right, 1)
			if err := tc.set(tc.node, tc.offset); err != nil {
				t.Fatal(err)
			}
			if !r.IsCollapsed() || r.StartContainer() != tc.node || r.StartOffset() != tc.offset {
				t.Fatal("did not collapse at the supplied point")
			}
		})
	}
}

func TestRangeErrors(t *testing.T) {
	d := NewDocument()
	r := d.CreateRange()
	text := d.CreateTextNode("é")
	for _, tc := range []struct {
		node   dom.Node
		offset int
		want   error
	}{
		{want: dom.InvalidNodeTypeError},
		{node: NewDocument(), want: dom.WrongDocumentError},
		{node: text, offset: -1, want: dom.IndexSizeError},
		{node: text, offset: 2, want: dom.IndexSizeError},
		{node: d.Body(), offset: 1, want: dom.IndexSizeError},
	} {
		for _, set := range []func(dom.Node, int) error{r.SetStart, r.SetEnd} {
			if err := set(tc.node, tc.offset); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		}
	}
	for _, set := range []func(dom.Node) error{
		r.SetStartBefore, r.SetStartAfter, r.SetEndBefore, r.SetEndAfter, r.SelectNode,
	} {
		if err := set(text); !errors.Is(err, dom.InvalidNodeTypeError) {
			t.Errorf("parentless node: %v", err)
		}
	}
	if !r.IsCollapsed() || r.StartContainer() != d {
		t.Fatal("invalid operation changed range")
	}
}

func TestCompareBoundaryPoints(t *testing.T) {
	d := NewDocument()
	text := d.CreateTextNode("1234")
	d.Body().AppendChild(text)
	r := d.CreateRange()
	if err := r.SelectNode(text); err != nil {
		t.Fatal(err)
	}
	other := r.CloneRange()
	if err := other.SelectNodeContents(text); err != nil {
		t.Fatal(err)
	}
	for how, want := range map[dom.BoundaryComparison]int{
		dom.StartToStart: -1,
		dom.StartToEnd:   1,
		dom.EndToEnd:     1,
		dom.EndToStart:   -1,
	} {
		if got, err := r.CompareBoundaryPoints(how, other); err != nil || got != want {
			t.Errorf("mode %d: got %d, %v, want %d", how, got, err, want)
		}
	}
	if got, err := r.CompareBoundaryPoints(dom.StartToStart, r); err != nil || got != 0 {
		t.Fatalf("equal endpoints: %d, %v", got, err)
	}
	if err := other.SelectNodeContents(d.CreateDocumentFragment()); err != nil {
		t.Fatal(err)
	}
	_, err := r.CompareBoundaryPoints(dom.StartToStart, other)
	if !errors.Is(err, dom.WrongDocumentError) || other.IntersectsNode(text) {
		t.Fatalf("disconnected ranges: %v", err)
	}
}
