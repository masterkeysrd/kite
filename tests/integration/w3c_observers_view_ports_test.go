package integration_test

import (
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gstyle "github.com/masterkeysrd/kite/gfx/style"
	s "github.com/masterkeysrd/kite/term/element"
	tstyle "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

const (
	// gfxUnit is how many logical pixels one fixture unit spans on GFX; the
	// terminal spends one cell per unit, so one scenario fits both ports.
	gfxUnit = 10

	// gfxBorderPx is the border width the GFX fixtures draw.
	gfxBorderPx = 2

	gfxViewWidth  = 800
	gfxViewHeight = 600
	termCols      = 60
	termRows      = 24

	// geometryEpsilon absorbs layout quantisation in float comparisons.
	geometryEpsilon = 0.01
)

// viewOverflow selects the overflow fixture of a viewBox.
type viewOverflow uint8

const (
	overflowVisible viewOverflow = iota
	overflowHidden
	overflowScroll
)

// viewBox describes one fixture box in port-neutral units. Zero fields are
// unset; the port maps units to pixels or cells.
type viewBox struct {
	w, h         float32
	pad          float32
	dx, dy       float32
	overflow     viewOverflow
	zero         bool
	border       bool
	hidden       bool
	visible      bool
	noPointer    bool
	pointerAuto  bool
	marginTop    float32
	marginBottom float32
}

// viewPort is one port's harness behind the helpers the scenarios need.
type viewPort struct {
	name string
	doc  dom.Document

	flush  func()
	resize func(width, height float32)

	// unit converts fixture units to logical units, scale is the device
	// pixel ratio, border the drawn border width and viewport the initial
	// viewport size in logical units.
	unit     float32
	scale    float32
	border   float32
	viewport geom.Size

	box func(spec viewBox, children ...any) dom.Element
	inl func(children ...any) dom.Element
	// owned builds a box owned by the document so it can be shown as an
	// overlay without ever being appended to the tree.
	owned func(spec viewBox) dom.Element
	apply func(el dom.Element, spec viewBox)
}

// u converts fixture units to logical units.
func (p viewPort) u(n float32) float32 { return n * p.unit }

// mount appends el to the body and flushes a frame.
func (p viewPort) mount(el dom.Element) {
	p.doc.Body().AppendChild(el)
	p.flush()
}

// rect returns el's bounding rect and fails the test when it is unrendered.
func (p viewPort) rect(t *testing.T, el dom.Element) geom.Rect {
	t.Helper()

	rect, ok := el.GetBoundingClientRect()
	if !ok {
		t.Fatalf("%s: element is not rendered", p.name)
	}

	return rect
}

type viewPortFactory func(t *testing.T) viewPort

// viewPortFactories builds one fresh harness per port: terminal, GFX at 1x
// and GFX at 2x.
func viewPortFactories() []viewPortFactory {
	return []viewPortFactory{newTermView, newGfxView(1), newGfxView(2)}
}

// forEachView runs fn as a subtest on a fresh harness of every port.
func forEachView(t *testing.T, fn func(t *testing.T, p viewPort)) {
	t.Helper()

	for _, build := range viewPortFactories() {
		p := build(t)
		t.Run(p.name, func(t *testing.T) { fn(t, p) })
	}
}

func newTermView(t *testing.T) viewPort {
	env := termtest.New(t, termtest.Config{Width: termCols, Height: termRows})

	return viewPort{
		name:     "term",
		doc:      env.Document(),
		flush:    env.Flush,
		resize:   func(w, h float32) { env.Resize(int(w), int(h)) },
		unit:     1,
		scale:    1,
		border:   1,
		viewport: geom.Size{Width: termCols, Height: termRows},
		box: func(spec viewBox, children ...any) dom.Element {
			return s.Box(children...).Style(termViewStyle(spec))
		},
		inl: func(children ...any) dom.Element { return s.Span(children...) },
		owned: func(spec viewBox) dom.Element {
			return s.NewBox(env.Document()).Style(termViewStyle(spec))
		},
		apply: func(el dom.Element, spec viewBox) {
			el.(*s.BoxElement).Style(termViewStyle(spec))
		},
	}
}

func newGfxView(scale float32) viewPortFactory {
	name := "gfx"
	if scale != 1 {
		name = "gfx2x"
	}

	return func(t *testing.T) viewPort {
		env := gfxtest.New(t, gfxtest.Config{
			Headless: gfxtest.WindowConfig{
				Width:       gfxViewWidth,
				Height:      gfxViewHeight,
				ScaleFactor: scale,
			},
		})

		return viewPort{
			name:     name,
			doc:      env.Window.Document(),
			flush:    env.Flush,
			resize:   func(w, h float32) { env.Resize(w, h, scale) },
			unit:     gfxUnit,
			scale:    scale,
			border:   gfxBorderPx,
			viewport: geom.Size{Width: gfxViewWidth, Height: gfxViewHeight},
			box: func(spec viewBox, children ...any) dom.Element {
				return g.Box(children...).Style(gfxViewStyle(spec))
			},
			inl: func(children ...any) dom.Element { return g.Span(children...) },
			owned: func(spec viewBox) dom.Element {
				return g.NewBox(env.Window.Document()).Style(gfxViewStyle(spec))
			},
			apply: func(el dom.Element, spec viewBox) {
				el.(*g.BoxElement).Style(gfxViewStyle(spec))
			},
		}
	}
}

func gfxViewStyle(spec viewBox) gstyle.Style {
	st := gstyle.S()
	px := func(n float32) gstyle.Dimension { return gstyle.Px(n * gfxUnit) }

	if spec.zero {
		st = st.Width(gstyle.Px(0)).Height(gstyle.Px(0))
	}

	if spec.w > 0 {
		st = st.Width(px(spec.w))
	}

	if spec.h > 0 {
		st = st.Height(px(spec.h))
	}

	if spec.pad > 0 {
		st = st.Padding(spec.pad * gfxUnit)
	}

	if spec.border {
		st = st.Border(gstyle.BorderAll(gfxBorderPx, gstyle.Black))
	}

	if spec.marginTop > 0 || spec.marginBottom > 0 {
		st = st.Margin(spec.marginTop*gfxUnit, 0, spec.marginBottom*gfxUnit, 0)
	}

	if spec.dx != 0 || spec.dy != 0 {
		st = st.Translate(px(spec.dx), px(spec.dy))
	}

	st = gfxOverflowStyle(st, spec.overflow)

	return gfxInteractionStyle(st, spec)
}

func gfxOverflowStyle(st gstyle.Style, mode viewOverflow) gstyle.Style {
	switch mode {
	case overflowHidden:
		return st.OverflowX(gstyle.OverflowHidden).OverflowY(gstyle.OverflowHidden)
	case overflowScroll:
		return st.
			OverflowX(gstyle.OverflowScroll).
			OverflowY(gstyle.OverflowScroll).
			ScrollbarX(false).
			ScrollbarY(false)
	default:
		return st
	}
}

func gfxInteractionStyle(st gstyle.Style, spec viewBox) gstyle.Style {
	if spec.hidden {
		st = st.Visibility(gstyle.VisibilityHidden)
	}

	if spec.visible {
		st = st.Visibility(gstyle.VisibilityVisible)
	}

	if spec.noPointer {
		st = st.PointerEvents(gstyle.PointerEventsNone)
	}

	if spec.pointerAuto {
		st = st.PointerEvents(gstyle.PointerEventsAuto)
	}

	return st
}

func termViewStyle(spec viewBox) tstyle.Style {
	st := tstyle.S()

	if spec.zero {
		st = st.Width(tstyle.Cells(0)).Height(tstyle.Cells(0))
	}

	if spec.w > 0 {
		st = st.Width(tstyle.Cells(int(spec.w)))
	}

	if spec.h > 0 {
		st = st.Height(tstyle.Cells(int(spec.h)))
	}

	if spec.pad > 0 {
		st = st.Padding(int(spec.pad))
	}

	if spec.border {
		st = st.Border(true)
	}

	if spec.marginTop > 0 || spec.marginBottom > 0 {
		st = st.Margin(int(spec.marginTop), 0, int(spec.marginBottom), 0)
	}

	if spec.dx != 0 || spec.dy != 0 {
		st = st.Translate(tstyle.Cells(int(spec.dx)), tstyle.Cells(int(spec.dy)))
	}

	st = termOverflowStyle(st, spec.overflow)

	return termInteractionStyle(st, spec)
}

func termOverflowStyle(st tstyle.Style, mode viewOverflow) tstyle.Style {
	switch mode {
	case overflowHidden:
		return st.Overflow(tstyle.OverflowHidden)
	case overflowScroll:
		return st.Overflow(tstyle.OverflowScroll).ScrollbarX(false).ScrollbarY(false)
	default:
		return st
	}
}

func termInteractionStyle(st tstyle.Style, spec viewBox) tstyle.Style {
	if spec.hidden {
		st = st.Visibility(tstyle.VisibilityHidden)
	}

	if spec.visible {
		st = st.Visibility(tstyle.VisibilityVisible)
	}

	if spec.noPointer {
		st = st.PointerEvents(tstyle.PointerEventsNone)
	}

	if spec.pointerAuto {
		st = st.PointerEvents(tstyle.PointerEventsAuto)
	}

	return st
}

// collector gathers callback payloads that may arrive on the document loop.
type collector[T any] struct {
	mu    sync.Mutex
	items []T
	calls int
}

func (c *collector[T]) add(items ...T) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = append(c.items, items...)
	c.calls++
}

func (c *collector[T]) all() []T {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]T(nil), c.items...)
}

func (c *collector[T]) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.items)
}

func (c *collector[T]) callbacks() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.calls
}

func (c *collector[T]) last() (T, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	var zero T
	if len(c.items) == 0 {
		return zero, false
	}

	return c.items[len(c.items)-1], true
}

func (c *collector[T]) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = nil
	c.calls = 0
}

func nearly(got, want float32) bool {
	diff := got - want
	if diff < 0 {
		diff = -diff
	}

	return diff <= geometryEpsilon
}

func centerOf(r geom.Rect) (x, y float32) {
	return r.Origin.X + r.Size.Width/2, r.Origin.Y + r.Size.Height/2
}

func unionOf(rects []geom.Rect) geom.Rect {
	if len(rects) == 0 {
		return geom.Rect{}
	}

	left, top := rects[0].Origin.X, rects[0].Origin.Y
	right := left + rects[0].Size.Width
	bottom := top + rects[0].Size.Height

	for _, r := range rects[1:] {
		left = min(left, r.Origin.X)
		top = min(top, r.Origin.Y)
		right = max(right, r.Origin.X+r.Size.Width)
		bottom = max(bottom, r.Origin.Y+r.Size.Height)
	}

	return geom.Rect{
		Origin: geom.Point{X: left, Y: top},
		Size:   geom.Size{Width: right - left, Height: bottom - top},
	}
}

func rectsNear(got, want geom.Rect) bool {
	return nearly(got.Origin.X, want.Origin.X) &&
		nearly(got.Origin.Y, want.Origin.Y) &&
		nearly(got.Size.Width, want.Size.Width) &&
		nearly(got.Size.Height, want.Size.Height)
}
