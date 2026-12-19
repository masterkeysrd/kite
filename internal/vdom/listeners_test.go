package vdom_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/vdom"
)

func TestListenerSlots(t *testing.T) {
	for _, tt := range []struct {
		name string
		slot vdom.Slot
		want string
	}{
		{"capture", vdom.Capture, "bp"},
		{"bubble", vdom.Bubble, "cp"},
		{"press", vdom.Press, "cb"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := internaldom.NewDocument()
			parent := doc.Body()
			child := doc.CreateElement("button", nil)
			parent.AppendChild(child)
			t.Cleanup(func() { vdom.ClearAllSubscriptions(parent) })
			var got string
			bind := func(slot vdom.Slot, label string) {
				vdom.Bind(parent, event.EventClick, slot, func(event.Event) { got += label })
			}
			bind(vdom.Capture, "c")
			bind(vdom.Bubble, "stale")
			bind(vdom.Press, "p")
			bind(vdom.Bubble, "b")
			vdom.Bind(parent, event.EventClick, tt.slot, nil)
			ev := event.New(event.EventClick, event.Init{Bubbles: true})
			internaldom.NewDispatcher().Dispatch(ev, []event.EventTarget{parent, child})
			if got != tt.want {
				t.Errorf("remaining handlers = %q, want %q", got, tt.want)
			}
		})
	}
}
