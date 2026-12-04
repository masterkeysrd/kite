package vdom

import (
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/desktop/element"
)

const eventPressSubKey event.EventType = "__kitex_button_press"

type binding struct {
	handler atomic.Pointer[event.Listener]
	cancel  event.Subscription
}

var registry = struct {
	sync.Mutex
	nodes map[dom.Node]map[event.EventType]*binding
}{nodes: make(map[dom.Node]map[event.EventType]*binding)}

func bind(node dom.Node, key, typ event.EventType, handler event.Listener) {
	registry.Lock()
	defer registry.Unlock()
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
		bindings = make(map[event.EventType]*binding)
		registry.nodes[node] = bindings
	}
	current = new(binding)
	current.handler.Store(&handler)
	current.cancel = node.AddEventListener(typ, func(ev event.Event) {
		fn := current.handler.Load()
		(*fn)(ev)
	})
	bindings[key] = current
}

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
	for child := range node.ChildNodes() {
		ClearAllSubscriptions(child)
	}
}

func listen[T event.Event](el element.Element, typ event.EventType, fn func(T)) {
	if fn == nil {
		bind(el, typ, typ, nil)
		return
	}
	bind(el, typ, typ, func(ev event.Event) {
		if typed, ok := ev.(T); ok {
			fn(typed)
		}
	})
}

func listenPress(el element.Element, fn func()) {
	if fn == nil {
		bind(el, eventPressSubKey, event.EventClick, nil)
		return
	}
	bind(el, eventPressSubKey, event.EventClick, func(event.Event) {
		fn()
	})
}
