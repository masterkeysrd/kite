package dom_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/dom"
)

func TestDispatchListenerSnapshot(t *testing.T) {
	for _, typ := range []event.EventType{event.EventInput, event.EventChange} {
		t.Run(string(typ), func(t *testing.T) {
			target := event.NewTarget()
			d := dom.NewDispatcher()
			path := []event.EventTarget{target}
			var calls []string
			record := func(name string) event.Listener {
				return func(event.Event) { calls = append(calls, name) }
			}

			removed := target.AddEventListener(typ, record("removed"))
			target.AddEventListener(typ, func(event.Event) {
				calls = append(calls, "once")
				removed.Cancel()
				target.AddEventListener(typ, record("new"))
				d.Dispatch(event.NewBaseEvent(typ, target, true), path)
			}, event.Once(), event.Capture())
			target.AddEventListener(typ, record("existing"))

			d.Dispatch(event.NewBaseEvent(typ, target, true), path)
			want := []string{"once", "existing", "new", "existing"}
			if !slices.Equal(calls, want) {
				t.Errorf("calls = %v, want %v", calls, want)
			}
		})
	}
}
