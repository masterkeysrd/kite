package flight

import (
	"fmt"
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitextest"
	"github.com/masterkeysrd/kite/internal/focus"
)

type HomeRoute struct{}
type DetailsRoute struct{ ID string }

func TestStackNavigation(t *testing.T) {
	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	doc.SetFocusHandle(fm)

	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	var nav Navigator

	HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "home"})
	})

	DetailsView := kitex.FC("DetailsView", func(props struct{ ID string }) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "details_" + props.ID})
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
				return kitex.Box(kitex.BoxProps{ID: "unknown"})
			}
		},
	})

	// 1. Initial Render
	kitex.Render(stack, container)

	if nav == nil {
		t.Fatal("expected UseNavigation to retrieve navigator")
	}
	if nav.CanPop() {
		t.Error("expected CanPop() to be false at initial root")
	}

	// Verify home is rendered
	first := container.FirstChild()
	if first == nil {
		t.Fatal("expected container to have children")
	}
	screen, ok := first.(dom.Element)
	if !ok {
		t.Fatalf("expected active screen element, got %T", first)
	}
	if screen.ID() != "home" {
		t.Errorf("expected active screen to be 'home', got %q", screen.ID())
	}

	// 2. Push DetailsRoute
	nav.Push(DetailsRoute{ID: "42"})
	if !nav.CanPop() {
		t.Error("expected CanPop() to be true after pushing route")
	}

	// Verify details rendered
	screen = container.FirstChild().(dom.Element)
	if screen.ID() != "details_42" {
		t.Errorf("expected active screen to be 'details_42', got %q", screen.ID())
	}

	// 3. Pop
	nav.Pop()
	if nav.CanPop() {
		t.Error("expected CanPop() to be false after popping back to root")
	}
	screen = container.FirstChild().(dom.Element)
	if screen.ID() != "home" {
		t.Errorf("expected active screen to return to 'home', got %q", screen.ID())
	}

	// 4. Pop beyond bounds (bounds check)
	nav.Pop()
	if nav.CanPop() {
		t.Error("expected CanPop() to remain false after popping beyond bounds")
	}
	screen = container.FirstChild().(dom.Element)
	if screen.ID() != "home" {
		t.Errorf("expected active screen to remain 'home' after popping beyond bounds, got %q", screen.ID())
	}

	// 5. Replace
	nav.Replace(DetailsRoute{ID: "99"})
	if nav.CanPop() {
		t.Error("expected CanPop() to be false when replacing sole root route")
	}
	screen = container.FirstChild().(dom.Element)
	if screen.ID() != "details_99" {
		t.Errorf("expected active screen to be replaced with 'details_99', got %q", screen.ID())
	}

	// 6. Reset from depth > 1
	nav.Push(DetailsRoute{ID: "100"})
	if !nav.CanPop() {
		t.Error("expected CanPop() to be true after push")
	}
	nav.Reset(HomeRoute{})
	if nav.CanPop() {
		t.Error("expected CanPop() to be false after Reset")
	}
	screen = container.FirstChild().(dom.Element)
	if screen.ID() != "home" {
		t.Errorf("expected active screen to be reset to 'home', got %q", screen.ID())
	}
}

func TestFocusScopeIsolation(t *testing.T) {
	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	doc.SetFocusHandle(fm)

	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{},
			kitex.Button(kitex.ButtonProps{ID: "outer-btn"}),
			Stack(StackProps{
				InitialRoute: HomeRoute{},
				RenderRoute: func(r Route) kitex.Node {
					return kitex.Box(kitex.BoxProps{ID: "screen"},
						kitex.Button(kitex.ButtonProps{ID: "inner-btn-1"}),
						kitex.Button(kitex.ButtonProps{ID: "inner-btn-2"}),
					)
				},
			}),
		)
	})

	kitex.Render(app(), container)

	scope := doc.ActiveScope()
	if scope == nil {
		t.Fatal("expected Document to provide ActiveScope()")
	}

	outerBtn := doc.GetElementByID("outer-btn")
	innerBtn1 := doc.GetElementByID("inner-btn-1")
	innerBtn2 := doc.GetElementByID("inner-btn-2")

	if outerBtn == nil || innerBtn1 == nil || innerBtn2 == nil {
		t.Fatal("expected buttons to be instantiated and reachable via GetElementByID")
	}

	screenEl := doc.GetElementByID("screen")

	// Verify that the focus scope is active
	activeScope := doc.ActiveScope()
	if activeScope == nil {
		t.Fatal("expected active focus scope")
	}
	if activeScope.Root != screenEl.Unwrap() {
		t.Errorf("expected active scope root to be screen element DOM node, got %v", activeScope.Root)
	}

	// Set focus to innerBtn1
	doc.Focus(innerBtn1)
	if doc.CurrentFocus() != innerBtn1 {
		t.Errorf("expected inner-btn-1 to be focused, got %v", doc.CurrentFocus())
	}

	// Cycle next: innerBtn1 -> innerBtn2
	doc.NextFocus()
	if doc.CurrentFocus() != innerBtn2 {
		t.Errorf("expected focus to move to inner-btn-2, got %v", doc.CurrentFocus())
	}

	// Cycle next: innerBtn2 -> innerBtn1 (should wrap within scope, skipping outerBtn!)
	doc.NextFocus()
	if doc.CurrentFocus() != innerBtn1 {
		t.Errorf("expected focus to wrap to inner-btn-1, got %v", doc.CurrentFocus())
	}
}

func TestNavigator_CurrentDepthAndPopToTop(t *testing.T) {
	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	doc.SetFocusHandle(fm)

	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	var nav Navigator

	HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "home"})
	})

	DetailsView := kitex.FC("DetailsView", func(props struct{ ID string }) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "details_" + props.ID})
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
				return kitex.Box(kitex.BoxProps{ID: "unknown"})
			}
		},
	})

	kitex.Render(stack, container)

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
	screen := container.FirstChild().(dom.Element)
	if screen.ID() != "home" {
		t.Errorf("expected active screen 'home' after PopToTop, got %q", screen.ID())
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

func TestNavigator_RapidAtomicUpdates(t *testing.T) {
	var nav Navigator

	HomeView := kitex.FC("RapidHomeView", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "home"},
			kitex.Button(kitex.ButtonProps{
				ID: "push-two",
				OnClick: func(_ *event.MouseEvent) {
					nav.Push(DetailsRoute{ID: "first"})
					nav.Push(DetailsRoute{ID: "second"})
				},
			}, kitex.Text("Push Two")),
		)
	})

	DetailsView := kitex.FC("RapidDetailsView", func(props struct{ ID string }) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "details_" + props.ID},
			kitex.Text("Details "+props.ID),
		)
	})

	h := kitextest.Render(t, Stack(StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(struct{ ID string }{ID: route.ID})
			default:
				return kitex.Box(kitex.BoxProps{})
			}
		},
	}))

	if nav.Depth() != 1 {
		t.Fatalf("expected initial Depth() == 1, got %d", nav.Depth())
	}

	h.ClickByID("push-two")

	if nav.Depth() != 3 {
		t.Fatalf("expected Depth() == 3 after rapid back-to-back pushes, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "second"}) {
		t.Fatalf("expected Current() == DetailsRoute{second}, got %#v", nav.Current())
	}

	// Pop once should land on the first pushed route, proving neither push was lost.
	nav.Pop()
	h.Flush()

	if nav.Depth() != 2 {
		t.Fatalf("expected Depth() == 2 after Pop, got %d", nav.Depth())
	}
	if nav.Current() != (DetailsRoute{ID: "first"}) {
		t.Fatalf("expected Current() == DetailsRoute{first}, got %#v", nav.Current())
	}
}

func TestNavigator_PopAtRootDoesNotReRender(t *testing.T) {
	var nav Navigator
	renders := 0

	HomeView := kitex.FC("RootNoopHome", func(_ kitex.NoProps) kitex.Node {
		nav = UseNavigation()
		return kitex.Box(kitex.BoxProps{ID: "home"}, kitex.Text("Home"))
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
		return kitex.Box(kitex.BoxProps{}, kitex.Text("Screen"))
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
