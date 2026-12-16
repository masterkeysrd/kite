package kitex_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type labelProps struct{ Key, Value string }

var label = kitex.NewHostElement("label",
	func(kitex.Host) kitex.HostNode { return new(kitextest.MemoryNode) },
	func(node kitex.HostNode, _, props *labelProps) { node.(*kitextest.MemoryNode).Value = props.Value },
)

type refProps struct {
	Key string
	Ref kitex.RefSetter
}

func (p refProps) HostRef() kitex.RefSetter { return p.Ref }

func TestHostRefLifecycle(t *testing.T) {
	box := kitex.NewHostElement("ref-box",
		func(kitex.Host) kitex.HostNode { return new(kitextest.MemoryNode) },
		func(kitex.HostNode, *refProps, *refProps) {},
	)
	for _, name := range []string{"detach", "move", "redirect", "replace", "remove"} {
		t.Run(name, func(t *testing.T) {
			var ref kitex.Ref[*kitextest.MemoryNode]
			other := kitex.CreateRef[*kitextest.MemoryNode]()
			app := kitex.FC("RefApp", func(stage int) kitex.Node {
				ref = kitex.UseRef[*kitextest.MemoryNode](nil)
				if stage == 0 {
					return box(refProps{Key: "a", Ref: ref})
				}
				switch name {
				case "move":
					return box(refProps{Key: "b", Ref: ref})
				case "replace":
					return box(refProps{Key: "a", Ref: other})
				case "remove":
					return box(refProps{Key: "a"})
				default:
					return nil
				}
			})
			h := kitextest.Render(t, app.Props(0))
			first := ref.Current
			if first == nil {
				t.Fatal("missing mounted ref")
			}
			var want *kitextest.MemoryNode
			if name == "redirect" {
				want = new(kitextest.MemoryNode)
				ref.Current = want
			}
			h.Root.Render(app.Props(1))
			h.Flush()
			if name == "move" {
				if len(h.Container.Children) != 1 || h.Container.Children[0] == first {
					t.Fatal("expected a new host node")
				}
				want = h.Container.Children[0]
			}
			if name == "replace" && other.Current != first {
				t.Error("replacement ref not attached to existing node")
			}
			if ref.Current != want {
				t.Errorf("Current = %p, want %p", ref.Current, want)
			}
		})
	}
}

func TestHostComponentLifecycle(t *testing.T) {
	theme := kitex.CreateContext("default")
	var flip kitex.StateSetter[bool]
	var events []string
	list := kitex.FC("List", func(kitex.NoProps) kitex.Node {
		reverse, set := kitex.UseState(false)
		flip = set
		color := kitex.UseContext(theme)
		kitex.UseLayoutEffect(func() { events = append(events, "layout") }, reverse())
		kitex.UseEffectCleanup(func() func() {
			events = append(events, "effect")
			return func() { events = append(events, "cleanup") }
		}, reverse())
		first := label(labelProps{Key: "a", Value: color})
		second := label(labelProps{Key: "b", Value: "second"})
		if reverse() {
			return kitex.Fragment(second, first)
		}
		return kitex.Fragment(first, second)
	})
	h := kitextest.Render(t, label(labelProps{}, theme.Provider("blue", list())))
	parent := h.Container.Children[0]
	first, second := parent.Children[0], parent.Children[1]
	if first.Value != "blue" {
		t.Fatalf("context value = %q", first.Value)
	}
	flip(true)
	h.Flush()
	if !slices.Equal(parent.Children, []*kitextest.MemoryNode{second, first}) {
		t.Fatal("keyed update did not move the existing nodes")
	}
	h.Root.Unmount()
	if len(h.Container.Children) != 0 {
		t.Fatal("unmount left host nodes attached")
	}
	if want := []string{"layout", "effect", "layout", "cleanup", "effect", "cleanup"}; !slices.Equal(events, want) {
		t.Fatalf("lifecycle = %v, want %v", events, want)
	}
}

func BenchmarkHostKeyedMove(b *testing.B) {
	a := labelProps{Key: "a"}
	z := labelProps{Key: "z"}
	h := kitextest.Render(b, kitex.Fragment(label(a), label(z)))
	b.ReportAllocs()
	for b.Loop() {
		a, z = z, a
		h.Root.Render(kitex.Fragment(label(a), label(z)))
		h.Flush()
	}
}

func TestHostTextUpdatesInPlace(t *testing.T) {
	h := kitextest.Render(t, kitex.Text("first"))
	if len(h.Container.Children) != 1 {
		t.Fatalf("got %d children, want one text node", len(h.Container.Children))
	}
	text := h.Container.Children[0]
	h.Root.Render(kitex.Text("second"))
	h.Flush()
	if len(h.Container.Children) != 1 || h.Container.Children[0] != text || text.Value != "second" {
		t.Errorf("text was replaced or not updated: %+v", h.Container.Children)
	}
}

func TestReconciler_UnmountAlreadyDetachedNode(t *testing.T) {
	root := newTestRoot(t)

	// Mount a Box with two children
	root.Render(boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child1"}, kitex.Text("Hello")),
		testSpan(testProps{ID: "child2"}, kitex.Text("World")),
	))

	appReal := root.container.First()
	child1Real := appReal.First()

	// Manually remove child1 from appReal outside of kitex (direct DOM manipulation)
	root.host.RemoveChild(appReal, child1Real)

	// Now render with child1 removed in VDOM
	// This will trigger unmounting of child1 in reconciler. Since child1 is already detached,
	// it should NOT panic.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("reconciler panicked when unmounting already detached node: %v", r)
		}
	}()

	root.Render(boxWith(testProps{ID: "app"},
		testSpan(testProps{ID: "child2"}, kitex.Text("World")),
	))
}
