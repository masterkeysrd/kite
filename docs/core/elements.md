---
title: Elements
description: Compose retained trees from text, form controls, lists, tables, and overlays.
---

# Compose a retained tree

Pass children to constructors in display order. A string child becomes text; keep an `element.Text` node when you need to update the same label later. `Box` groups blocks, `Span` groups inline content, and `element.Br()` inserts a hard line break (the constructor is `Br`, not `BR`).

```go
password := element.Input("").WithName("password").WithPassword(true)
submit := element.Button("Sign in").Disabled(true)
password.OnChange(func(value string) {
    submit.Disabled(value == "")
})

login := element.Form(
    element.Box(element.Span("Password"), element.Br(), password),
    submit,
).WithID("login")
```

Use `WithID` for lookup, `WithClass` to identify a group, and `WithTabIndex` to control keyboard navigation. For other attributes use `SetAttribute(name, value)`, for example `login.SetAttribute("data-screen", "auth")`. Disable a control with `Disabled(true)` rather than merely changing its color. A password mask changes **display**, not the value delivered to the change handler; use `WithMask` for a custom mask rune. Do not log password values.

| Need | Constructor and usage |
| --- | --- |
| Edit text | `Input(initialValue)` for a single line; `TextArea(initialValue)` for multiple lines. |
| Toggle a setting | `Checkbox(false)` starts unchecked; its change handler receives a boolean. |
| Pick one value | Put `Radio(value)` children in a `RadioGroup`, or pass `Option(label, value)` children to `Select`. The group or select reports the selected value. |
| Submit related values | Place named controls inside `Form`. |
| Show a sequence | Put `LI` children in `UL` or `OL`; let layout draw the markers. |
| Show tabular data | Put `TR` rows inside `THead`, `TBody`, or `TFoot`. Use `TD` for cells, **including header cells**: there is no separate `element.TH` constructor. |
| Add transient UI | `Overlay(anchor, children...)` positions content relative to a target; `Dialog(children...)` is for modal interaction with trapped focus. |

See [Events and focus](./events-and-focus.md) to connect handlers and [Layout](./layout.md) to size the tree.
