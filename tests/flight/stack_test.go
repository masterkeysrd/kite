package flight_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
	"github.com/masterkeysrd/kite/x/flight"
)

type HomeRoute struct{}
type DetailsRoute struct{ ID string }

func TestStackNavigation(t *testing.T) {
	doc := dom.NewDocument()
	fm := focus.NewManager(doc, event.NewDispatcher())
	doc.SetFocusHandle(fm)

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer tui.Render(nil, container)

	var nav flight.Navigator

	HomeView := kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
		nav = flight.UseNavigation()
		return tui.Box(tui.BoxProps{ID: "home"})
	})

	DetailsView := kitex.FC("DetailsView", func(props struct{ ID string }) kitex.Node {
		nav = flight.UseNavigation()
		return tui.Box(tui.BoxProps{ID: "details_" + props.ID})
	})

	stack := flight.Stack(flight.StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r flight.Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(struct{ ID string }{ID: route.ID})
			default:
				return tui.Box(tui.BoxProps{ID: "unknown"})
			}
		},
	})

	// 1. Initial Render
	tui.Render(stack, container)

	if nav == nil {
		t.Fatal("expected flight.UseNavigation to retrieve navigator")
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

	container := tui.Instantiate(tui.Div(tui.BoxProps{}), doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer tui.Render(nil, container)

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return tui.Box(tui.BoxProps{},
			tui.Button(tui.ButtonProps{ID: "outer-btn"}),
			flight.Stack(flight.StackProps{
				InitialRoute: HomeRoute{},
				RenderRoute: func(r flight.Route) kitex.Node {
					return tui.Box(tui.BoxProps{ID: "screen"},
						tui.Button(tui.ButtonProps{ID: "inner-btn-1"}),
						tui.Button(tui.ButtonProps{ID: "inner-btn-2"}),
					)
				},
			}),
		)
	})

	tui.Render(app(), container)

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

func TestNavigator_RapidAtomicUpdates(t *testing.T) {
	var nav flight.Navigator

	HomeView := kitex.FC("RapidHomeView", func(_ kitex.NoProps) kitex.Node {
		nav = flight.UseNavigation()
		return tui.Box(tui.BoxProps{ID: "home"},
			tui.Button(tui.ButtonProps{
				ID: "push-two",
				OnClick: func(_ *event.MouseEvent) {
					nav.Push(DetailsRoute{ID: "first"})
					nav.Push(DetailsRoute{ID: "second"})
				},
			}, kitex.Text("Push Two")),
		)
	})

	DetailsView := kitex.FC("RapidDetailsView", func(props struct{ ID string }) kitex.Node {
		nav = flight.UseNavigation()
		return tui.Box(tui.BoxProps{ID: "details_" + props.ID},
			kitex.Text("Details "+props.ID),
		)
	})

	h := tuitest.Render(t, flight.Stack(flight.StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r flight.Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(struct{ ID string }{ID: route.ID})
			default:
				return tui.Box(tui.BoxProps{})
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
