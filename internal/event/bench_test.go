package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/ports/tui/backend"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internal "github.com/masterkeysrd/kite/internal/event"
)

// BenchmarkDispatcher_3Phase_DepthN measures the cost of dispatching a
// bubbling event through a linear ancestor chain of depth N.
func BenchmarkDispatcher_3Phase_DepthN(b *testing.B) {
	const depth = 32
	nodes := make([]*stubObject, depth)
	for i := range depth {
		nodes[i] = newStub(geom.Rect{})
	}
	for i := 1; i < depth; i++ {
		nodes[i].parent = nodes[i-1]
	}

	d := event.NewDispatcher()
	// Register a capture and bubble listener at root.
	nodes[0].AddEventListener(event.EventClick, func(_ event.Event) {}, event.Capture())
	nodes[0].AddEventListener(event.EventClick, func(_ event.Event) {})
	// Register listeners at target.
	nodes[depth-1].AddEventListener(event.EventClick, func(_ event.Event) {})

	path := make([]event.EventTarget, depth)
	for i, n := range nodes {
		path[i] = n
	}

	for b.Loop() {
		e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
		d.Dispatch(e, path)
	}
}

// BenchmarkHitTest_FullScreenTree measures hit-test performance over a
// representative flat tree (many siblings, no deep nesting).
func BenchmarkHitTest_FullScreenTree(b *testing.B) {
	const cols = 80
	const rows = 24
	root := newStub(geom.Rect{Size: geom.Size{Width: cols, Height: rows}})
	// Add one cell-sized child per cell.
	for y := range rows {
		for x := range cols {
			child := newStub(geom.Rect{
				Origin: geom.Point{X: float32(x), Y: float32(y)},
				Size:   geom.Size{Width: 1, Height: 1},
			})
			addChild(root, child)
		}
	}

	view := &stubRenderView{stubObject: *root}
	view.stubObject.children = root.children
	ht := &testHitTester{view: view}

	b.ResetTimer()
	for i := range b.N {
		x := i % cols
		y := (i / cols) % rows
		_ = ht.HitTest(x, y)
	}
}

// BenchmarkSynthesizer_ClickStream_1k measures the cost of processing 1000
// mousedown+mouseup pairs through the synthesizer.
func BenchmarkSynthesizer_ClickStream_1k(b *testing.B) {
	target := newStub(geom.Rect{Size: geom.Size{Width: 80, Height: 24}})
	hit := &stubHitTester{result: target}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	for b.Loop() {
		for range 1000 {
			s.Process(&backend.RawMouseEvent{X: 5, Y: 5, Button: event.ButtonLeft})
			s.Process(&backend.RawMouseEvent{X: 5, Y: 5, Button: event.ButtonLeft, Up: true})
		}
	}
}

// BenchmarkSynthesizer_HoverTransition_Sibling measures the cost of transitioning
// the mouse between siblings (where the common ancestor is their direct parent).
func BenchmarkSynthesizer_HoverTransition_Sibling(b *testing.B) {
	root := &mockDomNode{target: event.NewTarget()}
	parent := &mockDomNode{target: event.NewTarget(), parent: root}

	siblingA := &mockDomNode{target: event.NewTarget(), parent: parent}
	siblingB := &mockDomNode{target: event.NewTarget(), parent: parent}

	hit := &stubHitTester{}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	b.ResetTimer()
	for i := range b.N {
		if i%2 == 0 {
			hit.result = siblingA
		} else {
			hit.result = siblingB
		}
		_ = s.Process(&backend.RawMouseEvent{X: 1, Y: 1, Move: true})
	}
}

// BenchmarkSynthesizer_HoverTransition_DeepTree measures the cost of transitioning
// the mouse between two elements in different deep subtrees (where the common ancestor is the root).
func BenchmarkSynthesizer_HoverTransition_DeepTree(b *testing.B) {
	const depth = 16
	root := &mockDomNode{target: event.NewTarget()}

	// Branch A
	var lastA dom.Node = root
	for range depth {
		node := &mockDomNode{target: event.NewTarget(), parent: lastA}
		lastA = node
	}

	// Branch B
	var lastB dom.Node = root
	for range depth {
		node := &mockDomNode{target: event.NewTarget(), parent: lastB}
		lastB = node
	}

	hit := &stubHitTester{}
	s := internal.NewSynthesizer(hit, nil, internal.SynthesizerOptions{})

	b.ResetTimer()
	for i := range b.N {
		if i%2 == 0 {
			hit.result = lastA
		} else {
			hit.result = lastB
		}
		_ = s.Process(&backend.RawMouseEvent{X: 1, Y: 1, Move: true})
	}
}
