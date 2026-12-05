---
title: Hooks
description: Manage state, effects, context, and host services from a component.
---

> `kitex.Use*` hooks work on every port. Examples that need port elements show Terminal and GFX tabs. Hooks in the `term` package, such as `term.UseKeyboard` and `term.UseColorScheme`, are terminal-only; the GFX port has no equivalents yet. Listen to GFX input with element handlers such as `OnKeyDown` instead.

## Rules of hooks

Call hooks at the top level of a Kitex component's render function, in the same order on every render, before any conditional return. Kitex associates each hook with its **position** in that component, not its variable name. Don't call hooks inside an `if`, a loop, an event handler, or an effect callback. Instead, call the hook during render and use the value or function it returns later. For a list, give each row its own [component](components.md) and call its hooks there.

## State: replace a value or update the current one

`UseState(initial)` returns a **getter** (`func() T`) and a **setter** (`kitex.StateSetter[T]`). Read with `query()`, not `query`. The setter is callable and assignable directly to a `func(T)` callback; no wrapper is needed for an input:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
var filter = kitex.FC("Filter", func(kitex.NoProps) kitex.Node {
    query, setQuery := kitex.UseState("")
    return kitex.Fragment(
        term.Input(term.InputProps{Value: query(), OnValueChange: setQuery}),
        term.Button(term.ButtonProps{OnPress: func() { setQuery("") }}, kitex.Text("Clear")),
    )
})
```

<kite-platform label="GFX"></kite-platform>

```go
var filter = kitex.FC("Filter", func(kitex.NoProps) kitex.Node {
    query, setQuery := kitex.UseState("")
    return kitex.Fragment(
        gfx.TextInput(gfx.TextInputProps{Value: query(), OnChange: setQuery}),
        gfx.Button(gfx.ButtonProps{OnPress: func() { setQuery("") }}, kitex.Text("Clear")),
    )
})
```

</kite-platforms>

Use `set(next)` when you know the replacement. When the next value depends on the previous one, use `set.Update`: it reads, transforms, and writes under one lock, so concurrent goroutines don't lose increments. A separate `set(count() + 1)` is not atomic. Keep the transformation short and don't call the same slot's getter or setter from inside it.

```go
var clock = kitex.FC("Clock", func(kitex.NoProps) kitex.Node {
    seconds, setSeconds := kitex.UseState(0)
    kitex.UseInterval(func() {
        setSeconds.Update(func(n int) int { return n + 1 })
    }, time.Second)
    return kitex.Textf("Elapsed: %ds", seconds())
})
```

<kite-example name="doc-kitex-state" title="State updates" hint="Increment the counter, then reset it."></kite-example>

### Lazy initial state

Go evaluates `UseState(loadInitialItems())` on **every render**, even though Kitex only uses the first value. Pass the function itself to `UseStateFunc` for expensive synchronous initialization. A non-nil initializer runs once per mount. Passing a `nil` initializer panics on any render, even after the state has been initialized. The getter and `StateSetter` are identical to `UseState`'s. For blocking I/O, use an async effect instead.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
func loadInitialItems() []string { return strings.Fields("build test release") }

var queue = kitex.FC("Queue", func(kitex.NoProps) kitex.Node {
    items, setItems := kitex.UseStateFunc(loadInitialItems)
    return term.Button(term.ButtonProps{OnPress: func() { setItems(nil) }},
        kitex.Textf("Clear queue (%d)", len(items())),
    )
})
```

<kite-platform label="GFX"></kite-platform>

```go
func loadInitialItems() []string { return strings.Fields("build test release") }

var queue = kitex.FC("Queue", func(kitex.NoProps) kitex.Node {
    items, setItems := kitex.UseStateFunc(loadInitialItems)
    return gfx.Button(gfx.ButtonProps{OnPress: func() { setItems(nil) }},
        kitex.Textf("Clear queue (%d)", len(items())),
    )
})
```

</kite-platforms>

### Group transitions with a reducer

`UseReducer(reducer, initial)` returns a state getter and `dispatch(action)`. Use it when a transition has rules worth testing independently of the UI:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
type Page struct{ Number int }
type Move int

func turnPage(p Page, by Move) Page {
    return Page{Number: max(1, p.Number + int(by))}
}

var pager = kitex.FC("Pager", func(kitex.NoProps) kitex.Node {
    page, dispatch := kitex.UseReducer(turnPage, Page{Number: 1})
    return kitex.Fragment(
        term.Button(term.ButtonProps{OnPress: func() { dispatch(-1) }}, kitex.Text("Previous")),
        kitex.Textf("Page %d", page().Number),
        term.Button(term.ButtonProps{OnPress: func() { dispatch(1) }}, kitex.Text("Next")),
    )
})
```

<kite-platform label="GFX"></kite-platform>

```go
type Page struct{ Number int }
type Move int

func turnPage(p Page, by Move) Page {
    return Page{Number: max(1, p.Number + int(by))}
}

var pager = kitex.FC("Pager", func(kitex.NoProps) kitex.Node {
    page, dispatch := kitex.UseReducer(turnPage, Page{Number: 1})
    return kitex.Fragment(
        gfx.Button(gfx.ButtonProps{OnPress: func() { dispatch(-1) }}, kitex.Text("Previous")),
        kitex.Textf("Page %d", page().Number),
        gfx.Button(gfx.ButtonProps{OnPress: func() { dispatch(1) }}, kitex.Text("Next")),
    )
})
```

</kite-platforms>

## Memoized values, callbacks, and refs

`UseMemo(factory, deps...)` caches the factory's result. `UseCallback(fn, deps...)` caches the function itself. Both compare dependencies in order, element by element, using `==` for comparable types (including pointers by identity) and structural comparison (still comparing pointers by identity) otherwise; with no dependencies the first result lasts for the mount. Pass the **values** used by the computation, not a getter function. Non-nil Go functions never compare equal as dependencies, so a function used as a dependency causes a cache miss even if it is a stable callback.

```go
type NamesProps struct{ Names []string }

var namesView = kitex.FC("Names", func(p NamesProps) kitex.Node {
    sorted := kitex.UseMemo(func() []string {
        names := slices.Clone(p.Names)
        slices.Sort(names)
        return names
    }, p.Names)
    return kitex.Text(strings.Join(sorted, ", "))
})
```

Publish a new slice when data changes: mutating the old backing array also changes what the previous dependency points to. Use `UseCallback` when passing a handler to a memoized child or context consumer (below). Use `UseRef(initial)` when you want a persistent mutable `Current` value, **without** scheduling a render. See [attaching a typed input ref](components.md#refs-versus-state).

## Effects and async work

**Unlike React, omitting `deps` means once on mount, not after every render.** Supply dependencies to repeat work when their values change. Choose an `EveryRender` variant only when the work really must follow each render. Cleanup runs before the next setup and on unmount.

| Hook | When setup runs | Teardown |
| --- | --- | --- |
| `UseEffect` / `UseEffectCleanup` | After commit, on mount and changed dependencies | Only the `Cleanup` form returns a cleanup from setup |
| `UseEffectEveryRender` / `UseEffectEveryRenderCleanup` | After each committed render | Same cleanup rule; no dependency arguments |
| `UseLayoutEffect` / `UseLayoutEffectCleanup` | Synchronously after reconciliation, on mount and changed dependencies | Same cleanup rule; keep synchronous work short |
| `UseLayoutEffectEveryRender` / `UseLayoutEffectEveryRenderCleanup` | Synchronously after reconciliation on each render | Same cleanup rule; no dependency arguments |
| `UseAsyncEffect` | Starts background work after commit, on mount and changed dependencies | Kitex cancels its `context.Context` before restarting, on unmount, or when the scheduler stops |

Return the subscription's cancel function, **not the result of calling it**. This component counts updates from an application-owned `feed` for as long as it is mounted. `feed.Subscribe` returns a function that cancels the subscription:

```go
var updateCount = kitex.FC("UpdateCount", func(kitex.NoProps) kitex.Node {
    count, setCount := kitex.UseState(0)
    kitex.UseEffectCleanup(func() func() {
        cancel := feed.Subscribe(func() {
            setCount.Update(func(n int) int { return n + 1 })
        })
        return cancel
    })
    return kitex.Textf("Updates: %d", count())
})
```

Cancellation is cooperative. Here switching feeds cancels the old wait even if its channel never closes. For a network call, pass the supplied context into the request too.

```go
type FeedProps struct{ Messages <-chan string }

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

Create the context once. `UseContext` reads and subscribes to the **nearest** provider of that context. Without one, it returns the default passed to `CreateContext`:

```go
var theme = kitex.CreateContext("light")
var themeLabel = kitex.FC("ThemeLabel", func(kitex.NoProps) kitex.Node {
    return kitex.Text(kitex.UseContext(theme))
})
var darkPanel = kitex.FC("DarkPanel", func(kitex.NoProps) kitex.Node {
    return theme.Provider("dark", themeLabel())
})
```

Context values need not be comparable. This provider shares both recent searches and an action. The action captures a stable setter, not a particular render's slice; `Update` supplies the current slice at call time.

```go
type History struct {
    Recent []string
    Add    func(string)
}

var history = kitex.CreateContext(History{})

var historyPanel = kitex.FCC("HistoryPanel", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
    recent, setRecent := kitex.UseState([]string(nil))
    add := kitex.UseCallback(func(term string) {
        setRecent.Update(func(prev []string) []string { return append(slices.Clone(prev), term) })
    })
    return history.Provider(History{Recent: recent(), Add: add}, children...)
})

var historySummary = kitex.FC("HistorySummary", func(kitex.NoProps) kitex.Node {
    h := kitex.UseContext(history)
    return kitex.Textf("Recent searches: %d", len(h.Recent))
})
```

<kite-example name="doc-kitex-context" title="Context action" hint="Change the theme through a nested consumer."></kite-example>

Mount `historyPanel(historySummary())` to connect them. A changed provider value notifies subscribers. Safely comparable types use `==`. For other values Kitex compares fields, recognizing shared pointer and map identities and same-length slices sharing a starting address; different identities can still compare equal by content. Publish new data instead of mutating an already-provided pointer, slice, or map. `UseCallback` keeps actions equal across unrelated renders. For custom value equality, implement [`EquatableProps`](components.md#when-kitex-can-skip-a-render); don't ignore actions whose behavior can change.

Export `func` fields and fields that implement `EquatableProps` on context structs so Kitex can compare callback identity or call `Equal`, respectively. Kitex conservatively treats unexported `func` fields as unequal.

## Keyboard shortcuts and timers

Use `term.UseKey` (terminal port) for a single document keydown combo. For example, an editor can pass its save and quit actions as props:

<kite-example name="doc-kitex-usekey" title="Editor shortcuts" hint="Type q in the input, press Ctrl+S to save, then focus Save and press q."></kite-example>

Supply a non-nil `Save` in this example. Typing `q` into the focused input edits the text: the control prevents the default, so the document shortcut skips it. An unhandled `ctrl+s` still fires. `UseKey` replaces its listener when the combo, handler nilness, or dependencies change and removes it on unmount. Disable it with `""` or a nil handler rather than conditionally calling the hook.

Without dependencies, an enabled shortcut keeps its original handler while the combo stays the same. Include captured values that can change; a state getter such as `draft()` reads the current value **when invoked**, so edits don't need to be dependencies. The function props above deliberately cause re-subscription on render because of Go's deep-equality rule for functions.

Use `term.UseKeyboard(handler func(event.KeyEvent), deps ...any)` to inspect the full keydown or handle several keys in one listener. Unlike `UseKey`, it doesn't filter prevented events for you; check `e.DefaultPrevented()` if controls should get first refusal.

`UseTimeout(handler, delay, deps...)` queues a one-shot callback; `UseInterval(handler, interval, deps...)` queues repeated callbacks (use a positive interval). Both stop the timer on unmount and replace it when the duration or dependencies change. The clock above uses an interval; for a debounced preview, restart a timeout on each text change:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
var preview = kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
    draft, setDraft := kitex.UseState("")
    shown, setShown := kitex.UseState("")
    text := draft()
    kitex.UseTimeout(func() { setShown(text) }, 200*time.Millisecond, text)
    return kitex.Fragment(
        term.Input(term.InputProps{Value: text, OnValueChange: setDraft}),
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
    kitex.UseTimeout(func() { setShown(text) }, 200*time.Millisecond, text)
    return kitex.Fragment(
        gfx.TextInput(gfx.TextInputProps{Value: text, OnChange: setDraft}),
        kitex.Text(shown()),
    )
})
```

</kite-platforms>

## Terminal-only hooks

These hooks live in the `term` package. Call the hook during render. For hooks that return a getter, resolve the handle when needed and check for `nil`, especially before mount or after unmount.

| Signature (in `term`) | Use |
| --- | --- |
| `UseFocus(ref Ref[dom.Element]) bool` | Track focus and blur of the referenced element. Use `UseRef[dom.Element](nil)` for this signature. |
| `UseWindowFocus() bool` | Track focus of the terminal window, not of an individual control. |
| `UseViewportSize() geom.Size` | Read viewport dimensions in cells; updates on resize. |
| `UseColorScheme() style.ColorScheme` | Read the host's preferred scheme and follow changes; it can be unknown. |
| `UseElement() func() dom.Node` | Get the component's first real DOM node, if any. For a particular descendant, attach a ref. |
| `UseDocument() func() dom.Document` | Resolve the owning document, for example to subscribe in an effect. |
| `UseTerminal() func() term.Terminal` | Resolve the document's terminal to access host services. |
| `UseTitle(initialTitle string) (func() string, func(string))` | Read and set the title; Kitex applies changes to the terminal window. |
| `UseBell() func()` | Get a bell callback during render; invoke it in a handler, **not** during render. |
| `UseProgressBar() func(state term.ProgressBarState, percentage int)` | Update the host's native progress indicator. |
| `UseProgramResume() func(resume *term.ProgramResume)` | Register a resume command on a supporting terminal; pass `nil` to clear it. |
