package dom

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func testEvent(typ dom.EventType) *BaseEvent {
	ev := NewEvent(typ, EventInit{Bubbles: true})

	return &ev
}

func TestDispatchListenerSnapshot(t *testing.T) {
	for _, typ := range []dom.EventType{"first", "second"} {
		t.Run(string(typ), func(t *testing.T) {
			target := new(Target)
			d := NewDispatcher()
			path := []dom.EventTarget{target}
			var calls []string
			record := func(name string) dom.Listener {
				return func(dom.Event) { calls = append(calls, name) }
			}

			removed := target.AddEventListener(typ, record("removed"))
			target.AddEventListener(typ, func(dom.Event) {
				calls = append(calls, "once")
				removed.Cancel()
				target.AddEventListener(typ, record("new"))
				d.Dispatch(testEvent(typ), path)
			}, dom.Once(), dom.Capture())
			target.AddEventListener(typ, record("existing"))

			d.Dispatch(testEvent(typ), path)
			want := []string{"once", "existing", "new", "existing"}
			if !slices.Equal(calls, want) {
				t.Errorf("calls = %v, want %v", calls, want)
			}
		})
	}
}

func TestDispatcher_CaptureTargetBubble_Order(t *testing.T) {
	t.Parallel()

	root := new(Target)
	mid := new(Target)
	target := new(Target)
	d := NewDispatcher()

	var order []string
	root.AddEventListener("sample", func(dom.Event) {
		order = append(order, "root-capture")
	}, dom.Capture())
	mid.AddEventListener("sample", func(dom.Event) {
		order = append(order, "mid-capture")
	}, dom.Capture())
	target.AddEventListener("sample", func(dom.Event) {
		order = append(order, "target-capture")
	}, dom.Capture())
	target.AddEventListener("sample", func(dom.Event) {
		order = append(order, "target-bubble")
	})
	mid.AddEventListener("sample", func(dom.Event) {
		order = append(order, "mid-bubble")
	})
	root.AddEventListener("sample", func(dom.Event) {
		order = append(order, "root-bubble")
	})

	path := []dom.EventTarget{root, mid, target}
	d.Dispatch(testEvent("sample"), path)

	want := []string{
		"root-capture",
		"mid-capture",
		"target-capture",
		"target-bubble",
		"mid-bubble",
		"root-bubble",
	}
	if len(order) != len(want) {
		t.Fatalf("dispatch order length: got %v, want %v", order, want)
	}
	for i, v := range want {
		if order[i] != v {
			t.Errorf("order[%d] = %q, want %q", i, order[i], v)
		}
	}
}

func TestDispatcher_StopPropagation_HaltsBubble(t *testing.T) {
	t.Parallel()

	root := new(Target)
	target := new(Target)
	d := NewDispatcher()

	reached := false
	target.AddEventListener("sample", func(e dom.Event) {
		e.StopPropagation()
	})
	root.AddEventListener("sample", func(dom.Event) {
		reached = true
	})

	path := []dom.EventTarget{root, target}
	d.Dispatch(testEvent("sample"), path)

	if reached {
		t.Error("root bubble listener should not have been reached after StopPropagation")
	}
}

func TestDispatcher_PreventDefault_FlagOnly(t *testing.T) {
	t.Parallel()

	root := new(Target)
	target := new(Target)
	d := NewDispatcher()

	target.AddEventListener("sample", func(e dom.Event) {
		e.PreventDefault()
	})

	rootReached := false
	root.AddEventListener("sample", func(dom.Event) {
		rootReached = true
	})

	path := []dom.EventTarget{root, target}
	e := testEvent("sample")
	d.Dispatch(e, path)

	if !e.DefaultPrevented() {
		t.Error("expected DefaultPrevented to be true")
	}
	if !rootReached {
		t.Error("PreventDefault should not stop propagation; root should still be reached")
	}
}

// BenchmarkDispatcher_3Phase_DepthN measures the cost of dispatching a
// bubbling event through a linear ancestor chain of depth N.
func BenchmarkDispatcher_3Phase_DepthN(b *testing.B) {
	const depth = 32
	path := make([]dom.EventTarget, depth)
	for i := range path {
		path[i] = new(Target)
	}

	d := NewDispatcher()
	path[0].AddEventListener("sample", func(dom.Event) {}, dom.Capture())
	path[0].AddEventListener("sample", func(dom.Event) {})
	path[depth-1].AddEventListener("sample", func(dom.Event) {})

	for b.Loop() {
		e := testEvent("sample")
		d.Dispatch(e, path)
	}
}
