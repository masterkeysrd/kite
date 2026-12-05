---
title: Elements
description: Compose retained trees from text, form controls, lists, tables, and overlays.
platforms: [Terminal]
---

> Building a GFX app? See [GFX widgets](../gfx/widgets.md) for the elements the GFX port provides.

## Build a login form

Pass children to constructors in display order. A string child becomes text; keep an `element.Text` node when you need to update the same label later. `Box` groups blocks, `Span` groups inline content, and `element.Br()` inserts a hard line break (the constructor is `Br`, not `BR`).

<kite-example name="doc-elements-login" title="Sign in" hint="Enter a password to enable Sign in."></kite-example>

Use `WithID` for lookup, `WithClass` to identify a group, and `WithTabIndex` to control keyboard navigation. For other attributes use `SetAttribute(name, value)`, for example `login.SetAttribute("data-screen", "auth")`. Disable a control with `Disabled(true)` rather than merely changing its color. A password mask changes **display**, not the value delivered to the change handler; use `WithMask` for a custom mask rune. Do not log password values.

| Need | Constructor and usage |
| --- | --- |
| Edit text | `Input(initialValue)` for a single line; `TextArea(initialValue)` for multiple lines. |
| Toggle a setting | `Checkbox(false)` starts unchecked; its change handler receives a boolean. |
| Pick one value | Put `Radio(value)` children in a `RadioGroup`, or pass `Option(label, value)` children to `Select`. The group or select reports the selected value. |
| Submit related values | Place named controls inside `Form`. `Values()` reads submission data; `SetValues()` writes named controls in place. |
| Reset controls | `form.Reset()` or `element.Button("Reset").Type("reset")` restores control defaults unless a `reset` listener calls `PreventDefault()`. |
| Show a sequence | Put `LI` children in `UL` or `OL`; let layout draw the markers. |
| Show tabular data | Put `TR` rows inside `THead`, `TBody`, or `TFoot`. Use `TD` for cells, **including header cells**: there is no separate `element.TH` constructor. |
| Add transient UI | `Overlay(anchor, children...)` positions content relative to a target; `Dialog(children...)` is for modal interaction with trapped focus. |

## Connect and disconnect

Register `OnConnect(func() { ... })` to run setup each time an element joins a live document, including when it is reattached. Use `OnDisconnect(func() { ... })` for cleanup just before it leaves. Both hooks run synchronously, in registration order, while `IsConnected()` is true. Adding a child to a detached tree does not run its connect hooks until the tree is mounted.

## Label a control

Wrap a control and its caption in `element.Label(element.Checkbox(false), " Send release notes")`. The label is inline by default and targets its first labelable descendant. To put the caption elsewhere, give the control an ID, such as `element.Input("").WithID("name")`, and use `element.Label("Your name").For("name")` in the same document. An explicit ID that is missing or names a non-control leaves the label unassociated.

Try both associations in the same form:

<kite-example name="doc-elements-label" title="Associated labels" hint="Click Your name, then type without clicking the field."></kite-example>

Clicking a caption focuses its input or text area, toggles a checkbox, selects a radio, presses a button, or opens a select. Disabled controls are not activated.

## Choose a notification preference

Use a checkbox for an independent yes/no setting. Use a radio group when the alternatives should stay visible, or a select when space is tight. A checkbox reports a `bool`; the other two report a `string`. The select reports the option's **value**, not its display text.

<kite-example name="doc-elements" title="Notification preferences" hint="Choose a frequency and region, or toggle email notifications."></kite-example>

## Present a sequence or compare rows

Use an unordered list for independent items and an ordered list when the order matters. Supply the text, not the marker:

```go
requirements := element.UL(element.LI("Go toolchain"), element.LI("Git"))
steps := element.OL(element.LI("Build the binary"), element.LI("Run the tests"))
release := element.Box("Requirements", requirements, "Release steps", steps)
```

For a table, group rows by purpose and use `TD` even in the header. Here one platform owns two jobs. The second body row needs only a job cell because the platform cell already occupies its first column.

```go
jobs := element.Table(
    element.THead(element.TR(element.TD("Platform"), element.TD("Job"))),
    element.TBody(
        element.TR(element.TD("Linux").SetRowSpan(2), element.TD("Build")),
        element.TR(element.TD("Test")),
    ),
    element.TFoot(element.TR(element.TD("2 jobs").SetColSpan(2))),
)
```

## Open a hint or a modal dialog

Attach an `Overlay` to show it and detach it to dismiss it. The anchor determines **position**, not parentage. This hint prefers the space below its button; `WithFlip(true)` lets it move above when it would overflow. If neither side fits, layout chooses the side with more room.

```go
func helpButton() *element.BoxElement {
    button := element.Button("Help")
    root := element.Box(button)
    hint := element.Overlay(button, "Press Tab to move between fields").
        WithPlacement(geom.PlacementBottom).WithFlip(true)
    button.OnPress(func() {
        if hint.IsConnected() {
            root.RemoveChild(hint)
        } else {
            root.AddChild(hint)
        }
    })
    return root
}
```

A `Dialog` covers the viewport and traps keyboard focus. Connecting it registers it in the top layer and opens its focus scope; disconnecting it undoes both. Use a dismissal action inside the dialog:

<kite-example name="doc-elements-dialog" title="About dialog" hint="Open About and dismiss it with Close."></kite-example>

For an ordinary, mounted element, manage **top-layer membership** directly. Showing an existing entry updates its z-index; hiding it removes the entry, not the DOM node. This is not a substitute for disconnecting a modal dialog.

```go
func pinNotice(doc dom.Document, notice dom.Element) func() {
    doc.ShowOverlay(notice, 10)
    return func() { doc.HideOverlay(notice) }
}
```

See [Events and focus](events-and-focus.md) to connect handlers and [Layout](layout.md) to size the tree.
