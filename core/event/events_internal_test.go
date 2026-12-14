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
			listens := interest.Watch(target)
			if listens() != (typ == EventCloseRequest) {
				t.Fatal("wrong initial listener state")
			}
			regs := target.listeners[typ]
			if len(regs) != 1 {
				t.Fatalf("registrations = %d, want 1", len(regs))
			}
			target.RemoveRegistration(regs[0].id)
			target.DispatchToTarget(NewBaseEvent(typ, target, false))
			if listens() || calls != 0 {
				t.Errorf("after removal: listening = %v, calls = %d", listens(), calls)
			}
		})
	}
}
