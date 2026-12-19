package interest_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/event/interest"
)

func TestListenerRemoval(t *testing.T) {
	for _, name := range []string{"subscription", "once", "once at target"} {
		t.Run(name, func(t *testing.T) {
			target := event.NewTarget()
			changes := 0
			interest.BindOwner(target, func() { changes++ })
			count := func() int {
				return len(interest.Append(nil, target.ListenerSnapshot(event.EventClick)))
			}
			calls := 0
			fn := func(event.Event) { calls++ }
			target.AddEventListener(event.EventChange, fn)
			if count() != 0 {
				t.Fatal("unrelated listener in snapshot")
			}

			first := target.AddEventListener(event.EventClick, fn)
			if count() != 1 {
				t.Fatal("missing first listener")
			}
			opts := []event.Option{event.Once()}
			if name == "once" {
				opts = append(opts, event.Capture())
			}
			sub := target.AddEventListener(event.EventClick, fn, opts...)
			first.Cancel()
			first.Cancel()
			if count() != 1 {
				t.Fatal("remaining listener lost")
			}

			wantCalls := 1
			switch name {
			case "subscription":
				sub.Cancel()
				wantCalls = 0
			case "once":
				child := event.NewTarget()
				ev := event.NewBaseEvent(event.EventClick, child, true)
				dom.NewDispatcher().Dispatch(ev, []event.EventTarget{target, child})
			case "once at target":
				ev := event.NewBaseEvent(event.EventClick, target, true)
				dom.NewDispatcher().Dispatch(ev, []event.EventTarget{target})
			}

			const mutations = 3 + 2
			if count() != 0 || calls != wantCalls || changes != mutations {
				t.Errorf(
					"listeners = %d, calls = %d, ownership checks = %d",
					count(),
					calls,
					changes,
				)
			}
		})
	}
}
