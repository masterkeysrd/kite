# ⚛️ Kitex

Kitex is a lightweight, reactive Virtual DOM framework for Kite. It gives you a declarative, type-safe API built on functional components and hooks, similar to React. Kitex is port-neutral: the same components, hooks and reconciler run on the Terminal port (`term`) and on the GFX port (`gfx`); only the element tags, styles and the host that mounts the root differ.

```go
type CounterProps struct{ Label string }

// Counter uses only kitex, so it runs unchanged on both ports.
var Counter = kitex.FC("Counter", func(p CounterProps) kitex.Node {
    count, setCount := kitex.UseState(0)

    kitex.UseInterval(func() {
        setCount.Update(func(n int) int {
            return n + 1
        })
    }, time.Second)

    return kitex.Textf("%s: %d", p.Label, count())
})
```

## ✨ Features

- 🧩 **Functional components**: `kitex.FC` for leaf components and `kitex.FCC` for containers that accept children. `kitex.NoProps` marks components without props; call `Comp()` or `Comp.Props(p)`.
- 🧱 **Typed element wrappers**: each port exposes typed tags such as `ui.Box` and `ui.Button`, with `Tag.Style(s, children...)` as a shortcut.
- 🪝 **Hooks**: state, refs, memoization, reducers, effects, layout effects, timers and context. See the [hooks guide](../docs/kitex/hooks.md).
- 🔄 **Efficient reconciliation** with keyed lists, so only what changed reaches the real DOM.
- 🌐 **Context** (`CreateContext`, `Provider`, `UseContext`) shares values down the tree without prop drilling.
- 🧰 **Utilities**: `Map`, `Nodes`, `If`, `IfElse`, `IfElseFn` and `Fragment` keep render code declarative.
- 🛠 **DevTools integration**: a **Components** tab shows the component tree, hook state, props and source locations (`kitex/kitexdt`).

## Roots and custom hosts

Both ports use `ui.CreateRoot(container)` to render into an existing element.
With `term/ui`, `ui.CreateRoot(eng.Document().Body())` mounts until engine stop.
With `gfx/ui`, `ui.CreateRoot(win.Body())` mounts until window destruction.
Call `Unmount` for roots on application-owned elements. For a non-DOM tree, use
`kitex.CreateRoot(host, container)` with `kitex.NewHostElement`, and test it with
`kitextest.Render`.

## Examples

Run any of these with `go run ./examples/<port>/<name>`.

- [`examples/term/kitex`](../examples/term/kitex/): components and hooks in the terminal.
- [`examples/term/navigation`](../examples/term/navigation/): multi-screen terminal app.
- [`examples/gfx/counter`](../examples/gfx/counter/): the smallest GFX component (`go run ./examples/gfx/counter`).
- [`examples/gfx/todo`](../examples/gfx/todo/) and [`examples/gfx/dashboard`](../examples/gfx/dashboard/): larger GFX apps.
- [`examples/gfx/form_demo`](../examples/gfx/form_demo/): controlled inputs with the [`form`](../form/) package.

## Learn more

- [Components and rendering](../docs/kitex/components.md) and [hooks](../docs/kitex/hooks.md)
- Port hooks: [Terminal](../docs/term/hooks.md) · [GFX](../docs/gfx/hooks.md)
- [Writing Kite code](../docs/getting-started/code-style.md): style, structure and behavior conventions
- [DevTools](../docs/tooling/devtools.md), [Kitex architecture](../docs/architecture/kitex-and-tooling.md) and [the reconciler](../docs/architecture/kitex-reconciler.md)
- [Testing](../docs/term/testing.md) with `kitex/kitextest`
