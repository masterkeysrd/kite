package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
)

func TestToggleEventTypes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		typ  event.EventType
		want string
	}{
		{event.EventBeforeToggle, "beforetoggle"},
		{event.EventToggle, "toggle"},
	} {
		if string(tc.typ) != tc.want {
			t.Errorf("event type = %q, want %q", tc.typ, tc.want)
		}
	}
}

func TestToggleStateString(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		state event.ToggleState
		want  string
	}{
		{event.ToggleStateClosed, "closed"},
		{event.ToggleStateOpen, "open"},
	} {
		if got := tc.state.String(); got != tc.want {
			t.Errorf("ToggleState(%v).String() = %q, want %q", bool(tc.state), got, tc.want)
		}
	}
}

func TestNewToggleEvent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		init       event.ToggleEventInit
		cancelable bool
	}{
		{name: "zero init"},
		{
			name: "cancelable open",
			init: event.ToggleEventInit{
				Init:     event.Init{Cancelable: true},
				NewState: event.ToggleStateOpen,
			},
			cancelable: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := event.NewToggleEvent(event.EventBeforeToggle, tc.init)
			if ev.Type() != event.EventBeforeToggle {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventBeforeToggle)
			}
			if ev.Bubbles() {
				t.Error("toggle event bubbles")
			}
			if ev.Cancelable() != tc.cancelable {
				t.Errorf("Cancelable() = %v, want %v", ev.Cancelable(), tc.cancelable)
			}
			if ev.IsTrusted() {
				t.Error("author-constructed event is trusted")
			}
			if ev.OldState != tc.init.OldState || ev.NewState != tc.init.NewState {
				t.Errorf("states = %v/%v", ev.OldState, ev.NewState)
			}
			if ev.Source != nil {
				t.Errorf("Source = %v, want nil", ev.Source)
			}
		})
	}
}
