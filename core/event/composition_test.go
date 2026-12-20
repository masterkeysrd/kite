package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
)

func TestNewCompositionEventDefaults(t *testing.T) {
	for _, tc := range []struct {
		name string
		init []event.CompositionEventInit
		want event.CompositionEventInit
	}{
		{name: "no init", want: event.CompositionEventInit{}},
		{name: "zero init", init: []event.CompositionEventInit{{}}},
		{
			name: "explicit init",
			init: []event.CompositionEventInit{{
				Bubbles: true, Cancelable: true, Composed: true, Detail: 3, Data: "あ",
			}},
			want: event.CompositionEventInit{
				Bubbles: true, Cancelable: true, Composed: true, Detail: 3, Data: "あ",
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ev := event.NewCompositionEvent(event.EventCompositionUpdate, tc.init...)
			got := event.CompositionEventInit{
				Bubbles:    ev.Bubbles(),
				Cancelable: ev.Cancelable(),
				Composed:   ev.Composed(),
				Detail:     ev.Detail,
				Data:       ev.Data,
			}
			if got != tc.want {
				t.Errorf("event = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// userCompositionInit is the init dict the user agent uses for each type, per
// the UI Events event summary table.
func userCompositionInit(typ event.EventType, data string) event.CompositionEventInit {
	return event.CompositionEventInit{
		Bubbles:    true,
		Cancelable: typ == event.EventCompositionStart,
		Composed:   true,
		Data:       data,
	}
}

func TestCompositionEventInitFlags(t *testing.T) {
	for _, tc := range []struct {
		typ        event.EventType
		cancelable bool
	}{
		{event.EventCompositionStart, true},
		{event.EventCompositionUpdate, false},
		{event.EventCompositionEnd, false},
	} {
		t.Run(string(tc.typ), func(t *testing.T) {
			ev := event.NewCompositionEvent(tc.typ, userCompositionInit(tc.typ, "text"))
			if !ev.Bubbles() || !ev.Composed() || ev.Cancelable() != tc.cancelable {
				t.Errorf("bubbles %v composed %v cancelable %v, want true true %v",
					ev.Bubbles(), ev.Composed(), ev.Cancelable(), tc.cancelable)
			}
			if ev.Type() != tc.typ || ev.Data != "text" {
				t.Errorf("type %s data %q", ev.Type(), ev.Data)
			}
		})
	}
}

func TestCompositionEventPreventDefault(t *testing.T) {
	for _, tc := range []struct {
		typ  event.EventType
		want bool
	}{
		{event.EventCompositionStart, true},
		{event.EventCompositionUpdate, false},
		{event.EventCompositionEnd, false},
	} {
		t.Run(string(tc.typ), func(t *testing.T) {
			ev := event.NewCompositionEvent(tc.typ, userCompositionInit(tc.typ, ""))
			ev.PreventDefault()
			if ev.DefaultPrevented() != tc.want {
				t.Errorf("DefaultPrevented = %v, want %v", ev.DefaultPrevented(), tc.want)
			}
		})
	}
}
