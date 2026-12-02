---
title: Inline CLIs with Trail
description: Keep live progress below permanent output in the user's own terminal.
---


Use `extras/trail` when finished work should stay in terminal scrollback while a smaller live region updates beneath it. Start an application with `trail.Run(ctx, app, trail.WithInterceptLog(true))`. The option redirects the standard Go logger above the live frame during the run and restores its writer on return; it does not intercept arbitrary writes to stdout.

## Separate history from live state

Treat the items passed to `<Static>` as an **append-only history**. `trail.Static` remembers how many items it already emitted. New items are rendered and permanently inserted above the frame. Changing a previously emitted item cannot rewrite scrollback. Put current progress outside `Static` so it can change in place:

```go
func progress(completed []string, current string) kitex.Node {
    history := trail.Static(completed, func(name string, _ int) kitex.Node {
        return kitex.Textf("Done: %s", name)
    })

    return kitex.Box(kitex.BoxProps{},
        history,
        kitex.Textf("Working on %s…", current),
    )
}
```

A canvas has no terminal scrollback. This simulation keeps completed lines above a divider; Reset starts a fresh session.

<div class="doc-split">
<div class="doc-split-code">

```go
var trailPreview = kitex.FC("Progress", func(kitex.NoProps) kitex.Node {
	steps := []string{"lint", "build", "test"}
	completed, setCompleted := kitex.UseState(0)
	n := completed()
	current := "All steps complete"
	if n < len(steps) {
		current = "Working on " + steps[n] + "…"
	}
	history := kitex.Map(steps[:n], func(name string, _ int) kitex.Node {
		return kitex.Box(kitex.BoxProps{Key: name, Style: mutedTextStyle}, kitex.Text("Done: "+name))
	})
	complete := kitex.Button(kitex.ButtonProps{
		Style: primaryButtonStyle, Disabled: n == len(steps),
		OnPress: func() { setCompleted(n + 1) },
	}, kitex.Text("Complete step"))
	return kitex.Box.Style(demoContainerStyle, history,
		kitex.Box.Style(style.S().BorderTop(true), kitex.Text(current)),
		kitex.Box.Style(buttonRowStyle,
			complete,
			action("Reset", func() { setCompleted(0) }),
		),
	)
})
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-trail" title="Simulated scrollback" hint="Complete steps and compare history with the live region."></kite-demo>

</div>
</div>

## Interact with the host

- `UseApp()` returns the running app handle: call `Println` for a permanent line or `Exit(err)` to end the command.
- `UseInput` receives printable input and the underlying `event.KeyEvent`. Use the event for control keys, whose input string may be empty.
- `UseStdout()` exposes `Write` and `Size`; `UseStderr()` exposes `Write`. Prefer these handles over printing through the live frame.
- `MeasureElement(ref)` returns the mounted element's size. Read it after layout, not while constructing the node. `UseFocus(ref)` tracks whether a referenced control has focus.
