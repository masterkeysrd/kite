---
title: Hooks
description: Manage state, effects, context, and host services from a component.
---

> Import `term/ui` for Terminal examples and `gfx/ui` for GFX examples. Both use `ui`.
>
> `kitex.Use*` hooks work on every port. Examples that need port elements show Terminal and GFX tabs. Looking for port-specific hooks? See [Terminal hooks](../term/hooks.md) or [GFX hooks](../gfx/hooks.md).

## Rules of hooks

Hook slots belong to a mounted component instance. Even when two slots receive the same
node, their setters, context subscriptions and effect cleanups are independent. A setter
from an unmounted instance cannot update a later mount.

Call hooks at the top level of a component's render function, in the same order on every render, before any conditional return. Kitex identifies each hook by its **call position**, not its variable name:

- Don't call hooks inside an `if`, loop, event handler, or effect callback — call the hook during render and use its returned getter or setter later.
- For dynamic lists, give each row its own [component](components.md) and call its hooks there.

## State: replace a value or update the current one

`UseState(initial)` returns a **getter** (`func() T`) and a **setter** (`kitex.StateSetter[T]`). Read with `query()`, not `query`. Because the setter is directly assignable to a `func(T)` callback, you can pass it straight to input handlers:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
var filter = kitex.FC("Filter", func(kitex.NoProps) kitex.Node {
	query, setQuery := kitex.UseState("")

	handleClear := func() { setQuery("") }

	return kitex.Fragment(
		ui.Input(ui.InputProps{
			Value:         query(),
			OnValueChange: setQuery,
		}),
		ui.Button(ui.ButtonProps{
			OnPress: handleClear,
		}, kitex.Text("Clear")),
	)
})
```

<kite-platform label="GFX"></kite-platform>

```go
var filter = kitex.FC("Filter", func(kitex.NoProps) kitex.Node {
	query, setQuery := kitex.UseState("")

	handleClear := func() { setQuery("") }

	return kitex.Fragment(
		ui.TextInput(ui.TextInputProps{
			Value:    query(),
			OnChange: setQuery,
		}),
		ui.Button(ui.ButtonProps{
			OnPress: handleClear,
		}, kitex.Text("Clear")),
	)
})
```

</kite-platforms>

Use `set(next)` when replacing a value. When the next value depends on the previous one, use `set.Update` — it reads, transforms, and writes under one lock so concurrent goroutines never lose updates (whereas `set(count() + 1)` is not atomic). Keep the transform short and don't call the same slot's getter or setter inside it.

```go
var clock = kitex.FC("Clock", func(kitex.NoProps) kitex.Node {
	seconds, setSeconds := kitex.UseState(0)

	kitex.UseInterval(func() {
		setSeconds.Update(func(n int) int {
			return n + 1
		})
	}, time.Second)

	return kitex.Textf("Elapsed: %ds", seconds())
})
```

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-kitex-state" title="State updates" hint="Increment the counter, then reset it."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-kitex-state" title="State updates" hint="Increment the counter, then reset it."></kite-example>

</kite-platforms>

### Lazy initial state

Go evaluates `UseState(loadInitialItems())` on **every render**, even though Kitex only uses the first value. Pass the function itself to `UseStateFunc` for expensive synchronous initialization (runs once per mount; a `nil` initializer panics). For blocking I/O, use `UseAsyncEffect` instead.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
func loadInitialItems() []string {
	return strings.Fields("build test release")
}

var queue = kitex.FC("Queue", func(kitex.NoProps) kitex.Node {
	items, setItems := kitex.UseStateFunc(loadInitialItems)

	handleClear := func() { setItems(nil) }

	return ui.Button(ui.ButtonProps{
		OnPress: handleClear,
	}, kitex.Textf("Clear queue (%d)", len(items())))
})
```

<kite-platform label="GFX"></kite-platform>

```go
func loadInitialItems() []string {
	return strings.Fields("build test release")
}

var queue = kitex.FC("Queue", func(kitex.NoProps) kitex.Node {
	items, setItems := kitex.UseStateFunc(loadInitialItems)

	handleClear := func() { setItems(nil) }

	return ui.Button(ui.ButtonProps{
		OnPress: handleClear,
	}, kitex.Textf("Clear queue (%d)", len(items())))
})
```

</kite-platforms>

### Group transitions with a reducer

`UseReducer(reducer, initial)` returns a state getter and `dispatch(action)`. Use it when state transitions have rules worth testing independently of the UI:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
type Page struct {
	Number int
}

type Move int

func turnPage(p Page, by Move) Page {
	return Page{Number: max(1, p.Number+int(by))}
}

var pager = kitex.FC("Pager", func(kitex.NoProps) kitex.Node {
	page, dispatch := kitex.UseReducer(turnPage, Page{Number: 1})

	handlePrev := func() { dispatch(-1) }
	handleNext := func() { dispatch(1) }

	return kitex.Fragment(
		ui.Button(ui.ButtonProps{
			OnPress: handlePrev,
		}, kitex.Text("Previous")),
		kitex.Textf("Page %d", page().Number),
		ui.Button(ui.ButtonProps{
			OnPress: handleNext,
		}, kitex.Text("Next")),
	)
})
```

<kite-platform label="GFX"></kite-platform>

```go
type Page struct {
	Number int
}

type Move int

func turnPage(p Page, by Move) Page {
	return Page{Number: max(1, p.Number+int(by))}
}

var pager = kitex.FC("Pager", func(kitex.NoProps) kitex.Node {
	page, dispatch := kitex.UseReducer(turnPage, Page{Number: 1})

	handlePrev := func() { dispatch(-1) }
	handleNext := func() { dispatch(1) }

	return kitex.Fragment(
		ui.Button(ui.ButtonProps{
			OnPress: handlePrev,
		}, kitex.Text("Previous")),
		kitex.Textf("Page %d", page().Number),
		ui.Button(ui.ButtonProps{
			OnPress: handleNext,
		}, kitex.Text("Next")),
	)
})
```

</kite-platforms>

## Memoized values, callbacks, and refs

`UseMemo(factory, deps...)` caches a derived value; `UseCallback(fn, deps...)` caches a function. With no dependencies, the first result lasts for the mount.

- Pass the **values** read by the computation, not a getter function.
- Non-nil Go functions never compare equal as dependencies, so a function dependency always misses the cache.
- Publish a new slice/map when data changes — mutating a shared backing array also mutates what the previous dependency points to.

```go
type NamesProps struct {
	Names []string
}

var namesView = kitex.FC("Names", func(p NamesProps) kitex.Node {
	sorted := kitex.UseMemo(func() []string {
		names := slices.Clone(p.Names)
		slices.Sort(names)
		return names
	}, p.Names)

	return kitex.Text(strings.Join(sorted, ", "))
})
```

Use `UseCallback` when passing a handler to a memoized child or context consumer. Use `UseRef(initial)` for a persistent mutable `Current` value **without** scheduling a render (see [attaching a typed input ref](components.md#refs-versus-state)).

## Effects and async work

Setups run in tree order among siblings, children before parents. When a component is
removed, its layout and passive cleanups run synchronously, parent before child, before any
setup. For updates, all layout cleanups precede all layout setups in the commit task. One
macrotask runs the updated passive cleanups, then all passive setups. The root drains pending
passive work before another render, even when a layout effect schedules it. See the
[reconciler phases](../architecture/kitex-reconciler.md#phases).

`kitex.UseAsync(fn)` returns a `func()` handler. Each invocation runs `fn` on its own
goroutine. The handler can await a promise while the loop
continues processing input and frames. Unmount cancels its context and disables the handler.

```go
refresh := kitex.UseAsync(func(ctx context.Context) {
    items, err := promise.New(ctx, fetchItems).Await(ctx)
    if err == nil && ctx.Err() == nil {
        setItems(items)
    }
})
```

`promise.New` uses the worker pool. `promise.Go` starts a dedicated goroutine. Both
preserve context values and cancellation. Kitex setters are safe from either worker.
For DOM or app state, use [Update](../gfx/services.md#loop-ownership).

**Unlike React, omitting `deps` means once on mount, not after every render.** Pass dependencies to re-run when values change, or choose an `EveryRender` variant when work truly belongs on every render. Cleanup runs before the next setup and on unmount.

| Hook | When setup runs | Teardown |
| --- | --- | --- |
| `UseEffect` / `UseEffectCleanup` | After commit, on mount and changed dependencies | Only the `Cleanup` form returns a cleanup from setup |
| `UseEffectEveryRender` / `UseEffectEveryRenderCleanup` | After each committed render | Same cleanup rule; no dependency arguments |
| `UseLayoutEffect` / `UseLayoutEffectCleanup` | Synchronously after reconciliation, on mount and changed dependencies | Same cleanup rule; keep synchronous work short |
| `UseLayoutEffectEveryRender` / `UseLayoutEffectEveryRenderCleanup` | Synchronously after reconciliation on each render | Same cleanup rule; no dependency arguments |
| `UseAsyncEffect` | Starts background work after commit, on mount and changed dependencies | Kitex cancels its `context.Context` before restarting, on unmount, or when the scheduler stops |

Return the subscription's cancel function, **not the result of calling it**:

```go
var updateCount = kitex.FC("UpdateCount", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)

	kitex.UseEffectCleanup(func() func() {
		return feed.Subscribe(func() {
			setCount.Update(func(n int) int {
				return n + 1
			})
		})
	})

	return kitex.Textf("Updates: %d", count())
})
```

Cancellation is cooperative: switching `p.Messages` cancels the previous goroutine even if the old channel stays open. Pass the supplied `ctx` into network/I/O calls too.

```go
type FeedProps struct {
	Messages <-chan string
}

var ticker = kitex.FC("Feed", func(p FeedProps) kitex.Node {
	latest, setLatest := kitex.UseState("Waiting…")

	kitex.UseAsyncEffect(func(ctx context.Context) {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-p.Messages:
				if !ok || ctx.Err() != nil {
					return
				}
				setLatest(msg)
			}
		}
	}, p.Messages)

	return kitex.Text(latest())
})
```

## Share values with context

Create a context once with `CreateContext(defaultValue)`. `UseContext` reads and subscribes to the **nearest** provider (or the default when no provider wraps the component):

```go
var theme = kitex.CreateContext("light")

var themeLabel = kitex.FC("ThemeLabel", func(kitex.NoProps) kitex.Node {
	return kitex.Text(kitex.UseContext(theme))
})

var darkPanel = kitex.FC("DarkPanel", func(kitex.NoProps) kitex.Node {
	return theme.Provider("dark", themeLabel())
})
```

Context values need not be comparable. This provider shares both recent searches and a stable action (capturing `setRecent.Update`, never a stale slice):

```go
type History struct {
	Recent []string
	Add    func(string)
}

var history = kitex.CreateContext(History{})

var historyPanel = kitex.FCC("HistoryPanel", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
	recent, setRecent := kitex.UseState([]string(nil))

	add := kitex.UseCallback(func(entry string) {
		setRecent.Update(func(prev []string) []string {
			return append(slices.Clone(prev), entry)
		})
	})

	value := History{
		Recent: recent(),
		Add:    add,
	}
	return history.Provider(value, children...)
})

var historySummary = kitex.FC("HistorySummary", func(kitex.NoProps) kitex.Node {
	h := kitex.UseContext(history)
	return kitex.Textf("Recent searches: %d", len(h.Recent))
})
```

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-kitex-context" title="Context action" hint="Change the theme through a nested consumer."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-kitex-context" title="Context action" hint="Change the theme through a nested consumer."></kite-example>

</kite-platforms>

Mount `historyPanel(historySummary())` to connect them. Changed provider values notify subscribers:
- Publish new data instead of mutating a previously provided pointer, slice, or map.
- Export `func` fields (and `UseCallback` for stable identity) or implement [`EquatableProps`](components.md#when-kitex-can-skip-a-render); Kitex conservatively treats unexported `func` fields as unequal.

## Timers

`UseInterval(handler, interval)` calls `handler` every `interval`, like a `useInterval` hook on the web. Each tick calls the handler from the latest render, so it always sees current state and re-rendering never restarts the timer; only a new `interval` does. A zero or negative interval pauses it, the way `null` does on the web, and a positive value starts a fresh timer:

```go
kitex.UseInterval(tick, interval) // interval is 0 while paused
```

`UseTimeout(handler, delay, deps...)` schedules a one-shot callback that restarts when `delay` or its dependencies change — ideal for debouncing. Both timers stop on unmount:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
var preview = kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
	draft, setDraft := kitex.UseState("")
	shown, setShown := kitex.UseState("")
	text := draft()

	kitex.UseTimeout(func() {
		setShown(text)
	}, 200*time.Millisecond, text)

	return kitex.Fragment(
		ui.Input(ui.InputProps{
			Value:         text,
			OnValueChange: setDraft,
		}),
		kitex.Text(shown()),
	)
})
```

<kite-platform label="GFX"></kite-platform>

```go
var preview = kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
	draft, setDraft := kitex.UseState("")
	shown, setShown := kitex.UseState("")
	text := draft()

	kitex.UseTimeout(func() {
		setShown(text)
	}, 200*time.Millisecond, text)

	return kitex.Fragment(
		ui.TextInput(ui.TextInputProps{
			Value:    text,
			OnChange: setDraft,
		}),
		kitex.Text(shown()),
	)
})
```

</kite-platforms>

## Port-specific hooks

Host integrations such as keyboard shortcuts, viewport dimensions, window titles, and color scheme live in each port's package:

- **[Terminal hooks](../term/hooks.md)** — `ui.UseKey`, `ui.UseKeyboard`, `ui.UseFocus`, `ui.UseWindowFocus`, `ui.UseViewportSize`, `ui.UseColorScheme`, `ui.UseTitle`, `ui.UseBell`, `ui.UseProgressBar`, `ui.UseProgramResume`, `ui.UseElement`, `ui.UseDocument`, `ui.UseTerminal`, and `ui.UseClipboard`.
- **[GFX hooks](../gfx/hooks.md)** — `ui.UseColorScheme` and `ui.UseDocument`.
