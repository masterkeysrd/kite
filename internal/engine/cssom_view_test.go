package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/render"
)

func cssomScroller(f *ixFixture) (scroller, content dom.Element) {
	scroller = f.box(f.root, map[string]string{"w": "50", "h": "40", "o": "scroll"})
	f.box(scroller, map[string]string{"w": "50", "h": "30"})
	content = f.box(scroller, map[string]string{"w": "50", "h": "30"})
	f.box(scroller, map[string]string{"w": "50", "h": "100", "mt": "0"})

	return scroller, content
}

func TestCSSOMBoundingClientRectFollowsTransform(t *testing.T) {
	f := newIXFixture(t)
	box := f.box(f.root, ixSquare("20"))
	f.pipeline.Port.TransformOffset = func(ro render.Object, _ geom.Size) geom.Point {
		if ro.LogicalNode() == box {
			return geom.Point{X: 7, Y: 3}
		}

		return geom.Point{}
	}
	f.render(t)

	rect, ok := box.GetBoundingClientRect()
	if !ok || rect.Origin != (geom.Point{X: 7, Y: 3}) || rect.Size.Width != 20 {
		t.Fatalf("rect = %+v, %v; want origin (7,3) width 20", rect, ok)
	}

	rects := box.GetClientRects()
	if len(rects) != 1 || rects[0] != rect {
		t.Fatalf("client rects = %+v, want [%+v]", rects, rect)
	}
}

func TestCSSOMUnrenderedElementHasNoGeometry(t *testing.T) {
	f := newIXFixture(t)
	detached := f.doc.CreateElement("box")
	f.render(t)

	if _, ok := detached.GetBoundingClientRect(); ok {
		t.Error("detached element reported a rect")
	}

	if rects := detached.GetClientRects(); rects != nil {
		t.Errorf("rects = %v, want nil", rects)
	}

	if detached.ClientWidth() != 0 || detached.ScrollHeight() != 0 {
		t.Error("detached element reported a size")
	}
}

func TestCSSOMClientBox(t *testing.T) {
	f := newIXFixture(t)
	box := f.box(f.root, map[string]string{"w": "50", "h": "40", "b": "2", "p": "3"})
	f.render(t)

	if box.ClientTop() != 2 || box.ClientLeft() != 2 {
		t.Errorf("client top/left = %v/%v, want 2/2", box.ClientTop(), box.ClientLeft())
	}

	if box.ClientWidth() != 46 || box.ClientHeight() != 36 {
		t.Errorf("client size = %vx%v, want 46x36", box.ClientWidth(), box.ClientHeight())
	}
}

func TestCSSOMScrollSize(t *testing.T) {
	f := newIXFixture(t)
	scroller, _ := cssomScroller(f)
	f.render(t)

	if scroller.ScrollHeight() <= scroller.ClientHeight() {
		t.Errorf("scroll height %v not above client height %v",
			scroller.ScrollHeight(), scroller.ClientHeight())
	}

	if scroller.ScrollWidth() < scroller.ClientWidth() {
		t.Errorf("scroll width %v below client width %v",
			scroller.ScrollWidth(), scroller.ClientWidth())
	}
}

func TestCSSOMElementsFromPoint(t *testing.T) {
	f := newIXFixture(t)
	back := f.box(f.root, ixSquare("50"))
	front := f.box(f.root, map[string]string{"w": "50", "h": "50", "mt": "-50"})
	f.render(t)

	if got := f.doc.ElementFromPoint(10, 10); got != front {
		t.Errorf("ElementFromPoint = %v, want front", got)
	}

	stack := f.doc.ElementsFromPoint(10, 10)
	if len(stack) < 2 || stack[0] != front {
		t.Fatalf("stack = %v, want front first", stack)
	}

	seen := map[dom.Element]bool{}
	for _, el := range stack {
		if seen[el] {
			t.Errorf("duplicate %v in stack", el)
		}

		seen[el] = true
	}

	if !seen[back] {
		t.Error("back element missing from stack")
	}

	if got := f.doc.ElementFromPoint(-1, 5); got != nil {
		t.Errorf("outside viewport = %v, want nil", got)
	}

	if got := f.doc.ElementsFromPoint(ixViewportWidth+5, 5); len(got) != 0 {
		t.Errorf("outside viewport stack = %v, want empty", got)
	}
}

func TestCSSOMScrollIntoView(t *testing.T) {
	tests := []struct {
		name string
		opts dom.ScrollIntoViewOptions
		want float32
	}{
		{"default start", dom.ScrollIntoViewOptions{}, 30},
		{"start", dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalStart}, 30},
		{"center", dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalCenter}, 25},
		{"end", dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalEnd}, 20},
		{"nearest", dom.ScrollIntoViewOptions{Block: dom.ScrollLogicalNearest}, 20},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newIXFixture(t)
			scroller, content := cssomScroller(f)
			f.render(t)

			content.ScrollIntoView(tc.opts)

			if _, y := scroller.Scroll(); y != tc.want {
				t.Errorf("scrollTop = %v, want %v", y, tc.want)
			}
		})
	}
}

func TestCSSOMNestedScrollIntoView(t *testing.T) {
	f := newIXFixture(t)
	outer := f.box(f.root, map[string]string{"w": "80", "h": "40", "o": "scroll"})
	f.box(outer, ixSquare("30"))
	inner := f.box(outer, map[string]string{"w": "60", "h": "30", "o": "scroll"})
	f.box(inner, ixSquare("30"))
	target := f.box(inner, ixSquare("30"))
	f.box(inner, ixSquare("60"))
	f.render(t)

	target.ScrollIntoView(dom.ScrollIntoViewOptions{})

	if _, y := inner.Scroll(); y == 0 {
		t.Error("inner scroller did not move")
	}
}

func TestCSSOMCaretPositionFromPointOutside(t *testing.T) {
	f := newIXFixture(t)
	f.render(t)

	if _, ok := f.doc.CaretPositionFromPoint(-5, -5); ok {
		t.Error("caret resolved outside the viewport")
	}
}

func TestCSSOMRangeUnrendered(t *testing.T) {
	f := newIXFixture(t)
	f.render(t)

	r := f.doc.CreateRange()
	if rects := r.GetClientRects(); rects != nil {
		t.Errorf("collapsed range rects = %v, want nil", rects)
	}
}

func BenchmarkBoundingClientRect(b *testing.B) {
	f := newIXFixture(b)
	box := f.box(f.root, ixSquare("20"))
	f.render(b)
	b.ReportAllocs()

	for b.Loop() {
		box.GetBoundingClientRect()
	}
}

func BenchmarkElementsFromPoint(b *testing.B) {
	f := newIXFixture(b)
	for range 10 {
		f.box(f.root, ixSquare("20"))
	}

	f.render(b)
	b.ReportAllocs()

	for b.Loop() {
		f.doc.ElementsFromPoint(5, 5)
	}
}

func BenchmarkScrollIntoView(b *testing.B) {
	f := newIXFixture(b)
	_, content := cssomScroller(f)
	f.render(b)
	b.ReportAllocs()

	for b.Loop() {
		content.ScrollIntoView(dom.ScrollIntoViewOptions{})
	}
}
