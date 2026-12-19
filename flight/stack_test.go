package flight

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type HomeRoute struct{}
type DetailsRoute struct{ ID string }

func TestStackNavigation(t *testing.T) {
	var nav Navigator
	screen := kitex.FC("Screen", func(route string) kitex.Node {
		nav = UseNavigation()
		return kitex.Text(route)
	})
	h := kitextest.Render(t, Stack(StackProps{
		InitialRoute: "home",
		RenderRoute: func(route Route) kitex.Node {
			return screen.Props(route.(string))
		},
	}))
	if nav == nil {
		t.Fatal("screen did not receive navigator")
	}

	assertScreen := func(want string, depth int) {
		t.Helper()
		h.Flush()

		if got := nav.Current(); got != want {
			t.Fatalf("current route = %v, want %q", got, want)
		}
		if got := nav.Depth(); got != depth {
			t.Fatalf("depth at %q = %d, want %d", want, got, depth)
		}
		if got, wantPop := nav.CanPop(), depth > 1; got != wantPop {
			t.Fatalf("can pop at %q = %t, want %t", want, got, wantPop)
		}

		children := h.Container.Children
		if len(children) != 1 {
			t.Fatalf("rendered %d screens, want one", len(children))
		}
		if got := children[0].Value; got != want {
			t.Fatalf("rendered screen = %q, want %q", got, want)
		}
	}

	assertScreen("home", 1)
	nav.PopToTop()
	assertScreen("home", 1)

	nav.Push("details_42")
	assertScreen("details_42", 2)
	nav.Pop()
	assertScreen("home", 1)
	nav.Pop()
	assertScreen("home", 1)

	nav.Replace("details_99")
	assertScreen("details_99", 1)
	nav.Push("other")
	assertScreen("other", 2)
	nav.Reset("home")
	assertScreen("home", 1)

	button := internaldom.NewDocument().CreateElement("button", nil)
	button.AddEventListener(event.EventClick, func(event.Event) {
		nav.Push("first")
		nav.Push("second")
	})
	internaldom.NewDispatcher().Dispatch(
		event.New(event.EventClick, event.Init{Bubbles: true}),
		[]event.EventTarget{button},
	)
	assertScreen("second", 3)

	nav.Replace("replacement")
	assertScreen("replacement", 3)
	nav.Pop()
	assertScreen("first", 2)

	nav.Push("last")
	assertScreen("last", 3)
	nav.PopToTop()
	assertScreen("home", 1)
}

func TestEmptyNavigator(t *testing.T) {
	nav := &stackNavigator{getStack: func() []Route { return nil }}
	if nav.Current() != nil || nav.Depth() != 0 {
		t.Fatalf("empty route=%v depth=%d", nav.Current(), nav.Depth())
	}
}

type focusHost struct {
	kitextest.MemoryHost
	scope, focused *kitextest.MemoryNode
}

var _ kitex.Host = (*focusHost)(nil)

func (h *focusHost) PushFocusScope(n kitex.HostNode) func() {
	previousScope, previousFocus := h.scope, h.focused
	h.scope = n.(*kitextest.MemoryNode)
	return func() { h.scope, h.focused = previousScope, previousFocus }
}

func (h *focusHost) nextFocus() {
	buttons := h.scope.Children
	next := (slices.Index(buttons, h.focused) + 1) % len(buttons)
	h.focused = buttons[next]
}

func TestFocusScopeIsolation(t *testing.T) {
	outer := &kitextest.MemoryNode{Value: "outer"}
	container := new(kitextest.MemoryNode)
	host := &focusHost{focused: outer, scope: container}
	host.AppendChild(container, outer)
	root := kitex.CreateRoot(host, container)
	defer root.Unmount()
	root.Render(Stack(StackProps{
		InitialRoute: "home",
		RenderRoute: func(Route) kitex.Node {
			return kitextest.Group(kitextest.Props{Value: "screen"},
				kitex.Text("first"),
				kitex.Text("second"),
			)
		},
	}))
	host.Flush()

	if got := len(container.Children); got != 2 {
		t.Fatalf("container has %d children, want 2", got)
	}
	if host.scope != container.Children[1] {
		t.Fatal("screen is not the active focus scope")
	}
	if got := len(host.scope.Children); got != 2 {
		t.Fatalf("screen has %d children, want 2", got)
	}

	for _, want := range []string{"first", "second", "first"} {
		host.nextFocus()
		if host.focused.Value != want {
			t.Fatalf("focused %q, want %q", host.focused.Value, want)
		}
	}
	root.Unmount()
	if host.focused != outer || host.scope != container {
		t.Fatal("unmount did not restore outer focus scope")
	}
}

func TestNavigator_PopAtRootDoesNotReRender(t *testing.T) {
	var nav Navigator
	renders := 0

	HomeView := kitex.FC("RootNoopHome", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{Value: "home"}, kitex.Text("Home"))
	})

	h := kitextest.Render(t, Stack(StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r Route) kitex.Node {
			renders++
			return HomeView()
		},
	}))

	if renders != 1 {
		t.Fatalf("expected initial render count 1, got %d", renders)
	}

	nav.Pop()
	nav.PopToTop()
	h.Flush()

	if renders != 1 {
		t.Fatalf("expected Pop/PopToTop at root not to trigger re-renders, got %d", renders)
	}
}

func TestNavigator_ConcurrentAtomicUpdates(t *testing.T) {
	var nav Navigator

	Screen := kitex.FC("ConcurrentScreen", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{}, kitex.Text("Screen"))
	})

	h := kitextest.Render(t, Stack(StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r Route) kitex.Node {
			return Screen()
		},
	}))

	const writers = 20
	var wg sync.WaitGroup

	for i := range writers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			nav.Push(DetailsRoute{ID: fmt.Sprintf("r-%d", idx)})
			_ = nav.Current()
			_ = nav.Depth()
		}(i)
	}
	wg.Wait()
	h.Flush()

	if got := nav.Depth(); got != 1+writers {
		t.Fatalf("expected Depth() == %d after concurrent pushes, got %d", 1+writers, got)
	}
}
