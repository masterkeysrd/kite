---
title: Elements
description: Compose terminal interfaces with reactive term/ui tags or retained term/element trees, from text and form controls to lists, tables, and overlays.
platforms: [Terminal]
---

Kite offers two authoring layers for the terminal port: **Reactive (Kitex)** uses tags from `term/ui` inside `kitex.FC` components with `kitex.UseState` (the default for most apps), while **Imperative (DOM)** constructs retained `term/element` trees directly with `.Ref(&x)`, `.SetText(...)`, `.OnPress(...)`, and `.OnKey(...)` when you want zero-VDOM trees, typed element refs, or custom widgets. Building a GFX app instead? See [GFX elements](../gfx/elements.md).

`OnEvent` and typed helpers such as `OnClick` register on the DOM target and
ignore nil handlers. Use `AddEventListener` when you need a subscription to
cancel. `DispatchEvent` follows parents, crossing a private root to its host
and a parentless overlay to its anchor. A detached tree does not bubble to
its owner document. The DOM invokes each listener in the current document's
callback scope, including when the element moves between documents.

`DispatchEvent` is synchronous. For document selection, read `doc.Selection()` immediately
or listen on `doc` for `event.EventSelectionChange`. The terminal queues one task for all
changes before delivery. `input.OnSelectionChange` still reports byte offsets synchronously.

`dom.RoleOf` uses the explicit `role` when present. Buttons, inputs, selects,
options, checkboxes and progress controls default to `button`, `textbox`, `combobox`,
`option`, `checkbox` and `progressbar`. `dom.AccessibleName` prefers `aria-label`
(set via `AccessibleLabel`), then an associated or wrapping label, then content
for roles such as buttons. These are DOM semantics for [testing](testing.md),
not a platform accessibility bridge.

The terminal body fills the viewport by default. Use `ui.CreateRoot(eng.Document().Body())`
for a root the app unmounts on stop. `term.App.Mount` replaces the body with an imperative
tree and resets the terminal's focus scope. To keep the body, append children to it instead.

`el.Focus()` asks the terminal to focus a control. `el.Blur()` clears focus only when
that control has focus. `doc.ActiveElement()` returns the focused control or, without focus,
the body. `doc.IsElementActive(el)` includes this fallback. If you mount a control as the
body, it remains the active element even after blur. Use `doc.IsElementFocused(el)` or,
in tests, `env.HasFocus(el)` to check actual focus. Inputs and text areas request
caret scrolling only if they hold focus after the request.

For a Kitex subtree inside an imperative element, keep `root := ui.CreateRoot(container)`.
Call `root.Render(node)` for the first render and subsequent updates. Call `root.Unmount()`
before removing the container. A detached box in a fresh document renders synchronously.

## Build a form

In reactive components, state drives `ui.Input`, `ui.Button`, and `ui.Form` through props. In imperative trees, keep typed refs with `.Ref(&x)` and wire `.OnChange(...)` and `.OnEvent(...)` below the tree. Strings passed to imperative constructors become text nodes, and `element.Br()` inserts a hard line break (the constructor is `Br`, not `BR`).

<kite-example name="doc-elements-login" reactive="doc-elements-login-reactive" imperative="doc-elements-login-imperative" title="Sign in" hint="Enter a password to enable Sign in."></kite-example>

Use `ID` / `WithID` for lookup, `Class` / `WithClass` to identify a group, and `WithTabIndex` to control keyboard navigation. For custom attributes use `Attributes` or `SetAttribute(name, value)`, for example `form.SetAttribute("data-screen", "auth")`. Disable a control with `Disabled` rather than merely changing its color. A password mask changes **display**, not the value delivered to the change handler; use `Mask` / `WithMask` for a custom mask rune, and never log password values.

## Canvas

`element.Canvas(width, height, mode)` creates a retained bitmap. Dimensions are in drawing
units, with `(0, 0)` at the top left and positive y pointing down. Its default size in cells
rounds each dimension up. Style sizes change the box, not the bitmap. Paint clips the bitmap
to the content box and ancestor clips without stretching it. Canvas glyphs do not join borders.

| `element` mode | Units per cell | Color |
| --- | --- | --- |
| `CanvasBlock` (zero) | 1 × 1 | Foreground and background |
| `CanvasHalfBlock` | 1 × 2 | Independent top and bottom colors (`▀` and `▄`) |
| `CanvasBraille` | 2 × 4 | All dots share the last color set in their cell |

Draw on the window loop. `Context()` returns the same context across resizes. Its `Color`
(default white) and Block `Background` (default transparent) are `color.NRGBA` values.
`Size()` returns a `geom.CellSize` in drawing units. `Set(x, y)` plots a unit. `Line(a, b)`
includes both `geom.CellPoint` endpoints. `Rect(r)` and `FillRect(r)` take a `geom.CellRect`.
`Circle(center, radius)` draws an outline. `Text(x, y, text)` writes printable single-cell
clusters only in Block mode. `Clear()` erases the bitmap. Drawing requests paint, not layout.

`Resize(width, height, mode)` or a change to the corresponding Kitex props clears the bitmap
and dispatches a non-bubbling `canvasresize` with the new drawing dimensions. Listen with
`OnEvent(event.EventCanvasResize, handler)`. Identical settings preserve the contents.
Mouse and wheel `Local` coordinates identify the top-left drawing unit of the terminal cell
relative to the content box. Hit testing is cell-accurate in every mode. `Screen` stays in cells.

With Kitex, use a ref and draw in `UseLayoutEffect`:

```go
var Spark = kitex.FC("Spark", func(kitex.NoProps) kitex.Node {
    ref := kitex.UseRef[*element.CanvasElement](nil)
    kitex.UseLayoutEffect(func() {
        if canvas := ref.Current; canvas != nil {
            canvas.Context().Line(geom.CellPoint{Y: 7}, geom.CellPoint{X: 31})
        }
    })
    return ui.Canvas(ui.CanvasProps{
        Ref: ref, Width: 32, Height: 8, Mode: element.CanvasBraille,
    })
})
```

## Button

A `Button` activates on click, or on Space or Enter while focused; disabling it removes it from focus order and suppresses activation. Inside a `Form`, buttons default to `"submit"`, so set `"button"` explicitly for non-submitting actions.

<kite-example name="doc-elements-button" reactive="doc-elements-button-reactive" imperative="doc-elements-button-imperative" title="Button" hint="Press Deploy, then toggle Disable / Enable."></kite-example>

<!-- genref:start props pkg=term/ui type=ButtonProps omit=ElementProps details="Props (`ui.ButtonProps`)" -->
<details>
<summary>Props (<code>ui.ButtonProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Active` | `bool` | Marks the button as pressed. |
| `Type` | `string` | Form action type: "submit" (default in a Form), "button", or "reset". |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnPress` | `func()` | Runs on click, Space, or Enter when the button is enabled. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Input

`Input` is a single-line editable text field with horizontal scrolling, cursor navigation, text selection, and clipboard support. Change callbacks (`OnValueChange` / `.OnChange`) fire only on user edits, not on programmatic `SetValue` calls.

<kite-example name="doc-elements-input" reactive="doc-elements-input-reactive" imperative="doc-elements-input-imperative" title="Input" hint="Click the field and type to see the live character count."></kite-example>

<!-- genref:start props pkg=term/ui type=InputProps omit=ElementProps details="Props (`ui.InputProps`)" -->
<details>
<summary>Props (<code>ui.InputProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Mask` | `rune` | Custom rune used to mask characters when Password is true. |
| `Name` | `string` | Field name used when collecting Form values. |
| `Password` | `bool` | Masks rendered glyphs without changing the underlying value. |
| `Placeholder` | `string` | Hint shown while the field is empty; never submitted as a value. |
| `PlaceholderStyle` | `style.Style` | Style applied to the placeholder text. |
| `Value` | `string` | Initial text value; replaces the field content when the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnValueChange` | `func(string)` | Runs with the updated string after each user edit. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## TextArea

`TextArea` wraps words and scrolls vertically when content exceeds its height.
Enter inserts `"\n"`, Up and Down move between lines, and Home and End jump to the
start and end of the text.

The default right padding is one cell. When text fills a row, the caret occupies
that cell on the same row. The next character wraps. At a soft wrap, typing and
horizontal arrows place the caret at the preceding row's end. Clicking past the
last character keeps the caret on the clicked row. Clicking column zero or moving
vertically to it selects the start of that row. An explicit selection at a wrap
uses the following row. With `Padding(0)`, a caret just outside a full row is clipped.

<kite-example name="doc-elements-textarea" reactive="doc-elements-textarea-reactive" imperative="doc-elements-textarea-imperative" title="TextArea" hint="Edit lines or press Enter to add a new line."></kite-example>

<!-- genref:start props pkg=term/ui type=TextAreaProps omit=ElementProps details="Props (`ui.TextAreaProps`)" -->
<details>
<summary>Props (<code>ui.TextAreaProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Field name used when collecting Form values. |
| `Placeholder` | `string` | Hint shown while the field is empty. |
| `PlaceholderStyle` | `style.Style` | Style applied to the placeholder text. |
| `Value` | `string` | Initial multi-line text; replaces content when the prop changes. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnValueChange` | `func(string)` | Runs with the full text after each user edit. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Checkbox

`Checkbox` represents an independent boolean setting toggled by click or Space. Change callbacks (`OnCheckedChange` / `.OnChange`) fire only on user toggles, not on programmatic `SetChecked` or prop updates.

<kite-example name="doc-elements-checkbox" reactive="doc-elements-checkbox-reactive" imperative="doc-elements-checkbox-imperative" title="Checkbox" hint="Click the checkbox or label, or focus and press Space."></kite-example>

<!-- genref:start props pkg=term/ui type=CheckboxProps omit=ElementProps details="Props (`ui.CheckboxProps`)" -->
<details>
<summary>Props (<code>ui.CheckboxProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Checked` | `bool` | Initial checked state; updates the control when the prop changes. |
| `CheckedGlyph` | `string` | Custom glyph shown when checked (defaults to "[X]"). |
| `Name` | `string` | Field name used when collecting Form values. |
| `UncheckedGlyph` | `string` | Custom glyph shown when unchecked (defaults to "[ ]"). |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnCheckedChange` | `func(bool)` | Runs with the new boolean state after a user toggle. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## RadioGroup and Radio

A `RadioGroup` coordinates its descendant `Radio` controls so only one remains selected at a time (use `.DefaultValue(...)` imperatively for the initial selection). Arrow keys cycle selection through the group with wrap-around, and disabling the group disables every radio inside it.

<kite-example name="doc-elements-radio" reactive="doc-elements-radio-reactive" imperative="doc-elements-radio-imperative" title="RadioGroup and Radio" hint="Select a digest frequency."></kite-example>

<!-- genref:start props pkg=term/ui type=RadioGroupProps omit=ElementProps details="Props (`ui.RadioGroupProps`)" -->
<details>
<summary>Props (<code>ui.RadioGroupProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Value` | `string` | Selected radio value; synchronizes descendant Radio elements. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnValueChange` | `func(string)` | Runs with the selected radio value after a user change. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

<!-- genref:start props pkg=term/ui type=RadioProps omit=ElementProps details="Props (`ui.RadioProps`)" -->
<details>
<summary>Props (<code>ui.RadioProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `CheckedGlyph` | `string` | Custom glyph shown when selected (defaults to "(•)"). |
| `Name` | `string` | Field name used when collecting Form values. |
| `UncheckedGlyph` | `string` | Custom glyph shown when unselected (defaults to "( )"). |
| `Value` | `string` | Option value reported to the enclosing RadioGroup. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Select

`Select` opens a dropdown overlay on click, Enter, Space, Up, or Down; Up and Down navigate options, Enter or Space chooses, and Escape or an outside click closes it. It reports each option's underlying **value** rather than its display text—note that imperative `element.Option(text, value)` takes display text first and value second.

<kite-example name="doc-elements-select" reactive="doc-elements-select-reactive" imperative="doc-elements-select-imperative" title="Select" hint="Open the dropdown and pick a region to compare label vs value."></kite-example>

<!-- genref:start props pkg=term/ui type=SelectProps omit=ElementProps details="Props (`ui.SelectProps`)" -->
<details>
<summary>Props (<code>ui.SelectProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Name` | `string` | Field name used when collecting Form values. |
| `Value` | `string` | Selected option value. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnValueChange` | `func(string)` | Runs with the chosen option value after a user selection. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

<!-- genref:start props pkg=term/ui type=OptionProps omit=ElementProps details="Props (`ui.OptionProps`)" -->
<details>
<summary>Props (<code>ui.OptionProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `Text` | `string` | Display label shown in the dropdown menu. |
| `Value` | `string` | Underlying value reported by Select when chosen. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Label

A `Label` associates with its first wrapped control or a matching `ID` elsewhere in the same document via `For` / `.For(id)`. Clicking it focuses an `Input` or `TextArea`, toggles a `Checkbox`, selects a `Radio`, presses a `Button`, or opens a `Select`. Disabled targets are ignored, and a missing or non-control ID leaves the label unassociated.

<kite-example name="doc-elements-label" reactive="doc-elements-label-reactive" imperative="doc-elements-label-imperative" title="Label" hint="Click Send release notes to toggle, or click Your name to focus the input."></kite-example>

<!-- genref:start props pkg=term/ui type=LabelProps omit=ElementProps details="Props (`ui.LabelProps`)" -->
<details>
<summary>Props (<code>ui.LabelProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `For` | `string` | ID of the target control; when empty, targets the first labelable descendant. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Form

`Form` groups named descendant controls (`Name` / `WithName`) and coordinates submission and reset:

- `Values()` returns a `map[string]any` of all named controls in the subtree.
- `SetValues(values)` writes matching named controls in place.
- `Submit()` (also triggered by Enter in an `Input` or a `"submit"` button) dispatches `event.EventSubmit` with the collected values.
- `Reset()` (also triggered by a `"reset"` button) dispatches a cancelable `event.EventReset` and restores initial values unless a listener calls `PreventDefault()`.

<kite-example name="doc-elements-form" reactive="doc-elements-form-reactive" imperative="doc-elements-form-imperative" title="Form" hint="Click Fill, edit fields, Submit, or Reset."></kite-example>

<!-- genref:start props pkg=term/ui type=FormProps omit=ElementProps details="Props (`ui.FormProps`)" -->
<details>
<summary>Props (<code>ui.FormProps</code>)</summary>

| Event | Type | Description |
| --- | --- | --- |
| `OnSubmit` | `func(map[string]any)` | Runs on form submission with the map of named control values. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Lists

`UL` and `OL` synthesize bullet and ordinal markers automatically for `LI` children; customize or hide markers with `ListStyleType` (or `ListStyleNone`) in `Style`. Inside inline text, `Span` styles a run without breaking the line and `Br` inserts a forced line break.

<kite-example name="doc-elements-lists" reactive="doc-elements-lists-reactive" imperative="doc-elements-lists-imperative" title="Lists" hint="Unordered and ordered lists render markers automatically."></kite-example>

## Table

Structure tables with `THead`, `TBody`, and `TFoot` sections holding `TR` rows of `TH` and `TD`
cells. Cells in each column share a resolved width. Borders are separate by default. Set
`BorderCollapse(style.BorderCollapse)` on the table or an ancestor for shared seams and
box-drawing junctions.

<kite-example name="doc-elements-table" reactive="doc-elements-table-reactive" imperative="doc-elements-table-imperative" title="Table" hint="Linux spans two body rows; the footer spans both columns."></kite-example>

<!-- genref:start props pkg=term/ui type=TDProps omit=ElementProps details="Props (`ui.TDProps` / `ui.THProps`)" -->
<details>
<summary>Props (<code>ui.TDProps</code> / <code>ui.THProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `ColSpan` | `int` | Number of columns the cell spans (0 means 1). |
| `RowSpan` | `int` | Number of rows the cell spans (0 means 1). |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Overlay

Attach an `Overlay` to show floating content and detach it to hide it; it shrink-wraps to its content by default. `Anchor` controls **position**, not DOM parentage—in Kitex, read the anchor element from a `Ref` after the first render. When flipping is enabled and neither the preferred nor opposite side fits in the viewport, layout picks the side with more available space.

<kite-example name="doc-elements-overlay" reactive="doc-elements-overlay-reactive" imperative="doc-elements-overlay-imperative" title="Overlay" hint="Press Help to toggle the anchored hint."></kite-example>

<!-- genref:start props pkg=term/ui type=OverlayProps omit=ElementProps details="Props (`ui.OverlayProps`)" -->
<details>
<summary>Props (<code>ui.OverlayProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `Anchor` | `dom.Element` | Reference element used to position the overlay. |
| `Flip` | `bool` | Flips to the opposite side when the preferred placement overflows the viewport. |
| `Placement` | `geom.Placement` | Preferred side relative to Anchor. |
| `ZIndex` | `int` | Stacking order among overlays; higher values paint on top. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Dialog

`Dialog` covers the full viewport in the top layer and traps keyboard focus inside its own focus scope. Connecting it registers the top-layer entry and pushes its focus scope; disconnecting it removes both. A dialog never closes itself, so always provide an explicit dismissal control inside it.

<kite-example name="doc-elements-dialog" reactive="doc-elements-dialog-reactive" imperative="doc-elements-dialog-imperative" title="Dialog" hint="Open About and dismiss it with Close."></kite-example>

<!-- genref:start props pkg=term/ui type=DialogProps omit=ElementProps details="Props (`ui.DialogProps`)" -->
<details>
<summary>Props (<code>ui.DialogProps</code>)</summary>

| Property | Type | Description |
| --- | --- | --- |
| `ZIndex` | `int` | Stacking order in the document overlay list. |

Also accepts all shared `ElementProps` fields.

</details>
<!-- genref:end -->

## Connect and disconnect

Register `OnConnect(func() { ... })` on an imperative element to run setup each time it joins a live document, including on reattachment, and `OnDisconnect(func() { ... })` for cleanup right before it leaves. Both hooks run synchronously in registration order while `IsConnected()` is true; adding a child to a detached tree defers its connect hooks until the tree is mounted.

For an ordinary mounted element that needs top-layer stacking without `Overlay` or `Dialog`, manage membership directly on the document. Calling `ShowOverlay` for an existing element updates its z-index; `HideOverlay` removes the top-layer entry without detaching the DOM node (not a substitute for disconnecting a modal `Dialog`).

```go
func pinNotice(doc dom.Document, notice dom.Element) func() {
	doc.ShowOverlay(notice, 10)
	return func() { doc.HideOverlay(notice) }
}
```

## Define an element

Embed `term/element.Custom` and choose one initializer per card:

- `c.Init(c, "x-card")` starts detached like `element.Box()` for later adoption.
- `c.InitIn(doc, c, "x-card")` starts detached like `element.NewBox(doc)`, with `doc` and its loop available immediately.

Appending the card preserves its identity. Embedding `dom.Element` alone does not create a node.

```go
type CardElement struct{
    element.Custom[CardElement]
}

func (*CardElement) DefaultStyle() style.Style {
    return style.S().Width(style.Cells(24))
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
            c.SetStyle(style.S().Width(style.Cells(32)))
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

<!-- genref:start elements port=term -->
| Reactive tag (Kitex) | Imperative (`element`) | Use it for |
| --- | --- | --- |
| `ui.Box` | `element.Box` | Creates a generic container for block, flex, or grid layout. |
| `ui.Canvas` | `element.Canvas` | Displays a retained bitmap. |
| `ui.Span` | `element.Span` | Creates an inline container for styled text runs. |
| `kitex.Text`, `kitex.Textf` | `element.Text` (or `string`) | Text leaf node; update containers in place with `.SetText(...)`. |
| `ui.Br` | `element.Br` | Forces a line break inside inline content. |
| `ui.Label` | `element.Label` | Captions a control and focuses or activates it when clicked. |
| `ui.Button` | `element.Button` | Creates a focusable control activated by click, Space, or Enter. |
| `ui.Input` | `element.Input` | Creates a single-line editable text field. |
| `ui.TextArea` (`ui.Textarea`) | `element.TextArea` | Creates a multi-line editable text field. |
| `ui.Checkbox` | `element.Checkbox` | Creates a toggle control with checked and unchecked states. |
| `ui.RadioGroup`, `ui.Radio` | `element.RadioGroup`, `element.Radio` | Owns a set of `Radio` options and keeps one selected. |
| `ui.Select`, `ui.Option` | `element.Select`, `element.Option` | Lets the user choose one `Option` from a dropdown overlay. |
| `ui.Form` | `element.Form` | Groups named controls to collect values, submit, and reset. |
| `ui.UL`, `ui.OL`, `ui.LI` | `element.UL`, `element.OL`, `element.LI` | Bulleted (`UL`) and numbered (`OL`) lists of `LI` items. |
| `ui.Table`, `ui.THead`, `ui.TBody`, `ui.TFoot`, `ui.TR`, `ui.TH`, `ui.TD` | `element.Table`, `element.THead`, `element.TBody`, `element.TFoot`, `element.TR`, `element.TH`, `element.TD` | Lays out rows, columns, and spanned cells. |
| `ui.Overlay` | `element.Overlay` | Renders a floating layer positioned against an anchor element. |
| `ui.Dialog` | `element.Dialog` | Renders a full-viewport modal layer that traps keyboard focus. |
<!-- genref:end -->

## Props shared by every element

`OnPasteCapture` and `OnPaste` receive the same `*event.ClipboardEvent`, including
for bracketed paste. Check `Formats()` and prevent default in either listener to block
insertion into `Input` or `TextArea` before requesting a format with `Read(mime).Then`.
See [Clipboard](../platforms/clipboard.md).

`ElementProps` holds the common attributes and typed event listeners accepted by every `term.*` tag:

<!-- genref:start props pkg=term/ui type=ElementProps omit_suffix=Capture details="Shared props (`ui.ElementProps`)" -->
<details>
<summary>Shared props (<code>ui.ElementProps</code>)</summary>

**Properties**

| Property | Type | Description |
| --- | --- | --- |
| `Aria` | `dom.AriaProps` | Declares typed ARIA attributes. Set the role and aria-label through Attributes. |
| `Attributes` | `map[string]string` | Sets arbitrary string attributes on the element. |
| `Class` | `string` | Sets the element's class attribute. |
| `CursorNavigable` | `bool` | Enables spatial cursor navigation for this element. |
| `Disabled` | `bool` | Disables the element and removes it from focus order. |
| `Draggable` | `bool` | Makes the element a drag source. |
| `Hidden` | `bool` | Hides the element from layout and paint. |
| `ID` | `string` | Identifies the element in the document for lookup and label association. |
| `Inert` | `bool` | Makes the element and its subtree ignore pointer, focus, selection and accessibility interaction. |
| `Key` | `string` | Identifies this element among its siblings during reconciliation. |
| `Ref` | `kitex.RefSetter` | Receives the underlying host element. |
| `Style` | `style.Style` | Supplies the element's author-defined style. |

**Events**

| Event | Type | Description |
| --- | --- | --- |
| `OnBeforeInput` | `func(*event.InputEvent)` | Handles cancelable beforeinput events during bubble phase. |
| `OnBlur` | `func(*event.FocusEvent)` | Handles blur events (does not bubble). |
| `OnChange` | `func(*event.ChangeEvent)` | Handles change events during bubble phase. |
| `OnClick` | `func(*event.MouseEvent)` | Handles click events during bubble phase. |
| `OnCopy` | `func(*event.ClipboardEvent)` | Handles copy events during bubble phase. |
| `OnCut` | `func(*event.ClipboardEvent)` | Handles cut events during bubble phase. |
| `OnDrag` | `func(*event.DragEvent)` | Handles pointer drag events during bubble phase. |
| `OnDragEnd` | `func(*event.DragEvent)` | Handles drag end events during bubble phase. |
| `OnDragEnter` | `func(*event.DragEvent)` | Handles drag enter events during bubble phase. |
| `OnDragLeave` | `func(*event.DragEvent)` | Handles drag leave events during bubble phase. |
| `OnDragOver` | `func(*event.DragEvent)` | Handles drag over events during bubble phase. |
| `OnDragStart` | `func(*event.DragEvent)` | Handles drag start events during bubble phase. |
| `OnDrop` | `func(*event.DragEvent)` | Handles drop events during bubble phase. |
| `OnFocus` | `func(*event.FocusEvent)` | Handles focus events (does not bubble). |
| `OnFocusIn` | `func(*event.FocusEvent)` | Handles bubbling focus-in events. |
| `OnFocusOut` | `func(*event.FocusEvent)` | Handles bubbling focus-out events. |
| `OnInput` | `func(*event.InputEvent)` | Handles input events during bubble phase. |
| `OnKeyDown` | `func(*event.KeyEvent)` | Handles key press events during bubble phase. |
| `OnKeyUp` | `func(*event.KeyEvent)` | Handles key release events during bubble phase. |
| `OnMouseDown` | `func(*event.MouseEvent)` | Handles mouse button press events during bubble phase. |
| `OnMouseEnter` | `func(*event.MouseEvent)` | Handles pointer enter events (does not bubble). |
| `OnMouseLeave` | `func(*event.MouseEvent)` | Handles pointer leave events (does not bubble). |
| `OnMouseMove` | `func(*event.MouseEvent)` | Handles pointer movement events during bubble phase. |
| `OnMouseOut` | `func(*event.MouseEvent)` | Handles bubbling pointer-out events. |
| `OnMouseOver` | `func(*event.MouseEvent)` | Handles bubbling pointer-over events. |
| `OnMouseUp` | `func(*event.MouseEvent)` | Handles mouse button release events during bubble phase. |
| `OnPaste` | `func(*event.ClipboardEvent)` | Handles paste events during bubble phase. |
| `OnPointerCancel` | `func(*event.PointerEvent)` | Handles canceled pointer events during bubble phase. |
| `OnPointerDown` | `func(*event.PointerEvent)` | Handles pointer press events during bubble phase. |
| `OnPointerEnter` | `func(*event.PointerEvent)` | Handles pointer enter events (does not bubble). |
| `OnPointerLeave` | `func(*event.PointerEvent)` | Handles pointer leave events (does not bubble). |
| `OnPointerMove` | `func(*event.PointerEvent)` | Handles pointer movement events during bubble phase. |
| `OnPointerOut` | `func(*event.PointerEvent)` | Handles bubbling pointer-out events. |
| `OnPointerOver` | `func(*event.PointerEvent)` | Handles bubbling pointer-over events. |
| `OnPointerUp` | `func(*event.PointerEvent)` | Handles pointer release events during bubble phase. |
| `OnScroll` | `func(*event.ScrollEvent)` | Handles scroll events during bubble phase. |
| `OnSelectionChange` | `func(*event.SelectionChangeEvent)` | Handles text selection change events during bubble phase. |
| `OnWheel` | `func(*event.WheelEvent)` | Handles mouse wheel events during bubble phase. |

Every bubbling event prop also has an `On<Event>Capture` counterpart for the capture phase (38 capture handlers omitted).

</details>
<!-- genref:end -->

See [Events and focus](../core/events-and-focus.md) to connect handlers and [Layout](../core/layout.md) to size the tree.
