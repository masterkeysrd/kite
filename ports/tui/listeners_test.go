package tui

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
)

func TestReconciler_ClearAllSubscriptionsRecursive(t *testing.T) {
	doc := dom.NewDocument()
	container := Instantiate(Div(BoxProps{}), doc)[0].(dom.Element)

	innerRef := kitex.CreateRef[dom.Node]()
	childRef := kitex.CreateRef[dom.Node]()

	root := Box(BoxProps{},
		Box(BoxProps{ID: "inner-box", OnClick: func(e *event.MouseEvent) {}, Ref: innerRef},
			Span(SpanProps{ID: "child-span", OnClick: func(e *event.MouseEvent) {}, Ref: childRef}),
		),
	)

	Render(root, container)

	innerBoxReal := innerRef.Current
	childSpanReal := childRef.Current

	if innerBoxReal == nil || childSpanReal == nil {
		t.Fatalf("expected real DOM elements to be captured via Ref")
	}

	// Lock the subMutex to safely read subscriptions
	subMutex.Lock()
	_, hasInner := subscriptions[innerBoxReal]
	_, hasChild := subscriptions[childSpanReal]
	subMutex.Unlock()

	if !hasInner {
		t.Error("expected inner box to have registered event subscriptions")
	}
	if !hasChild {
		t.Error("expected child span to have registered event subscriptions")
	}

	// Now unmount the root
	Render(nil, container)

	// Verify that both have been removed from the global subscriptions map (no memory leak)
	subMutex.Lock()
	_, hasInnerAfter := subscriptions[innerBoxReal]
	_, hasChildAfter := subscriptions[childSpanReal]
	subMutex.Unlock()

	if hasInnerAfter {
		t.Error("expected inner box subscriptions to be cleaned up after unmount")
	}
	if hasChildAfter {
		t.Error("expected child span subscriptions to be cleaned up after unmount")
	}
}
