# ⚛️ Kitex

Kitex is a lightweight, reactive Virtual DOM (VDOM) framework for Kite. It provides a declarative, type-safe API for building complex UIs using functional components and hooks, similar to React. Kitex is port-neutral: the same components, hooks and reconciler run on the Terminal port (`term`) and on the GFX port (`gfx`); only the element tags, styles and the host that mounts the root differ.

## ✨ Features

- 🧩 **Functional Components**: Define reusable UI logic using `kitex.FC` (leaf components) or `kitex.FCC` (container components accepting `children ...kitex.Node`), with `kitex.NoProps` for components without props. Call `Comp()` / `Cont(children...)` for zero-value props or `Comp.Props(p)` / `Cont.Props(p, children...)` for explicit props.
- 🧱 **Typed Element Wrappers**: Build UIs with typed `ContainerTag` and `LeafTag` constructors for each port's elements, such as `Box`, `Span`, `Button`, `Table`, `UL`, `OL`, and `LI` in `term` and `View`, `Text`, `Button` and `TextInput` in `gfx`. Call `term.Box(term.BoxProps{...}, children...)` or `gfx.View(gfx.ViewProps{...}, children...)` for full props, or `term.Box.Style(s, children...)` / `gfx.View.Style(s, children...)` when only setting `Style`.
- 🪝 **Hooks**: Manage state and lifecycle with `UseState`, `UseRef`, `UseMemo`, `UseReducer`, and `UseCallback`.
- 🔄 **Efficient Reconciliation**: A high-performance diffing algorithm that updates only what changed in the real DOM.
- 🔑 **Keyed Lists**: Optimized list updates using unique keys to track element identity.
- 🛠 **DevTools Integration**: Deep integration with the Kite Web Inspector, including a dedicated **Components** tab.

## Custom hosts

Use `kitex.CreateHostRoot(host, container)` for a non-DOM tree. A `kitex.HostNode` is the port's own node handle, typically a pointer: handles must have comparable identity, and absent parents and siblings must be returned as `nil`. `InsertBefore` moves existing children and appends when the anchor is `nil`. `Schedule` must be safe to call from workers and enqueue the callback on the owning window's event loop.

Define port-specific elements with `kitex.NewHostElement(tag, create, update)`. The constructor it returns accepts typed props and optional children; a string `Key` field supplies reconciliation identity. `create` receives the host, and `update` receives the native handle and old/new props (`old == nil` on mount). Components, contexts, fragments and boundaries work on these elements without a document. The built-in `term` and `gfx` elements remain DOM-specific.

For tests, `kitextest.RenderWithHost(t, component())` mounts into a `*kitextest.MemoryNode`. Inspect `h.Container.Children` and call `h.Flush()` to drain only that host's queued tasks.

## 🚀 Getting Started

### Basic Usage

`Greeting` below uses only `kitex`, so it is identical on both ports. `Counter` uses the port's tags and styles, so each port has its own version, followed by the host that mounts it.

#### Terminal

```go
package main

import (
    "context"
    "log"

    "github.com/masterkeysrd/kite/kitex"
    "github.com/masterkeysrd/kite/term"
    "github.com/masterkeysrd/kite/term/backend/uv"
    "github.com/masterkeysrd/kite/term/style"
)

// GreetingProps configures Greeting.
type GreetingProps struct {
    Name string
}

// Greeting says hello. It uses no port tags, so it runs on any port.
var Greeting = kitex.FC("Greeting", func(p GreetingProps) kitex.Node {
    return kitex.Textf("Hello, %s!", p.Name)
})

// CounterStyle holds the styles of Counter.
type CounterStyle struct {
    Card, Button style.Style
}

var counterStyle = CounterStyle{
    Card: style.S().Padding(1, 1),

    Button: style.S().
        Padding(0, 2).
        Hover(style.S().Background(style.Hex("#334155"))),
}

// Counter counts button presses.
var Counter = kitex.FC("Counter", func(_ kitex.NoProps) kitex.Node {
    s := counterStyle
    count, setCount := kitex.UseState(0)

    increment := func() {
        setCount.Update(func(previous int) int {
            return previous + 1
        })
    }

    return term.Box.Style(s.Card,
        Greeting.Props(GreetingProps{Name: "Kite"}),
        kitex.Textf("Count: %d", count()),
        term.Button(term.ButtonProps{
            Style:   s.Button,
            OnPress: increment,
        },
            kitex.Text("Increment"),
        ),
    )
})

func main() {
    b, err := uv.New()
    if err != nil {
        log.Fatal(err)
    }

    app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
    term.CreateRoot(app).Render(Counter())

    if err := app.Run(context.Background()); err != nil {
        log.Fatal(err)
    }
}
```

#### GFX

```go
package main

import (
    "context"
    "log"

    "github.com/masterkeysrd/kite/gfx"
    "github.com/masterkeysrd/kite/gfx/style"
    "github.com/masterkeysrd/kite/kitex"
)

// GreetingProps configures Greeting.
type GreetingProps struct {
    Name string
}

// Greeting says hello. It uses no port tags, so it runs on any port.
var Greeting = kitex.FC("Greeting", func(p GreetingProps) kitex.Node {
    return kitex.Textf("Hello, %s!", p.Name)
})

var buttonHover = style.S().Background(style.Hex("#334155"))

// CounterStyle holds the styles of Counter.
type CounterStyle struct {
    Card, Button style.Style
}

var counterStyle = CounterStyle{
    Card: style.S().Padding(16),

    Button: style.S().
        Padding(8, 14).
        Hover(&buttonHover),
}

// Counter counts button presses.
var Counter = kitex.FC("Counter", func(_ kitex.NoProps) kitex.Node {
    s := counterStyle
    count, setCount := kitex.UseState(0)

    increment := func() {
        setCount.Update(func(previous int) int {
            return previous + 1
        })
    }

    return gfx.View.Style(s.Card,
        Greeting.Props(GreetingProps{Name: "Kite"}),
        kitex.Textf("Count: %d", count()),
        gfx.Button(gfx.ButtonProps{
            Style:   s.Button,
            OnPress: increment,
        },
            kitex.Text("Increment"),
        ),
    )
})

func main() {
    cfg := gfx.WindowConfig{Title: "Counter", Width: 320, Height: 200}
    err := gfx.Run(context.Background(), cfg, func(w *gfx.WindowHandle) {
        gfx.CreateRoot(w.Engine()).Render(Counter())
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

#### Composing components

Container components built with `kitex.FCC` receive their children after the props. This pair uses only `kitex`, so it also runs unchanged on both ports:

```go
package main

import "github.com/masterkeysrd/kite/kitex"

// TitledProps configures Titled.
type TitledProps struct {
    Title string
}

// Titled shows a title above its children. It uses only kitex, so it runs
// on any port.
var Titled = kitex.FCC("Titled", func(p TitledProps, children ...kitex.Node) kitex.Node {
    return kitex.Fragment(
        kitex.Text(p.Title),
        kitex.Fragment(children...),
    )
})

// Stack groups children and takes no props.
var Stack = kitex.FCC("Stack", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
    return kitex.Fragment(children...)
})

// Stats composes both containers.
var Stats = kitex.FC("Stats", func(_ kitex.NoProps) kitex.Node {
    return Stack(
        Titled.Props(TitledProps{Title: "Stats"},
            kitex.Text("42 sessions"),
        ),
    )
})
```

### Roots

`term.CreateRoot` and `gfx.CreateRoot` mount a 100% × 100% container and unmount its tree when the engine stops. Pass `term.WithContainerStyle(s)` (or the `gfx` equivalent) to replace the default style, or use `root.Container()` to access the underlying DOM element.

To embed a component in an existing DOM layout, use `root := term.CreateRootIn(container)` or `gfx.CreateRootIn(container)` and call `root.Unmount()` when done. `root.Render(nil)` clears the tree but allows another render; `root.Unmount()` permanently closes the root without detaching the container. The lower-level `Render(node, container)` and `Unmount(container)` of each port remain available.

## 🪝 Hooks

Kitex provides several standard hooks to manage component logic:

- **`UseState[T](initial T) (func() T, StateSetter[T])`**: Returns a getter and a `StateSetter[T]` handle (`type StateSetter[T any] func(T)`). Call `set(val)` directly to replace the state, or `set.Update(func(prev T) T)` for an atomic, goroutine-safe read-modify-write under the hook mutex. `StateSetter[T]` is directly assignable to `func(T)` callback props (e.g. `OnValueChange: setQuery`). Updating state triggers a re-render of the component.
- **`UseStateFunc[T](init func() T)`**: Pass a non-nil initializer to compute state only on mount. Returns the same getter and setter as `UseState`.
- **`UseRef[T](initial T) Ref[T]`**: Returns a persistent, mutable reference that doesn't trigger re-renders when modified.
- **`UseMemo[T](factory func() T, deps ...any) T`**: Memoizes an expensive calculation and re-runs it only when dependencies change (runs once on mount when called with no `deps`).
- **`UseReducer[S, A any](reducer func(S, A) S, initial S) (func() S, func(A))`**: Manages complex state logic using a reducer pattern. Returns a getter and a dispatch function.
- **`UseCallback[T any](callback T, deps ...any) T`**: Memoizes a callback function and returns the cached reference unless dependencies change (memoizes across component lifetime when called with no `deps`).
- **`UseEffect(effect func(), deps ...any)`**: Schedules a side effect to run asynchronously after the render is committed (runs once on mount when called with no `deps`).
- **`UseEffectCleanup(effect func() func(), deps ...any)`**: Schedules a side effect with a cleanup function that runs before the next effect run or on component destroy.
- **`UseEffectEveryRender(effect func())`** / **`UseEffectEveryRenderCleanup(effect func() func())`**: Schedules a post-commit side effect (with optional cleanup) to run after every render.
- **`UseAsyncEffect(effect func(ctx context.Context), deps ...any)`**: Schedules a cancellable asynchronous side effect managed by the host scheduler.
- **`UseLayoutEffect(effect func(), deps ...any)`**: Schedules a side effect that runs synchronously after reconciliation but before the layout is painted (runs once on mount when called with no `deps`).
- **`UseLayoutEffectCleanup(effect func() func(), deps ...any)`**: Schedules a layout side effect with a cleanup function.
- **`UseLayoutEffectEveryRender(effect func())`** / **`UseLayoutEffectEveryRenderCleanup(effect func() func())`**: Schedules a synchronous layout side effect (with optional cleanup) to run after every render.

### Port Convenience Hooks

Each port adds hooks built on the core primitives. `UseTimeout` and `UseInterval` live in `kitex`; the rest below are the Terminal port's `term.UseFocus`, `term.UseKey` and so on. The GFX port has its own set, such as `gfx.UseWindow`, `gfx.UseWindowState`, `gfx.UseViewport` and `gfx.UseTheme`, listed in the [GFX hooks guide](../docs/gfx/hooks.md).

- **`UseFocus(ref Ref[dom.Element]) bool`**: Tracks whether the referenced element currently has focus. Returns a reactive boolean.
- **`UseKey(combo string, handler func(), deps ...any)`**: Registers a shortcut such as `"ctrl+s"` for unconsumed keydowns. List captured values as dependencies. An empty combo or nil handler disables the shortcut; unmount removes it.
- **`UseKeyboard(handler func(event.KeyEvent), deps ...any)`**: Registers a global keyboard listener on the document. Automatically cleans up when the component is unmounted or when `deps` change.
- **`UseTimeout(handler func(), delay time.Duration, deps ...any)`** / **`UseInterval(handler func(), interval time.Duration, deps ...any)`**: Schedules one-shot or repeating callbacks on the host scheduler with automatic unmount cleanup.
- **`UseDocument() func() dom.Document`**: Returns a lazy getter for the component's owner document. Useful for building custom hooks that need document-level event subscriptions.
- **`UseElement() func() dom.Node`**: Returns a lazy getter for the underlying raw DOM node associated with the current component. Useful for retrieving the component's element inside side effects (e.g., to focus or measure it).
- **`UseViewportSize() geom.Size`**: Subscribes the component to viewport resize events and returns the current terminal size. Triggering a resize dynamically re-renders the component to support responsive layout restructuring.
- **`UseTerminal() func() terminal.Terminal`**: Returns a lazy getter for the terminal object associated with the current component.
- **`UseTitle(initialTitle string) (func() string, func(string))`**: Initializes and manages the terminal window title. Returns a getter and a setter; calling the setter automatically updates the window title.
- **`UseBell() func()`**: Returns a memoized callback function to trigger the terminal hardware bell without causing re-renders.

## 🌐 Context System

The Context system allows sharing values deep down the component tree without manually passing props through every level (avoiding "prop drilling").

`CreateContext[T]` accepts any Go value, including maps, slices and structs containing functions. Replace previously provided data instead of mutating it in place. Use `UseCallback` for stable closures or `EquatableProps` for custom equality.

### 1. Create a Context
```go
type Theme string
var ThemeContext = kitex.CreateContext[Theme]("light")
```

### 2. Provide a Value
Wrap your subtree with the context provider:
```go
ThemeContext.Provider("dark", 
    MyApp(),
)
```

### 3. Consume the Value
Call `UseContext` inside any functional component in the subtree:
```go
var ThemeLabel = kitex.FC("ThemeLabel", func(_ kitex.NoProps) kitex.Node {
    theme := kitex.UseContext(ThemeContext)
    return kitex.Text(string(theme))
})
```

When the provider value changes, only the components consuming the context (via `UseContext`) will re-render. Memoized wrapper components will not block this update, and the VDOM reconciler flattens the provider node to guarantee **zero DOM footprint** (no layout-breaking elements).

## 📝 Forms

On the Terminal port, Kitex provides a declarative `<form>` wrapper via `term.Form` to handle form submission and value collection. GFX has no `<form>` wrapper: build forms from controlled `gfx.TextInput` fields and the port-neutral [`form`](../form/) package, as the [profile editor example](../examples/gfx/form_demo/) does. Form controls (such as `term.Input`, `term.Checkbox`, `term.Radio`, and `term.Select`) must specify a `Name` attribute. When the form is submitted (either by pressing `Enter` on a single-line input field or clicking a button with `Type: "submit"`), the form automatically gathers the name-value mappings of all descendants and triggers `OnSubmit`.

### Example Form

```go
var UserForm = kitex.FC("UserForm", func(_ kitex.NoProps) kitex.Node {
    handleSubmit := func(data map[string]any) {
        fmt.Printf("Form submitted: %v\n", data)
    }

    return term.Form(term.FormProps{
        OnSubmit: handleSubmit,
    },
        term.Input(term.InputProps{
            Name:  "username",
            Value: "default_user",
        }),
        term.Checkbox(term.CheckboxProps{
            Name:    "agree",
            Checked: false,
        }),
        term.Button(term.ButtonProps{
            Type: "submit",
        }, kitex.Text("Submit")),
    )
})
```

## 🧰 Utilities

Kitex provides several ergonomic helpers to make VDOM construction cleaner, especially for declarative rendering:

- **`kitex.Map(items []D, fn func(D, int) Node) Node`**: Transforms a slice of data into a Node (a Fragment). Excellent for rendering keyed lists.
- **`kitex.Nodes(nodes ...Node) Node`**: Merges multiple nodes (including Fragments and individual nodes) into a single flat Fragment. Filters out `nil` values.
- **`kitex.If(cond bool, fn func() Node) Node`**: Conditionally renders a node if `cond` is true; otherwise, returns `Empty()` (which is safely ignored by Kitex).
- **`kitex.IfElse(cond bool, thenNode Node, elseNode Node) Node`**: Returns `thenNode` if true, or `elseNode` if false. Both branches are evaluated eagerly.
- **`kitex.IfElseFn(cond bool, thenFn, elseFn func() Node) Node`**: Lazily evaluates only `thenFn` when `cond` is true or `elseFn` when false, returning `Empty()` if the chosen closure is `nil` or returns `nil`.
- **`kitex.Fragment(children ...Node) Node`**: Returns the provided children grouped together as a single Node without introducing a wrapper element in the DOM.

### Example Utilities Usage

```go
var ItemList = kitex.FC("ItemList", func(props struct{ Items []string }) kitex.Node {
    return kitex.Fragment(
        kitex.If(len(props.Items) == 0, func() kitex.Node {
            return kitex.Text("No items found.")
        }),
        kitex.Map(props.Items, func(item string, idx int) kitex.Node {
            return kitex.Textf("%d: %s", idx, item)
        }),
    )
})
```

## 🛠 Developer Tools

When using Kitex, you can enable the **Components** inspector in the Kite Web Inspector. This provides a live view of your VDOM tree, including:

- **Component Hierarchy**: Inspect the nesting of functional components.
- **Hook State**: View the current values of all `UseState` and `UseRef` hooks.
- **Props**: See the properties passed to each component.
- **Source Tracking**: Jump directly to the file and line where a component or element was instantiated.

### Enabling DevTools

```go
package main

import (
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
)

// installTools works with either port: pass a *term.Engine or the engine of
// a GFX window (w.Engine()).
func installTools(eng inspector.Target) error {
	kitex.EnableDevMode = true
	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		return err
	}

	kitexdt.Register(insp)
	return nil
}
```

## 📖 Best Practices

- **Use Keys**: Always provide a unique `Key` prop when rendering lists of elements to ensure optimal reconciliation.
- **Keep Components Small**: Break down complex UIs into smaller, focused functional components.
- **Memoize Expensive Renders**: Use `UseMemo` for heavy computations or complex subtrees that don't change often.
