package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/domtest"
)

func changeDocument() (dom.Document, *Loop[any]) {
	doc := internaldom.NewDocument()
	loop := &Loop[any]{Inbox: NewInbox[any](nil), Scheduler: &Scheduler{}}
	host := domtest.NewStandaloneHost(doc, nil, loop)
	host.Changes = loop
	internaldom.BindHost(doc, host)

	return doc, loop
}

func TestElement_ScrollEvent(t *testing.T) {
	doc, loop := changeDocument()
	el := doc.CreateElement("div")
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
	doc, loop := changeDocument()
	fired := 0
	doc.AddEventListener(event.EventSelectionChange, func(e event.Event) {
		if e.Target() != doc || e.Bubbles() || e.Cancelable() {
			t.Error("expected non-bubbling, non-cancelable document selectionchange")
		}
		fired++
	})
	sel := doc.Selection()
	r := doc.CreateRange()
	setStart := func(r dom.Range) {
		if err := r.SetStart(doc.Body(), 0); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name   string
		run    func()
		ranges int
	}{
		{name: "AddRange", run: func() { sel.AddRange(r) }, ranges: 1},
		{name: "SetStart", run: func() { setStart(r) }, ranges: 1},
		{name: "RemoveAllRanges", run: sel.RemoveAllRanges},
	} {
		fired = 0
		tc.run()
		if fired != 0 || sel.RangeCount() != tc.ranges {
			t.Fatalf("%s: immediate events=%d ranges=%d", tc.name, fired, sel.RangeCount())
		}
		loop.Scheduler.drainMacrotasks(1, loop)
		if fired != 1 {
			t.Errorf("%s: got %d events after task, want 1", tc.name, fired)
		}

		setStart(doc.CreateRange())
		loop.Scheduler.drainMacrotasks(1, loop)
		if fired != 1 {
			t.Fatalf("%s: standalone range fired selectionchange", tc.name)
		}
	}
}

func TestSelectionCoalescing(t *testing.T) {
	doc, loop := changeDocument()
	fired := 0
	doc.AddEventListener(event.EventSelectionChange, func(event.Event) { fired++ })
	sel := doc.Selection()
	for want := 1; want <= 2; want++ {
		sel.AddRange(doc.CreateRange())
		sel.RemoveAllRanges()
		if fired != want-1 {
			t.Fatal("notification was synchronous")
		}
		loop.Scheduler.drainMacrotasks(3, loop)
		if fired != want {
			t.Fatalf("got %d notifications, want %d", fired, want)
		}
	}
}

func TestSelectionChangeDuringDelivery(t *testing.T) {
	doc, loop := changeDocument()
	fired := 0
	doc.AddEventListener(event.EventSelectionChange, func(event.Event) {
		fired++
		if fired == 1 {
			doc.Selection().RemoveAllRanges()
		}
	})
	doc.Selection().AddRange(doc.CreateRange())
	loop.Scheduler.drainMacrotasks(1, loop)
	if fired != 1 || doc.Selection().RangeCount() != 0 {
		t.Fatal("listener mutation must take effect now but notify later")
	}
	loop.Scheduler.drainMacrotasks(2, loop)
	if fired != 2 {
		t.Fatalf("got %d events, want 2", fired)
	}
}

func TestExplicitSelectionChange(t *testing.T) {
	doc, loop := changeDocument()
	fired := 0
	doc.AddEventListener(event.EventSelectionChange, func(event.Event) { fired++ })
	doc.Selection().AddRange(doc.CreateRange())
	doc.DispatchEvent(event.NewSelectionChange(0, 0))
	if fired != 1 {
		t.Fatal("explicit dispatch was not immediate")
	}
	loop.Scheduler.drainMacrotasks(1, loop)
	if fired != 2 {
		t.Fatal("explicit dispatch consumed the pending event")
	}
}

func TestChangesWithoutHost(t *testing.T) {
	doc := internaldom.NewDocument()
	unexpected := func(e event.Event) { t.Errorf("unexpected %s without a host", e.Type()) }
	doc.AddEventListener(event.EventSelectionChange, unexpected)
	doc.Body().AddEventListener(event.EventScroll, unexpected)
	if err := doc.Selection().Collapse(doc, 0); err != nil {
		t.Fatal(err)
	}
	doc.Body().ScrollTo(5, 10)
}
