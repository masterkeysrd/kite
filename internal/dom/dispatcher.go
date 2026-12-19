package dom

import (
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/event/interest"
)

// Dispatcher routes events on one document loop. Nested calls reserve disjoint
// regions of the path and retargeting buffers until their listeners return.
type Dispatcher struct {
	// Host is the document's event parent, fixed before the loop starts.
	Host dom.Host
	// Scope belongs to the loop, including loops without a document.
	Scope     callbackScope
	paths     []event.EventTarget
	targets   []event.EventTarget
	listeners []*interest.Registration[event.Listener]
}

var detachedDispatchers struct {
	sync.Mutex
	free []*Dispatcher
}

// NewDispatcher creates a dispatcher for one loop.
func NewDispatcher() *Dispatcher { return &Dispatcher{} }

// DispatcherFor returns the owning dispatcher or an independent one for an orphan.
func DispatcherFor(doc dom.Document) *Dispatcher {
	if d := dispatcherOf(doc); d != nil {
		return d
	}

	return NewDispatcher()
}

// DispatchEvent routes e through the logical ancestry of target on its owning loop.
func DispatchEvent(target dom.Node, e event.Event) {
	doc := target.OwnerDocument()
	if d := dispatcherOf(doc); d != nil {
		d.dispatchFrom(target, e)

		return
	}

	d := acquireDetached()
	defer releaseDetached(d)
	if doc != nil {
		d.Host = doc.Host()
	}
	d.dispatchFrom(target, e)
}

func acquireDetached() *Dispatcher {
	pool := &detachedDispatchers
	pool.Lock()
	defer pool.Unlock()

	if len(pool.free) == 0 {
		return NewDispatcher()
	}

	last := len(pool.free) - 1
	d := pool.free[last]
	pool.free[last] = nil
	pool.free = pool.free[:last]

	return d
}

func releaseDetached(d *Dispatcher) {
	const retainedDispatchers = 8
	d.Host = nil
	pool := &detachedDispatchers
	pool.Lock()
	if len(pool.free) < retainedDispatchers {
		pool.free = append(pool.free, d)
	}
	pool.Unlock()
}

func (d *Dispatcher) dispatchFrom(target dom.Node, e event.Event) {
	start := len(d.paths)
	d.paths = AppendEventPath(d.paths, target)
	defer func() {
		clear(d.paths[start:])
		d.paths = d.paths[:start]
	}()

	d.Dispatch(e, d.paths[start:])
}

// AppendEventPath appends the root-to-target nodes on the owning loop.
// Overlays continue at the anchor instead of a layout parent.
func AppendEventPath(path []event.EventTarget, target dom.Node) []event.EventTarget {
	start := len(path)
	for node := target; node != nil; node = eventParent(node) {
		path = append(path, node)
	}
	slices.Reverse(path[start:])

	return path
}

func eventParent(node dom.Node) dom.Node {
	if parent := node.Parent(); parent != nil {
		return parent
	}
	if IsUANode(node) {
		return Outer(node)
	}
	if overlay, ok := Outer(node).(dom.AnchoredOverlay); ok {
		if anchor := overlay.Anchor(); anchor != nil {
			return anchor
		}
	}
	if node.IsConnected() && node.Kind() != dom.KindDocument {
		return node.OwnerDocument()
	}

	return nil
}

// Dispatch routes e along a root-to-target path on the document loop.
func (d *Dispatcher) Dispatch(e event.Event, path []event.EventTarget) {
	ie, ok := e.(event.InternalEvent)
	if !ok || len(path) == 0 {
		return
	}

	d.propagate(ie, path, nil)
	if mouse, ok := e.(*event.MouseEvent); ok && mouse.Type() == event.EventContextMenu {
		if open := interest.TakeMenu(mouse); open != nil && !e.DefaultPrevented() {
			open()
		}
	}
	if !e.DefaultPrevented() {
		if handler, ok := path[len(path)-1].(event.DefaultActionHandler); ok {
			handler.HandleDefaultAction(e)
		}
	}
}

// DispatchWheel routes a wheel event along a root-to-target path on the owning
// loop. Scrollable ancestors handle bubbling until one consumes the event.
func (d *Dispatcher) DispatchWheel(
	e *event.WheelEvent,
	path []event.EventTarget,
	scrollables []event.Scrollable,
) {
	if len(path) != 0 {
		d.propagate(e, path, &wheelRoute{wheel: e, scrollables: scrollables})
	}
}

type wheelRoute struct {
	wheel       *event.WheelEvent
	scrollables []event.Scrollable
}

func (w *wheelRoute) scroll(i int) bool {
	if w == nil || i >= len(w.scrollables) || w.scrollables[i] == nil {
		return false
	}
	w.scrollables[i].OnWheel(w.wheel)

	return true
}

func (d *Dispatcher) propagate(e event.InternalEvent, path []event.EventTarget, wheel *wheelRoute) {
	start := len(d.targets)
	targets := d.retarget(path)
	defer func() {
		clear(d.targets[start:])
		d.targets = d.targets[:start]
	}()

	last := len(path) - 1
	host := d.Host
	_, documentRoot := path[0].(*Document)
	if !documentRoot || e.Type() == event.EventLoad {
		host = nil
	}

	e.SetPhase(event.PhaseCapture)
	if host != nil {
		e.SetTarget(targets[0])
		e.SetCurrentTarget(host)
		d.invoke(host, e, event.PhaseCapture)
	}
	for i, node := range path[:last] {
		if e.PropagationStopped() {
			return
		}
		e.SetTarget(targets[i])
		e.SetCurrentTarget(node)
		d.invoke(node, e, event.PhaseCapture)
	}
	if e.PropagationStopped() {
		return
	}

	e.SetPhase(event.PhaseTarget)
	e.SetTarget(path[last])
	e.SetCurrentTarget(path[last])
	d.invoke(path[last], e, event.PhaseTarget)
	wheel.scroll(last)
	if e.PropagationStopped() || (wheel == nil && !e.Bubbles()) {
		return
	}

	e.SetPhase(event.PhaseBubble)
	for i := last - 1; i >= 0; i-- {
		if e.PropagationStopped() {
			return
		}
		e.SetTarget(targets[i])
		e.SetCurrentTarget(path[i])
		if !wheel.scroll(i) {
			d.invoke(path[i], e, event.PhaseBubble)
		}
	}
	if host != nil && !e.PropagationStopped() {
		e.SetTarget(targets[0])
		e.SetCurrentTarget(host)
		d.invoke(host, e, event.PhaseBubble)
	}
}

func (d *Dispatcher) invoke(target event.EventTarget, e event.Event, phase event.EventPhase) {
	typ := e.Type()
	if isInteractionEvent(typ) && isDisabled(target) {
		return
	}

	start := len(d.listeners)
	d.listeners = interest.Append(d.listeners, target.ListenerSnapshot(typ))
	if start == len(d.listeners) {
		return
	}
	defer func() {
		clear(d.listeners[start:])
		d.listeners = d.listeners[:start]
	}()

	snapshot := d.listeners[start:]
	if phase != event.PhaseBubble {
		d.invokeGroup(target, e, snapshot, event.PhaseCapture)
	}
	if phase == event.PhaseBubble || (phase == event.PhaseTarget && !e.PropagationStopped()) {
		d.invokeGroup(target, e, snapshot, event.PhaseBubble)
	}
}

func (d *Dispatcher) invokeGroup(
	target event.EventTarget,
	e event.Event,
	snapshot []*interest.Registration[event.Listener],
	phase event.EventPhase,
) {
	for _, reg := range snapshot {
		if reg.Capture != (phase == event.PhaseCapture) || reg.Cancelled.Load() {
			continue
		}
		if reg.Once {
			target.RemoveRegistration(reg.ID)
		}
		if d.Scope != nil {
			d.Scope.AssertInTask()
			d.Scope.InvokeListener(reg.Listener, e)
		} else {
			reg.Listener(e)
		}
		if e.PropagationStopped() {
			return
		}
	}
}

func (d *Dispatcher) retarget(path []event.EventTarget) []event.EventTarget {
	start := len(d.targets)
	d.targets = slices.Grow(d.targets, len(path))[:start+len(path)]
	targets := d.targets[start:]
	current := path[len(path)-1]
	for i := len(path) - 1; i > 0; i-- {
		targets[i] = current
		parent := path[i-1]
		visible := path[i].EventTarget()
		overlay, anchored := visible.(dom.AnchoredOverlay)
		if visible == parent || (anchored && overlay.Anchor() == parent) {
			current = parent
			if outer := parent.EventTarget(); outer != nil {
				current = outer
			}
		}
	}
	targets[0] = current

	return targets
}

func isDisabled(target event.EventTarget) bool {
	if visible, ok := target.EventTarget().(dom.DisabledState); ok && visible.IsDisabled() {
		return true
	}
	disabled, ok := target.(dom.DisabledState)

	return ok && disabled.IsDisabled()
}

func isInteractionEvent(typ event.EventType) bool {
	switch typ {
	case event.EventClick,
		event.EventMouseDown,
		event.EventMouseUp,
		event.EventMouseMove,
		event.EventDrag,
		event.EventWheel,
		event.EventKeyDown,
		event.EventKeyUp,
		event.EventDblClick,
		event.EventAuxClick,
		event.EventContextMenu:
		return true
	default:
		return false
	}
}
