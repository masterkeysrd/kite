# ✈️ Flight

Flight is a standard-compliant, wrapper-free stack-based navigation system for Kitex applications. By favoring a type-safe stack navigator (push/pop) over URL-based path routing, Flight provides a paradigm that matches terminal and desktop app design patterns and enforces strict keyboard focus containment to the active screen. Flight is port-neutral: the stack, hooks and routes are identical on the Terminal and GFX ports, and only the screens' element tags differ.

## ✨ Features

- ✈️ **Type-Safe Stack Navigation**: Define routes as user-defined structs with type-safe parameters, rather than fragile URL/string path routing.
- 🔒 **Keyboard Focus Containment**: Seamlessly restricts Tab focus loop and keyboard interaction to the top-most/active route screen.
- 📦 **Wrapper-Free Design**: Focus containment registers the active route's underlying raw DOM element directly with `focus.Manager` via `UseElement()`, avoiding layout-breaking wrapper components like `<focus-scope>` or `<box>`.
- 🪝 **Ergonomic Hooks**: Access the navigator stack anywhere in the component tree with `UseNavigation()`.

## 🚀 Getting Started

### Basic Navigation

First, define your routes as structs. Concrete routes can hold parameters:

```go
package main

import (
	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/kitex"
)

// Define your routes
type HomeRoute struct{}
type DetailsRoute struct {
	ItemID string
}

// Parent App component rendering the stack
var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	return flight.Stack(flight.StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r flight.Route) kitex.Node {
			switch route := r.(type) {
			case HomeRoute:
				return HomeView()
			case DetailsRoute:
				return DetailsView.Props(route.ItemID)
			default:
				panic("unknown route")
			}
		},
	})
})
```

### Navigating Between Screens

Use the `flight.UseNavigation()` hook to access the `Navigator` interface and execute actions. The screens use each port's tags; the navigation calls are the same.

**Terminal:**

```go
package main

import (
	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
)

// ScreenStyle holds the styles shared by both screens.
type ScreenStyle struct {
	Screen style.Style
}

var screenStyle = ScreenStyle{
	Screen: style.S().Padding(1, 2),
}

// HomeView is the first screen.
var HomeView = kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
	s := screenStyle
	nav := flight.UseNavigation()

	openDetails := func() {
		// Push a new details route onto the stack
		nav.Push(DetailsRoute{ItemID: "42"})
	}

	return term.Box.Style(s.Screen,
		kitex.Text("Welcome Home"),
		term.Button(term.ButtonProps{OnPress: openDetails},
			kitex.Text("Go to Details"),
		),
	)
})

// DetailsView shows one item and can go back.
var DetailsView = kitex.FC("DetailsView", func(props string) kitex.Node {
	s := screenStyle
	nav := flight.UseNavigation()

	goBack := func() {
		// Pop the screen to return to the home screen
		nav.Pop()
	}

	return term.Box.Style(s.Screen,
		kitex.Text("Item Details: "+props),
		term.Button(term.ButtonProps{OnPress: goBack},
			kitex.Text("Go Back"),
		),
	)
})
```

**GFX:**

```go
package main

import (
	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// ScreenStyle holds the styles shared by both screens.
type ScreenStyle struct {
	Screen style.Style
}

var screenStyle = ScreenStyle{
	Screen: style.S().Padding(16),
}

// HomeView is the first screen.
var HomeView = kitex.FC("HomeView", func(_ kitex.NoProps) kitex.Node {
	s := screenStyle
	nav := flight.UseNavigation()

	openDetails := func() {
		// Push a new details route onto the stack
		nav.Push(DetailsRoute{ItemID: "42"})
	}

	return gfx.View.Style(s.Screen,
		kitex.Text("Welcome Home"),
		gfx.Button(gfx.ButtonProps{OnPress: openDetails},
			kitex.Text("Go to Details"),
		),
	)
})

// DetailsView shows one item and can go back.
var DetailsView = kitex.FC("DetailsView", func(props string) kitex.Node {
	s := screenStyle
	nav := flight.UseNavigation()

	goBack := func() {
		// Pop the screen to return to the home screen
		nav.Pop()
	}

	return gfx.View.Style(s.Screen,
		kitex.Text("Item Details: "+props),
		gfx.Button(gfx.ButtonProps{OnPress: goBack},
			kitex.Text("Go Back"),
		),
	)
})
```

## 🛠 Navigator API

The `Navigator` interface returned by `UseNavigation()` provides the following operations to manage the stack:

- **`Push(r Route)`**: Pushes a new route onto the stack, making it the active screen.
- **`Pop()`**: Pops the current top route from the stack, returning to the previous one (does nothing if only the initial route is present).
- **`PopToTop()`**: Pops all routes above the initial root route (no-op if depth is 1 or less).
- **`CanPop() bool`**: Reports whether the stack has more than one route (i.e., whether `Pop()` will navigate back).
- **`Current() Route`**: Returns the active top-most route on the stack, or `nil` if empty.
- **`Depth() int`**: Returns the number of routes currently on the stack.
- **`Replace(r Route)`**: Replaces the current top route with a new one.
- **`Reset(r Route)`**: Clears the stack entirely and sets the given route as the sole entry.

## 🔒 Keyboard Focus Isolation

Under the hood, Flight leverages Kitex's `UseElement()` and `UseLayoutEffectCleanup` hooks to obtain the raw DOM node of the active screen. When a screen becomes active, Flight pushes a new `focus.Scope` pointing to this DOM node onto the `focus.Manager` stack. This ensures:
- Keyboard tab/arrow navigation is locked inside the active view's boundary.
- Child components do not need to wrap themselves in arbitrary navigation UI wrappers.
- The layout is not broken by structural VDOM wrapping nodes.
