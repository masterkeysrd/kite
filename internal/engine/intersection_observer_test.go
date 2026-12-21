package engine

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

const (
	ixViewportWidth  = 200
	ixViewportHeight = 100
	ixRatioTolerance = 1e-5
)

// ixComputed carries the box metrics the intersection fixtures set by
// attribute: w, h, p (padding), b (border), o (overflow) and mt (top margin).
type ixComputed struct {
	width, height, padding, border, marginTop layout.Unit
	hasWidth, hasHeight                       bool
	overflow                                  layout.Overflow
}

type ixPipeline = Pipeline[ixComputed, ixComputed, int]

// ixFixture is a pipeline over attribute-driven boxes with a stepped clock.
type ixFixture struct {
	pipeline *ixPipeline
	doc      *internaldom.Document
	host     *domtest.StandaloneHost
	root     dom.Element
	loop     *Loop[int]
	now      time.Time
	requests int
}

func (f *ixFixture) Paint(*render.RenderView, int) {}
func (f *ixFixture) BeginFrame() int               { return 1 }
func (f *ixFixture) EndFrame() error               { return nil }

// ixRecorder collects delivered entries and the order observers ran in.
type ixRecorder struct {
	entries []dom.IntersectionObserverEntry
}

func (r *ixRecorder) callback(
	entries []dom.IntersectionObserverEntry,
	_ dom.IntersectionObserver,
) {
	r.entries = append(r.entries, entries...)
}

func (r *ixRecorder) last(t testing.TB) dom.IntersectionObserverEntry {
	t.Helper()

	if len(r.entries) == 0 {
		t.Fatal("no entries delivered")
	}

	return r.entries[len(r.entries)-1]
}

func ixOverflow(value string) layout.Overflow {
	switch value {
	case "hidden":
		return layout.OverflowHidden
	case "scroll":
		return layout.OverflowScroll
	case "auto":
		return layout.OverflowAuto
	}

	return layout.OverflowVisible
}

func ixAttribute(n dom.Node, name string) (string, bool) {
	el, ok := n.(dom.Element)
	if !ok {
		return "", false
	}

	return el.Attribute(name)
}

func ixUnit(n dom.Node, name string) (layout.Unit, bool) {
	value, ok := ixAttribute(n, name)
	parsed, _ := strconv.Atoi(value)

	return layout.Unit(parsed), ok
}

func newIXFixture(t testing.TB) *ixFixture {
	t.Helper()

	f := &ixFixture{doc: internaldom.NewDocument(), now: time.Unix(1000, 0)}
	f.root = f.doc.CreateElement("root")
	f.doc.AppendChild(f.root)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: ixViewportWidth, Height: ixViewportHeight})
	resolver := styler.NewResolver(styler.Spec[ixComputed, ixComputed]{
		Defaults: ixComputed{},
		Root:     ixComputed{},
		Inherit:  func(*ixComputed) ixComputed { return ixComputed{} },
		ApplyElementDefaults: func(
			_ dom.Node,
			base ixComputed,
			_ *ixComputed,
		) ixComputed {
			return base
		},
		ResolveNode: func(_ render.Object, n dom.Node, base ixComputed) ixComputed {
			base.width, base.hasWidth = ixUnit(n, "w")
			base.height, base.hasHeight = ixUnit(n, "h")
			base.padding, _ = ixUnit(n, "p")
			base.border, _ = ixUnit(n, "b")
			base.marginTop, _ = ixUnit(n, "mt")
			overflow, _ := ixAttribute(n, "o")
			base.overflow = ixOverflow(overflow)

			return base
		},
		ProjectLayout: func(c *ixComputed) layout.Style {
			style := layout.Style{Display: layout.DisplayBlock}
			if c.hasWidth {
				style.Width = layout.Length(c.width)
			}
			if c.hasHeight {
				style.Height = layout.Length(c.height)
			}
			style.Padding = uniformEdges(c.padding)
			style.BorderWidth = uniformEdges(c.border)
			style.Margin.Top = c.marginTop
			style.OverflowX = c.overflow
			style.OverflowY = c.overflow

			return style
		},
		AffectsLayout: func(old, next *ixComputed) bool { return *old != *next },
		AffectsPaint:  func(old, next *ixComputed) bool { return *old != *next },
	})

	f.host = domtest.NewStandaloneHost(f.doc, nil, nil)
	f.loop = &Loop[int]{Scheduler: &Scheduler{}}
	port := Port[ixComputed, ixComputed, int]{
		Resolver:       resolver,
		Context:        &layout.Context{},
		Painter:        f,
		Target:         f,
		InvokeCallback: f.loop.Invoke,
		RequestFrame:   func() { f.requests++ },
		Now:            func() time.Time { return f.now },
	}
	f.pipeline = NewPipeline(f.doc, view, f.host.BindFocus(), port)
	f.host.IntersectionObservers = f.pipeline.NewIntersectionObserver
	f.host.LayoutSource = f.pipeline.DocumentLayout()

	return f
}

func (f *ixFixture) box(parent dom.Element, attrs map[string]string) dom.Element {
	el := f.doc.CreateElement("box")
	for name, value := range attrs {
		el.SetAttribute(name, value)
	}

	parent.AppendChild(el)

	return el
}

func (f *ixFixture) render(t testing.TB) {
	t.Helper()

	if err := f.pipeline.Render(nil); err != nil {
		t.Fatal(err)
	}
}

func (f *ixFixture) observe(
	t testing.TB,
	init dom.IntersectionObserverInit,
	targets ...dom.Element,
) (*ixRecorder, dom.IntersectionObserver) {
	t.Helper()

	recorder := &ixRecorder{}
	observer, err := f.host.NewIntersectionObserver(recorder.callback, init)
	if err != nil {
		t.Fatalf("NewIntersectionObserver: %v", err)
	}

	for _, target := range targets {
		observer.Observe(target)
	}

	return recorder, observer
}

func ixNear(got, want float32) bool {
	return math.Abs(float64(got-want)) <= ixRatioTolerance
}

func ixSquare(size string) map[string]string {
	return map[string]string{"w": size, "h": size}
}

func TestIntersectionObserverRejectsInvalidThresholds(t *testing.T) {
	tests := []struct {
		name       string
		thresholds []float32
	}{
		{name: "negative", thresholds: []float32{0, -0.1}},
		{name: "above one", thresholds: []float32{0.5, 1.1}},
		{name: "nan", thresholds: []float32{float32(math.NaN())}},
		{name: "infinite", thresholds: []float32{float32(math.Inf(1))}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newIXFixture(t)

			observer, err := f.host.NewIntersectionObserver(
				nil,
				dom.IntersectionObserverInit{Thresholds: tc.thresholds},
			)
			if !errors.Is(err, dom.RangeError) || observer != nil {
				t.Fatalf("got (%v, %v), want RangeError", observer, err)
			}
		})
	}
}

func TestIntersectionObserverRejectsInvalidRoots(t *testing.T) {
	f := newIXFixture(t)
	foreign := internaldom.NewDocument()

	tests := []struct {
		name string
		root dom.Node
	}{
		{name: "text node", root: f.doc.CreateTextNode("text")},
		{name: "foreign document", root: foreign},
		{name: "foreign element", root: foreign.CreateElement("other")},
		{name: "document fragment", root: f.doc.CreateDocumentFragment()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			observer, err := f.host.NewIntersectionObserver(
				nil,
				dom.IntersectionObserverInit{Root: tc.root},
			)
			if !errors.Is(err, dom.TypeError) || observer != nil {
				t.Fatalf("got (%v, %v), want TypeError", observer, err)
			}
		})
	}
}

func TestIntersectionObserverAcceptsValidRoots(t *testing.T) {
	f := newIXFixture(t)
	element := f.box(f.root, nil)

	for name, root := range map[string]dom.Node{
		"nil":      nil,
		"document": f.doc,
		"element":  element,
	} {
		observer, err := f.host.NewIntersectionObserver(
			nil,
			dom.IntersectionObserverInit{Root: root},
		)
		if err != nil {
			t.Errorf("%s root: %v", name, err)

			continue
		}

		if observer.Root() != root {
			t.Errorf("%s root: Root() = %v, want %v", name, observer.Root(), root)
		}
	}
}

func TestIntersectionObserverThresholds(t *testing.T) {
	f := newIXFixture(t)

	_, defaulted := f.observe(t, dom.IntersectionObserverInit{})
	if got := defaulted.Thresholds(); !slices.Equal(got, []float32{0}) {
		t.Errorf("default thresholds = %v, want [0]", got)
	}

	input := []float32{1, 0.5, 0}
	_, sorted := f.observe(t, dom.IntersectionObserverInit{Thresholds: input})
	want := []float32{0, 0.5, 1}

	if got := sorted.Thresholds(); !slices.Equal(got, want) {
		t.Fatalf("thresholds = %v, want ascending %v", got, want)
	}

	input[0] = 0.9
	returned := sorted.Thresholds()
	returned[1] = 0.8

	if got := sorted.Thresholds(); !slices.Equal(got, want) {
		t.Errorf("thresholds changed through a copy: %v, want %v", got, want)
	}
}

func TestIntersectionObserverRootMarginAccessor(t *testing.T) {
	f := newIXFixture(t)
	margin := geom.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4}

	_, observer := f.observe(t, dom.IntersectionObserverInit{RootMargin: margin})
	if observer.RootMargin() != margin {
		t.Errorf("RootMargin() = %+v, want %+v", observer.RootMargin(), margin)
	}
}

func TestIntersectionObserverViewportDelivery(t *testing.T) {
	f := newIXFixture(t)
	spacer := f.box(f.root, map[string]string{"h": "150"})
	target := f.box(f.root, map[string]string{"w": "40", "h": "20"})
	f.render(t)

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{}, target)
	f.render(t)

	if len(recorder.entries) != 1 {
		t.Fatalf("entries = %d, want one initial entry", len(recorder.entries))
	}

	initial := recorder.entries[0]
	wantRoot := geom.Rect{Size: geom.Size{Width: ixViewportWidth, Height: ixViewportHeight}}

	if initial.Target != target || initial.IsIntersecting || initial.IntersectionRatio != 0 {
		t.Errorf("initial = %+v, want a non-intersecting entry for the target", initial)
	}

	if !initial.HasRootBounds || initial.RootBounds != wantRoot {
		t.Errorf(
			"RootBounds = %+v (has %v), want %+v",
			initial.RootBounds,
			initial.HasRootBounds,
			wantRoot,
		)
	}

	if initial.IntersectionRect != (geom.Rect{}) {
		t.Errorf("IntersectionRect = %+v, want zero", initial.IntersectionRect)
	}

	f.render(t)
	if len(recorder.entries) != 1 {
		t.Fatalf("unchanged frame delivered: %d entries", len(recorder.entries))
	}

	spacer.SetAttribute("h", "50")
	f.render(t)

	entered := recorder.last(t)
	if len(recorder.entries) != 2 || !entered.IsIntersecting || entered.IntersectionRatio != 1 {
		t.Fatalf("entered = %+v (n=%d), want a fully visible entry", entered, len(recorder.entries))
	}

	wantRect := geom.Rect{
		Origin: geom.Point{Y: 50},
		Size:   geom.Size{Width: 40, Height: 20},
	}
	if entered.BoundingClientRect != wantRect || entered.IntersectionRect != wantRect {
		t.Errorf(
			"rects = %+v / %+v, want %+v",
			entered.BoundingClientRect,
			entered.IntersectionRect,
			wantRect,
		)
	}

	spacer.SetAttribute("h", "150")
	f.render(t)

	if left := recorder.last(t); len(recorder.entries) != 3 || left.IsIntersecting {
		t.Errorf("left = %+v (n=%d), want a non-intersecting entry", left, len(recorder.entries))
	}
}

func TestIntersectionObserverMultipleThresholds(t *testing.T) {
	f := newIXFixture(t)
	spacer := f.box(f.root, map[string]string{"h": "95"})
	target := f.box(f.root, map[string]string{"w": "40", "h": "40"})
	f.render(t)

	recorder, _ := f.observe(
		t,
		dom.IntersectionObserverInit{Thresholds: []float32{0, 0.25, 0.5, 0.75, 1}},
		target,
	)
	f.render(t)

	steps := []struct {
		spacer    string
		ratio     float32
		wantCount int
	}{
		{spacer: "95", ratio: 0.125, wantCount: 1},
		{spacer: "90", ratio: 0.25, wantCount: 2},
		{spacer: "85", ratio: 0.375, wantCount: 2},
		{spacer: "80", ratio: 0.5, wantCount: 3},
		{spacer: "70", ratio: 0.75, wantCount: 4},
		{spacer: "60", ratio: 1, wantCount: 5},
		{spacer: "130", ratio: 0, wantCount: 6},
		{spacer: "100", ratio: 0, wantCount: 7},
	}

	for _, step := range steps {
		before := len(recorder.entries)

		spacer.SetAttribute("h", step.spacer)
		f.render(t)

		if len(recorder.entries) != step.wantCount {
			t.Fatalf(
				"spacer %s: entries = %d, want %d",
				step.spacer,
				len(recorder.entries),
				step.wantCount,
			)
		}

		if len(recorder.entries) == before {
			continue
		}

		if got := recorder.last(t).IntersectionRatio; !ixNear(got, step.ratio) {
			t.Errorf("spacer %s: ratio = %v, want %v", step.spacer, got, step.ratio)
		}
	}

	if last := recorder.last(t); !last.IsIntersecting || last.IntersectionRatio != 0 {
		t.Errorf("edge touch = %+v, want intersecting with ratio 0", last)
	}
}

func TestIntersectionObserverScrollContainer(t *testing.T) {
	f := newIXFixture(t)
	scroller := f.box(f.root, map[string]string{"h": "100", "o": "hidden"})
	f.box(scroller, map[string]string{"h": "150"})
	target := f.box(scroller, map[string]string{"w": "40", "h": "20"})
	f.render(t)

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{}, target)
	f.render(t)

	if got := recorder.last(t); got.IsIntersecting {
		t.Fatalf("clipped initial entry = %+v, want not intersecting", got)
	}

	scroller.ScrollTo(0, 70)
	f.render(t)

	visible := recorder.last(t)
	if len(recorder.entries) != 2 || !visible.IsIntersecting || visible.IntersectionRatio != 1 {
		t.Fatalf("scrolled in = %+v (n=%d), want fully visible", visible, len(recorder.entries))
	}

	if visible.BoundingClientRect.Origin.Y != 80 {
		t.Errorf("BoundingClientRect.Y = %v, want 80", visible.BoundingClientRect.Origin.Y)
	}

	scroller.ScrollTo(0, 0)
	f.render(t)

	if got := recorder.last(t); len(recorder.entries) != 3 || got.IsIntersecting {
		t.Errorf("scrolled out = %+v (n=%d), want not intersecting", got, len(recorder.entries))
	}
}

func TestIntersectionObserverNestedOverflowClipping(t *testing.T) {
	for _, overflow := range []string{"hidden", "scroll", "auto"} {
		t.Run(overflow, func(t *testing.T) {
			f := newIXFixture(t)
			rootEl := f.box(f.root, map[string]string{"w": "100", "h": "50"})
			clipper := f.box(rootEl, map[string]string{"w": "100", "h": "20", "o": overflow})
			target := f.box(clipper, map[string]string{"w": "100", "h": "60"})
			f.render(t)

			recorder, _ := f.observe(t, dom.IntersectionObserverInit{Root: rootEl}, target)
			f.render(t)

			got := recorder.last(t)
			if !got.IsIntersecting || !ixNear(got.IntersectionRatio, 1.0/3) {
				t.Fatalf("entry = %+v, want ratio 1/3 clipped by the %s ancestor", got, overflow)
			}

			if got.IntersectionRect.Size.Height != 20 || got.BoundingClientRect.Size.Height != 60 {
				t.Errorf(
					"rects = %+v / %+v, want a 20 high visible part of 60",
					got.IntersectionRect,
					got.BoundingClientRect,
				)
			}
		})
	}
}

func TestIntersectionObserverCustomRoot(t *testing.T) {
	f := newIXFixture(t)
	rootEl := f.box(f.root, map[string]string{"w": "100", "h": "50", "o": "hidden", "b": "2"})
	f.box(rootEl, map[string]string{"h": "60"})
	inside := f.box(rootEl, map[string]string{"w": "10", "h": "10"})
	outside := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{Root: rootEl}, inside, outside)
	f.render(t)

	if len(recorder.entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(recorder.entries))
	}

	wantBounds := geom.Rect{
		Origin: geom.Point{X: 2, Y: 2},
		Size:   geom.Size{Width: 96, Height: 46},
	}

	for _, entry := range recorder.entries {
		if !entry.HasRootBounds || entry.RootBounds != wantBounds {
			t.Errorf("RootBounds = %+v, want the padding box %+v", entry.RootBounds, wantBounds)
		}

		if entry.IsIntersecting || entry.IntersectionRatio != 0 {
			t.Errorf("%v entry = %+v, want not intersecting", entry.Target, entry)
		}
	}
}

func TestIntersectionObserverNonDescendantTarget(t *testing.T) {
	f := newIXFixture(t)
	rootEl := f.box(f.root, map[string]string{"w": "100", "h": "50"})
	sibling := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{Root: rootEl}, sibling)
	f.render(t)

	if got := recorder.last(t); got.IsIntersecting || got.IntersectionRatio != 0 {
		t.Errorf("entry = %+v, want a non-descendant to not intersect", got)
	}
}

func TestIntersectionObserverUnrenderedRoot(t *testing.T) {
	f := newIXFixture(t)
	rootEl := f.box(f.root, nil)
	target := f.box(rootEl, ixSquare("10"))
	f.render(t)
	rootEl.Remove()
	f.render(t)

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{Root: rootEl}, target)
	f.render(t)

	got := recorder.last(t)
	if got.HasRootBounds || got.RootBounds != (geom.Rect{}) || got.IsIntersecting {
		t.Errorf("entry = %+v, want no root bounds and no intersection", got)
	}
}

func TestIntersectionObserverRootMargin(t *testing.T) {
	tests := []struct {
		name       string
		margin     geom.Edges
		spacer     string
		wantRatio  float32
		wantBounds geom.Rect
	}{
		{
			name:       "positive margin reveals the target",
			margin:     geom.Edges{Bottom: 20},
			spacer:     "60",
			wantRatio:  0.5,
			wantBounds: geom.Rect{Size: geom.Size{Width: 100, Height: 70}},
		},
		{
			name:       "negative margin hides part of the target",
			margin:     geom.Edges{Bottom: -20},
			spacer:     "20",
			wantRatio:  0.5,
			wantBounds: geom.Rect{Size: geom.Size{Width: 100, Height: 30}},
		},
		{
			name:      "horizontal margins move the origin",
			margin:    geom.Edges{Left: 5, Right: 5, Top: 3},
			spacer:    "0",
			wantRatio: 1,
			wantBounds: geom.Rect{
				Origin: geom.Point{X: -5, Y: -3},
				Size:   geom.Size{Width: 110, Height: 53},
			},
		},
		{
			name:      "shrinking beyond the size clamps to zero",
			margin:    geom.Edges{Top: -40, Bottom: -40},
			spacer:    "0",
			wantRatio: 0,
			wantBounds: geom.Rect{
				Origin: geom.Point{Y: 40},
				Size:   geom.Size{Width: 100},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newIXFixture(t)
			rootEl := f.box(f.root, map[string]string{"w": "100", "h": "50"})
			f.box(rootEl, map[string]string{"h": tc.spacer})
			target := f.box(rootEl, map[string]string{"w": "10", "h": "20"})
			f.render(t)

			recorder, _ := f.observe(
				t,
				dom.IntersectionObserverInit{Root: rootEl, RootMargin: tc.margin},
				target,
			)
			f.render(t)

			got := recorder.last(t)
			if got.RootBounds != tc.wantBounds {
				t.Errorf("RootBounds = %+v, want %+v", got.RootBounds, tc.wantBounds)
			}

			if !ixNear(got.IntersectionRatio, tc.wantRatio) {
				t.Errorf("ratio = %v, want %v", got.IntersectionRatio, tc.wantRatio)
			}
		})
	}
}

func TestIntersectionObserverZeroAreaSentinel(t *testing.T) {
	tests := []struct {
		name         string
		attrs        map[string]string
		spacer       string
		intersecting bool
		ratio        float32
	}{
		{
			name:         "zero by twenty inside",
			attrs:        map[string]string{"w": "0", "h": "20"},
			spacer:       "10",
			intersecting: true,
			ratio:        1,
		},
		{
			name:         "zero by zero inside",
			attrs:        map[string]string{"w": "0", "h": "0"},
			spacer:       "10",
			intersecting: true,
			ratio:        1,
		},
		{
			name:         "zero by zero touching the bottom edge",
			attrs:        map[string]string{"w": "0", "h": "0"},
			spacer:       "100",
			intersecting: true,
			ratio:        1,
		},
		{
			name:         "zero by zero outside",
			attrs:        map[string]string{"w": "0", "h": "0"},
			spacer:       "150",
			intersecting: false,
			ratio:        0,
		},
		{
			name:         "positive area touching the edge",
			attrs:        map[string]string{"w": "10", "h": "10"},
			spacer:       "100",
			intersecting: true,
			ratio:        0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newIXFixture(t)
			f.box(f.root, map[string]string{"h": tc.spacer})
			target := f.box(f.root, tc.attrs)
			f.render(t)

			recorder, _ := f.observe(t, dom.IntersectionObserverInit{}, target)
			f.render(t)

			got := recorder.last(t)
			if got.IsIntersecting != tc.intersecting || got.IntersectionRatio != tc.ratio {
				t.Errorf(
					"entry = {intersecting: %v, ratio: %v}, want {%v, %v}",
					got.IsIntersecting,
					got.IntersectionRatio,
					tc.intersecting,
					tc.ratio,
				)
			}
		})
	}
}

func TestIntersectionObserverUnrenderedTarget(t *testing.T) {
	f := newIXFixture(t)
	detached := f.doc.CreateElement("detached")
	hidden := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)
	hidden.Remove()

	recorder, _ := f.observe(t, dom.IntersectionObserverInit{}, detached, hidden)
	f.render(t)

	if len(recorder.entries) != 2 {
		t.Fatalf("entries = %d, want an initial entry per target", len(recorder.entries))
	}

	for _, entry := range recorder.entries {
		if entry.IsIntersecting || entry.IntersectionRatio != 0 {
			t.Errorf("entry = %+v, want not intersecting", entry)
		}

		if entry.BoundingClientRect != (geom.Rect{}) {
			t.Errorf("BoundingClientRect = %+v, want zero", entry.BoundingClientRect)
		}
	}
}

func TestIntersectionObserverIgnoresInvalidTargets(t *testing.T) {
	f := newIXFixture(t)
	recorder, observer := f.observe(t, dom.IntersectionObserverInit{})

	observer.Observe(nil)
	observer.Observe(internaldom.NewDocument().CreateElement("foreign"))
	f.render(t)

	if len(recorder.entries) != 0 || f.pipeline.hasIntersectionObservers() {
		t.Errorf("entries = %d, registered = %v, want neither", len(recorder.entries),
			f.pipeline.hasIntersectionObservers())
	}
}

func TestIntersectionObserverObserveTwiceIsOnce(t *testing.T) {
	f := newIXFixture(t)
	target := f.box(f.root, ixSquare("10"))
	f.render(t)

	recorder, observer := f.observe(t, dom.IntersectionObserverInit{}, target)
	observer.Observe(target)
	f.render(t)

	if len(recorder.entries) != 1 {
		t.Errorf("entries = %d, want 1", len(recorder.entries))
	}
}

func TestIntersectionObserverUnobserve(t *testing.T) {
	f := newIXFixture(t)
	spacer := f.box(f.root, map[string]string{"h": "150"})
	first := f.box(f.root, ixSquare("10"))
	second := f.box(f.root, ixSquare("10"))
	f.render(t)

	recorder, observer := f.observe(t, dom.IntersectionObserverInit{}, first, second)
	observer.Unobserve(first)
	f.render(t)

	if len(recorder.entries) != 1 || recorder.entries[0].Target != second {
		t.Fatalf("entries = %+v, want only the second target", recorder.entries)
	}

	observer.Unobserve(second)
	spacer.SetAttribute("h", "0")
	f.render(t)

	if len(recorder.entries) != 1 || f.pipeline.hasIntersectionObservers() {
		t.Errorf("entries = %d, registered = %v, want an idle observer",
			len(recorder.entries), f.pipeline.hasIntersectionObservers())
	}
}

func TestIntersectionObserverTakeRecordsAndDisconnect(t *testing.T) {
	f := newIXFixture(t)
	spacer := f.box(f.root, map[string]string{"h": "150"})
	target := f.box(f.root, ixSquare("10"))
	f.render(t)

	observer, err := f.host.NewIntersectionObserver(nil, dom.IntersectionObserverInit{})
	if err != nil {
		t.Fatal(err)
	}

	observer.Observe(target)
	f.render(t)

	records := observer.TakeRecords()
	if len(records) != 1 || records[0].IsIntersecting {
		t.Fatalf("records = %+v, want one non-intersecting entry", records)
	}

	if again := observer.TakeRecords(); len(again) != 0 {
		t.Errorf("second TakeRecords = %d entries, want none", len(again))
	}

	spacer.SetAttribute("h", "0")
	f.render(t)

	if !f.pipeline.hasIntersectionObservers() {
		t.Fatal("observer unregistered before Disconnect")
	}

	observer.Disconnect()

	if got := observer.TakeRecords(); len(got) != 0 {
		t.Errorf("TakeRecords after Disconnect = %d entries, want none", len(got))
	}

	if f.pipeline.hasIntersectionObservers() {
		t.Error("disconnected observer is still registered")
	}
}

func TestIntersectionObserverCreationOrder(t *testing.T) {
	f := newIXFixture(t)
	target := f.box(f.root, ixSquare("10"))
	f.render(t)

	var order []string
	record := func(name string) dom.IntersectionObserverCallback {
		return func([]dom.IntersectionObserverEntry, dom.IntersectionObserver) {
			order = append(order, name)
		}
	}

	first, _ := f.host.NewIntersectionObserver(record("first"), dom.IntersectionObserverInit{})
	second, _ := f.host.NewIntersectionObserver(record("second"), dom.IntersectionObserverInit{})
	second.Observe(target)
	first.Observe(target)
	f.render(t)

	if !slices.Equal(order, []string{"first", "second"}) {
		t.Errorf("order = %v, want creation order [first second]", order)
	}
}

func TestIntersectionObserverTimestampFollowsHostClock(t *testing.T) {
	f := newIXFixture(t)
	spacer := f.box(f.root, map[string]string{"h": "150"})
	target := f.box(f.root, ixSquare("10"))
	f.render(t)

	f.now = f.now.Add(16 * time.Millisecond)
	recorder, _ := f.observe(t, dom.IntersectionObserverInit{}, target)
	f.render(t)

	f.now = f.now.Add(34 * time.Millisecond)
	spacer.SetAttribute("h", "0")
	f.render(t)

	got := []time.Duration{recorder.entries[0].Time, recorder.entries[1].Time}
	want := []time.Duration{16 * time.Millisecond, 50 * time.Millisecond}

	if !slices.Equal(got, want) {
		t.Errorf("times = %v, want %v", got, want)
	}

	f.now = f.now.Add(time.Second)
	f.pipeline.RestartClock()
	spacer.SetAttribute("h", "150")
	f.now = f.now.Add(5 * time.Millisecond)
	f.render(t)

	if got := recorder.last(t).Time; got != 5*time.Millisecond {
		t.Errorf("time after RestartClock = %v, want 5ms", got)
	}
}

func TestIntersectionObserverCallbackMutationsPaintCleanly(t *testing.T) {
	f := newIXFixture(t)
	target := f.box(f.root, ixSquare("10"))
	grown := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	observer, err := f.host.NewIntersectionObserver(
		func([]dom.IntersectionObserverEntry, dom.IntersectionObserver) {
			grown.SetAttribute("h", "30")
		},
		dom.IntersectionObserverInit{},
	)
	if err != nil {
		t.Fatal(err)
	}

	observer.Observe(target)
	f.requests = 0
	f.render(t)

	if size := sizeOfIX(grown, f); size.Height != 30 {
		t.Errorf("height after callback = %v, want 30 laid out in the same frame", size.Height)
	}

	if f.requests == 0 {
		t.Error("RequestFrame was not called after a callback mutated the document")
	}
}

func sizeOfIX(el dom.Element, f *ixFixture) geom.Size {
	size, _ := f.pipeline.DocumentLayout().Size(el)

	return size
}

func TestIntersectionObserverRequestsFrame(t *testing.T) {
	f := newIXFixture(t)
	target := f.box(f.root, nil)
	f.render(t)

	f.requests = 0
	_, _ = f.observe(t, dom.IntersectionObserverInit{}, target)

	if f.requests != 1 {
		t.Errorf("RequestFrame calls = %d, want 1", f.requests)
	}
}

func TestIntersectionObserverRejectsOutsideTask(t *testing.T) {
	if !checkTasks {
		t.Skip("requires kitestrict")
	}

	f := newIXFixture(t)
	f.host.Scope = f.loop
	target := f.box(f.root, nil)
	f.render(t)

	_, observer := f.observe(t, dom.IntersectionObserverInit{})

	f.loop.taskScope.leave()

	calls := map[string]func(){
		"observe":    func() { observer.Observe(target) },
		"unobserve":  func() { observer.Unobserve(target) },
		"disconnect": observer.Disconnect,
		"take":       func() { observer.TakeRecords() },
		"create": func() {
			_, _ = f.pipeline.NewIntersectionObserver(nil, dom.IntersectionObserverInit{})
		},
	}

	for name, call := range calls {
		if mutationPanic(call) == nil {
			t.Errorf("%s outside a task did not panic", name)
		}
	}
}

func BenchmarkIntersectionObserverIdleFastPath(b *testing.B) {
	f := newIXFixture(b)
	f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(b)

	b.ReportAllocs()

	for b.Loop() {
		if f.pipeline.hasIntersectionObservers() {
			b.Fatal("unexpected observers")
		}

		_ = f.pipeline.Render(nil)
	}
}

func BenchmarkIntersectionObserverActive(b *testing.B) {
	f := newIXFixture(b)
	scroller := f.box(f.root, map[string]string{"h": "100", "o": "hidden"})
	f.box(scroller, map[string]string{"h": "150"})
	target := f.box(scroller, map[string]string{"w": "10", "h": "20"})
	f.render(b)

	observer, err := f.host.NewIntersectionObserver(
		func([]dom.IntersectionObserverEntry, dom.IntersectionObserver) {},
		dom.IntersectionObserverInit{Thresholds: []float32{0, 0.5, 1}},
	)
	if err != nil {
		b.Fatal(err)
	}

	observer.Observe(target)

	offset := float32(0)

	b.ReportAllocs()

	for b.Loop() {
		offset = float32(int(offset+10) % 70)
		scroller.ScrollTo(0, offset)
		_ = f.pipeline.Render(nil)
	}
}
