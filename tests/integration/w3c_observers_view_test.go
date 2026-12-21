package integration_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// mutationFixture is a root box with an observer that collects its records.
type mutationFixture struct {
	root    dom.Element
	observe dom.MutationObserver
	records *collector[dom.MutationRecord]
}

func newMutationFixture(p viewPort) mutationFixture {
	f := mutationFixture{
		root:    p.box(viewBox{w: 10, h: 4}),
		records: &collector[dom.MutationRecord]{},
	}
	f.observe = p.doc.Host().NewMutationObserver(
		func(records []dom.MutationRecord, _ dom.MutationObserver) {
			f.records.add(records...)
		},
	)
	p.mount(f.root)

	return f
}

func TestW3CMutationObserverChildList(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		if err := f.observe.Observe(f.root, dom.MutationObserverInit{ChildList: true}); err != nil {
			t.Fatalf("Observe: %v", err)
		}

		child := p.box(viewBox{w: 2, h: 1})
		f.root.AppendChild(child)

		if got := f.records.count(); got != 0 {
			t.Fatalf("records delivered before the microtask checkpoint: %d", got)
		}

		p.flush()
		got := f.records.all()
		if len(got) != 1 || got[0].Type != dom.MutationChildList || got[0].Target != f.root {
			t.Fatalf("append records = %+v", got)
		}

		if len(got[0].AddedNodes) != 1 || got[0].AddedNodes[0] != child {
			t.Errorf("AddedNodes = %v, want [child]", got[0].AddedNodes)
		}

		f.records.reset()
		f.root.RemoveChild(child)
		p.flush()

		got = f.records.all()
		if len(got) != 1 || len(got[0].RemovedNodes) != 1 || got[0].RemovedNodes[0] != child {
			t.Fatalf("remove records = %+v", got)
		}
	})
}

func TestW3CMutationObserverAttributeFilterAndOldValue(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		err := f.observe.Observe(f.root, dom.MutationObserverInit{
			AttributeFilter:   []string{"data-a"},
			AttributeOldValue: true,
		})
		if err != nil {
			t.Fatalf("Observe: %v", err)
		}

		f.root.SetAttribute("data-a", "1")
		f.root.SetAttribute("data-b", "ignored")
		f.root.SetAttribute("data-a", "2")
		p.flush()

		got := f.records.all()
		if len(got) != 2 {
			t.Fatalf("records = %+v, want 2 for data-a only", got)
		}

		first, second := got[0], got[1]
		if first.AttributeName != "data-a" || first.HasOldValue {
			t.Errorf("first = %+v, want newly added attribute without old value", first)
		}

		if second.AttributeName != "data-a" || !second.HasOldValue || second.OldValue != "1" {
			t.Errorf("second = %+v, want old value %q", second, "1")
		}
	})
}

func TestW3CMutationObserverCharacterData(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		text := p.doc.CreateTextNode("hello")
		f.root.AppendChild(text)
		p.flush()

		err := f.observe.Observe(text, dom.MutationObserverInit{
			CharacterData:         true,
			CharacterDataOldValue: true,
		})
		if err != nil {
			t.Fatalf("Observe: %v", err)
		}

		text.SetData("world")
		p.flush()

		got := f.records.all()
		if len(got) != 1 || got[0].Type != dom.MutationCharacterData {
			t.Fatalf("records = %+v", got)
		}

		if got[0].Target != text || !got[0].HasOldValue || got[0].OldValue != "hello" {
			t.Errorf("record = %+v, want old value %q on the text node", got[0], "hello")
		}
	})
}

func TestW3CMutationObserverSubtree(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		shallow := &collector[dom.MutationRecord]{}
		flat := p.doc.Host().NewMutationObserver(
			func(records []dom.MutationRecord, _ dom.MutationObserver) {
				shallow.add(records...)
			},
		)
		mid := p.box(viewBox{w: 5, h: 2})
		f.root.AppendChild(mid)
		p.flush()

		deep := dom.MutationObserverInit{ChildList: true, Subtree: true}
		if err := f.observe.Observe(f.root, deep); err != nil {
			t.Fatalf("Observe subtree: %v", err)
		}

		if err := flat.Observe(f.root, dom.MutationObserverInit{ChildList: true}); err != nil {
			t.Fatalf("Observe flat: %v", err)
		}

		mid.AppendChild(p.box(viewBox{w: 1, h: 1}))
		p.flush()

		got := f.records.all()
		if len(got) != 1 || got[0].Target != mid {
			t.Fatalf("subtree records = %+v, want one on the nested box", got)
		}

		if shallow.count() != 0 {
			t.Errorf("non-subtree observer saw %d nested records", shallow.count())
		}
	})
}

func TestW3CMutationObserverTransientRegistration(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		branch := p.box(viewBox{w: 5, h: 2})
		leaf := p.box(viewBox{w: 1, h: 1})
		branch.AppendChild(leaf)
		f.root.AppendChild(branch)
		p.flush()

		init := dom.MutationObserverInit{ChildList: true, Attributes: true, Subtree: true}
		if err := f.observe.Observe(f.root, init); err != nil {
			t.Fatalf("Observe: %v", err)
		}

		f.root.RemoveChild(branch)
		leaf.SetAttribute("data-late", "x")
		p.flush()

		got := f.records.all()
		if len(got) != 2 {
			t.Fatalf("records = %+v, want removal then transient attribute", got)
		}

		if got[0].Type != dom.MutationChildList || got[1].Type != dom.MutationAttributes {
			t.Errorf("types = %s, %s", got[0].Type, got[1].Type)
		}

		if got[1].Target != leaf {
			t.Errorf("transient record target = %v, want the detached leaf", got[1].Target)
		}

		f.records.reset()
		leaf.SetAttribute("data-later", "y")
		p.flush()

		if f.records.count() != 0 {
			t.Errorf("transient registration outlived the checkpoint: %+v", f.records.all())
		}
	})
}

func TestW3CMutationObserverTakeRecordsAndDisconnect(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newMutationFixture(p)
		if err := f.observe.Observe(f.root, dom.MutationObserverInit{ChildList: true}); err != nil {
			t.Fatalf("Observe: %v", err)
		}

		f.root.AppendChild(p.box(viewBox{w: 1, h: 1}))
		taken := f.observe.TakeRecords()
		p.flush()

		if len(taken) != 1 || f.records.callbacks() != 0 {
			t.Fatalf("taken = %d, callbacks = %d; want 1 and 0", len(taken), f.records.callbacks())
		}

		f.root.AppendChild(p.box(viewBox{w: 1, h: 1}))
		p.flush()

		if f.records.callbacks() != 1 {
			t.Fatalf("callbacks = %d, want 1 after a normal checkpoint", f.records.callbacks())
		}

		f.root.AppendChild(p.box(viewBox{w: 1, h: 1}))
		f.observe.Disconnect()
		p.flush()
		f.root.AppendChild(p.box(viewBox{w: 1, h: 1}))
		p.flush()

		if f.records.callbacks() != 1 {
			t.Errorf("callbacks = %d after Disconnect, want 1", f.records.callbacks())
		}
	})
}

// resizeProbe observes one element and collects its entries.
type resizeProbe struct {
	observer dom.ResizeObserver
	entries  *collector[dom.ResizeObserverEntry]
}

func newResizeProbe(
	p viewPort,
	el dom.Element,
	box dom.ResizeObserverBox,
) resizeProbe {
	probe := resizeProbe{entries: &collector[dom.ResizeObserverEntry]{}}
	probe.observer = p.doc.Host().NewResizeObserver(
		func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
			probe.entries.add(entries...)
		},
	)
	probe.observer.Observe(el, dom.ResizeObserverOptions{Box: box})

	return probe
}

func TestW3CResizeObserverBoxModes(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		spec := viewBox{w: 10, h: 6, pad: 1}
		target := p.box(spec)
		p.mount(target)

		content := newResizeProbe(p, target, dom.ResizeObserverContentBox)
		border := newResizeProbe(p, target, dom.ResizeObserverBorderBox)
		device := newResizeProbe(p, target, dom.ResizeObserverDevicePixelContentBox)
		p.flush()

		rect := p.rect(t, target)
		pad := p.u(spec.pad)
		wantContent := geom.Size{Width: rect.Size.Width - 2*pad, Height: rect.Size.Height - 2*pad}

		got, ok := content.entries.last()
		if !ok || content.entries.count() != 1 {
			t.Fatalf("content-box deliveries = %d, want 1 initial", content.entries.count())
		}

		if !nearly(got.ContentBoxSize[0].InlineSize, wantContent.Width) ||
			!nearly(got.ContentBoxSize[0].BlockSize, wantContent.Height) {
			t.Errorf("ContentBoxSize = %+v, want %+v", got.ContentBoxSize, wantContent)
		}

		if !nearly(got.ContentRect.Size.Width, wantContent.Width) {
			t.Errorf("ContentRect = %+v, want width %g", got.ContentRect, wantContent.Width)
		}

		gotBorder, _ := border.entries.last()
		if !nearly(gotBorder.BorderBoxSize[0].InlineSize, rect.Size.Width) ||
			!nearly(gotBorder.BorderBoxSize[0].BlockSize, rect.Size.Height) {
			t.Errorf("BorderBoxSize = %+v, want %+v", gotBorder.BorderBoxSize, rect.Size)
		}

		gotDevice, _ := device.entries.last()
		wantDevice := wantContent.Width * p.scale
		if !nearly(gotDevice.DevicePixelContentBoxSize[0].InlineSize, wantDevice) {
			t.Errorf(
				"DevicePixelContentBoxSize = %+v, want inline %g at scale %g",
				gotDevice.DevicePixelContentBoxSize, wantDevice, p.scale,
			)
		}

		p.flush()
		if content.entries.count() != 1 {
			t.Errorf("idle frame redelivered: %d entries", content.entries.count())
		}

		spec.w = 12
		p.apply(target, spec)
		p.flush()

		if content.entries.count() != 2 {
			t.Fatalf("deliveries after resize = %d, want 2", content.entries.count())
		}

		content.observer.Unobserve(target)
		spec.w = 14
		p.apply(target, spec)
		p.flush()

		if content.entries.count() != 2 {
			t.Errorf("Unobserve still delivered: %d entries", content.entries.count())
		}

		before := border.entries.count()
		border.observer.Disconnect()
		spec.w = 9
		p.apply(target, spec)
		p.flush()

		if border.entries.count() != before {
			t.Errorf("Disconnect delivered: %d entries, want %d", border.entries.count(), before)
		}
	})
}

// frameCounter counts frames through a short chain of animation frames.
type frameCounter struct {
	mu     sync.Mutex
	frames int
}

func (c *frameCounter) now() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.frames
}

func (c *frameCounter) run(doc dom.Document, remaining int) {
	doc.Host().RequestAnimationFrame(func(time.Time) {
		c.mu.Lock()
		c.frames++
		c.mu.Unlock()

		if remaining > 1 {
			c.run(doc, remaining-1)
		}
	})
}

func TestW3CResizeObserverZeroFrameLag(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		const frameChain = 4

		child := p.box(viewBox{w: 1, h: 1})
		parent := p.box(viewBox{w: 10, h: 4}, child)
		p.mount(parent)

		type seen struct {
			frame int
			width float32
		}

		counter := &frameCounter{}
		resized := &collector[seen]{}
		childSeen := &collector[seen]{}
		grow := p.u(4)

		parentObserver := p.doc.Host().NewResizeObserver(
			func(_ []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				if resized.count() > 0 {
					return
				}

				p.apply(child, viewBox{w: 4, h: 1})
				rect, _ := child.GetBoundingClientRect()
				resized.add(seen{frame: counter.now(), width: rect.Size.Width})
			},
		)
		childObserver := p.doc.Host().NewResizeObserver(
			func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				rect, _ := child.GetBoundingClientRect()
				childSeen.add(seen{frame: counter.now(), width: rect.Size.Width})
				_ = entries
			},
		)

		parentObserver.Observe(parent, dom.ResizeObserverOptions{})
		childObserver.Observe(child, dom.ResizeObserverOptions{})
		counter.run(p.doc, frameChain)
		p.flush()

		resizedAt, ok := resized.last()
		if !ok {
			t.Fatal("parent observer never ran")
		}

		if !nearly(resizedAt.width, grow) {
			t.Errorf("bounds read inside the callback = %g, want fresh %g", resizedAt.width, grow)
		}

		var final seen
		for _, entry := range childSeen.all() {
			final = entry
		}

		if !nearly(final.width, grow) {
			t.Fatalf("child observer saw width %g, want %g", final.width, grow)
		}

		if final.frame != resizedAt.frame {
			t.Errorf(
				"child resize delivered in frame %d, want the same frame %d",
				final.frame, resizedAt.frame,
			)
		}
	})
}

func TestW3CResizeObserverLoopGuardTerminates(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		const (
			maxGrowth  = 5
			maxFlushes = 12
		)

		child := p.box(viewBox{w: 2, h: 1})
		parent := p.box(viewBox{w: 10, h: 4}, child)
		p.mount(parent)

		parentEntries := &collector[dom.ResizeObserverEntry]{}
		childCalls := &collector[int]{}

		parentObserver := p.doc.Host().NewResizeObserver(
			func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				parentEntries.add(entries...)
			},
		)
		childObserver := p.doc.Host().NewResizeObserver(
			func(_ []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
				calls := childCalls.count()
				childCalls.add(calls)

				if calls >= maxGrowth {
					return
				}

				p.apply(parent, viewBox{w: float32(11 + calls), h: 4})
				p.apply(child, viewBox{w: float32(3 + calls), h: 1})
			},
		)

		parentObserver.Observe(parent, dom.ResizeObserverOptions{})
		childObserver.Observe(child, dom.ResizeObserverOptions{})

		for range maxFlushes {
			p.flush()
		}

		if childCalls.count() == 0 || childCalls.count() > maxGrowth+1 {
			t.Fatalf("child callbacks = %d, want 1..%d", childCalls.count(), maxGrowth+1)
		}

		last, ok := parentEntries.last()
		if !ok {
			t.Fatal("parent never delivered")
		}

		rect := p.rect(t, parent)
		if !nearly(last.BorderBoxSize[0].InlineSize, rect.Size.Width) {
			t.Errorf(
				"parent last reported %g, current width %g: undelivered notification dropped",
				last.BorderBoxSize[0].InlineSize, rect.Size.Width,
			)
		}
	})
}

// intersectionProbe observes targets and collects entries.
type intersectionProbe struct {
	observer dom.IntersectionObserver
	entries  *collector[dom.IntersectionObserverEntry]
}

func newIntersectionProbe(
	t *testing.T,
	p viewPort,
	opts dom.IntersectionObserverInit,
) intersectionProbe {
	t.Helper()

	probe := intersectionProbe{entries: &collector[dom.IntersectionObserverEntry]{}}
	observer, err := p.doc.Host().NewIntersectionObserver(
		func(entries []dom.IntersectionObserverEntry, _ dom.IntersectionObserver) {
			probe.entries.add(entries...)
		},
		opts,
	)
	if err != nil {
		t.Fatalf("NewIntersectionObserver: %v", err)
	}

	probe.observer = observer

	return probe
}

func (ip intersectionProbe) last(t *testing.T) dom.IntersectionObserverEntry {
	t.Helper()

	entry, ok := ip.entries.last()
	if !ok {
		t.Fatal("observer never delivered")
	}

	return entry
}

// scrollFixture is a no-scrollbar scroller with a filler and a target.
type scrollFixture struct {
	scroller, target dom.Element
}

func newScrollFixture(p viewPort, filler, targetHeight float32) scrollFixture {
	target := p.box(viewBox{w: 4, h: targetHeight})
	scroller := p.box(
		viewBox{w: 10, h: 5, overflow: overflowScroll},
		p.box(viewBox{w: 4, h: filler}),
		target,
		p.box(viewBox{w: 4, h: 20}),
	)
	p.mount(scroller)

	return scrollFixture{scroller: scroller, target: target}
}

func TestW3CIntersectionObserverCustomRootThresholds(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newScrollFixture(p, 8, 2)
		probe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{
			Root:       f.scroller,
			Thresholds: []float32{0, 0.5, 1},
		})
		probe.observer.Observe(f.target)
		p.flush()

		if first := probe.last(t); first.IsIntersecting || first.IntersectionRatio != 0 {
			t.Fatalf("initial entry = %+v, want not intersecting", first)
		}

		steps := []struct {
			scrollTo float32
			ratio    float32
			visible  bool
		}{
			{scrollTo: 4, ratio: 0.5, visible: true},
			{scrollTo: 8, ratio: 1, visible: true},
			{scrollTo: 0, ratio: 0, visible: false},
		}

		for _, step := range steps {
			f.scroller.ScrollTo(0, p.u(step.scrollTo))
			p.flush()

			entry := probe.last(t)
			wrong := entry.IsIntersecting != step.visible ||
				!nearly(entry.IntersectionRatio, step.ratio)
			if wrong {
				t.Errorf(
					"scrollTo %g: entry = visible %v ratio %g, want %v %g",
					step.scrollTo, entry.IsIntersecting, entry.IntersectionRatio,
					step.visible, step.ratio,
				)
			}

			if entry.Target != f.target {
				t.Errorf("entry target = %v, want the observed element", entry.Target)
			}
		}

		if got := probe.entries.count(); got != 4 {
			t.Errorf("deliveries = %d, want initial plus 3 threshold transitions", got)
		}
	})
}

func TestW3CIntersectionObserverViewportAndRootMargin(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		f := newScrollFixture(p, 6, 2)
		margin := geom.Edges{Bottom: p.u(2)}
		probe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{
			Root:       f.scroller,
			RootMargin: margin,
			Thresholds: []float32{0, 0.5, 1},
		})
		probe.observer.Observe(f.target)
		p.flush()

		entry := probe.last(t)
		if !entry.IsIntersecting || !nearly(entry.IntersectionRatio, 0.5) {
			t.Fatalf("RootMargin entry = %+v, want visible ratio 0.5", entry)
		}

		viewportProbe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{})
		viewportProbe.observer.Observe(f.target)
		p.flush()

		if inView := viewportProbe.last(t); !inView.IsIntersecting && !inView.HasRootBounds {
			t.Errorf("viewport entry lacks root bounds: %+v", inView)
		}

		if viewportProbe.last(t).RootBounds.Size != p.viewport {
			t.Errorf(
				"RootBounds = %+v, want viewport %+v",
				viewportProbe.last(t).RootBounds.Size, p.viewport,
			)
		}
	})
}

func TestW3CIntersectionObserverNestedClipping(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		for _, mode := range []viewOverflow{overflowHidden, overflowScroll} {
			target := p.box(viewBox{w: 4, h: 2})
			clip := p.box(
				viewBox{w: 6, h: 2, overflow: mode},
				p.box(viewBox{w: 4, h: 3}),
				target,
			)
			p.mount(clip)

			probe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{})
			probe.observer.Observe(target)
			p.flush()

			if probe.last(t).IsIntersecting {
				t.Fatalf("overflow %d: clipped target reported intersecting", mode)
			}

			if mode != overflowScroll {
				continue
			}

			clip.ScrollTo(0, p.u(3))
			p.flush()

			if !probe.last(t).IsIntersecting {
				t.Errorf("scrolled target still clipped: %+v", probe.last(t))
			}
		}
	})
}

func TestW3CIntersectionObserverZeroAreaSentinel(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		sentinel := p.box(viewBox{zero: true})
		p.mount(p.box(viewBox{w: 6, h: 3}, sentinel))

		probe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{})
		probe.observer.Observe(sentinel)
		p.flush()

		entry := probe.last(t)
		if !entry.IsIntersecting || !nearly(entry.IntersectionRatio, 1) {
			t.Errorf("zero-area sentinel = %+v, want intersecting ratio 1", entry)
		}
	})
}

func TestW3CIntersectionObserverTransformedTarget(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		const far = 100

		spec := viewBox{w: 4, h: 2}
		target := p.box(spec)
		p.mount(target)

		probe := newIntersectionProbe(t, p, dom.IntersectionObserverInit{})
		probe.observer.Observe(target)
		p.flush()

		if !probe.last(t).IsIntersecting {
			t.Fatalf("untransformed target not intersecting: %+v", probe.last(t))
		}

		spec.dy = far
		p.apply(target, spec)
		p.flush()

		if probe.last(t).IsIntersecting {
			t.Errorf("target translated out of view still intersecting: %+v", probe.last(t))
		}

		spec.dy = 0
		p.apply(target, spec)
		p.flush()

		if !probe.last(t).IsIntersecting {
			t.Errorf("target translated back is not intersecting: %+v", probe.last(t))
		}
	})
}

func TestW3CIntersectionObserverRejectsInvalidInit(t *testing.T) {
	forEachView(t, func(t *testing.T, p viewPort) {
		noop := func([]dom.IntersectionObserverEntry, dom.IntersectionObserver) {}

		_, err := p.doc.Host().NewIntersectionObserver(
			noop,
			dom.IntersectionObserverInit{Thresholds: []float32{1.5}},
		)
		if err == nil {
			t.Error("threshold above 1 accepted")
		}

		observer, err := p.doc.Host().NewIntersectionObserver(
			noop,
			dom.IntersectionObserverInit{Thresholds: []float32{1, 0.25}},
		)
		if err != nil {
			t.Fatalf("valid thresholds rejected: %v", err)
		}

		if !slices.IsSorted(observer.Thresholds()) {
			t.Errorf("Thresholds() = %v, want ascending", observer.Thresholds())
		}
	})
}
