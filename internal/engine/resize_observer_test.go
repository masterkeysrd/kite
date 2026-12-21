package engine

import (
	"strconv"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
)

// resizeComputed carries the box metrics the resize fixtures set by attribute.
type resizeComputed struct {
	width, height, padding, border layout.Unit
}

type resizePipeline = Pipeline[resizeComputed, resizeComputed, int]

// resizeFixture is a pipeline whose element boxes come from the w, h, p and b
// attributes, plus the bookkeeping the tests assert on.
type resizeFixture struct {
	pipeline *resizePipeline
	doc      *internaldom.Document
	host     *domtest.StandaloneHost
	root     dom.Element
	loop     *Loop[int]
	paints   int
	errors   []string
	invoked  int
}

func (f *resizeFixture) Paint(*render.RenderView, int) { f.paints++ }
func (f *resizeFixture) BeginFrame() int               { return 1 }
func (f *resizeFixture) EndFrame() error               { return nil }

// entryList and observerRef shorten callback signatures in the fixtures.
type (
	entryList   = dom.ResizeObserverEntry
	observerRef = dom.ResizeObserver
)

func uniformEdges(u layout.Unit) layout.Edges {
	return layout.Edges{Top: u, Right: u, Bottom: u, Left: u}
}

func attributeUnit(n dom.Node, name string) layout.Unit {
	el, ok := n.(dom.Element)
	if !ok {
		return 0
	}

	value, _ := el.Attribute(name)
	parsed, _ := strconv.Atoi(value)

	return layout.Unit(parsed)
}

func newResizeFixture(t testing.TB, ratio float32) *resizeFixture {
	t.Helper()

	f := &resizeFixture{doc: internaldom.NewDocument()}
	f.root = f.doc.CreateElement("root")
	f.doc.AppendChild(f.root)

	view := render.NewRenderView()
	view.SetViewportSize(geom.Size{Width: 200, Height: 100})
	resolver := styler.NewResolver(styler.Spec[resizeComputed, resizeComputed]{
		Defaults: resizeComputed{},
		Root:     resizeComputed{},
		Inherit:  func(*resizeComputed) resizeComputed { return resizeComputed{} },
		ApplyElementDefaults: func(
			_ dom.Node,
			base resizeComputed,
			_ *resizeComputed,
		) resizeComputed {
			return base
		},
		ResolveNode: func(_ render.Object, n dom.Node, base resizeComputed) resizeComputed {
			base.width = attributeUnit(n, "w")
			base.height = attributeUnit(n, "h")
			base.padding = attributeUnit(n, "p")
			base.border = attributeUnit(n, "b")

			return base
		},
		ProjectLayout: func(c *resizeComputed) layout.Style {
			style := layout.Style{Display: layout.DisplayBlock}
			if c.width > 0 {
				style.Width = layout.Length(c.width)
			}
			if c.height > 0 {
				style.Height = layout.Length(c.height)
			}
			style.Padding = uniformEdges(c.padding)
			style.BorderWidth = uniformEdges(c.border)

			return style
		},
		AffectsLayout: func(old, next *resizeComputed) bool { return *old != *next },
		AffectsPaint:  func(old, next *resizeComputed) bool { return *old != *next },
	})

	f.host = domtest.NewStandaloneHost(f.doc, nil, nil)
	f.loop = &Loop[int]{Scheduler: &Scheduler{}}
	port := Port[resizeComputed, resizeComputed, int]{
		Resolver: resolver,
		Context:  &layout.Context{},
		Painter:  f,
		Target:   f,
		InvokeCallback: func(fn func()) {
			f.invoked++
			f.loop.Invoke(fn)
		},
		OnResizeLoopError: func(msg string) { f.errors = append(f.errors, msg) },
	}
	if ratio != 0 {
		port.DevicePixelRatio = func() float32 { return ratio }
	}
	f.pipeline = NewPipeline(f.doc, view, f.host.BindFocus(), port)
	f.host.ResizeObservers = f.pipeline.NewResizeObserver

	return f
}

func (f *resizeFixture) box(parent dom.Element, attrs map[string]string) dom.Element {
	el := f.doc.CreateElement("box")
	for name, value := range attrs {
		el.SetAttribute(name, value)
	}
	parent.AppendChild(el)

	return el
}

func (f *resizeFixture) render(t testing.TB) {
	t.Helper()

	if err := f.pipeline.Render(nil); err != nil {
		t.Fatal(err)
	}
}

func sizeOf(el dom.Element, f *resizeFixture) geom.Size {
	size, _ := f.pipeline.DocumentLayout().Size(el)

	return size
}

func TestResizeObserverInitialDelivery(t *testing.T) {
	f := newResizeFixture(t, 2)
	target := f.box(f.root, map[string]string{"w": "40", "h": "10", "p": "2", "b": "1"})
	f.render(t)

	var got []dom.ResizeObserverEntry
	observer := f.host.NewResizeObserver(func(entries []entryList, _ observerRef) {
		got = append(got, entries...)
	})
	observer.Observe(target, dom.ResizeObserverOptions{})
	f.render(t)

	if len(got) != 1 || got[0].Target != target {
		t.Fatalf("entries = %+v, want one entry for the target", got)
	}

	border := sizeOf(target, f)
	entry := got[0]
	wantBorder := dom.ResizeObserverSize{InlineSize: border.Width, BlockSize: border.Height}
	if entry.BorderBoxSize[0] != wantBorder {
		t.Errorf("BorderBoxSize = %+v, want %+v", entry.BorderBoxSize[0], wantBorder)
	}

	const inset = 2*2 + 2*1
	wantContent := dom.ResizeObserverSize{
		InlineSize: border.Width - inset,
		BlockSize:  border.Height - inset,
	}
	if entry.ContentBoxSize[0] != wantContent {
		t.Errorf("ContentBoxSize = %+v, want %+v", entry.ContentBoxSize[0], wantContent)
	}

	wantDevice := dom.ResizeObserverSize{
		InlineSize: wantContent.InlineSize * 2,
		BlockSize:  wantContent.BlockSize * 2,
	}
	if entry.DevicePixelContentBoxSize[0] != wantDevice {
		gotDevice := entry.DevicePixelContentBoxSize[0]
		t.Errorf("DevicePixelContentBoxSize = %+v, want %+v", gotDevice, wantDevice)
	}

	wantRect := geom.Rect{
		Origin: geom.Point{X: 2, Y: 2},
		Size:   geom.Size{Width: wantContent.InlineSize, Height: wantContent.BlockSize},
	}
	if entry.ContentRect != wantRect {
		t.Errorf("ContentRect = %+v, want %+v", entry.ContentRect, wantRect)
	}

	f.render(t)
	if len(got) != 1 {
		t.Errorf("unchanged size delivered again: %d entries", len(got))
	}
	if f.invoked != 1 {
		t.Errorf("InvokeCallback calls = %d, want 1", f.invoked)
	}
}

func TestResizeObserverNoLagInSameFrame(t *testing.T) {
	f := newResizeFixture(t, 0)
	parent := f.box(f.root, map[string]string{"w": "50", "h": "10"})
	child := f.box(parent, map[string]string{"w": "5", "h": "5"})
	f.render(t)

	observer := f.host.NewResizeObserver(func(entries []entryList, _ observerRef) {
		child.SetAttribute("w", "30")
	})
	observer.Observe(parent, dom.ResizeObserverOptions{})

	var painted float32
	f.pipeline.Painter = paintProbe{paint: func(view *render.RenderView) {
		painted = sizeOf(child, f).Width
	}}
	f.render(t)

	if painted != 30 {
		t.Errorf("child width at paint = %v, want 30 in the same frame", painted)
	}
}

type paintProbe struct{ paint func(*render.RenderView) }

func (p paintProbe) Paint(view *render.RenderView, _ int) { p.paint(view) }

func TestResizeObserverBoxOptions(t *testing.T) {
	f := newResizeFixture(t, 0)
	target := f.box(f.root, map[string]string{"w": "40", "h": "10", "p": "2"})
	f.render(t)

	calls := 0
	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {
		calls++
	})
	observer.Observe(target, dom.ResizeObserverOptions{})
	f.render(t)

	target.SetAttribute("p", "4")
	f.render(t)
	if calls != 2 {
		t.Fatalf("calls after padding change = %d, want 2 (content box shrank)", calls)
	}

	observer.Observe(target, dom.ResizeObserverOptions{Box: dom.ResizeObserverBorderBox})
	f.render(t)
	if calls != 3 {
		t.Fatalf("calls after re-observe = %d, want 3", calls)
	}

	target.SetAttribute("p", "6")
	f.render(t)
	if calls != 3 {
		t.Fatalf("calls after padding change = %d, want 3 (border box unchanged)", calls)
	}

	target.SetAttribute("w", "45")
	f.render(t)
	if calls != 4 {
		t.Errorf("calls after border box change = %d, want 4", calls)
	}
}

func TestResizeObserverLoopGuard(t *testing.T) {
	f := newResizeFixture(t, 0)
	target := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	width := 10
	calls := 0
	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {
		calls++
		width++
		target.SetAttribute("w", strconv.Itoa(width))
	})
	observer.Observe(target, dom.ResizeObserverOptions{})

	f.paints = 0
	f.render(t)

	const maxCallsPerFrame = 3
	if calls == 0 || calls > maxCallsPerFrame {
		t.Errorf("calls = %d, want a bounded count", calls)
	}
	if len(f.errors) != 1 || f.errors[0] != resizeLoopErrorMessage {
		t.Errorf("loop errors = %q, want one %q", f.errors, resizeLoopErrorMessage)
	}
	if f.paints != 1 {
		t.Errorf("paints = %d, want the frame to finish painting once", f.paints)
	}
}

func TestResizeObserverDeeperTargetsConverge(t *testing.T) {
	f := newResizeFixture(t, 0)
	parent := f.box(f.root, map[string]string{"w": "50", "h": "10"})
	child := f.box(parent, map[string]string{"w": "5", "h": "5"})
	f.render(t)

	var order []string
	observer := f.host.NewResizeObserver(func(entries []entryList, _ observerRef) {
		for _, entry := range entries {
			if entry.Target == parent {
				order = append(order, "parent")
				child.SetAttribute("w", "9")
			} else {
				order = append(order, "child")
			}
		}
	})
	observer.Observe(parent, dom.ResizeObserverOptions{})
	observer.Observe(child, dom.ResizeObserverOptions{})
	f.render(t)

	if len(f.errors) != 0 {
		t.Errorf("unexpected loop errors %q", f.errors)
	}
	want := []string{"parent", "child", "child"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}

func TestResizeObserverUnobserveAndDisconnect(t *testing.T) {
	f := newResizeFixture(t, 0)
	first := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	second := f.box(f.root, map[string]string{"w": "20", "h": "10"})
	f.render(t)

	var seen []dom.Element
	observer := f.host.NewResizeObserver(func(entries []entryList, o observerRef) {
		for _, entry := range entries {
			seen = append(seen, entry.Target)
		}
		o.Disconnect()
	})
	observer.Observe(first, dom.ResizeObserverOptions{})
	observer.Observe(second, dom.ResizeObserverOptions{})
	observer.Unobserve(first)
	f.render(t)

	if len(seen) != 1 || seen[0] != second {
		t.Fatalf("seen = %v, want only the second target", seen)
	}

	second.SetAttribute("w", "25")
	f.render(t)
	if len(seen) != 1 {
		t.Errorf("disconnected observer delivered again: %d", len(seen))
	}
	if f.pipeline.hasResizeObservers() {
		t.Error("disconnected observer is still registered")
	}
}

func TestResizeObserverCreationOrder(t *testing.T) {
	f := newResizeFixture(t, 0)
	target := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	var order []string
	late := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {
		order = append(order, "second")
	})
	early := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {
		order = append(order, "first")
	})
	_ = early
	late.Observe(target, dom.ResizeObserverOptions{})
	early.Observe(target, dom.ResizeObserverOptions{})
	f.render(t)

	if len(order) != 2 || order[0] != "second" {
		t.Errorf("order = %v, want creation order [second first]", order)
	}
}

func TestResizeObserverIgnoresInvalidTargets(t *testing.T) {
	f := newResizeFixture(t, 0)
	calls := 0
	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {
		calls++
	})

	observer.Observe(nil, dom.ResizeObserverOptions{})
	foreign := internaldom.NewDocument().CreateElement("foreign")
	observer.Observe(foreign, dom.ResizeObserverOptions{})
	detached := f.doc.CreateElement("detached")
	observer.Observe(detached, dom.ResizeObserverOptions{})
	f.render(t)

	if calls != 0 {
		t.Errorf("calls = %d, want none for nil, foreign and detached targets", calls)
	}
}

func TestResizeObserverUnrenderedTargetReportsZero(t *testing.T) {
	f := newResizeFixture(t, 0)
	target := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(t)

	var got []dom.ResizeObserverEntry
	observer := f.host.NewResizeObserver(func(entries []entryList, _ observerRef) {
		got = append(got, entries...)
	})
	observer.Observe(target, dom.ResizeObserverOptions{})
	f.render(t)
	target.Remove()
	f.render(t)

	if len(got) != 1 {
		t.Errorf("entries = %d, want 1 (a detached target is skipped)", len(got))
	}
}

func TestResizeObserverRejectsOutsideTask(t *testing.T) {
	if !checkTasks {
		t.Skip("requires kitestrict")
	}

	f := newResizeFixture(t, 0)
	f.host.Scope = f.loop
	target := f.box(f.root, nil)
	f.render(t)
	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {})

	f.loop.taskScope.leave()
	for name, call := range map[string]func(){
		"observe":    func() { observer.Observe(target, dom.ResizeObserverOptions{}) },
		"unobserve":  func() { observer.Unobserve(target) },
		"disconnect": observer.Disconnect,
	} {
		if mutationPanic(call) == nil {
			t.Errorf("%s outside a task did not panic", name)
		}
	}
}

func TestResizeObserverRequestsFrame(t *testing.T) {
	f := newResizeFixture(t, 0)
	target := f.box(f.root, nil)
	f.render(t)

	requests := 0
	f.pipeline.RequestFrame = func() { requests++ }
	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {})
	observer.Observe(target, dom.ResizeObserverOptions{})

	if requests != 1 {
		t.Errorf("RequestFrame calls = %d, want 1", requests)
	}
}

func BenchmarkResizeObserverIdleFastPath(b *testing.B) {
	f := newResizeFixture(b, 0)
	f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(b)

	b.ReportAllocs()
	for b.Loop() {
		if f.pipeline.hasResizeObservers() {
			b.Fatal("unexpected observers")
		}
		_ = f.pipeline.Render(nil)
	}
}

func BenchmarkResizeObserverActive(b *testing.B) {
	f := newResizeFixture(b, 0)
	target := f.box(f.root, map[string]string{"w": "10", "h": "10"})
	f.render(b)

	observer := f.host.NewResizeObserver(func([]dom.ResizeObserverEntry, dom.ResizeObserver) {})
	observer.Observe(target, dom.ResizeObserverOptions{})

	width := 10
	b.ReportAllocs()
	for b.Loop() {
		width++
		target.SetAttribute("w", strconv.Itoa(width))
		_ = f.pipeline.Render(nil)
	}
}
