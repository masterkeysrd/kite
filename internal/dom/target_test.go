package dom

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func TestListenerRemoval(t *testing.T) {
	for _, name := range []string{"subscription", "once", "once at target"} {
		t.Run(name, func(t *testing.T) {
			target := new(Target)
			changes := 0
			BindOwner(target, func() { changes++ })
			count := func() int { return len(target.listeners["sample"]) }
			calls := 0
			fn := func(dom.Event) { calls++ }
			target.AddEventListener("other", fn)
			if count() != 0 {
				t.Fatal("unrelated listener in list")
			}

			first := target.AddEventListener("sample", fn)
			if count() != 1 {
				t.Fatal("missing first listener")
			}
			opts := []dom.ListenerOption{dom.Once()}
			if name == "once" {
				opts = append(opts, dom.Capture())
			}
			sub := target.AddEventListener("sample", fn, opts...)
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
				path := []dom.EventTarget{target, new(Target)}
				NewDispatcher().Dispatch(testEvent("sample"), path)
			case "once at target":
				target.DispatchEvent(testEvent("sample"))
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

func TestCancelRegistration(t *testing.T) {
	for _, typ := range []dom.EventType{"request", "other"} {
		t.Run(string(typ), func(t *testing.T) {
			target := new(Target)
			calls := 0
			sub := target.AddEventListener(typ, func(dom.Event) { calls++ })
			requests := func() int { return len(target.listeners["request"]) }
			if (requests() == 1) != (typ == "request") {
				t.Fatal("wrong initial listener state")
			}
			if regs := target.listeners[typ]; len(regs) != 1 {
				t.Fatalf("registrations = %d, want 1", len(regs))
			}

			sub.Cancel()
			target.DispatchEvent(testEvent(typ))
			if requests() != 0 || calls != 0 || len(target.listeners[typ]) != 0 {
				t.Errorf("after removal: requests = %d, calls = %d", requests(), calls)
			}
		})
	}
}
