---
title: Inline CLIs with Trail
description: Keep live progress below permanent output in the user's own terminal.
platforms: [Terminal]
---


Use `trail` when finished work should stay in terminal scrollback while a smaller live region updates beneath it. Start an application with `trail.Run(ctx, app, trail.WithInterceptLog(true))`. The option redirects the standard Go logger above the live frame during the run and restores its writer on return; it does not intercept arbitrary writes to stdout.

## Separate history from live state

Treat the items passed to `<Static>` as an **append-only history**. `trail.Static` remembers how many items it already emitted. New items are rendered and permanently inserted above the frame. Changing a previously emitted item cannot rewrite scrollback. Put current progress outside `Static` so it can change in place:

```go
func progress(completed []string, current string) kitex.Node {
    history := trail.Static(completed, func(name string, _ int) kitex.Node {
        return kitex.Textf("Done: %s", name)
    })

    return ui.Box(ui.BoxProps{},
        history,
        kitex.Textf("Working on %s…", current),
    )
}
```

A canvas has no terminal scrollback, so this simulation mirrors `trail.Static` and intercepted log lines above the divider while re-rendering the live progress region below it.

<kite-example name="doc-trail" title="Simulated inline pipeline" hint="Step through the pipeline, insert a permanent log line above the divider, or reset the session."></kite-example>

## Interact with the host

- `handle := UseApp()` gives you the running command's handle. Call `handle.Println` for a permanent line, `handle.Exit(err)` to end the command, or `handle.App()` to access the underlying `*term.App`.
- `UseInput` receives printable input and the underlying `event.KeyEvent`. Use the event for control keys, whose input string may be empty.
- `UseStdout()` exposes `Write` and `Size`; `UseStderr()` exposes `Write`. Prefer these handles over printing through the live frame.
- `MeasureElement(ref)` returns the mounted element's size. Read it after layout, not while constructing the node. `UseFocus(ref)` tracks whether a referenced control has focus.
