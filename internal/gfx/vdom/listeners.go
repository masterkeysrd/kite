package vdom

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/vdom"
)

func listen[T event.Event](el element.Element, typ event.EventType, fn func(T)) {
	vdom.Listen(el, typ, vdom.Bubble, fn)
}

func listenPress(el element.Element, fn func()) {
	var handler event.Listener
	if fn != nil {
		handler = func(event.Event) { fn() }
	}
	vdom.Bind(el, event.EventClick, vdom.Press, handler)
}
