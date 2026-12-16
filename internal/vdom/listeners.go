package vdom

import (
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// Slot distinguishes independent handlers for the same event.
type Slot uint8

const (
	// Bubble selects the normal event prop.
	Bubble Slot = iota
	// Capture selects its capture counterpart.
	Capture
	// Press keeps button activation independent of OnClick.
	Press
)

// listenerKey identifies a prop, not just the event it listens for.
type listenerKey struct {
	typ  event.EventType
	slot Slot
}

// binding keeps listener order stable when a render replaces a closure.
type binding struct {
	handler atomic.Pointer[event.Listener]
	cancel  event.Subscription
}

var registry = struct {
	sync.Mutex
	nodes map[dom.Node]map[listenerKey]*binding
}{nodes: make(map[dom.Node]map[listenerKey]*binding)}

// Bind updates one event prop on the document loop. A nil handler removes it.
func Bind(node dom.Node, typ event.EventType, slot Slot, handler event.Listener) {
	registry.Lock()
	defer registry.Unlock()
	key := listenerKey{typ, slot}
	bindings := registry.nodes[node]
	current := bindings[key]
	if handler == nil {
		if current != nil {
			current.cancel.Cancel()
			delete(bindings, key)
			if len(bindings) == 0 {
				delete(registry.nodes, node)
			}
		}
		return
	}
	if current != nil {
		current.handler.Store(&handler)
		return
	}
	if bindings == nil {
		bindings = make(map[listenerKey]*binding)
		registry.nodes[node] = bindings
	}
	current = new(binding)
	current.handler.Store(&handler)
	invoke := func(ev event.Event) { (*current.handler.Load())(ev) }
	if slot == Capture {
		current.cancel = node.AddEventListener(typ, invoke, event.Capture())
	} else {
		current.cancel = node.AddEventListener(typ, invoke)
	}
	bindings[key] = current
}

// Listen binds a typed event prop on the document loop.
func Listen[E event.Event](node dom.Node, typ event.EventType, slot Slot, fn func(E)) {
	if fn == nil {
		Bind(node, typ, slot, nil)
		return
	}
	Bind(node, typ, slot, func(ev event.Event) {
		if typed, ok := ev.(E); ok {
			fn(typed)
		}
	})
}

// ClearAllSubscriptions releases a detached subtree's props on the document loop.
func ClearAllSubscriptions(node dom.Node) {
	if node == nil {
		return
	}
	registry.Lock()
	for _, b := range registry.nodes[node] {
		b.cancel.Cancel()
	}
	delete(registry.nodes, node)
	registry.Unlock()
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		ClearAllSubscriptions(child)
	}
}

// HasSubscriptions reports whether a node has any live prop handlers.
func HasSubscriptions(node dom.Node) bool {
	registry.Lock()
	defer registry.Unlock()
	return len(registry.nodes[node]) != 0
}
