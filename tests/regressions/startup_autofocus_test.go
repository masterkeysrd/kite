// Regression tests for focus — covers startup and stack navigation.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

// TestRegression_StartupAutofocus verifies that the first focusable element
// is automatically focused on the first frame, and its cursor is shown.
func TestRegression_StartupAutofocus(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	inp := element.NewInput(env.Document(), "initial")
	env.Mount(inp)

	domtest.Expect(t, inp).ToNotBeFocused()
	if env.Document().Body() != inp || env.ActiveElement() != inp || env.HasFocus(inp) {
		t.Fatal("expected only the mounted body fallback before the first frame")
	}

	// Trigger the first frame.
	env.RenderFrame()

	// 1. Focus should be on the input.
	domtest.Expect(t, inp).ToBeFocused()

	// 2. The hardware cursor should be visible in the backend.
	termtest.Expect(t, inp).ExpectHardwareCursorVisible(env)
}

// TestRegression_StackNavigation_FocusTransition verifies that when navigation swaps screens,
// the focus manager blurs the disconnected element and automatically focuses the first
// focusable child in the new scope even if the autofocus target (the route root) is not focusable.
func TestRegression_StackNavigation_FocusTransition(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	// 1. Initial screen structure
	container := element.NewBox(env.Document())
	env.Mount(container)

	btn1 := element.NewButton(env.Document())
	screen1 := element.Box(btn1)
	container.AppendChild(screen1)

	env.Flush()

	// Initial autofocus should focus btn1
	if env.ActiveElement() != btn1 {
		t.Fatalf("expected btn1 to be focused initially, got %v", env.ActiveElement())
	}

	// 2. Navigate: unmount screen1, mount screen2
	container.RemoveChild(screen1)

	btn2 := element.NewButton(env.Document())
	screen2 := element.Box(btn2)
	container.AppendChild(screen2)

	// Mimic flight.Stack pushing the new route's scope
	scope := &dom.FocusScope{
		Root:      screen2,
		Autofocus: screen2,
	}
	env.Document().PushScope(scope)

	env.Flush()

	// Focus should have transitioned to btn2
	if env.ActiveElement() != btn2 {
		t.Fatalf("expected focus to transition to btn2, got %v", env.ActiveElement())
	}
}

// TestRegression_StackNavigation_UseKeyboard verifies that key hooks inside
// routed screens are registered correctly and handle keystrokes like Esc.
func TestRegression_StackNavigation_UseKeyboard(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 80, Height: 24})
	defer env.Close()

	container := element.NewBox(env.Document())
	env.Mount(container)

	type Route1 struct{}
	type Route2 struct{}

	var nav flight.Navigator

	View1 := kitex.FC("View1", func(_ kitex.NoProps) kitex.Node {
		nav = flight.UseNavigation()
		ui.UseKeyboard(func(e event.KeyEvent) {
			t.Logf("View1 received key: %s (code: %d)", e.Text, e.Code)
			if e.MatchString("enter") {
				t.Log("View1 enter matched, pushing Route2")
				nav.Push(Route2{})
			}
		}, nav)

		cancelActivation := func(e *event.KeyEvent) {
			if e.MatchString("enter") {
				e.PreventDefault()
			}
		}

		return ui.Box(ui.BoxProps{},
			ui.Button(ui.ButtonProps{
				ID:        "btn1",
				OnKeyDown: cancelActivation,
				OnClick: func(e *event.MouseEvent) {
					nav.Push(Route2{})
				},
			}),
		)
	})

	View2 := kitex.FC("View2", func(_ kitex.NoProps) kitex.Node {
		nav = flight.UseNavigation()
		ui.UseKeyboard(func(e event.KeyEvent) {
			t.Logf("View2 received key: %s (code: %d)", e.Text, e.Code)
			if e.MatchString("esc") || e.MatchString("escape") {
				t.Log("View2 esc matched, popping")
				nav.Pop()
			}
		}, nav)

		return ui.Box(ui.BoxProps{},
			ui.Button(ui.ButtonProps{
				ID: "btn2",
				OnClick: func(e *event.MouseEvent) {
					nav.Pop()
				},
			}),
		)
	})

	app := flight.Stack(flight.StackProps{
		InitialRoute: Route1{},
		RenderRoute: func(r flight.Route) kitex.Node {
			switch r.(type) {
			case Route1:
				return View1()
			case Route2:
				return View2()
			default:
				return ui.Box(ui.BoxProps{})
			}
		},
	})

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(app)
	env.Flush()

	// Initial screen should render and focus btn1
	btn1 := env.Document().GetElementByID("btn1")
	if btn1 == nil {
		t.Fatal("expected btn1 to be rendered")
	}
	if env.ActiveElement() != btn1 {
		t.Fatalf("expected btn1 to be focused, got %v", env.ActiveElement())
	}

	// Press Enter to push Route2
	env.SendKey(key.Key{Code: 13}) // Enter
	env.Flush()

	// Verify details screen is loaded and btn2 is focused
	btn2 := env.Document().GetElementByID("btn2")
	if btn2 == nil {
		t.Fatal("expected btn2 to be rendered")
	}
	if env.ActiveElement() != btn2 {
		t.Fatalf("expected btn2 to be focused after push, got %v", env.ActiveElement())
	}

	// Press Esc to pop back to Route1
	env.SendKey(key.Key{Code: 27}) // Escape
	env.Flush()

	// Verify we are back on Route1 and btn1 is focused again
	btn1AfterPop := env.Document().GetElementByID("btn1")
	if btn1AfterPop == nil {
		t.Fatal("expected btn1 to be rendered after pop")
	}
	if env.ActiveElement() != btn1AfterPop {
		t.Fatalf("expected focus to return to btn1 after escape, got %v", env.ActiveElement())
	}
}
