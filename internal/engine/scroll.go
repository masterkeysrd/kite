package engine

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

var _ event.Scrollable = (*defaultScroller)(nil)

// DispatchWheel offers each scrollable ancestor the event during propagation.
func DispatchWheel(
	d dom.Document,
	ev *event.WheelEvent,
	path []event.EventTarget,
	scrollables []event.Scrollable,
) {
	internaldom.DispatchSteps(d, ev, path, wheelRoute{wheel: ev, scrollables: scrollables})
}

type wheelRoute struct {
	wheel       *event.WheelEvent
	scrollables []event.Scrollable
}

func (w wheelRoute) Step(i int) bool {
	if i >= len(w.scrollables) || w.scrollables[i] == nil {
		return false
	}
	w.scrollables[i].OnWheel(w.wheel)

	return true
}

// defaultScroller is the framework's internal WheelEvent handler for elements
// that indicate scroll containerness via their computed style.
type defaultScroller struct {
	host dom.Element
}

// OnWheel implements event.Scrollable.
func (s *defaultScroller) OnWheel(e *event.WheelEvent) {
	layout := internaldom.GeometryFor(s.host.OwnerDocument())
	if layout == nil {
		s.host.ScrollBy(e.DeltaX, e.DeltaY)
		e.StopPropagation()

		return
	}

	maxSX, maxSY := layout.MaxScroll(s.host)
	oldX, oldY := s.host.Scroll()
	oldX = max(0, min(oldX, maxSX))
	oldY = max(0, min(oldY, maxSY))

	targetX := oldX + e.DeltaX
	targetY := oldY + e.DeltaY

	newX := max(0, min(targetX, maxSX))
	newY := max(0, min(targetY, maxSY))

	if newX != oldX || newY != oldY {
		s.host.ScrollTo(newX, newY)
		e.StopPropagation()
	}
}

// DefaultScroller returns a new Scrollable implementation for the given host.
func DefaultScroller(host dom.Element) event.Scrollable {
	return &defaultScroller{host: host}
}
