package integration_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

const wrappedCopy = "alpha beta gamma delta epsilon zeta eta theta"

// wrapFixture is a narrow block whose inline span wraps across lines.
type wrapFixture struct {
	box, span dom.Element
	text      dom.TextNode
}

func newWrapFixture(t *testing.T, p viewPort) wrapFixture {
	t.Helper()

	span := p.inl(wrappedCopy)
	box := p.box(viewBox{w: 8}, span)
	p.mount(box)

	text, ok := span.FirstChild().(dom.TextNode)
	if !ok {
		t.Fatalf("span child = %T, want a text node", span.FirstChild())
	}

	return wrapFixture{box: box, span: span, text: text}
}

func (f wrapFixture) rangeOf(t *testing.T, p viewPort, start, end int) dom.Range {
	t.Helper()

	rng := p.doc.CreateRange()
	if err := rng.SetStart(f.text, start); err != nil {
		t.Fatalf("SetStart: %v", err)
	}

	if err := rng.SetEnd(f.text, end); err != nil {
		t.Fatalf("SetEnd: %v", err)
	}

	return rng
}

func TestW3CElementGeometryPostTransform(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		spec := viewBox{w: 4, h: 2}
		box := p.box(spec)
		p.mount(box)

		before := p.rect(t, box)
		spec.dx, spec.dy = 3, 1
		p.apply(box, spec)
		p.flush()

		after := p.rect(t, box)
		if !nearly(after.Origin.X-before.Origin.X, p.u(3)) ||
			!nearly(after.Origin.Y-before.Origin.Y, p.u(1)) {
			t.Errorf("transformed rect %+v, want %+v shifted by (%g,%g)",
				after, before, p.u(3), p.u(1))
		}

		if rects := box.GetClientRects(); len(rects) != 1 || !rectsNear(rects[0], after) {
			t.Errorf("GetClientRects = %+v, want [%+v]", rects, after)
		}

		cx, cy := centerOf(after)
		if got := p.doc.ElementFromPoint(cx, cy); got != box {
			t.Errorf("hit test at the translated center = %v, want the box", got)
		}
	})
}

func TestW3CElementGeometryWrappedInline(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newWrapFixture(t, p)

		rects := f.span.GetClientRects()
		if len(rects) < 2 {
			t.Fatalf("wrapped span rects = %+v, want at least 2 lines", rects)
		}

		bounds := p.rect(t, f.span)
		if union := unionOf(rects); !rectsNear(bounds, union) {
			t.Errorf("GetBoundingClientRect = %+v, want union %+v", bounds, union)
		}

		if rects[1].Origin.Y <= rects[0].Origin.Y {
			t.Errorf("second line %+v is not below the first %+v", rects[1], rects[0])
		}
	})
}

func TestW3CRangeGeometry(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newWrapFixture(t, p)
		spanRect := p.rect(t, f.span)

		word := f.rangeOf(t, p, 0, 5)
		wordRects := word.GetClientRects()
		if len(wordRects) != 1 || wordRects[0].Size.Width <= 0 || wordRects[0].Size.Height <= 0 {
			t.Fatalf("single-line range rects = %+v, want one positive rect", wordRects)
		}

		wordBounds, ok := word.GetBoundingClientRect()
		if !ok || !rectsNear(wordBounds, wordRects[0]) {
			t.Errorf("single-line bounds = %+v, %v; want %+v", wordBounds, ok, wordRects[0])
		}

		if wordBounds.Size.Width >= spanRect.Size.Width {
			t.Errorf("substring rect %+v is not narrower than span %+v", wordBounds, spanRect)
		}

		whole := f.rangeOf(t, p, 0, len(wrappedCopy))
		wholeRects := whole.GetClientRects()
		if len(wholeRects) < 2 {
			t.Fatalf("wrapped range rects = %+v, want at least 2 lines", wholeRects)
		}

		wholeBounds, ok := whole.GetBoundingClientRect()
		if !ok || !rectsNear(wholeBounds, unionOf(wholeRects)) {
			t.Errorf(
				"wrapped bounds = %+v, %v; want union %+v",
				wholeBounds, ok, unionOf(wholeRects),
			)
		}

		caret := f.rangeOf(t, p, 3, 3)
		caretBounds, ok := caret.GetBoundingClientRect()
		if !ok || caretBounds.Size.Width != 0 || caretBounds.Size.Height <= 0 {
			t.Errorf("collapsed caret bounds = %+v, %v; want zero width, positive height",
				caretBounds, ok)
		}

		element := p.doc.CreateRange()
		if err := element.SelectNode(f.span); err != nil {
			t.Fatalf("SelectNode: %v", err)
		}

		elementRects := element.GetClientRects()
		if len(elementRects) < 2 {
			t.Fatalf("element range rects = %+v, want at least 2", elementRects)
		}

		elementBounds, ok := element.GetBoundingClientRect()
		if !ok || !rectsNear(elementBounds, unionOf(elementRects)) {
			t.Errorf("element bounds = %+v, %v", elementBounds, ok)
		}
	})
}

func TestW3CElementClientAndScrollMetrics(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		framed := p.box(viewBox{w: 10, h: 6, border: true, pad: 1})
		p.mount(framed)

		rect := p.rect(t, framed)
		if framed.ClientTop() != p.border || framed.ClientLeft() != p.border {
			t.Errorf("ClientTop/Left = %g/%g, want border %g",
				framed.ClientTop(), framed.ClientLeft(), p.border)
		}

		if !nearly(framed.ClientWidth(), rect.Size.Width-2*p.border) ||
			!nearly(framed.ClientHeight(), rect.Size.Height-2*p.border) {
			t.Errorf("Client size = %gx%g inside rect %+v",
				framed.ClientWidth(), framed.ClientHeight(), rect.Size)
		}

		scroller := p.box(
			viewBox{w: 10, h: 5, overflow: overflowScroll},
			p.box(viewBox{w: 4, h: 12}),
		)
		p.mount(scroller)

		if !nearly(scroller.ScrollHeight(), p.u(12)) || !nearly(scroller.ClientHeight(), p.u(5)) {
			t.Errorf("scroll/client height = %g/%g, want %g/%g",
				scroller.ScrollHeight(), scroller.ClientHeight(), p.u(12), p.u(5))
		}

		if !nearly(scroller.ScrollWidth(), scroller.ClientWidth()) {
			t.Errorf("ScrollWidth = %g, want ClientWidth %g",
				scroller.ScrollWidth(), scroller.ClientWidth())
		}
	})
}

func TestW3CHostViewportSize(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		if got := p.doc.Host().ViewportSize(); got != p.viewport {
			t.Fatalf("ViewportSize = %+v, want %+v", got, p.viewport)
		}

		p.resize(p.u(40), p.u(20))

		want := geom.Size{Width: p.u(40), Height: p.u(20)}
		if got := p.doc.Host().ViewportSize(); got != want {
			t.Errorf("ViewportSize after resize = %+v, want %+v", got, want)
		}
	})
}

func indexOfElement(list []dom.Element, want dom.Element) int {
	for i, el := range list {
		if el == want {
			return i
		}
	}

	return -1
}

func TestW3CElementsFromPointStack(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		inner := p.box(viewBox{w: 4, h: 2})
		outer := p.box(viewBox{w: 10, h: 5}, inner)
		p.mount(outer)

		cx, cy := centerOf(p.rect(t, inner))
		if got := p.doc.ElementFromPoint(cx, cy); got != inner {
			t.Errorf("ElementFromPoint = %v, want inner", got)
		}

		stack := p.doc.ElementsFromPoint(cx, cy)
		in, out := indexOfElement(stack, inner), indexOfElement(stack, outer)
		if in != 0 || out != 1 {
			t.Fatalf("stack inner=%d outer=%d, want 0 and 1 (len %d)", in, out, len(stack))
		}

		seen := map[dom.Element]bool{}
		for _, el := range stack {
			if seen[el] {
				t.Errorf("element %v appears twice in the stack", el)
			}

			seen[el] = true
		}

		if got := p.doc.ElementFromPoint(-5, -5); got != nil && got == outer {
			t.Errorf("point outside the fixture hit %v", got)
		}
	})
}

func TestW3CElementFromPointVisibilityAndPointerEvents(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		cases := []struct {
			name         string
			outer, inner viewBox
			want         string
			skipOuter    bool
		}{
			{
				name:  "hidden inner falls through",
				outer: viewBox{w: 10, h: 5},
				inner: viewBox{w: 4, h: 2, hidden: true},
				want:  "outer",
			},
			{
				name:      "hidden outer keeps visible inner",
				outer:     viewBox{w: 10, h: 5, hidden: true},
				inner:     viewBox{w: 4, h: 2, visible: true},
				want:      "inner",
				skipOuter: true,
			},
			{
				name:  "pointer-events none inner falls through",
				outer: viewBox{w: 10, h: 5},
				inner: viewBox{w: 4, h: 2, noPointer: true},
				want:  "outer",
			},
			{
				name:      "pointer-events none outer keeps auto inner",
				outer:     viewBox{w: 10, h: 5, noPointer: true},
				inner:     viewBox{w: 4, h: 2, pointerAuto: true},
				want:      "inner",
				skipOuter: true,
			},
		}

		for _, tc := range cases {
			inner := p.box(tc.inner)
			outer := p.box(tc.outer, inner)
			p.mount(outer)

			cx, cy := centerOf(p.rect(t, inner))
			got := p.doc.ElementFromPoint(cx, cy)
			want := map[string]dom.Element{"outer": outer, "inner": inner}[tc.want]

			if got != want {
				t.Errorf("%s: ElementFromPoint = %v, want %s", tc.name, got, tc.want)
			}

			stack := p.doc.ElementsFromPoint(cx, cy)
			if tc.skipOuter && indexOfElement(stack, outer) >= 0 {
				t.Errorf("%s: outer element still in stack", tc.name)
			}

			p.doc.Body().RemoveChild(outer)
			p.flush()
		}
	})
}

func TestW3CElementsFromPointOverlay(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		base := p.box(viewBox{w: 30, h: 12})
		p.mount(base)

		overlay := p.owned(viewBox{w: 6, h: 3})
		overlay.SetPopover(dom.PopoverManual)
		p.doc.Body().AppendChild(overlay)
		if err := overlay.ShowPopover(dom.PopoverOptions{}); err != nil {
			t.Fatalf("ShowPopover: %v", err)
		}
		p.flush()

		cx, cy := centerOf(p.rect(t, overlay))
		if got := p.doc.ElementFromPoint(cx, cy); got != overlay {
			t.Fatalf("ElementFromPoint over the overlay = %v, want the overlay", got)
		}

		stack := p.doc.ElementsFromPoint(cx, cy)
		top, below := indexOfElement(stack, overlay), indexOfElement(stack, base)
		if top != 0 || below <= top {
			t.Errorf("stack overlay=%d base=%d, want the overlay first then the base", top, below)
		}

		if err := overlay.HidePopover(); err != nil {
			t.Fatalf("HidePopover: %v", err)
		}
		p.flush()

		if got := p.doc.ElementFromPoint(cx, cy); got == overlay {
			t.Error("hidden overlay still hit")
		}
	})
}

func TestW3CCaretPositionFromPoint(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newWrapFixture(t, p)

		firstChar := f.rangeOf(t, p, 2, 3).GetClientRects()
		if len(firstChar) == 0 {
			t.Fatal("character range has no rect")
		}

		cx, cy := centerOf(firstChar[0])
		pos, ok := p.doc.CaretPositionFromPoint(cx, cy)
		if !ok || pos.OffsetNode != dom.Node(f.text) {
			t.Fatalf("caret = %+v, %v; want the span's text node", pos, ok)
		}

		if pos.Offset != 2 && pos.Offset != 3 {
			t.Errorf("offset at the center of rune 2 = %d, want 2 or 3", pos.Offset)
		}

		if !pos.HasRect || pos.Rect.Size.Height <= 0 {
			t.Errorf("caret rect = %+v (has %v), want positive height", pos.Rect, pos.HasRect)
		}

		lines := f.rangeOf(t, p, 0, len(wrappedCopy)).GetClientRects()
		if len(lines) < 2 {
			t.Fatalf("wrapped lines = %+v", lines)
		}

		lx, ly := centerOf(lines[1])
		second, ok := p.doc.CaretPositionFromPoint(lines[1].Origin.X+0.1, ly)
		if !ok || second.OffsetNode != dom.Node(f.text) {
			t.Fatalf("second-line caret = %+v, %v (x %g)", second, ok, lx)
		}

		if second.Offset <= pos.Offset || second.Offset >= len(wrappedCopy) {
			t.Errorf("second-line offset %d not after first line's %d", second.Offset, pos.Offset)
		}
	})
}

// scrollIntoViewFixture scrolls a 6-unit port over a 2-unit target.
type scrollIntoViewFixture struct {
	scroller, target dom.Element
}

func newScrollIntoViewFixture(p viewPort) scrollIntoViewFixture {
	target := p.box(viewBox{w: 4, h: 2})
	scroller := p.box(
		viewBox{w: 10, h: 6, overflow: overflowScroll},
		p.box(viewBox{w: 4, h: 5}),
		target,
		p.box(viewBox{w: 4, h: 10}),
	)
	p.mount(scroller)

	return scrollIntoViewFixture{scroller: scroller, target: target}
}

func scrollTopOf(el dom.Element) float32 {
	_, y := el.Scroll()

	return y
}

func TestW3CScrollIntoViewAlignments(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newScrollIntoViewFixture(p)

		block := func(pos dom.ScrollLogicalPosition) dom.ScrollIntoViewOptions {
			return dom.ScrollIntoViewOptions{Block: pos}
		}

		cases := []struct {
			name   string
			opts   dom.ScrollIntoViewOptions
			before float32
			want   float32
		}{
			{"auto defaults to start", dom.ScrollIntoViewOptions{}, 0, 5},
			{"start", block(dom.ScrollLogicalStart), 0, 5},
			{"center", block(dom.ScrollLogicalCenter), 0, 3},
			{"end", block(dom.ScrollLogicalEnd), 0, 1},
			{"nearest from above", block(dom.ScrollLogicalNearest), 0, 1},
			{"nearest when visible", block(dom.ScrollLogicalNearest), 3, 3},
			{"nearest from below", block(dom.ScrollLogicalNearest), 8, 5},
		}

		for _, tc := range cases {
			f.scroller.ScrollTo(0, p.u(tc.before))
			p.flush()

			f.target.ScrollIntoView(tc.opts)
			p.flush()

			if got := scrollTopOf(f.scroller); !nearly(got, p.u(tc.want)) {
				t.Errorf("%s: scrollTop = %g, want %g", tc.name, got, p.u(tc.want))
			}
		}
	})
}

func TestW3CScrollIntoViewNestedContainers(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		target := p.box(viewBox{w: 4, h: 2})
		inner := p.box(
			viewBox{w: 8, h: 4, overflow: overflowScroll},
			p.box(viewBox{w: 4, h: 6}),
			target,
			p.box(viewBox{w: 4, h: 6}),
		)
		outer := p.box(
			viewBox{w: 10, h: 6, overflow: overflowScroll},
			p.box(viewBox{w: 4, h: 8}),
			inner,
			p.box(viewBox{w: 4, h: 10}),
		)
		p.mount(outer)

		target.ScrollIntoView(dom.ScrollIntoViewOptions{})
		p.flush()

		if got := scrollTopOf(inner); !nearly(got, p.u(6)) {
			t.Errorf("inner scrollTop = %g, want %g", got, p.u(6))
		}

		if got := scrollTopOf(outer); !nearly(got, p.u(8)) {
			t.Errorf("outer scrollTop = %g, want %g", got, p.u(8))
		}

		if got, want := p.rect(t, target).Origin.Y, p.rect(t, outer).Origin.Y; !nearly(got, want) {
			t.Errorf("target top = %g, want outer top %g", got, want)
		}
	})
}
