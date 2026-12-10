# ✈️ Flight

Flight is a standard-compliant, wrapper-free stack-based navigation system for Kitex applications. By favoring a type-safe stack navigator (push/pop) over URL-based path routing, Flight provides a paradigm that matches terminal and desktop app design patterns and enforces strict keyboard focus containment to the active screen. Flight is port-neutral: the stack, hooks and routes are identical on the Terminal and GFX ports, and only the screens' element tags differ.

```go
type HomeRoute struct{}

type DetailsRoute struct{ ItemID string }

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	return flight.Stack(flight.StackProps{
		InitialRoute: HomeRoute{},
		RenderRoute: func(r flight.Route) kitex.Node {
			switch route := r.(type) {
			case DetailsRoute:
				return DetailsView.Props(route.ItemID)
			default:
				return HomeView()
			}
		},
	})
})
```

Screens call `flight.UseNavigation()` to get the `Navigator`, for example `nav.Push(DetailsRoute{ItemID: "42"})` and `nav.Pop()`.

## ✨ Features

- ✈️ **Type-safe stack navigation**: routes are user-defined structs with typed parameters, not URL strings.
- 🔒 **Keyboard focus containment**: Tab focus and keyboard interaction stay inside the top-most route screen.
- 📦 **Wrapper-free design**: the active route's raw DOM element is registered with `focus.Manager` via `UseElement()`, so no layout-breaking wrapper elements are added.
- 🪝 **Ergonomic hooks**: reach the navigator anywhere in the tree with `UseNavigation()`.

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

When a screen becomes active, Flight pushes a new `focus.Scope` pointing to its DOM node onto the `focus.Manager` stack. Keyboard tab/arrow navigation stays inside the active view, child components need no navigation wrappers, and the layout is not changed by extra VDOM nodes.

## Examples

- [`examples/term/flight`](../examples/term/flight/): a stack with push, pop and replace (`go run ./examples/term/flight`).
- [`examples/term/navigation`](../examples/term/navigation/): multi-screen navigation (`go run ./examples/term/navigation`).

## Learn more

- [Flight guide](../docs/ecosystem/flight.md)
- [Ecosystem overview](../docs/ecosystem/index.md)
- [Events and focus](../docs/core/events-and-focus.md)
