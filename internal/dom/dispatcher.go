package dom

import (
	"context"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
)

// Dispatcher routes events on one loop. Nested calls reserve disjoint regions
// of the path, retargeting and registration buffers until listeners return.
type Dispatcher struct {
	Host      dom.Host
	Scope     callbackScope
	Context   context.Context
	paths     []dom.EventTarget
	targets   []dom.EventTarget
	listeners []*registration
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
func DispatchEvent(target dom.Node, e dom.Event) {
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

func (d *Dispatcher) dispatchFrom(target dom.Node, e dom.Event) {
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
func AppendEventPath(path []dom.EventTarget, target dom.Node) []dom.EventTarget {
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

// Dispatch routes e along a root-to-target path on the owning loop.
func (d *Dispatcher) Dispatch(e dom.Event, path []dom.EventTarget) {
	d.dispatch(e, path, d.Host)
}

// DispatchLocal delivers only to target, without visiting the document's host.
func (d *Dispatcher) DispatchLocal(e dom.Event, target dom.EventTarget) {
	d.dispatch(e, []dom.EventTarget{target}, nil)
}

func (d *Dispatcher) dispatch(e dom.Event, path []dom.EventTarget, host dom.Host) {
	ev, ok := e.(dispatchable)
	if !ok || len(path) == 0 {
		return
	}

	propagate(d, ev, path, route[ordinary]{host: host})
	base := ev.eventBase()
	action := base.pending
	base.pending = nil
	if action != nil && !e.DefaultPrevented() {
		action()
	}
	if !e.DefaultPrevented() {
		if handler, ok := path[len(path)-1].(dom.DefaultActionHandler); ok {
			handler.HandleDefaultAction(e)
		}
	}
}

type steps interface{ Step(int) bool }

type ordinary struct{}

func (ordinary) Step(int) bool { return false }

type route[S steps] struct {
	host dom.Host
	hook S
}

// DispatchSteps invokes hook after target delivery and before each bubbling
// ancestor. A true result replaces that ancestor's listeners.
func DispatchSteps[S steps](d *Dispatcher, e dom.Event, path []dom.EventTarget, hook S) {
	if ev, ok := e.(dispatchable); ok && len(path) != 0 {
		propagate(d, ev, path, route[S]{host: d.Host, hook: hook})
	}
}

func propagate[S steps](d *Dispatcher, e dispatchable, path []dom.EventTarget, r route[S]) {
	start := len(d.targets)
	targets := d.retarget(path)
	defer func() {
		clear(d.targets[start:])
		d.targets = d.targets[:start]
	}()

	last := len(path) - 1
	base := e.eventBase()
	base.ctx = d.Context
	if _, documentRoot := path[0].(*Document); !documentRoot {
		r.host = nil
	}

	base.phase = dom.PhaseCapture
	if r.host != nil {
		base.target, base.currentTarget = targets[0], r.host
		d.invoke(e, base)
	}
	for i, node := range path[:last] {
		if base.propagationStop {
			return
		}
		base.target, base.currentTarget = targets[i], node
		d.invoke(e, base)
	}
	if base.propagationStop {
		return
	}

	base.phase = dom.PhaseTarget
	base.target, base.currentTarget = path[last], path[last]
	d.invoke(e, base)
	r.hook.Step(last)
	if base.propagationStop || !base.init.Bubbles {
		return
	}

	base.phase = dom.PhaseBubble
	for i := last - 1; i >= 0; i-- {
		if base.propagationStop {
			return
		}
		base.target, base.currentTarget = targets[i], path[i]
		if !r.hook.Step(i) {
			d.invoke(e, base)
		}
	}
	if r.host != nil && !base.propagationStop {
		base.target, base.currentTarget = targets[0], r.host
		d.invoke(e, base)
	}
}

func (d *Dispatcher) invoke(e dom.Event, base *BaseEvent) {
	target := base.currentTarget
	if base.init.Interaction && isDisabled(target) {
		return
	}
	storage := storageOf(target)
	if storage == nil {
		return
	}

	start := len(d.listeners)
	d.listeners = append(d.listeners, storage.listeners[base.typ]...)
	if start == len(d.listeners) {
		return
	}
	defer func() {
		clear(d.listeners[start:])
		d.listeners = d.listeners[:start]
	}()

	snapshot := d.listeners[start:]
	if base.phase != dom.PhaseBubble {
		d.invokeGroup(e, base, snapshot, dom.PhaseCapture)
	}
	if base.phase == dom.PhaseBubble || (base.phase == dom.PhaseTarget && !base.propagationStop) {
		d.invokeGroup(e, base, snapshot, dom.PhaseBubble)
	}
}

func (d *Dispatcher) invokeGroup(
	e dom.Event,
	base *BaseEvent,
	snapshot []*registration,
	phase dom.EventPhase,
) {
	for _, reg := range snapshot {
		if reg.options.Capture != (phase == dom.PhaseCapture) || reg.cancelled.Load() {
			continue
		}
		if reg.options.Once {
			reg.Cancel()
		}

		d.invokeListener(e, base, reg)
		if e.PropagationStopped() {
			return
		}
	}
}

func (d *Dispatcher) invokeListener(e dom.Event, base *BaseEvent, reg *registration) {
	previous := base.passive
	base.passive = reg.options.Passive
	defer func() { base.passive = previous }()

	if d.Scope != nil {
		d.Scope.AssertInTask()
		d.Scope.InvokeListener(reg.listener, e)
	} else {
		reg.listener(e)
	}
}

func (d *Dispatcher) retarget(path []dom.EventTarget) []dom.EventTarget {
	start := len(d.targets)
	d.targets = slices.Grow(d.targets, len(path))[:start+len(path)]
	targets := d.targets[start:]
	current := path[len(path)-1]
	for i := len(path) - 1; i > 0; i-- {
		targets[i] = current
		parent := path[i-1]
		if path[i].EventTarget() == parent {
			current = parent
			if outer := parent.EventTarget(); outer != nil {
				current = outer
			}
		}
	}
	targets[0] = current

	return targets
}

func isDisabled(target dom.EventTarget) bool {
	if visible, ok := target.EventTarget().(dom.DisabledState); ok && visible.IsDisabled() {
		return true
	}
	disabled, ok := target.(dom.DisabledState)

	return ok && disabled.IsDisabled()
}
