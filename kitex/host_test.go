package kitex_test

import (
	"slices"
	"strconv"
	"sync"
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
			h := kitextest.RenderWithHost(t, app.Props(0))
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
	h := kitextest.RenderWithHost(t, label(labelProps{}, theme.Provider("blue", list())))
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

func TestHostBoundaryRetry(t *testing.T) {
	broken := true
	var retry func()
	child := kitex.FC("Child", func(kitex.NoProps) kitex.Node {
		if broken {
			panic("offline")
		}
		return label(labelProps{Value: "ready"})
	})
	boundary := kitex.ErrorBoundary(kitex.ErrorBoundaryProps{Fallback: func(err any, reset func()) kitex.Node {
		retry = reset
		return label(labelProps{Value: err.(string)})
	}}, child())
	h := kitextest.RenderWithHost(t, boundary)
	if got := h.Container.Children[0].Value; got != "offline" {
		t.Fatalf("fallback = %q", got)
	}
	broken = false
	retry()
	h.Flush()
	if got := h.Container.Children[0].Value; got != "ready" {
		t.Fatalf("retry = %q", got)
	}
}

func TestHostWindowsHaveIndependentDirtyQueues(t *testing.T) {
	newWindow := func() (*kitextest.HostHarness, kitex.StateSetter[int]) {
		var increment kitex.StateSetter[int]
		counter := kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
			value, set := kitex.UseState(0)
			increment = set
			return label(labelProps{Value: strconv.Itoa(value())})
		})
		h := kitextest.RenderWithHost(t, counter())
		return h, increment
	}
	left, setLeft := newWindow()
	right, setRight := newWindow()
	var workers sync.WaitGroup
	for range 50 {
		workers.Go(func() { setLeft.Update(func(n int) int { return n + 1 }) })
		workers.Go(func() { setRight.Update(func(n int) int { return n + 2 }) })
	}
	workers.Wait()
	left.Flush()
	if got := left.Container.Children[0].Value; got != "50" {
		t.Fatalf("left window = %s, want 50", got)
	}
	if got := right.Container.Children[0].Value; got != "0" {
		t.Fatalf("flushing left also updated right: %s", got)
	}
	right.Flush()
	if got := right.Container.Children[0].Value; got != "100" {
		t.Fatalf("right window = %s, want 100", got)
	}
}

func TestHostUpdatesDuringRender(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	var leftSetter, rightSetter kitex.StateSetter[int]

	leftApp := kitex.FC("Left", func(kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(0)
		leftSetter = set
		value := get()
		if value == 1 {
			close(entered)
			<-resume
		}
		return label(labelProps{Value: strconv.Itoa(value)})
	})
	rightApp := kitex.FC("Right", func(kitex.NoProps) kitex.Node {
		get, set := kitex.UseState(0)
		rightSetter = set
		return label(labelProps{Value: strconv.Itoa(get())})
	})

	left := kitextest.RenderWithHost(t, leftApp())
	right := kitextest.RenderWithHost(t, rightApp())
	setLeft, setRight := leftSetter, rightSetter
	setLeft(1)
	done := make(chan struct{})
	go func() {
		left.Flush()
		close(done)
	}()

	<-entered
	setLeft(2)
	setRight(3)
	close(resume)
	<-done

	if got := left.Container.Children[0].Value; got != "2" {
		t.Fatalf("lost mid-render update: left = %s", got)
	}
	if got := right.Container.Children[0].Value; got != "0" {
		t.Fatalf("left flush consumed right update: right = %s", got)
	}

	right.Flush()
	if got := right.Container.Children[0].Value; got != "3" {
		t.Fatalf("right update was stranded: right = %s", got)
	}
}

func BenchmarkHostKeyedMove(b *testing.B) {
	a := labelProps{Key: "a"}
	z := labelProps{Key: "z"}
	h := kitextest.RenderWithHost(b, kitex.Fragment(label(a), label(z)))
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
