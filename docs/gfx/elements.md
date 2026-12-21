---
title: Elements
description: Compose GFX windows with reactive gfx/ui tags or retained gfx/element trees from Box, Text, Button, TextInput, TextArea, Checkbox, Radio, Select, Progress, Dialog, popovers, lists, tables, and Image.
platforms: [GFX]
---

Kite offers two authoring layers for the GFX port: **Reactive (Kitex)** uses tags from `gfx/ui` inside `kitex.FC` components with `kitex.UseState` (the default for most apps), while **Imperative (DOM)** constructs retained `gfx/element` trees directly with `.Ref(&x)`, `.SetText(...)`, `.OnPress(...)`, and `.OnChange(...)` when you want zero-VDOM trees, typed element refs, or custom widgets. Building a terminal app instead? See [Terminal elements](../term/elements.md).

`OnEvent` and typed helpers such as `OnClick` register on the DOM target and
ignore nil handlers. Use `AddEventListener` when you need a subscription to
cancel. `DispatchEvent` follows parents, crossing a private root to its host. A detached tree does not bubble to
its owner document. The DOM invokes each listener in the current document's
callback scope, including when the element moves between documents.

`DispatchEvent` is synchronous. A document selection changes immediately, but the window
queues one `event.EventSelectionChange` task for all changes before delivery. Listen on
`doc` for that event. Text control selection callbacks still run synchronously.

`dom.RoleOf` uses the explicit `role` when present. Buttons, text inputs and areas,
selects, options, checkboxes and progress controls default to `button`, `textbox`,
`combobox`, `option`, `checkbox` and `progressbar`. `dom.AccessibleName` prefers
`aria-label` (set via `AccessibleLabel`), then an associated or wrapping label,
then content for roles such as buttons. These are DOM semantics for
[testing](testing.md), not a platform accessibility bridge.

## Build a form

This form asks for a notebook title and shows the saved value. In reactive components, state lives in `kitex.UseState` and drives props. In imperative trees, pass styles and attributes inline during construction, keep typed refs with `.Ref(&x)`, and wire handlers cleanly below the tree.

<kite-example port="gfx" name="doc-elements-form" reactive="doc-elements-form-reactive" imperative="doc-elements-form-imperative" title="Notebook form" hint="Type a notebook title to enable Save, then press Save."></kite-example>

Use `ID` / `SetID` for test lookups (`GetNodeByID`) and label association, `Class` / `SetClass` for grouping, and `AccessibleLabel` / `SetAccessibleLabel` to name inputs and icon-only buttons for assistive tech. Disable controls with `Disabled` / `SetDisabled(true)` so they drop out of focus order and ignore pointer and keyboard input rather than merely recoloring them. Pass `Style` directly to constructors or props (see [GFX styling](styling.md)).

## Button

A `Button` activates on click, or on Space or Enter while focused; `OnPress` fires independently of `OnClick`. Disabled buttons drop out of focus order and ignore both pointer and keyboard activation. Style hover, focus, active, and disabled states through `Style` pseudo-states rather than extra props.

<kite-example port="gfx" name="doc-elements-button" reactive="doc-elements-button-reactive" imperative="doc-elements-button-imperative" title="Button" hint="Click Press me or press Space / Enter; toggle Disable to lock it."></kite-example>

<!-- genref:start props pkg=gfx/ui type=ButtonProps omit=ElementProps details="Props (`ui.ButtonProps`)" -->
<details>
<summary>Props (<code>ui.ButtonProps</code>)</summary>

| Event | Type | Description |
| --- | --- | --- |
| `OnPress` | `func()` | Handles clicks without an event argument, independently of OnClick. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## TextInput

`TextInput` and `TextArea` underline provisional IME text in place of the selection.
The selected clause has a thicker underline. The caret and candidate window follow
the IME cursor. `Value()` stays unchanged until commit, which fires `input` once.
Cancellation restores the selection. See [input methods](../core/events-and-focus.md#input-methods).

`TextInput` is a single-line editable field with horizontal scrolling, text selection, and clipboard shortcuts; update `Value` only when you intend to overwrite user input. The caret blinks every 500 ms while focused, stays solid for a full interval after focus, navigation, typing, or mouse presses (and while held), and hides during selection or when the window loses focus.

<kite-example port="gfx" name="doc-elements-input" reactive="doc-elements-input-reactive" imperative="doc-elements-input-imperative" title="TextInput" hint="Type a display name and toggle Mask to test password mode."></kite-example>

<!-- genref:start props pkg=gfx/ui type=TextInputProps omit=ElementProps details="Props (`ui.TextInputProps`)" -->
<details>
<summary>Props (<code>ui.TextInputProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Identifies the input as a form control. |
| `Password` | `bool` | Masks the displayed text without changing the underlying value. |
| `Placeholder` | `string` | Is shown when the input is empty. |
| `Value` | `string` | Sets the initial text and replaces it when the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnChange` | `func(string)` | Receives the updated text after an edit. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

`TextInput` and `TextArea` insert plain text after `event.EventPaste` bubbles.
A listener on the field or an ancestor can check `Formats()`, call `PreventDefault()`
and use `Read(mime).Then` to [handle a richer format](../platforms/clipboard.md).

`el.Focus()` asks the window to focus a control. `el.Blur()` clears focus only when
that control has focus. `doc.ActiveElement()` returns the focused control or, without focus,
the body. `doc.IsElementActive(el)` includes this fallback. Use `doc.IsElementFocused(el)`
to check whether the control actually has focus.

To focus or select text from code in a reactive component, keep a ref to the element:

```go
name := kitex.UseRef[*element.TextInputElement](nil)

kitex.UseLayoutEffect(func() {
	if el := name.Current; el != nil {
		el.Focus()
	}
})

return ui.TextInput(ui.TextInputProps{Ref: name, AccessibleLabel: "Name"})
```

## TextArea

`TextArea` is a multi-line text field where Enter inserts a newline, Up and Down move between lines, and Home and End jump to the start and end of the text. Long lines wrap inside the field, scroll vertically to keep the caret in view, and normalize `"\r\n"` and `"\r"` line endings to `"\n"` on paste or assignment. Its default size is 280 × 96 pixels; override `Width` and `Height` in `Style`.

<kite-example port="gfx" name="doc-elements-textarea" reactive="doc-elements-textarea-reactive" imperative="doc-elements-textarea-imperative" title="TextArea" hint="Edit or press Enter to add lines and watch the line count update."></kite-example>

<!-- genref:start props pkg=gfx/ui type=TextAreaProps omit=ElementProps details="Props (`ui.TextAreaProps`)" -->
<details>
<summary>Props (<code>ui.TextAreaProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Identifies the field to a form. |
| `Placeholder` | `string` | A hint shown while the field is empty. It is never the value. |
| `Value` | `string` | The initial text. It replaces the text whenever the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnChange` | `func(string)` | Receives the new text after every edit. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Checkbox

A `Checkbox` toggles on click or Space and renders its own indicator box for consistent appearance across platforms. Programmatic state updates do not trigger change callbacks—only user interaction does.

<kite-example port="gfx" name="doc-elements-checkbox" reactive="doc-elements-checkbox-reactive" imperative="doc-elements-checkbox-imperative" title="Checkbox" hint="Click the box or label, or focus it and press Space."></kite-example>

<!-- genref:start props pkg=gfx/ui type=CheckboxProps omit=ElementProps details="Props (`ui.CheckboxProps`)" -->
<details>
<summary>Props (<code>ui.CheckboxProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Checked` | `bool` | The initial state. It replaces the state whenever the prop changes, so update it only to overwrite what the user chose. |
| `Name` | `string` | Identifies the control to a form. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnChange` | `func(bool)` | Receives the new state after the user toggles the checkbox. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Constraint validation

`TextInput`, `TextArea`, `Select`, `Checkbox` and `Radio` implement `dom.Validatable`: `Validity()`, `ValidationMessage()`, `WillValidate()`, `CheckValidity()`, `ReportValidity()` and `SetCustomValidity()`. They read the `required`, `minlength`, `maxlength`, `pattern`, `type` (`email`, `url`, `number`), `min`, `max` and `step` attributes; `step` applies only when the attribute is set. Disabled, read-only and inert controls are exempt. `CheckValidity()` fires a cancelable `invalid` event (`OnInvalid`) on a failing control. `ReportValidity()` also marks the control as user-interacted and focuses it unless the event was prevented. Style the states with `Valid`, `Invalid` and `UserInvalid`; `:user-invalid` matches only after the user edited or left the control, or after `ReportValidity()`.

## RadioGroup and Radio

A `RadioGroup` coordinates its descendant `Radio` controls so only one stays selected at a time. Arrow keys cycle selection through the group with wrap-around, and disabling the group disables every radio inside it.

<kite-example port="gfx" name="doc-elements-radio" reactive="doc-elements-radio-reactive" imperative="doc-elements-radio-imperative" title="RadioGroup and Radio" hint="Click a plan or use arrow keys to move the selection."></kite-example>

<!-- genref:start props pkg=gfx/ui type=RadioGroupProps omit=ElementProps details="Props (`ui.RadioGroupProps`)" -->
<details>
<summary>Props (<code>ui.RadioGroupProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Identifies the group to a form. |
| `Value` | `string` | The value of the selected radio. It replaces the selection whenever the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnChange` | `func(string)` | Receives the value of the radio the user selects. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

<!-- genref:start props pkg=gfx/ui type=RadioProps omit=ElementProps details="Props (`ui.RadioProps`)" -->
<details>
<summary>Props (<code>ui.RadioProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Identifies the radio to a form. |
| `Value` | `string` | The value the radio selects in its group. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Select

`Select` opens a menu below its trigger (flipping above when space is tight): Enter, Space, or Down opens it; Up, Down, Home, and End navigate (skipping disabled items and wrapping); Enter or Space chooses; and Escape, Tab, or an outside click closes it. Options take display text from `Label` (not children) while reporting their underlying value rather than that label—note that imperative `element.Option(value, label)` takes the value first and display label second. When the select has an `ID`, the popup menu gets `<id>-menu` and each option gets `<id>-option-<value>` for test lookups.

<kite-example port="gfx" name="doc-elements-select" reactive="doc-elements-select-reactive" imperative="doc-elements-select-imperative" title="Select" hint="Open the menu and pick a fruit; Durian is disabled."></kite-example>

<!-- genref:start props pkg=gfx/ui type=SelectProps omit=ElementProps details="Props (`ui.SelectProps`)" -->
<details>
<summary>Props (<code>ui.SelectProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Identifies the control to a form. |
| `Placeholder` | `string` | Is shown while no option is selected. Empty means "Select…". |
| `Value` | `string` | The value of the selected option. It replaces the selection whenever the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnChange` | `func(string)` | Receives the value of the option the user chooses. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

<!-- genref:start props pkg=gfx/ui type=SelectOptionProps omit=ElementProps details="Props (`ui.SelectOptionProps`)" -->
<details>
<summary>Props (<code>ui.SelectOptionProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `Label` | `string` | The text shown for the option. |
| `Value` | `string` | What the option reports to its select. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Label

A `Label` associates with either a wrapped control or a matching `ID` via `For`, focusing the target on click and activating buttons, checkboxes, or radios (clicking a wrapped control directly still activates it only once). Because labels default to inline layout, apply `Display(style.DisplayInlineBlock)` or `Display(style.DisplayInlineFlex)` when you need a larger click target.

<kite-example port="gfx" name="doc-elements-label" reactive="doc-elements-label-reactive" imperative="doc-elements-label-imperative" title="Label" hint="Click Email to focus the input via For/ID, or click Subscribe to toggle."></kite-example>

<!-- genref:start props pkg=gfx/ui type=LabelProps omit=ElementProps details="Props (`ui.LabelProps`)" -->
<details>
<summary>Props (<code>ui.LabelProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `For` | `string` | The ID of the control the label captions. When empty, the label captions the first control it contains. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Progress

`Progress` clamps rendered completion to `[0, Max]` and animates its indeterminate sweep only while on screen. Its default track size is 160 × 8 pixels; override `Width` and `Height` in `Style`.

<kite-example port="gfx" name="doc-elements-progress" reactive="doc-elements-progress-reactive" imperative="doc-elements-progress-imperative" title="Progress" hint="Press +20% to advance or Indeterminate to toggle the sweeping animation."></kite-example>

<!-- genref:start props pkg=gfx/ui type=ProgressProps omit=ElementProps details="Props (`ui.ProgressProps`)" -->
<details>
<summary>Props (<code>ui.ProgressProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `FillStyle` | `style.Style` | Styles the filled part of the bar. |
| `Indeterminate` | `bool` | Shows a moving segment instead of a value, for tasks whose length is unknown. |
| `Max` | `float32` | The value that counts as complete. Zero means 1. |
| `Value` | `float32` | How much of the task is done, from 0 to Max. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Image

`Image` renders any Go `image.Image` at its intrinsic bitmap pixel dimensions by default. Override `Width` and `Height` in `Style` to scale it, and provide `AccessibleLabel` when the picture conveys meaning.

<kite-example port="gfx" name="doc-elements-image" reactive="doc-elements-image-reactive" imperative="doc-elements-image-imperative" title="Image" hint="Press Swap palette to replace the programmatic RGBA bitmap."></kite-example>

<!-- genref:start props pkg=gfx/ui type=ImageProps omit=ElementProps details="Props (`ui.ImageProps`)" -->
<details>
<summary>Props (<code>ui.ImageProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `Source` | `image.Image` | The image to display. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Lists

`UL` and `OL` synthesize disc and ordinal markers automatically for `LI` children and indent items by 28 pixels by default; change or hide markers with `ListStyleType` (or `ListStyleNone`) in `Style`. Inside inline text, `Span` styles a run without breaking the line and `Br` inserts a forced line break (it takes no children and is not focusable).

<kite-example port="gfx" name="doc-elements-lists" reactive="doc-elements-lists-reactive" imperative="doc-elements-lists-imperative" title="Lists, Span, and Br" hint="UL draws bullets, OL numbers items, and Span/Br format inline runs."></kite-example>

## Table

Structure tables with `THead`, `TBody`, and `TFoot` sections holding `TR` rows of `TH` and `TD` cells, placing data rows inside `TBody`. Cells in each column share a resolved width, and `TH` headers render bold and centered by default.

<kite-example port="gfx" name="doc-elements-table" reactive="doc-elements-table-reactive" imperative="doc-elements-table-imperative" title="Table" hint="Header cells center automatically and the footer row spans two columns."></kite-example>

<!-- genref:start props pkg=gfx/ui type=TableCellProps omit=ElementProps details="Props (`ui.TableCellProps`)" -->
<details>
<summary>Props (<code>ui.TableCellProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `ColSpan` | `int` | The number of columns the cell covers. Zero means one. |
| `RowSpan` | `int` | The number of rows the cell covers. Zero means one. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Popover

A popover is any element with `popover` set (`Popover: dom.PopoverManual` in Kitex, `SetPopover` on an element). It stays connected but renders as `display: none` until `ShowPopover` puts it in the top layer. Anchor it with `PositionArea` and `PositionTryFallbacks`; the popover shrink-wraps with `Display(style.DisplayInlineBlock)`, and passing the invoking element as `PopoverOptions.Source` anchors it to that element. When the preferred area overflows the viewport, the first fallback that fits wins. In Kitex, call `ShowPopover` from `UseLayoutEffect` once the popover mounts, with the anchor read from a `Ref`.

<kite-example port="gfx" name="doc-elements-overlay" reactive="doc-elements-overlay-reactive" imperative="doc-elements-overlay-imperative" title="Popover" hint="Click Info to toggle the floating popover anchored below the button."></kite-example>

## Dialog

`Dialog` is the HTML dialog element. It is closed, and renders as `display: none`, until `Show` or `ShowModal` opens it. `ShowModal` puts it in the top layer with a dimmed backdrop (customizable via `Background` in `Style` or the `:modal` style), centers its children, makes the rest of the document inert, traps keyboard focus and restores prior focus when it closes. Escape closes a modal dialog; set `ClosedBy` to `dom.DialogClosedByAny` to close on a backdrop click too, or `dom.DialogClosedByNone` to ignore user close requests. Listen for `cancel` (cancelable), `close`, `beforetoggle` and `toggle` with `OnEvent`. In Kitex, `Open` and `Modal` reconcile `Show`, `ShowModal` and `Close`; stop rendering the dialog or set `Open` to false from `OnClose`.

<kite-example port="gfx" name="doc-elements-dialog" reactive="doc-elements-dialog-reactive" imperative="doc-elements-dialog-imperative" title="Dialog" hint="Click Discard… to open the modal, then press Escape, Keep, or Discard."></kite-example>

<!-- genref:start props pkg=gfx/ui type=DialogProps omit=ElementProps details="Props (`ui.DialogProps`)" -->
<details>
<summary>Props (<code>ui.DialogProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `ClosedBy` | `dom.DialogClosedBy` | Picks which user actions close the dialog. |
| `Modal` | `bool` | Opens the dialog in the top layer with the rest of the document inert. A non-modal dialog stays in the normal flow. |
| `Open` | `bool` | Shows the dialog while true and closes it while false. A dialog is closed until Open is true. The prop is applied when it changes. |
| `ReturnValue` | `string` | The dialog's return value, reported with close. |
| `ZIndex` | `int` | The modal dialog's stacking order among overlays. Zero means 1000. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnCancel` | `func(event.Event)` | Runs when the user asks to close the dialog, with Escape or a click on the backdrop. Preventing the event keeps the dialog open. |
| `OnClose` | `func(event.Event)` | Runs after the dialog closed. Set Open to false here. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Mounting an imperative tree

Every tag wraps an imperative element in `gfx/element`. Append an imperative tree to the body on the window loop:

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()

root := NewButtonDemo()

app, err := gfx.New(b, gfx.AppConfig{})
if err != nil {
	log.Fatal(err)
}

win := app.CreateWindow(gfx.WindowConfig{})

win.Post(func() {
    win.Body().AppendChild(root)
})

app.OnStart(func(ctx context.Context) error {
    _, err := win.Open().Await(ctx)
    return err
})

err = app.Run(ctx)
```

## Define an element

Embed `gfx/element.Custom` and choose one initializer per card:

- `c.Init(c, "x-card")` starts detached like `element.Box()` for later adoption.
- `c.InitIn(doc, c, "x-card")` starts detached like `element.NewBox(doc)`, with `doc` and its loop available immediately.

Appending the card preserves its identity. Embedding `dom.Element` alone does not create a node.

```go
type CardElement struct{
    element.Custom[CardElement]
}

func (*CardElement) DefaultStyle() style.Style {
    return style.S().Width(style.Px(240))
}

func NewCard() *CardElement {
    c := &CardElement{}
    c.Init(c, "x-card")
    return c
}

func mountCard(doc dom.Document) {
    c := NewCard()
    c.OnClick(func(e *event.MouseEvent) {
        if e.Target() == c {
            c.SetStyle(style.S().Width(style.Px(320)))
        }
    })
    doc.Body().AppendChild(c)
}
```

A click directly on the card overrides its default width. Its children are
ordinary nodes: a click on a child bubbles with that child as `Target()` and
`c` as `CurrentTarget()`. Implement `OnConnected()` and `OnDisconnected()`
on `*CardElement` to start and clean up work each time it enters or leaves the tree.

## Available elements

<!-- genref:start elements port=gfx -->
| Reactive tag (Kitex) | Imperative (`element`) | Use it for |
| --- | --- | --- |
| `ui.Box` | `element.Box` | Creates a general-purpose container for child nodes. |
| `ui.Text` | `element.Text` | Creates an inline container for styled text. |
| `ui.Span` | `element.Span` | Creates an inline container, like an HTML span. |
| `ui.Br` | `element.Br` | Forces a line break inside inline content. |
| `ui.Label` | `element.Label` | Captions a control, and activates it when clicked. |
| `ui.Button` | `element.Button` | Creates a control that can be activated by mouse or keyboard. |
| `ui.TextInput` | `element.TextInput` | Creates an editable text field configured by `TextInputProps`. |
| `ui.TextArea` | `element.TextArea` | Creates an editable multi-line text field configured by `TextAreaProps`. |
| `ui.Checkbox` | `element.Checkbox` | Creates a control with an on and an off state. |
| `ui.RadioGroup`, `ui.Radio` | `element.RadioGroup`, `element.Radio` | Owns a set of `Radio` elements and keeps one of them selected. |
| `ui.Select`, `ui.SelectOption` | `element.Select`, `element.Option` | Lets the user pick one `Option` from a menu. |
| `ui.Progress` | `element.Progress` | Shows how far a task has come. |
| `ui.Image` | `element.Image` | Displays the source supplied in `ImageProps`. |
| `ui.UL`, `ui.OL`, `ui.LI` | `element.UL`, `element.OL`, `element.LI` | Bulleted (`UL`) and numbered (`OL`) lists of `LI` items. |
| `ui.Table`, `ui.THead`, `ui.TBody`, `ui.TFoot`, `ui.TR`, `ui.TH`, `ui.TD` | `element.Table`, `element.THead`, `element.TBody`, `element.TFoot`, `element.TR`, `element.TH`, `element.TD` | Lays its rows and cells out as a grid. |
| `ui.Dialog` | `element.Dialog` | An HTML dialog. It is closed until Open is true, and a modal dialog centers its children, traps focus and makes the rest inert. |
<!-- genref:end -->

There is no separate scroll element: any `Box` scrolls when it has a constrained height and `OverflowY(style.OverflowAuto)`. For menus other than a select, build them from `Button` and a popover.

## Props shared by every element

`ElementProps` (and the structs derived from it) carries these fields:

<!-- genref:start props pkg=gfx/ui type=ElementProps -->
**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `AccessibleLabel` | `string` | Names the element for assistive technology. |
| `Aria` | `dom.AriaProps` | Declares typed ARIA attributes. Name the element with AccessibleLabel and set the role with Role. |
| `Class` | `string` | Sets the element's class attribute. |
| `Disabled` | `bool` | Sets the disabled state on elements that support it. |
| `Draggable` | `bool` | Makes the element a drag source. |
| `Hidden` | `bool` | Hides the element from view. |
| `ID` | `string` | Identifies the element in the document. |
| `Inert` | `bool` | Makes the element and its subtree ignore pointer, focus, selection and accessibility interaction. |
| `Key` | `string` | Identifies this element among its siblings during reconciliation. |
| `Popover` | `dom.PopoverMode` | Makes the element a popover of the given mode. A popover is hidden until ShowPopover or TogglePopover shows it in the top layer. |
| `Ref` | `kitex.RefSetter` | Receives the underlying host element. |
| `Role` | `string` | Sets the element's accessibility role. |
| `Style` | `style.Style` | Supplies the element's author-defined style. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnBeforeInput` | `func(*event.InputEvent)` | Handles cancelable beforeinput events. |
| `OnBeforeToggle` | `func(*event.ToggleEvent)` | Handles beforetoggle events before a popover opens or closes. Preventing the default of an opening event keeps it closed. |
| `OnBlur` | `func(*event.FocusEvent)` | Runs when the element loses focus. |
| `OnClick` | `func(*event.MouseEvent)` | Handles click events. |
| `OnDrag` | `func(*event.DragEvent)` | Handles repeated drag events on the source. |
| `OnDragEnd` | `func(*event.DragEvent)` | Handles the end of a drag on the source. |
| `OnDragEnter` | `func(*event.DragEvent)` | Handles a drag entering the element. |
| `OnDragLeave` | `func(*event.DragEvent)` | Handles a drag leaving the element. |
| `OnDragOver` | `func(*event.DragEvent)` | Handles a drag over the element; preventing it allows a drop. |
| `OnDragStart` | `func(*event.DragEvent)` | Handles the start of a drag on this source. |
| `OnDrop` | `func(*event.DragEvent)` | Handles a drop on the element. |
| `OnFocus` | `func(*event.FocusEvent)` | Runs when the element gains focus. |
| `OnGotPointerCapture` | `func(*event.PointerEvent)` | Runs when the element captures the pointer. |
| `OnInput` | `func(*event.InputEvent)` | Handles input events. |
| `OnInvalid` | `func(event.Event)` | Handles invalid events when a control fails constraint validation. Preventing the default keeps ReportValidity from focusing it. |
| `OnKeyDown` | `func(*event.KeyEvent)` | Handles key presses. |
| `OnLostPointerCapture` | `func(*event.PointerEvent)` | Runs when the element loses pointer capture. |
| `OnMouseDown` | `func(*event.MouseEvent)` | Handles mouse button presses. |
| `OnMouseUp` | `func(*event.MouseEvent)` | Handles mouse button releases. |
| `OnPointerCancel` | `func(*event.PointerEvent)` | Handles canceled pointer interactions. |
| `OnPointerDown` | `func(*event.PointerEvent)` | Handles pointer presses. |
| `OnPointerEnter` | `func(*event.PointerEvent)` | Handles the pointer entering the element (does not bubble). |
| `OnPointerLeave` | `func(*event.PointerEvent)` | Handles the pointer leaving the element (does not bubble). |
| `OnPointerMove` | `func(*event.PointerEvent)` | Handles pointer movement. |
| `OnPointerOut` | `func(*event.PointerEvent)` | Handles bubbling pointer-out events. |
| `OnPointerOver` | `func(*event.PointerEvent)` | Handles bubbling pointer-over events. |
| `OnPointerUp` | `func(*event.PointerEvent)` | Handles pointer releases. |
| `OnScroll` | `func(*event.ScrollEvent)` | Handles scroll events. |
| `OnToggle` | `func(*event.ToggleEvent)` | Handles toggle events after a popover opened or closed. |
| `OnWheel` | `func(*event.WheelEvent)` | Handles wheel input. |
<!-- genref:end -->

Events follow the same capture, target, and bubble phases as in the terminal port. Call `StopPropagation` on the event to stop it bubbling. Elements that have a role of their own, such as `Checkbox` and `Progress`, keep it unless you set `Role`.
