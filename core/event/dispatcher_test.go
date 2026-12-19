package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestDispatcher_CaptureTargetBubble_Order(t *testing.T) {
	t.Parallel()

	root := event.NewTarget()
	mid := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	var order []string

	root.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "root-capture")
	}, event.Capture())
	mid.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "mid-capture")
	}, event.Capture())
	target.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "target-capture")
	}, event.Capture())
	target.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "target-bubble")
	})
	mid.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "mid-bubble")
	})
	root.AddEventListener(event.EventClick, func(e event.Event) {
		order = append(order, "root-bubble")
	})

	path := []event.EventTarget{root, mid, target}
	e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	d.Dispatch(e, path)

	want := []string{
		"root-capture",
		"mid-capture",
		"target-capture",
		"target-bubble",
		"mid-bubble",
		"root-bubble",
	}
	if len(order) != len(want) {
		t.Fatalf("dispatch order length: got %v, want %v", order, want)
	}
	for i, v := range want {
		if order[i] != v {
			t.Errorf("order[%d] = %q, want %q", i, order[i], v)
		}
	}
}

func TestDispatcher_StopPropagation_HaltsBubble(t *testing.T) {
	t.Parallel()

	root := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	reached := false
	target.AddEventListener(event.EventClick, func(e event.Event) {
		e.StopPropagation()
	})
	root.AddEventListener(event.EventClick, func(_ event.Event) {
		reached = true
	})

	path := []event.EventTarget{root, target}
	e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	d.Dispatch(e, path)

	if reached {
		t.Error("root bubble listener should not have been reached after StopPropagation")
	}
}

func TestDispatcher_PreventDefault_FlagOnly(t *testing.T) {
	t.Parallel()

	root := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	target.AddEventListener(event.EventClick, func(e event.Event) {
		e.PreventDefault()
	})

	rootReached := false
	root.AddEventListener(event.EventClick, func(_ event.Event) {
		rootReached = true
	})

	path := []event.EventTarget{root, target}
	e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	d.Dispatch(e, path)

	if !e.DefaultPrevented() {
		t.Error("expected DefaultPrevented to be true")
	}
	if !rootReached {
		t.Error("PreventDefault should not stop propagation; root should still be reached")
	}
}

func TestSubscription_Cancel_RemovesListener(t *testing.T) {
	t.Parallel()

	obj := event.NewTarget()
	d := internaldom.NewDispatcher()

	calls := 0
	sub := obj.AddEventListener(event.EventClick, func(_ event.Event) {
		calls++
	})
	sub.Cancel()

	path := []event.EventTarget{obj}
	e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	d.Dispatch(e, path)

	if calls != 0 {
		t.Errorf("cancelled listener was called %d times, expected 0", calls)
	}
}

type stubScrollable struct {
	calls []*event.WheelEvent
}

func (s *stubScrollable) OnWheel(e *event.WheelEvent) { s.calls = append(s.calls, e) }

func TestWheel_RoutesToFirstScrollableAncestor(t *testing.T) {
	t.Parallel()

	root := event.NewTarget()
	mid := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	sc := &stubScrollable{}
	scrollables := []event.Scrollable{nil, sc, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	d.DispatchWheel(e, path, scrollables)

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

	root := event.NewTarget()
	mid := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	scMid := &stubScrollable{}
	scRoot := &stubScrollable{}
	scrollables := []event.Scrollable{scRoot, scMid, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	d.DispatchWheel(e, path, scrollables)

	// Since mid did not call StopPropagation(), the event should bubble to root.
	if len(scMid.calls) != 1 {
		t.Errorf("expected 1 wheel call on mid scrollable, got %d", len(scMid.calls))
	}
	if len(scRoot.calls) != 1 {
		t.Errorf("expected 1 wheel call on root scrollable due to chaining, got %d", len(scRoot.calls))
	}
}

func TestWheel_ScrollChaining_Stopped(t *testing.T) {
	t.Parallel()

	root := event.NewTarget()
	mid := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	scMid := &stubScrollableStopping{}
	scRoot := &stubScrollable{}
	scrollables := []event.Scrollable{scRoot, scMid, nil} // root, mid, target

	path := []event.EventTarget{root, mid, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 3, 0)
	d.DispatchWheel(e, path, scrollables)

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

	root := event.NewTarget()
	target := event.NewTarget()

	d := internaldom.NewDispatcher()

	rootCalled := false
	root.AddEventListener(event.EventWheel, func(_ event.Event) {
		rootCalled = true
	})

	path := []event.EventTarget{root, target}
	e := event.NewWheelEvent(geom.Point{}, 0, 1, 0)
	d.DispatchWheel(e, path, nil)

	// Without a Scrollable, the event still bubbles normally.
	if !rootCalled {
		t.Error("expected root listener to be called when no Scrollable in chain")
	}
}

// BenchmarkDispatcher_3Phase_DepthN measures the cost of dispatching a
// bubbling event through a linear ancestor chain of depth N.
func BenchmarkDispatcher_3Phase_DepthN(b *testing.B) {
	const depth = 32
	path := make([]event.EventTarget, depth)
	for i := range path {
		path[i] = event.NewTarget()
	}

	d := internaldom.NewDispatcher()
	path[0].AddEventListener(event.EventClick, func(_ event.Event) {}, event.Capture())
	path[0].AddEventListener(event.EventClick, func(_ event.Event) {})
	path[depth-1].AddEventListener(event.EventClick, func(_ event.Event) {})

	for b.Loop() {
		e := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
		d.Dispatch(e, path)
	}
}
