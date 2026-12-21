package dom

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
)

func testEvent(typ dom.EventType) *BaseEvent {
	ev := NewEvent(typ, EventInit{Bubbles: true, Cancelable: true, Composed: true})

	return &ev
}

type activationControl struct {
	ElementStorage
	disabled bool
}

var _ dom.DisabledState = (*activationControl)(nil)

func (c *activationControl) IsDisabled() bool { return c.disabled }

func TestActivationTarget(t *testing.T) {
	for _, tc := range []struct {
		name     string
		typ      dom.EventType
		cancel   dom.EventPhase
		disabled bool
		want     string
	}{
		{name: "text in nested control", typ: "click", want: "offer inner local"},
		{name: "skip disabled", typ: "click", disabled: true, want: "offer outer local"},
		{name: "keyboard", typ: "keydown", want: "offer local"},
		{name: "capture", typ: "click", cancel: dom.PhaseCapture},
		{name: "bubble", typ: "click", cancel: dom.PhaseBubble},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := NewDocument()
			outer := NewElement(doc, "label", nil)
			inner := &activationControl{disabled: tc.disabled}
			inner.ElementStorage = NewElement(doc, "button", inner)
			span := NewElement(doc, "span", nil)
			leaf := NewTextNode(doc, "Save", nil)
			span.AppendChild(leaf)
			inner.AppendChild(span)
			outer.AppendChild(inner)

			var got string
			SetActivation(outer, func(dom.Event) { got += "outer " })
			SetActivation(inner, func(dom.Event) { got += "inner " })
			SetDefaultAction(inner, func(dom.Event) { t.Error("ancestor default") })
			SetDefaultAction(leaf, func(dom.Event) { got += "local" })
			e := testEvent(tc.typ)
			listen := func(ev dom.Event) {
				OfferDefault(e, func() { got += "offer " })
				if ev.Phase() == tc.cancel {
					ev.PreventDefault()
				}
			}
			outer.AddEventListener(tc.typ, listen, dom.Capture())
			outer.AddEventListener(tc.typ, listen)

			Fire(leaf, e)
			if got != tc.want {
				t.Fatalf("defaults = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFireCancellation(t *testing.T) {
	doc := NewDocument()
	doc.AddEventListener("test", func(e dom.Event) {
		if !e.IsTrusted() || Fire(doc, e) {
			t.Error("wrong trust or reentrant fire accepted")
		}
		e.PreventDefault()
	})
	if Fire(doc, testEvent("test")) || FireLocal(DispatchState{}, testEvent("test"), doc) {
		t.Fatal("trusted delivery ignored cancellation")
	}
}

func TestDispatchLifecycle(t *testing.T) {
	for _, immediate := range []bool{false, true} {
		doc := NewDocument()
		child := doc.CreateElement("child")
		doc.AppendChild(child)
		e := NewEvent("test", EventInit{Bubbles: true})
		var calls int
		child.AddEventListener("test", func(ev dom.Event) {
			calls++
			if doc.DispatchEvent(ev) || ev.CurrentTarget() != child || ev.Phase() != dom.PhaseTarget {
				t.Fatal("reentrant dispatch changed delivery")
			}
			ev.PreventDefault()
			if immediate {
				ev.StopImmediatePropagation()
			} else {
				ev.StopPropagation()
			}
		}, dom.Capture())
		child.AddEventListener("test", func(dom.Event) { calls++ }, dom.Capture())
		child.AddEventListener("test", func(dom.Event) { calls++ })
		doc.AddEventListener("test", func(dom.Event) { t.Error("event propagated") })

		if !Fire(child, &e) || !e.IsTrusted() || e.TimeStamp() <= 0 || e.DefaultPrevented() {
			t.Fatal("wrong runtime flags")
		}
		if !child.DispatchEvent(&e) || e.IsTrusted() || e.Target() != child {
			t.Fatal("wrong author dispatch state")
		}
		if e.CurrentTarget() != nil || e.Phase() != dom.PhaseNone || len(e.ComposedPath()) != 0 {
			t.Fatal("stale path after dispatch")
		}
		want := 6
		if immediate {
			want = 2
		}
		if calls != want {
			t.Errorf("calls = %d, want %d", calls, want)
		}
	}
}

func TestPassiveListener(t *testing.T) {
	target := new(Target)
	var prevented []bool
	prevent := func(e dom.Event) {
		e.PreventDefault()
		prevented = append(prevented, e.DefaultPrevented())
	}
	target.AddEventListener("test", prevent, dom.Capture(), dom.Passive())
	target.AddEventListener("test", prevent)
	target.AddEventListener("test", prevent, dom.Passive())

	Dispatch(nil, testEvent("test"), []dom.EventTarget{target})
	if want := []bool{false, true, true}; !slices.Equal(prevented, want) {
		t.Errorf("prevention after each listener = %v, want %v", prevented, want)
	}
}

func TestPassiveDispatchAllocations(t *testing.T) {
	d := DispatchState{DispatchScratch: new(DispatchScratch)}
	target := new(Target)
	target.AddEventListener("test", func(e dom.Event) { e.PreventDefault() }, dom.Passive())
	path := []dom.EventTarget{target}
	e := testEvent("test")

	allocs := testing.AllocsPerRun(100, func() { d.dispatchPath(nil, e, path) })
	if allocs != 0 || e.DefaultPrevented() {
		t.Errorf("passive dispatch: %v allocations, prevented = %v", allocs, e.DefaultPrevented())
	}
}

type checkpointScope struct{}

func (checkpointScope) AssertInTask() {}

func (checkpointScope) Invoke(fn func()) { fn() }

func (checkpointScope) InvokeListener(fn dom.Listener, e dom.Event) {
	fn(e)
	e.PreventDefault()
}

func TestPassiveListenerCheckpoint(t *testing.T) {
	target := new(Target)
	target.AddEventListener("test", func(e dom.Event) {
		e.PreventDefault()
		if e.DefaultPrevented() {
			t.Error("passive listener prevented the default")
		}
	}, dom.Passive())

	target.AddEventListener("ordinary", func(dom.Event) {})
	d := DispatchState{DispatchScratch: new(DispatchScratch)}
	d.Scope = checkpointScope{}
	path := []dom.EventTarget{target}
	e := testEvent("test")
	d.dispatchPath(nil, e, path)
	if e.DefaultPrevented() {
		t.Error("passive listener's checkpoint prevented the default")
	}

	ordinary := testEvent("ordinary")
	d.dispatchPath(nil, ordinary, path)
	if !ordinary.DefaultPrevented() {
		t.Error("ordinary listener's checkpoint did not prevent the default")
	}
}

func TestPassiveListenerNestedDispatch(t *testing.T) {
	d := DispatchState{DispatchScratch: new(DispatchScratch)}
	target := new(Target)
	path := []dom.EventTarget{target}
	inner := testEvent("inner")
	outer := testEvent("outer")
	target.AddEventListener("inner", func(e dom.Event) { e.PreventDefault() })
	target.AddEventListener("outer", func(e dom.Event) {
		d.dispatchPath(nil, inner, path)
		e.PreventDefault()
	}, dom.Passive())

	d.dispatchPath(nil, outer, path)
	if !inner.DefaultPrevented() || outer.DefaultPrevented() {
		t.Errorf(
			"prevented: inner = %v, outer = %v",
			inner.DefaultPrevented(),
			outer.DefaultPrevented(),
		)
	}
	outer.PreventDefault()
	if !outer.DefaultPrevented() {
		t.Error("passive mode persisted after dispatch")
	}
}

func TestPassiveListenerPanic(t *testing.T) {
	target := new(Target)
	target.AddEventListener("test", func(dom.Event) { panic("listener") }, dom.Passive())
	e := testEvent("test")
	defer func() {
		if got := recover(); got != "listener" {
			t.Errorf("recovered %v, want listener panic", got)
		}
		e.PreventDefault()
		if !e.DefaultPrevented() {
			t.Error("passive mode persisted after panic")
		}
	}()

	Dispatch(nil, e, []dom.EventTarget{target})
}

func TestDispatchListenerSnapshot(t *testing.T) {
	for _, typ := range []dom.EventType{"first", "second"} {
		t.Run(string(typ), func(t *testing.T) {
			target := new(Target)
			d := DispatchState{DispatchScratch: new(DispatchScratch)}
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
				d.dispatchPath(nil, testEvent(typ), path)
			}, dom.Once(), dom.Capture())
			target.AddEventListener(typ, record("existing"))

			d.dispatchPath(nil, testEvent(typ), path)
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
	d := DispatchState{DispatchScratch: new(DispatchScratch)}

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
	d.dispatchPath(nil, testEvent("sample"), path)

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
	d := DispatchState{DispatchScratch: new(DispatchScratch)}

	reached := false
	target.AddEventListener("sample", func(e dom.Event) {
		e.StopPropagation()
	})
	root.AddEventListener("sample", func(dom.Event) {
		reached = true
	})

	path := []dom.EventTarget{root, target}
	d.dispatchPath(nil, testEvent("sample"), path)

	if reached {
		t.Error("root bubble listener should not have been reached after StopPropagation")
	}
}

func TestDispatcher_PreventDefault_FlagOnly(t *testing.T) {
	t.Parallel()

	root := new(Target)
	target := new(Target)
	d := DispatchState{DispatchScratch: new(DispatchScratch)}

	target.AddEventListener("sample", func(e dom.Event) {
		e.PreventDefault()
	})

	rootReached := false
	root.AddEventListener("sample", func(dom.Event) {
		rootReached = true
	})

	path := []dom.EventTarget{root, target}
	e := testEvent("sample")
	d.dispatchPath(nil, e, path)

	if !e.DefaultPrevented() {
		t.Error("expected DefaultPrevented to be true")
	}
	if !rootReached {
		t.Error("PreventDefault should not stop propagation; root should still be reached")
	}
}

func BenchmarkDispatchEventDepth10(b *testing.B) {
	doc := NewDocument()
	var leaf dom.Node = doc
	for range 10 {
		child := doc.CreateElement("div")
		leaf.AppendChild(child)
		leaf = child
	}
	doc.AddEventListener("sample", func(dom.Event) {}, dom.Capture())
	leaf.AddEventListener("sample", func(dom.Event) {})
	doc.AddEventListener("sample", func(dom.Event) {})
	e := testEvent("sample")
	leaf.DispatchEvent(e)

	for b.Loop() {
		leaf.DispatchEvent(e)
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

	d := DispatchState{DispatchScratch: new(DispatchScratch)}
	path[0].AddEventListener("sample", func(dom.Event) {}, dom.Capture())
	path[0].AddEventListener("sample", func(dom.Event) {})
	path[depth-1].AddEventListener("sample", func(dom.Event) {})

	for b.Loop() {
		e := testEvent("sample")
		d.dispatchPath(nil, e, path)
	}
}
