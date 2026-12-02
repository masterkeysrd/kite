---
title: Elements
description: Compose retained trees from text, form controls, lists, tables, and overlays.
---

## Build a login form

Pass children to constructors in display order. A string child becomes text; keep an `element.Text` node when you need to update the same label later. `Box` groups blocks, `Span` groups inline content, and `element.Br()` inserts a hard line break (the constructor is `Br`, not `BR`).

<div class="doc-split">
<div class="doc-split-code">

```go
func mountLogin(eng *kite.Engine) {
	status := element.Text("Ready")
	password := element.Input("").WithName("password").WithPassword(true).
		WithPlaceholder("Type password").Style(inputStyle)
	submit := element.Button("Sign in").Style(primaryButtonStyle).Disabled(true)
	password.OnChange(func(value string) { submit.Disabled(value == "") })
	field := element.Box(element.Span("Password"), element.Br(), password)
	feedback := element.Box(status).Style(mutedTextStyle)
	login := element.Form(field, submit, feedback).WithID("login")
	login.Style(columnStyle)
	login.AddEventListener(event.EventSubmit, func(event.Event) {
		if !submit.IsDisabled() {
			status.SetData("Signed in")
		}
	})
	eng.Mount(login)
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-elements-login" title="Sign in" hint="Enter a password to enable Sign in."></kite-demo>

</div>
</div>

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

## Label a control

Wrap a control and its caption in `element.Label(element.Checkbox(false), " Send release notes")`. The label is inline by default and targets its first labelable descendant. To put the caption elsewhere, give the control an ID, such as `element.Input("").WithID("name")`, and use `element.Label("Your name").For("name")` in the same document. An explicit ID that is missing or names a non-control leaves the label unassociated.

Try both associations in the same form:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountLabels(eng *kite.Engine) {
	eng.Mount(element.Box(
		element.Label(element.Checkbox(false), " Send release notes"),
		element.Label("Your name").For("name"),
		element.Input("").WithID("name").WithPlaceholder("Type here").Style(inputStyle),
	).Style(columnStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-elements-label" title="Associated labels" hint="Click Your name, then type without clicking the field."></kite-demo>

</div>
</div>

Clicking a caption focuses its input or text area, toggles a checkbox, selects a radio, presses a button, or opens a select. Disabled controls are not activated.

## Choose a notification preference

Use a checkbox for an independent yes/no setting. Use a radio group when the alternatives should stay visible, or a select when space is tight. A checkbox reports a `bool`; the other two report a `string`. The select reports the option's **value**, not its display text.

<div class="doc-split">
<div class="doc-split-code">

```go
func preferences(notify func(bool), frequency, region func(string)) *element.BoxElement {
	return element.Box(
		element.Label(element.Checkbox(false).OnChange(notify), " Email notifications"),
		element.RadioGroup(
			element.Label(element.Radio("daily"), " Daily"),
			element.Label(element.Radio("weekly"), " Weekly"),
		).DefaultValue("daily").OnChange(frequency),
		element.Label("Region: ", element.Select(
			element.Option("Europe", "eu"),
			element.Option("North America", "na"),
		).OnChange(region)),
	).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignStart).
		Gap(1, 0))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-elements" title="Notification preferences" hint="Choose a frequency and region, or toggle email notifications."></kite-demo>

</div>
</div>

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

<div class="doc-split">
<div class="doc-split-code">

```go
func mountDialog(eng *kite.Engine) {
	open := element.Button("About").Style(buttonStyle)
	root := element.Box(open).Style(columnStyle)
	closeButton := element.Button("Close").Style(primaryButtonStyle)
	panel := element.Box(element.Box("Release monitor"), closeButton)
	panel.Style(style.S().Background(colorCardBg).Padding(1, 2))
	dialog := element.Dialog(panel).Style(style.S().Background(colorCanvasBg))
	open.OnPress(func() { root.AddChild(dialog) })
	closeButton.OnPress(func() { root.RemoveChild(dialog) })
	eng.Mount(root)
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-elements-dialog" title="About dialog" hint="Open About and dismiss it with Close."></kite-demo>

</div>
</div>

For an ordinary, mounted element, manage **top-layer membership** directly. Showing an existing entry updates its z-index; hiding it removes the entry, not the DOM node. This is not a substitute for disconnecting a modal dialog.

```go
func pinNotice(doc dom.Document, notice dom.Element) func() {
    doc.ShowOverlay(notice, 10)
    return func() { doc.HideOverlay(notice) }
}
```

See [Events and focus](events-and-focus.md) to connect handlers and [Layout](layout.md) to size the tree.
