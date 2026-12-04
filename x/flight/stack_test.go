package flight

import (
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitextest"
)

type HomeRoute struct{}
type DetailsRoute struct{ ID string }

func TestNavigator_CurrentDepthAndPopToTop(t *testing.T) {
	hostRoot := kitextest.NewImmediateRoot()

	defer hostRoot.Unmount()

	var nav Navigator

	HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{Value: "home"})
	})

	DetailsView := kitex.FC("DetailsView", func(props struct{ ID string }) kitex.Node {
		nav = UseNavigation()
		return kitextest.Group(kitextest.Props{Value: "details_" + props.ID})
	})

	stack := Stack(StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(struct{ ID string }{ID: route.ID})
			default:
				return kitextest.Group(kitextest.Props{Value: "unknown"})
			}
		},
	})

	hostRoot.Render(stack)

	// Depth 1: initial root route.
	if nav.Depth() != 1 {
		t.Fatalf("expected initial Depth() == 1, got %d", nav.Depth())
	}
	if nav.Current() != (HomeRoute{}) {
		t.Fatalf("expected initial Current() == HomeRoute{}, got %#v", nav.Current())
	}

	// PopToTop at depth 1 is a safe no-op.
	nav.PopToTop()
	if nav.Depth() != 1 {
		t.Fatalf("expected Depth() == 1 after no-op PopToTop, got %d", nav.Depth())
	}
	if nav.Current() != (HomeRoute{}) {
		t.Fatalf("expected Current() == HomeRoute{} after no-op PopToTop, got %#v", nav.Current())
	}

	// Push: depth 1 -> 2 -> 3.
	nav.Push(DetailsRoute{ID: "1"})
	if nav.Depth() != 2 {
		t.Fatalf("expected Depth() == 2 after first Push, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "1"}) {
		t.Fatalf("expected Current() == DetailsRoute{1}, got %#v", nav.Current())
	}

	nav.Push(DetailsRoute{ID: "2"})
	if nav.Depth() != 3 {
		t.Fatalf("expected Depth() == 3 after second Push, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "2"}) {
		t.Fatalf("expected Current() == DetailsRoute{2}, got %#v", nav.Current())
	}

	// Replace: depth stays 3, Current() updates.
	nav.Replace(DetailsRoute{ID: "3"})
	if nav.Depth() != 3 {
		t.Fatalf("expected Depth() == 3 after Replace, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "3"}) {
		t.Fatalf("expected Current() == DetailsRoute{3} after Replace, got %#v", nav.Current())
	}

	// Pop: depth 3 -> 2.
	nav.Pop()
	if nav.Depth() != 2 {
		t.Fatalf("expected Depth() == 2 after Pop, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "1"}) {
		t.Fatalf("expected Current() == DetailsRoute{1} after Pop, got %#v", nav.Current())
	}

	// Push back to depth 3, then PopToTop: depth 3 -> 1.
	nav.Push(DetailsRoute{ID: "4"})
	if nav.Depth() != 3 {
		t.Fatalf("expected Depth() == 3 before PopToTop, got %d", nav.Depth())
	}

	nav.PopToTop()
	if nav.Depth() != 1 {
		t.Fatalf("expected Depth() == 1 after PopToTop, got %d", nav.Depth())
	}
	if nav.Current() != (HomeRoute{}) {
		t.Fatalf("expected Current() == HomeRoute{} after PopToTop, got %#v", nav.Current())
	}
	if nav.CanPop() {
		t.Error("expected CanPop() to be false after PopToTop")
	}
	screen := hostRoot.Container().(*kitextest.MemoryNode).Children[0]
	if screen.Value != "home" {
		t.Errorf("expected active screen 'home' after PopToTop, got %q", screen.Value)
	}

	// Reset: depth 1, Current() is the reset route.
	nav.Push(DetailsRoute{ID: "5"})
	nav.Reset(DetailsRoute{ID: "99"})
	if nav.Depth() != 1 {
		t.Fatalf("expected Depth() == 1 after Reset, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "99"}) {
		t.Fatalf("expected Current() == DetailsRoute{99} after Reset, got %#v", nav.Current())
	}

	// Empty stack guard on Current() and Depth().
	emptyNav := &stackNavigator{
		getStack: func() []Route { return nil },
	}
	if emptyNav.Current() != nil {
		t.Errorf("expected Current() == nil on empty stack, got %#v", emptyNav.Current())
	}
	if emptyNav.Depth() != 0 {
		t.Errorf("expected Depth() == 0 on empty stack, got %d", emptyNav.Depth())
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
