package event

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/event/interest"
)

func TestRemoveRegistrationByID(t *testing.T) {
	for _, typ := range []EventType{EventCloseRequest, EventClose} {
		t.Run(string(typ), func(t *testing.T) {
			target := NewTarget()
			calls := 0
			target.AddEventListener(typ, func(Event) { calls++ })
			requests := func() int {
				return len(interest.Append(nil, target.ListenerSnapshot(EventCloseRequest)))
			}
			if (requests() == 1) != (typ == EventCloseRequest) {
				t.Fatal("wrong initial listener state")
			}
			regs := target.listeners[typ]
			if len(regs) != 1 {
				t.Fatalf("registrations = %d, want 1", len(regs))
			}
			target.RemoveRegistration(regs[0].ID)
			for _, reg := range interest.Append(nil, target.ListenerSnapshot(typ)) {
				reg.Listener(NewBaseEvent(typ, target, false))
			}
			if requests() != 0 || calls != 0 || len(target.listeners[typ]) != 0 {
				t.Errorf("after removal: requests = %d, calls = %d", requests(), calls)
			}
		})
	}
}
