package engine

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

type stubScrollable struct {
	calls []*event.WheelEvent
}

func (s *stubScrollable) OnWheel(e *event.WheelEvent) { s.calls = append(s.calls, e) }

func TestWheel_RoutesToFirstScrollableAncestor(t *testing.T) {
	t.Parallel()

	root := new(internaldom.Target)
	mid := new(internaldom.Target)
	target := new(internaldom.Target)

	d := internaldom.NewDispatcher()

	sc := &stubScrollable{}
	scrollables := []event.Scrollable{nil, sc, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	DispatchWheel(d, e, path, scrollables)

	if len(sc.calls) != 1 {
		t.Errorf("expected 1 wheel call on mid scrollable, got %d", len(sc.calls))
	}
}

type stubScrollableStopping struct {
	stubScrollable
}

func (s *stubScrollableStopping) OnWheel(e *event.WheelEvent) {
	s.stubScrollable.OnWheel(e)
	e.StopPropagation()
}

func TestWheel_ScrollChaining(t *testing.T) {
	t.Parallel()

	root := new(internaldom.Target)
	mid := new(internaldom.Target)
	target := new(internaldom.Target)

	d := internaldom.NewDispatcher()

	scMid := &stubScrollable{}
	scRoot := &stubScrollable{}
	scrollables := []event.Scrollable{scRoot, scMid, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	DispatchWheel(d, e, path, scrollables)

	// Since mid did not call StopPropagation(), the event should bubble to root.
	if len(scMid.calls) != 1 {
		t.Errorf("expected 1 wheel call on mid scrollable, got %d", len(scMid.calls))
	}
	if len(scRoot.calls) != 1 {
		t.Errorf(
			"expected 1 wheel call on root scrollable due to chaining, got %d",
			len(scRoot.calls),
		)
	}
}

func TestWheel_ScrollChaining_Stopped(t *testing.T) {
	t.Parallel()

	root := new(internaldom.Target)
	mid := new(internaldom.Target)
	target := new(internaldom.Target)

	d := internaldom.NewDispatcher()

	scMid := &stubScrollableStopping{}
	scRoot := &stubScrollable{}
	scrollables := []event.Scrollable{scRoot, scMid, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	DispatchWheel(d, e, path, scrollables)

	// Since mid stopped propagation, the event should NOT bubble to root.
	if len(scMid.calls) != 1 {
		t.Errorf("expected 1 wheel call on mid scrollable, got %d", len(scMid.calls))
	}
	if len(scRoot.calls) != 0 {
		t.Errorf("expected 0 wheel calls on root scrollable, got %d", len(scRoot.calls))
	}
}

func TestWheel_NoScrollable_NoOp(t *testing.T) {
	t.Parallel()

	root := new(internaldom.Target)
	target := new(internaldom.Target)

	d := internaldom.NewDispatcher()

	rootCalled := false
	root.AddEventListener(event.EventWheel, func(_ event.Event) {
		rootCalled = true
	})

	path := []event.EventTarget{root, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 1, 0)
	DispatchWheel(d, e, path, nil)

	// Without a Scrollable, the event still bubbles normally.
	if !rootCalled {
		t.Error("expected root listener to be called when no Scrollable in chain")
	}
}
