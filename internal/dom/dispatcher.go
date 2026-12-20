package dom

import (
	"context"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
)

// DispatchState borrows one loop's buffers, callback scope and task context
// for a synchronous dispatch. Its zero value selects detached dispatch.
type DispatchState struct {
	*DispatchScratch
	Scope   CallbackScope
	Context context.Context
	trusted bool
}

// DispatchScratch holds reusable path and listener buffers for one loop.
// Nested dispatches reserve disjoint suffixes until their listeners return.
type DispatchScratch struct {
	entries   []dispatchEntry
	listeners listenerGroup
}

type dispatchEntry struct {
	current dom.EventTarget
	visible dom.EventTarget
	storage *Target
	node    *BaseNode
}

var detachedBuffers struct {
	sync.Mutex
	free []*DispatchScratch
}

// Fire fires a trusted event through the target's logical ancestry. It returns
// false if the event is already in flight or its default was prevented.
func Fire(target dom.Node, e dom.Event) bool {
	return dispatchNode(target, e, true)
}

func dispatchNode(target dom.Node, e dom.Event, trusted bool) bool {
	if e.Phase() != dom.PhaseNone {
		return false
	}
	d, host := dispatchInputs(target.OwnerDocument())
	d.trusted = trusted
	if d.DispatchScratch == nil {
		d.DispatchScratch = acquireDetached()
		defer releaseDetached(d.DispatchScratch)
	}
	d.dispatchFrom(target, e, host)

	return !e.DefaultPrevented()
}

func acquireDetached() *DispatchScratch {
	pool := &detachedBuffers
	pool.Lock()
	defer pool.Unlock()

	if len(pool.free) == 0 {
		return new(DispatchScratch)
	}

	last := len(pool.free) - 1
	d := pool.free[last]
	pool.free[last] = nil
	pool.free = pool.free[:last]

	return d
}

func releaseDetached(d *DispatchScratch) {
	const retainedBuffers = 8
	pool := &detachedBuffers
	pool.Lock()
	if len(pool.free) < retainedBuffers {
		pool.free = append(pool.free, d)
	}
	pool.Unlock()
}

func (d *DispatchState) dispatchFrom(target dom.Node, e dom.Event, host dom.Host) {
	start := len(d.entries)
	defer d.releaseEntries(start)

	for target != nil {
		node := asBase(target)
		d.appendEntry(target, node)
		target = eventParent(target, node)
	}

	d.dispatchIfValid(e, d.entries[start:], host)
}

func (d *DispatchState) appendEntry(current dom.EventTarget, node *BaseNode) {
	var storage *Target
	if node != nil {
		storage = &node.Target
	} else {
		storage = storageOf(current)
	}

	d.entries = append(d.entries, dispatchEntry{current: current, storage: storage, node: node})
}

func (d *DispatchState) resolve(path []dom.EventTarget) []dispatchEntry {
	start := len(d.entries)
	for _, current := range slices.Backward(path) {
		d.appendEntry(current, asBase(current))
	}

	return d.entries[start:]
}

func (d *DispatchState) releaseEntries(start int) {
	clear(d.entries[start:])
	d.entries = d.entries[:start]
}

// AppendEventPath appends the root-to-target nodes on the owning loop.
// Overlays continue at the anchor instead of a layout parent.
func AppendEventPath(path []dom.EventTarget, target dom.Node) []dom.EventTarget {
	start := len(path)
	for node := target; node != nil; node = eventParent(node, asBase(node)) {
		path = append(path, node)
	}
	slices.Reverse(path[start:])

	return path
}

func eventParent(node dom.Node, base *BaseNode) dom.Node {
	if base != nil {
		base.assertInTask()
		if base.parent != nil {
			return base.parent
		}
		if base.inUASubtree {
			return base.outer
		}
		node = base.self
	} else if parent := node.Parent(); parent != nil {
		return parent
	}

	if overlay, ok := node.(dom.AnchoredOverlay); ok {
		if anchor := overlay.Anchor(); anchor != nil {
			return anchor
		}
	}
	if base != nil {
		if base.connected && base.kind != dom.KindDocument {
			return base.ownerDocument
		}
	} else if node.IsConnected() && node.Kind() != dom.KindDocument {
		return node.OwnerDocument()
	}

	return nil
}

func dispatchInputs(doc dom.Document) (DispatchState, dom.Host) {
	if r := runtimeFor(doc); r != nil {
		return r.DispatchState(), r.Host()
	}

	return DispatchState{}, nil
}

// Dispatch routes e along a root-to-target path on the owning loop.
func Dispatch(doc dom.Document, e dom.Event, path []dom.EventTarget) {
	d, host := dispatchInputs(doc)
	d.trusted = true
	d.dispatchPath(host, e, path)
}

// FireLocal fires a trusted event at its owner without visiting ancestors.
func FireLocal(d DispatchState, e dom.Event, target dom.EventTarget) bool {
	d.trusted = true

	return DispatchLocal(d, e, target)
}

// DispatchLocal delivers only to target, without visiting the document's host.
func DispatchLocal(d DispatchState, e dom.Event, target dom.EventTarget) bool {
	if e.Phase() != dom.PhaseNone {
		return false
	}
	d.dispatchPath(nil, e, []dom.EventTarget{target})

	return !e.DefaultPrevented()
}

func (d DispatchState) dispatchPath(host dom.Host, e dom.Event, path []dom.EventTarget) {
	if d.DispatchScratch == nil {
		d.DispatchScratch = acquireDetached()
		defer releaseDetached(d.DispatchScratch)
	}
	defer d.releaseEntries(len(d.entries))
	d.dispatchIfValid(e, d.resolve(path), host)
}

func (d *DispatchState) dispatchIfValid(e dom.Event, path []dispatchEntry, host dom.Host) {
	if ev, ok := e.(dispatchable); ok && len(path) != 0 && !ev.eventBase().dispatching {
		d.dispatch(ev, path, host)
	}
}

func (d *DispatchState) dispatch(e dispatchable, path []dispatchEntry, host dom.Host) {
	base := e.eventBase()
	var activationTarget *Target
	if base.typ == "click" {
		activationTarget = firstActivation(path, base.Composed())
	}

	propagate(d, e, path, route[ordinary]{host: host})
	action := base.pending
	base.pending = nil
	if e.DefaultPrevented() {
		return
	}

	if action != nil {
		action()
	}
	if activationTarget != nil && activationTarget.activation != nil {
		activationTarget.activation(e)
	}
	if target := path[0].storage; target != nil && target.defaultAction != nil {
		target.defaultAction(e)
	}
}

func firstActivation(path []dispatchEntry, composed bool) *Target {
	for _, entry := range path {
		n := entry.node
		if n == nil {
			continue
		}
		if n.kind == dom.KindElement {
			storage := entry.storage
			if storage != nil && storage.activation != nil && !isDisabled(entry.current, n) {
				return storage
			}
		}
		if !composed && n.inUASubtree && n.parent == nil {
			break
		}
	}

	return nil
}

// VisibleTarget replaces private UA nodes with their public host and leaves
// non-node targets unchanged.
func VisibleTarget(target dom.EventTarget) dom.EventTarget {
	if n, ok := target.(dom.Node); ok {
		return Outer(n)
	}

	return target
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
func DispatchSteps[S steps](doc dom.Document, e dom.Event, path []dom.EventTarget, hook S) {
	if ev, ok := e.(dispatchable); ok && len(path) != 0 {
		d, host := dispatchInputs(doc)
		d.trusted = true
		if d.DispatchScratch == nil {
			d.DispatchScratch = acquireDetached()
			defer releaseDetached(d.DispatchScratch)
		}
		defer d.releaseEntries(len(d.entries))
		propagate(&d, ev, d.resolve(path), route[S]{host: host, hook: hook})
	}
}

func propagate[S steps](d *DispatchState, e dispatchable, path []dispatchEntry, r route[S]) {
	base := e.eventBase()
	if base.dispatching {
		return
	}
	base.dispatching = true
	base.trusted = d.trusted
	defer base.finish()

	if !base.Composed() {
		for i, entry := range path {
			if entry.node != nil && entry.node.inUASubtree && entry.node.parent == nil {
				path = path[:i+1]

				break
			}
		}
	}
	retarget(path)
	last := len(path) - 1
	base.path = path
	base.ctx = d.Context
	base.phase = dom.PhaseCapture

	var host *Target
	if _, documentRoot := path[last].current.(*Document); documentRoot && r.host != nil {
		base.host = r.host
		host = storageOf(r.host)
		base.target, base.currentTarget = path[last].visible, r.host
		d.invoke(e, base, host, nil)
	} else {
		r.host = nil
	}
	for i := last; i > 0; i-- {
		if base.propagationStop {
			return
		}
		entry := &path[i]
		base.target, base.currentTarget = entry.visible, entry.current
		d.invoke(e, base, entry.storage, entry.node)
	}
	if base.propagationStop {
		return
	}

	base.phase = dom.PhaseTarget
	base.target, base.currentTarget = path[0].current, path[0].current
	d.invoke(e, base, path[0].storage, path[0].node)
	r.hook.Step(last)
	if base.propagationStop || !base.Bubbles() {
		return
	}

	base.phase = dom.PhaseBubble
	for i := 1; i <= last; i++ {
		if base.propagationStop {
			return
		}
		entry := &path[i]
		base.target, base.currentTarget = entry.visible, entry.current
		if !r.hook.Step(last - i) {
			d.invoke(e, base, entry.storage, entry.node)
		}
	}
	if r.host != nil && !base.propagationStop {
		base.target, base.currentTarget = path[last].visible, r.host
		d.invoke(e, base, host, nil)
	}
}

func (d *DispatchState) invoke(e dom.Event, base *BaseEvent, storage *Target, node *BaseNode) {
	if storage == nil || storage.listeners == nil {
		return
	}
	if base.init.Interaction && isDisabled(base.currentTarget, node) {
		return
	}

	start := len(d.listeners)
	d.listeners = append(d.listeners, storage.listeners[base.typ]...)
	if len(d.listeners) == start {
		return
	}
	defer func() {
		clear(d.listeners[start:])
		d.listeners = d.listeners[:start]
	}()

	group := d.listeners[start:]
	if base.phase != dom.PhaseBubble {
		group.deliver(e, base, d.Scope, true)
	}
	if base.phase != dom.PhaseCapture {
		group.deliver(e, base, d.Scope, false)
	}
}

func retarget(path []dispatchEntry) {
	visible := path[0].current
	path[0].visible = visible
	for i := 1; i < len(path); i++ {
		child := path[i-1].node
		if child != nil && child.inUASubtree && child.outer == path[i].current {
			visible = path[i].current
		}
		path[i].visible = visible
	}
}

func isDisabled(target dom.EventTarget, node *BaseNode) bool {
	if node != nil && node.inUASubtree {
		if visible, ok := node.outer.(dom.DisabledState); ok && visible.IsDisabled() {
			return true
		}
	}
	disabled, ok := target.(dom.DisabledState)

	return ok && disabled.IsDisabled()
}
