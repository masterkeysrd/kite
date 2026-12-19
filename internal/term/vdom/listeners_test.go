package vdom_test

import (
	"testing"

	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/term/ui"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
)

func TestReconciler_ClearAllSubscriptionsRecursive(t *testing.T) {
	doc := internaldom.NewDocument()
	container := doc.Body()

	innerRef := kitex.CreateRef[dom.Node]()
	childRef := kitex.CreateRef[dom.Node]()

	root := ui.Box(ui.BoxProps{},
		ui.Box(ui.BoxProps{ID: "inner-box", OnClick: func(e *event.MouseEvent) {}, Ref: innerRef},
			ui.Span(ui.SpanProps{ID: "child-span", OnClick: func(e *event.MouseEvent) {}, Ref: childRef}),
		),
	)

	mounted := ui.CreateRoot(container)
	defer mounted.Unmount()
	mounted.Render(root)

	innerBoxReal := innerRef.Current
	childSpanReal := childRef.Current

	if innerBoxReal == nil || childSpanReal == nil {
		t.Fatalf("expected real DOM elements to be captured via Ref")
	}

	if !vdom.HasSubscriptions(innerBoxReal) {
		t.Error("expected inner box to have registered event subscriptions")
	}
	if !vdom.HasSubscriptions(childSpanReal) {
		t.Error("expected child span to have registered event subscriptions")
	}

	// Now unmount the root
	mounted.Unmount()

	if vdom.HasSubscriptions(innerBoxReal) {
		t.Error("expected inner box subscriptions to be cleaned up after unmount")
	}
	if vdom.HasSubscriptions(childSpanReal) {
		t.Error("expected child span subscriptions to be cleaned up after unmount")
	}
}
