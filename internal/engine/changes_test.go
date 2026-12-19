package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func changeDocument() (dom.Document, *Loop[any]) {
	doc := internaldom.NewDocument()
	loop := &Loop[any]{Inbox: NewInbox[any](nil), Scheduler: &Scheduler{}}
	host := internaldom.NewStandaloneHost(doc, nil, loop)
	host.Changes = loop
	internaldom.BindHost(doc, host, &host.HostLoop)

	return doc, loop
}

func TestElement_ScrollEvent(t *testing.T) {
	doc, loop := changeDocument()
	el := doc.CreateElement("div", nil)
	var received *event.ScrollEvent
	el.AddEventListener(event.EventScroll, func(e event.Event) {
		received = e.(*event.ScrollEvent)
	})

	el.ScrollTo(5, 10)
	if received != nil {
		t.Fatal("scroll dispatched before scroll steps")
	}
	loop.notifyScroll()
	if received == nil {
		t.Fatal("ScrollEvent not received")
	}
	if received.X != 5 || received.Y != 10 || received.DeltaX != 5 || received.DeltaY != 10 {
		t.Errorf("ScrollTo: got %+v, want offset and delta (5, 10)", received)
	}

	el.ScrollBy(0.25, -0.5)
	loop.notifyScroll()
	if received.X != 5.25 || received.Y != 9.5 {
		t.Errorf("ScrollBy: got (%v, %v), want (5.25, 9.5)", received.X, received.Y)
	}
	if received.DeltaX != 0.25 || received.DeltaY != -0.5 {
		t.Errorf("ScrollBy delta: (%v, %v), want (0.25, -0.5)", received.DeltaX, received.DeltaY)
	}
}

func TestSelection_Events(t *testing.T) {
	doc, _ := changeDocument()
	fired := 0
	doc.AddEventListener(event.EventSelectionChange, func(event.Event) { fired++ })
	sel := doc.Selection()
	r := doc.CreateRange()
	for _, tc := range []struct {
		name string
		run  func()
	}{
		{name: "SetStart", run: func() { r.SetStart(doc, 0) }},
		{name: "AddRange", run: func() { sel.AddRange(r) }},
		{name: "RemoveAllRanges", run: sel.RemoveAllRanges},
	} {
		fired = 0
		tc.run()
		if fired == 0 {
			t.Errorf("expected selectionchange event to fire on %s", tc.name)
		}
	}
}

func TestChangesWithoutHost(t *testing.T) {
	doc := internaldom.NewDocument()
	unexpected := func(e event.Event) { t.Errorf("unexpected %s without a host", e.Type()) }
	doc.AddEventListener(event.EventSelectionChange, unexpected)
	doc.Body().AddEventListener(event.EventScroll, unexpected)
	doc.CreateRange().SetStart(doc, 0)
	doc.Body().ScrollTo(5, 10)
}
