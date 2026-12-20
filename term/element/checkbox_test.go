package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/element"
)

func TestCheckbox_Toggle(t *testing.T) {
	cb := element.Checkbox(false)
	if cb.Checked() {
		t.Error("expected unchecked by default")
	}

	root := internaldom.UARoot(cb)
	if root == nil {
		t.Fatal("expected UA root")
	}
	if root.TextContent() != "[ ]" {
		t.Errorf("expected [ ], got %q", root.TextContent())
	}

	changed := false
	cb.OnEvent(event.EventChange, func(e event.Event) {
		changed = true
	})

	path := []event.EventTarget{cb}

	// Click
	click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, path)

	if !cb.Checked() {
		t.Error("expected checked after click")
	}
	if root.TextContent() != "[X]" {
		t.Errorf("expected [X], got %q", root.TextContent())
	}
	if !changed {
		t.Error("expected EventChange after click")
	}

	changed = false
	// Space key
	kd := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: ' ', Text: " "})
	internaldom.Dispatch(nil, kd, path)

	if cb.Checked() {
		t.Error("expected unchecked after space")
	}
	if root.TextContent() != "[ ]" {
		t.Errorf("expected [ ], got %q", root.TextContent())
	}
}

func TestCheckbox_SetChecked(t *testing.T) {
	cb := element.Checkbox(false)
	cb.SetChecked(true)
	if !cb.Checked() {
		t.Error("expected checked")
	}
	root := internaldom.UARoot(cb)
	if root.TextContent() != "[X]" {
		t.Errorf("expected [X], got %q", root.TextContent())
	}
}

func TestCheckbox_SetGlyphs(t *testing.T) {
	cb := element.Checkbox(false)
	cb.SetGlyphs("N", "Y")
	root := internaldom.UARoot(cb)
	if root.TextContent() != "N" {
		t.Errorf("expected N, got %q", root.TextContent())
	}
	cb.SetChecked(true)
	if root.TextContent() != "Y" {
		t.Errorf("expected Y, got %q", root.TextContent())
	}
}

func TestCheckbox_UserToggleFiresInputBeforeChange(t *testing.T) {
	cb := element.Checkbox(false)
	var order []event.EventType
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		cb.AddEventListener(typ, func(e event.Event) { order = append(order, e.Type()) })
	}
	var input *event.InputEvent
	cb.AddEventListener(event.EventInput, func(e event.Event) { input = e.(*event.InputEvent) })

	click := event.NewMouseEvent(event.EventClick, geom.Point{}, event.ButtonLeft, 0)
	internaldom.Dispatch(nil, click, []event.EventTarget{cb})

	want := []event.EventType{event.EventInput, event.EventChange}
	if len(order) != 2 || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("events = %v, want %v", order, want)
	}
	if input.Cancelable() || !input.Bubbles() || !input.Composed() || !input.IsTrusted() ||
		input.Value != "true" {
		t.Errorf("input event = %+v", input)
	}

	order = nil
	cb.SetChecked(false)
	if len(order) != 1 || order[0] != event.EventChange {
		t.Errorf("SetChecked events = %v, want only change", order)
	}
}
