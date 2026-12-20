package element

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
)

func recordInputChange(target event.EventTarget) *[]event.EventType {
	var order []event.EventType
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		target.AddEventListener(typ, func(e event.Event) { order = append(order, e.Type()) })
	}

	return &order
}

func TestCheckboxUserToggleFiresInputBeforeChange(t *testing.T) {
	c := Checkbox(false)
	order := recordInputChange(c)
	var input *event.InputEvent
	c.AddEventListener(event.EventInput, func(e event.Event) { input = e.(*event.InputEvent) })

	c.toggle()

	want := []event.EventType{event.EventInput, event.EventChange}
	if !slices.Equal(*order, want) {
		t.Fatalf("events = %v, want %v", *order, want)
	}
	if input.Cancelable() || !input.Bubbles() || !input.Composed() || !input.IsTrusted() ||
		input.Value != "true" {
		t.Errorf("input event = %+v", input)
	}

	*order = nil
	c.SetChecked(false)
	if !slices.Equal(*order, []event.EventType{event.EventChange}) {
		t.Errorf("SetChecked events = %v, want only change", *order)
	}
}

func TestRadioGroupUserSelectionFiresInputBeforeChange(t *testing.T) {
	g := RadioGroup(Radio("1"), Radio("2"))
	order := recordInputChange(g)

	g.selectFromUser("2")

	want := []event.EventType{event.EventInput, event.EventChange}
	if !slices.Equal(*order, want) {
		t.Fatalf("events = %v, want %v", *order, want)
	}
	if g.Value() != "2" {
		t.Errorf("value = %q, want 2", g.Value())
	}

	*order = nil
	g.SetValue("1")
	if !slices.Equal(*order, []event.EventType{event.EventChange}) {
		t.Errorf("SetValue events = %v, want only change", *order)
	}
}
