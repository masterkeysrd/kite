---
title: Hooks
description: Manage state, effects, context, and terminal services from a component.
---


Call hooks in the same order on every render, before conditional returns. `UseState(initial)` returns a getter and a callable `StateSetter`. Call the setter with a replacement value; use `Update` when the new value depends on the old one. It applies the transformation atomically, avoiding lost increments from concurrent callbacks.

```go
var clock = kitex.FC("Clock", func(_ kitex.NoProps) kitex.Node {
    seconds, setSeconds := kitex.UseState(0)
    kitex.UseInterval(func() {
        setSeconds.Update(func(previous int) int { return previous + 1 })
    }, time.Second)

    return kitex.Textf("Elapsed: %d seconds", seconds())
})
```

Use `UseReducer(reducer, initial)` for related transitions: read state with the getter and send actions with the dispatch function. `UseMemo(factory, deps...)` caches a computed value; `UseCallback(fn, deps...)` preserves a callback across renders when its dependencies stay equal.

## Effects and cleanup

| When the work should happen | Hook |
| --- | --- |
| After commit, on mount or dependency change | `UseEffect`; no dependencies means once on mount, **not** every render |
| Same, with teardown | `UseEffectCleanup`; return a cleanup function for the next run or unmount |
| After each render | `UseEffectEveryRender`, `UseEffectEveryRenderCleanup` |
| Synchronously during the layout-effect phase | `UseLayoutEffect`, `UseLayoutEffectCleanup`, `UseLayoutEffectEveryRender`, `UseLayoutEffectEveryRenderCleanup` |
| In cancellable background work | `UseAsyncEffect`; honor its context when dependencies change or the component unmounts |

## Share a value with descendants

Create a context once, for example `var theme = kitex.CreateContext("light")`. Wrap a subtree with `theme.Provider("dark", child)` and read the nearest value with `kitex.UseContext(theme)`. A consumer without a provider gets the default.

## Terminal hooks

- `UseKeyboard` receives `event.KeyEvent` values. `UseTimeout` schedules a one-shot callback; `UseInterval` repeats it.
- `UseViewportSize()` returns the terminal size in cells. `UseColorScheme()` returns the host's preferred `style.ColorScheme` (`dark`, `light`, or `unknown`) and re-renders on changes.
- `UseFocus(ref)` tracks an element's focus, while `UseWindowFocus()` tracks the terminal window.
- `UseTerminal()` returns a getter for the document's `terminal.Terminal` (for `ExecProcess`, clipboard, cursor, or scheduler access).
- `UseTitle(initialTitle)` returns a getter and setter. `UseBell()` returns a function to ring the bell; call it in a handler, not during render.
- `UseProgramResume()` returns a setter for `*terminal.ProgramResume`; publish resume information when it changes.
