---
title: Components
description: Define Kitex components, reconcile keyed children, and manage root lifetime.
---

> Import `term/ui` for Terminal examples and `gfx/ui` for GFX examples. Both use `ui`.
>
> The component model is the same on every port. Examples that need port elements show Terminal and GFX tabs; see [GFX elements](../gfx/elements.md) for the GFX tags.

## Node reuse and identity

A `kitex.Node` describes UI, not a mounted occurrence. Treat its props and children as
read-only. `Children()` reports declared children, not a component's rendered output.
The same node can appear twice, including in different roots. Each occurrence has its own
host output, state, effects and subscriptions. An explicit ref still has only one `Current`
slot; use distinct refs to retain both host elements.

Within one parent, a key identifies a sibling across reordering. Unkeyed children match
by position, including an aligned suffix when siblings are inserted before it.
Changing type, key or parent mounts a new occurrence. Unmounting one root
does not invalidate descriptors held by another.

## Declare a component, then create nodes

`kitex.FC` defines a component. Its render function takes one props value and returns a `kitex.Node` describing the UI. Calling the resulting component creates a node; Kitex calls the render function when it needs the subtree. Declare the component once, usually in a package variable. Re-registering it inside another render repeats setup such as inspecting the props type for a key.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
type RowProps struct {
	Key   string
	Title string
}

var row = kitex.FC("TaskRow", func(p RowProps) kitex.Node {
	return ui.Box(ui.BoxProps{}, kitex.Text(p.Title))
})

var heading = kitex.FC("Heading", func(kitex.NoProps) kitex.Node {
	return kitex.Text("Tasks")
})
```

<kite-platform label="GFX"></kite-platform>

```go
type RowProps struct {
	Key   string
	Title string
}

var row = kitex.FC("TaskRow", func(p RowProps) kitex.Node {
	return ui.Box(ui.BoxProps{}, kitex.Text(p.Title))
})

var heading = kitex.FC("Heading", func(kitex.NoProps) kitex.Node {
	return kitex.Text("Tasks")
})
```

</kite-platforms>

Call `heading()` for a component with no props (`kitex.NoProps` is `struct{}`). Call `row.Props(RowProps{Key: "t1", Title: "Review patch"})` to pass props. `row()` is also valid: it passes the zero value of `RowProps`, not the last props used.

## Accept children with FCC

Use `kitex.FCC` when the caller supplies part of the UI. Children are variadic nodes, separate from props. A card can decide where to place them without knowing which components they are:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-kitex-card" title="Keyed task card" hint="Move the last task to the front."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-kitex-card" title="Keyed task card" hint="Move the last task to the front."></kite-example>

</kite-platforms>

`card(child1, child2)` uses zero-value card props; `card.Props(p, child1, child2)` supplies a title. `Fragment` groups siblings without inserting a DOM element. Use a `Box` instead when the group needs its own layout or event listeners.

## Render conditionals and keyed lists

`kitex.Map` returns a fragment, not a slice: pass its result as **one child**, without `...`. Put the key on the outer node returned by the mapper. For a component, Kitex reads the `Key string` field from its props.

```go
type Task struct {
	ID    string
	Title string
}

func taskList(tasks []Task) kitex.Node {
	return kitex.Fragment(
		kitex.If(len(tasks) == 0, func() kitex.Node {
			return kitex.Text("No tasks")
		}),
		kitex.Map(tasks, func(t Task, _ int) kitex.Node {
			return row.Props(RowProps{
				Key:   t.ID,
				Title: t.Title,
			})
		}),
	)
}
```

Use a stable ID unique among siblings. If a new task is inserted first, every later index changes, but each ID still identifies the same row. Local state (for example, whether a row is expanded) follows the task, not its old screen position.

An ordinary Go `if` works too. `Map` skips `nil` results and element children can be `nil`. `If(false, fn)` instead returns `Empty()`: it draws nothing but preserves a virtual sibling position. `IfElse` takes two already-evaluated nodes; `IfElseFn` calls only the selected branch. Keep [hooks](hooks.md) out of branch and mapper callbacks; put per-row hooks inside the row component.

## When Kitex can skip a render

On a parent update, Kitex can reuse a component's previous subtree if its props compare equal. This is an optimization for larger subtrees; small ones simply render again. Safely comparable props, such as a struct of strings and ints, use Go equality. Other props use a depth-limited reflection comparison. If equality cannot be established, Kitex renders. For function props, `UseCallback` keeps a closure's identity stable until its dependencies change.

Props equality does **not** suppress a component's own `UseState` or `UseReducer` updates, or changes from a subscribed `UseContext`. For `FCC`, non-empty passed children on either the previous or current render also bypass the shortcut: the parent may have changed the children without changing the props.

For complex props on a frequently updated path, implement `kitex.EquatableProps`. Compare everything that affects output **or behavior**. Here the only field is an ordered list of labels, so the standard library's `slices.Equal` suffices:

```go
type LabelsProps struct {
	Labels []string
}

var _ kitex.EquatableProps = LabelsProps{}

func (p LabelsProps) Equal(other any) bool {
	q, ok := other.(LabelsProps)
	return ok && slices.Equal(p.Labels, q.Labels)
}
```

## Refs versus state

Use [state](hooks.md) for a value that should change what the user sees. Use `UseRef` for a handle needed later by an effect or event handler. `Current` persists across renders; assigning it doesn't schedule one. A ref attached to an element is set when the element mounts and reset to its zero value when the element unmounts or the ref moves off it, as in React, so a ref never keeps a removed element alive. This component attaches a typed ref (`kitex.Ref[*element.InputElement]` on Terminal, `kitex.Ref[*element.TextInputElement]` on GFX) to the input, then focuses the mounted element when the button is pressed:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-kitex-ref" title="Input ref" hint="Click Focus input and type."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-kitex-ref" title="Input ref" hint="Click Focus input and type."></kite-example>

</kite-platforms>

Use `kitex.CreateRef[T]()` outside a render when the **caller** owns the handle. Keep that ref and pass it in; creating a new one on every render defeats its purpose.

## Error boundaries

Wrap a subtree that should fail independently. Crash the preview below to see `OnError` log the failure while the outer document switcher stays alive, then recover with **Retry preview** or by switching to **Doc B** (`ResetKeys`):

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-kitex-error-boundary" title="Error boundary" hint="Crash the preview, watch OnError count it while the switcher stays alive, then click Retry preview or switch to Doc B."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-kitex-error-boundary" title="Error boundary" hint="Crash the preview, watch OnError count it while the switcher stays alive, then click Retry preview or switch to Doc B."></kite-example>

</kite-platforms>

<!-- genref:start props pkg=kitex type=ErrorBoundaryProps details="Props (`kitex.ErrorBoundaryProps`)" -->
<details>
<summary>Props (<code>kitex.ErrorBoundaryProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Fallback` | `func(err any, reset func()) Node` | Renders replacement UI until reset. |
| `Key` | `string` | Identifies the boundary among its siblings. |
| `ResetKeys` | `[]any` | Trigger a retry on change. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnError` | `func(err any, stack []byte)` | Receives a panic and its stack. |

</details>
<!-- genref:end -->

- **Fresh remount on retry:** Calling `reset()` (from a handler or a background goroutine) or changing `ResetKeys` queues a fresh mount on the rendering thread—child state and effects start over. Without `Fallback`, the failed slot renders nothing.
- **Fallback panics bubble up:** A panic inside `Fallback` propagates to the next enclosing boundary rather than re-entering the same one.
- **Render-only scope:** Boundaries catch panics during mounting, reconciliation, and state-driven re-renders—not in event handlers, layout or post-commit effects, or async goroutines. Because Go evaluates arguments before calling `ErrorBoundary`, keep fallible logic inside the child's render function rather than in prop expressions.

- **Uncaught render panic:** The host keeps its previous output. The panic reaches the caller
  of the scheduled work, the root discards its instances, and the next render mounts afresh.

## Root ownership

To start the `CardDemo` component above, create an engine for your port, mount a root on it, and pass a context whose cancellation ends the event loop:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
func run(ctx context.Context) error {
	b, err := uv.New()
	if err != nil {
		return err
	}

	eng := term.New(b)
	root := ui.CreateRoot(eng.Document().Body())
	root.Render(CardDemo())

	return eng.Run(ctx)
}
```

<kite-platform label="GFX"></kite-platform>

```go
func run(ctx context.Context, b backend.Backend) error {
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		return err
	}
	w := app.CreateWindow(gfx.WindowConfig{Title: "Tasks"})
	root := ui.CreateRoot(w.Body())
	root.Render(CardDemo())
	w.Open()
	return app.Run(ctx)
}
```

</kite-platforms>

- `ui.CreateRoot(container)` renders into the element without replacing it. A nil container
  yields an inert root. The terminal runtime unmounts its body root on stop. A GFX window
  unmounts its body root on destruction. Without a document loop, call `root.Unmount()`
  yourself even for a body root.
- For an application-owned pane, keep the root returned by `ui.CreateRoot(container)`
  and unmount it when the pane closes. Custom hosts use `kitex.CreateRoot(host, container)`.
- `root.Render(next)` schedules the latest node on the host loop. Passing `nil` clears the
  rendered tree while keeping the root reusable.
- `root.Unmount()` synchronously cleans up and permanently closes the root without detaching
  its container. Later renders and extra unmounts are no-ops.
