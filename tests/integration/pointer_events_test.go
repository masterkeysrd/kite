package integration_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
)

// pointerPorts lists the drag coordinates that select "Hello " on each port.
var pointerPorts = []struct {
	port       string
	start, end int
}{
	{port: "term", start: 0, end: 6},
	{port: "gfx", start: 5, end: 40},
}

// recordPointerTypes returns a pointer to the types of the pointer, mouse and
// click events the document receives, in dispatch order. Each pointerdown is
// prevented while *prevent is true.
func recordPointerTypes(h dragHost, prevent *bool) *[]event.EventType {
	var got []event.EventType

	for _, typ := range []event.EventType{
		event.EventPointerDown, event.EventPointerMove, event.EventPointerUp,
		event.EventMouseDown, event.EventMouseMove, event.EventMouseUp,
		event.EventClick,
	} {
		h.doc.AddEventListener(typ, func(ev event.Event) {
			got = append(got, ev.Type())
			if *prevent && ev.Type() == event.EventPointerDown {
				ev.PreventDefault()
			}
		})
	}

	return &got
}

func TestHostPointerDownPrecedesMouseDown(t *testing.T) {
	for _, tc := range pointerPorts {
		t.Run(tc.port, func(t *testing.T) {
			h := newDragHost(t, tc.port)
			prevent := false
			got := recordPointerTypes(h, &prevent)

			h.mouse(mouse.ActionDown, tc.start)
			h.mouse(mouse.ActionMove, tc.end)
			h.mouse(mouse.ActionUp, tc.end)

			want := []event.EventType{
				event.EventPointerDown, event.EventMouseDown,
				event.EventPointerMove, event.EventMouseMove,
				event.EventPointerUp, event.EventMouseUp,
			}
			if !slices.Equal(*got, want) {
				t.Errorf("events = %v, want %v", *got, want)
			}
			if sel := h.doc.Selection().String(); sel != "Hello " {
				t.Errorf("selection = %q, want %q", sel, "Hello ")
			}
		})
	}
}

func TestHostPreventedPointerDownSuppressesMouseAndSelection(t *testing.T) {
	for _, tc := range pointerPorts {
		t.Run(tc.port, func(t *testing.T) {
			h := newDragHost(t, tc.port)
			prevent := true
			got := recordPointerTypes(h, &prevent)

			h.mouse(mouse.ActionDown, tc.start)
			h.mouse(mouse.ActionMove, tc.end)
			h.mouse(mouse.ActionUp, tc.start)

			want := []event.EventType{
				event.EventPointerDown,
				event.EventPointerMove,
				event.EventPointerUp,
			}
			if !slices.Equal(*got, want) {
				t.Errorf("events = %v, want %v", *got, want)
			}
			if h.doc.Selection().RangeCount() != 0 {
				t.Errorf("selection = %q, want none", h.doc.Selection().String())
			}

			prevent = false
			*got = (*got)[:0]
			h.mouse(mouse.ActionDown, tc.start)
			if !slices.Contains(*got, event.EventMouseDown) {
				t.Errorf("mousedown still suppressed on the next press: %v", *got)
			}
		})
	}
}
