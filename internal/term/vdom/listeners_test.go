package vdom_test

import (
	"github.com/masterkeysrd/kite/internal/term/vdom"
	"github.com/masterkeysrd/kite/term"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
)

func TestReconciler_ClearAllSubscriptionsRecursive(t *testing.T) {
	doc := dom.NewDocument()
	container := term.Instantiate(term.Div(term.BoxProps{}), doc)[0].(dom.Element)

	innerRef := kitex.CreateRef[dom.Node]()
	childRef := kitex.CreateRef[dom.Node]()

	root := term.Box(term.BoxProps{},
		term.Box(term.BoxProps{ID: "inner-box", OnClick: func(e *event.MouseEvent) {}, Ref: innerRef},
			term.Span(term.SpanProps{ID: "child-span", OnClick: func(e *event.MouseEvent) {}, Ref: childRef}),
		),
	)

	term.Render(root, container)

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
	term.Render(nil, container)

	if vdom.HasSubscriptions(innerBoxReal) {
		t.Error("expected inner box subscriptions to be cleaned up after unmount")
	}
	if vdom.HasSubscriptions(childSpanReal) {
		t.Error("expected child span subscriptions to be cleaned up after unmount")
	}
}
