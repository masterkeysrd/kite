---
title: GFX widgets
description: Compose windows from View, Text, Button, TextInput, TextArea, Checkbox, Radio, Progress, Dialog, lists, tables, Image, and Overlay, and learn which props and events each one supports.
platforms: [GFX]
---

The `gfx` package provides these widgets as Kitex tags. Each tag takes a props struct followed by child nodes. Use `kitex.Text` or `kitex.Textf` for text.

| Tag | Props | Use it for |
| --- | --- | --- |
| `gfx.View` | `ViewProps` | A box that groups and lays out other widgets (`gfx.Div` is an alias) |
| `gfx.Text` | `TextProps` | Inline text |
| `gfx.Span` | `SpanProps` | An inline container, like an HTML `span` |
| `gfx.Br` | `BrProps` | A forced line break inside inline content |
| `gfx.Label` | `LabelProps` | A caption that focuses and activates its control |
| `gfx.Button` | `ButtonProps` | A focusable control activated by click, Space, or Enter |
| `gfx.TextInput` | `TextInputProps` | A single-line editable field |
| `gfx.TextArea` | `TextAreaProps` | A multi-line editable field |
| `gfx.Checkbox` | `CheckboxProps` | A control with an on and an off state |
| `gfx.RadioGroup`, `gfx.Radio` | `RadioGroupProps`, `RadioProps` | One choice out of several |
| `gfx.Select`, `gfx.SelectOption` | `SelectProps`, `SelectOptionProps` | One choice out of several, picked from a menu |
| `gfx.Progress` | `ProgressProps` | How far a task has come, or an animation while that is unknown |
| `gfx.UL`, `gfx.OL`, `gfx.LI` | `ULProps`, `OLProps`, `LIProps` | Bulleted and numbered lists |
| `gfx.Table`, `gfx.THead`, `gfx.TBody`, `gfx.TFoot`, `gfx.TR`, `gfx.TH`, `gfx.TD` | `TableProps`, `TableGroupProps`, `TableRowProps`, `TableCellProps` | Rows and columns |
| `gfx.Image` | `ImageProps` | A bitmap from any Go `image.Image` |
| `gfx.Overlay` | `OverlayProps` | Content drawn above the window, positioned against an anchor |
| `gfx.Dialog` | `DialogProps` | A modal layer that centers its content and traps focus |

There is no separate scroll widget: any `View` scrolls when it has a constrained height and `OverflowY(style.OverflowAuto)`. For menus other than a select, build them from `Button` and `Overlay`.

## Build a form

This component asks for a notebook title and shows the saved value. State lives in Kitex, so the same hooks work as in a terminal app.

```go
var page = style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexColumn).
	Gap(style.Gap{Row: 8}).
	Padding(style.EdgesAll(16))

var NotebookForm = kitex.FC("NotebookForm", func(kitex.NoProps) kitex.Node {
	title, setTitle := kitex.UseState("")
	saved, setSaved := kitex.UseState("")

	return gfx.View(gfx.ViewProps{Style: page},
		gfx.Text(gfx.TextProps{}, kitex.Text("Notebook title")),
		gfx.TextInput(gfx.TextInputProps{
			AccessibleLabel: "Notebook title",
			Placeholder:     "Field notes",
			OnChange:        func(v string) { setTitle(v) },
		}),
		gfx.Button(gfx.ButtonProps{
			Disabled: title() == "",
			OnPress:  func() { setSaved(title()) },
		}, kitex.Text("Save")),
		gfx.Text(gfx.TextProps{}, kitex.Textf("Saved: %s", saved())),
	)
})
```

## Props shared by every widget

`ElementProps` (and the structs derived from it) carries these fields:

| Field | Purpose |
| --- | --- |
| `Key` | Identifies a child among its siblings when a list changes |
| `ID`, `Class` | Lookup and grouping; tests find nodes with `GetNodeByID` |
| `Role`, `AccessibleLabel` | Accessibility role and name. Always label inputs and icon-only buttons |
| `Style` | The author style (see [GFX styling](styling.md)) |
| `Hidden`, `Disabled` | Hide the widget, or disable it on widgets that support it |
| `Ref` | Receives the underlying element, for focus or measurement |
| `OnClick`, `OnMouseDown`, `OnMouseUp`, `OnWheel` | Pointer events |
| `OnKeyDown` | Key presses on the focused widget |
| `OnFocus`, `OnBlur` | Focus changes |
| `OnInput`, `OnScroll` | Edits and scroll changes |

Events follow the same capture, target, and bubble phases as in the terminal port. Call `StopPropagation` on the event to stop it bubbling. Widgets that have a role of their own, such as `Checkbox` and `Progress`, keep it unless you set `Role`.

## Button

`OnPress` runs with no arguments when the button is clicked, or when it is focused and the user presses Space or Enter. It runs independently of `OnClick`, which receives the mouse event. A disabled button isn't focusable and ignores both. Style `Hover`, `Focus`, `Active`, and `Disabled` states on its style, not with extra props.

## TextInput

- `Value` sets the initial text, and replaces the text when the prop changes. Update it only when you want to overwrite what the user typed.
- `OnChange` receives the new text after every edit.
- `Placeholder` is a hint shown while the field is empty. It is never the value.
- `Password` masks the displayed text with one centered dot per character, without changing the value.
- The caret blinks every 500 ms while the input is focused and stays solid for a full period after focus, caret movement, typing, or a mouse press, and for as long as a mouse button is held. It is hidden while text is selected and while the window is not focused.
- `Name` identifies the field to a form.
- `AccessibleLabel` names the field even after the user types, unlike a placeholder.

To focus or select text from code, keep a ref to the element:

```go
name := kitex.UseRef[*element.TextInputElement](nil)

kitex.UseLayoutEffect(func() {
	if el := name.Current; el != nil {
		el.Focus()
	}
})

return gfx.TextInput(gfx.TextInputProps{Ref: name, AccessibleLabel: "Name"})
```

## TextArea

A `TextArea` is a `TextInput` that keeps line breaks. It takes the same props (`Value`, `OnChange`, `Placeholder`, `Name`) and behaves the same way: the caret blinks, text can be selected and pasted, and `Value` replaces the text only when the prop changes.

- Enter starts a new line. Up and Down move between lines, and Home and End jump to the start and end of the text.
- Long lines wrap inside the field. When the text is taller than the field, it scrolls to keep the caret in view.
- Line endings are always `"\n"`. Pasted or assigned `"\r\n"` and `"\r"` are converted.
- The default size is 280 × 96 pixels. Set `Width` and `Height` in `Style` to change it.

## Checkbox, RadioGroup and Radio

A `Checkbox` toggles with a click or Space. `Checked` is the initial state and replaces it when the prop changes; `OnChange` receives the new state after the user toggles it, not after code does.

```go
gfx.Checkbox(gfx.CheckboxProps{
	ID: "news", AccessibleLabel: "Send me the newsletter",
	Checked: subscribed(), OnChange: setSubscribed,
})
```

A `RadioGroup` keeps exactly one `Radio` selected. Its `Value` holds the selected radio's `Value`, and `OnChange` receives the value the user picks. Arrow keys move the selection through the group and wrap around. Disabling the group disables every radio in it.

```go
gfx.RadioGroup(gfx.RadioGroupProps{Value: plan(), OnChange: setPlan},
	gfx.Radio(gfx.RadioProps{ID: "free", Value: "free", AccessibleLabel: "Free"}),
	gfx.Radio(gfx.RadioProps{ID: "pro", Value: "pro", AccessibleLabel: "Pro"}),
)
```

Checkbox and radio draw their own box, so they look the same on every platform. Restyle them with `Style`; the on state is set by the control, not by the style.

A `Select` shows the chosen option in a trigger and opens a menu of `SelectOption` choices below it, or above it when there is no room. The menu is at least as wide as the trigger and scrolls when it is long. Enter, Space, or Down opens it from the keyboard. Inside the menu, Up, Down, Home, and End move through the options (disabled ones are skipped and the list wraps), Enter or Space chooses, and Escape, Tab, or a click outside closes it. `Value` is the selected option's `Value` and replaces the selection only when the prop changes. `OnChange` runs only for choices the user makes. `Placeholder` shows while no option matches the value, and defaults to "Select…". Each option takes its text from `Label`, not from children.

```go
gfx.Select(gfx.SelectProps{ID: "fruit", Value: fruit(), Placeholder: "Pick a fruit", OnChange: setFruit},
	gfx.SelectOption(gfx.SelectOptionProps{Value: "apple", Label: "Apple"}),
	gfx.SelectOption(gfx.SelectOptionProps{Value: "durian", Label: "Durian", Disabled: true}),
)
```

When the select has an `ID`, the menu gets the ID `<id>-menu` and each item `<id>-option-<value>`, which is useful in tests. The trigger's focus ring shows only for keyboard focus.

## Label

A `Label` captions a control. Clicking it focuses the control and, for a button, checkbox, or radio, activates it. Wrap the control, or point `For` at its `ID`. Clicking the control inside its own label toggles it once.

```go
gfx.Label(gfx.LabelProps{For: "news"}, kitex.Text("Send me the newsletter"))
```

A label is inline by default, so it has no box of its own to click outside its text. Give it `Display(style.DisplayInlineBlock)` when you need a larger target.

## Progress

`Progress` shows `Value` out of `Max` (1 when `Max` is zero), clamped to that range. With `Indeterminate` set, it ignores the value and slides a segment back and forth while the widget is on screen, for work whose length is unknown. `FillStyle` styles the filled part, for example to change its color. The default track is 160 × 8 pixels.

## Span and Br

`Span` is an inline container, so styles such as color and weight apply to a run of text without breaking the line. `Br` ends the current line. It has no children and cannot be focused.

## Lists

`UL` draws a disc before each `LI`, and `OL` numbers them. Set `ListStyleType` in `Style` to change the marker, or to `ListStyleNone` to remove it. Both lists indent their items by 28 pixels, which you can change with padding.

## Tables

A `Table` holds `THead`, `TBody`, and `TFoot` groups of `TR` rows, which hold `TH` and `TD` cells. Cells in a column share a width. `TableCellProps` has `ColSpan` and `RowSpan` to cover several columns or rows. Header cells are bold and centered. Put rows inside a `TBody`, as you would in HTML.

```go
gfx.Table(gfx.TableProps{},
	gfx.THead(gfx.TableGroupProps{}, gfx.TR(gfx.TableRowProps{},
		gfx.TH(gfx.TableCellProps{}, kitex.Text("Item")),
		gfx.TH(gfx.TableCellProps{}, kitex.Text("Qty")),
	)),
	gfx.TBody(gfx.TableGroupProps{},
		gfx.TR(gfx.TableRowProps{},
			gfx.TD(gfx.TableCellProps{}, kitex.Text("Pears")),
			gfx.TD(gfx.TableCellProps{}, kitex.Text("3")),
		),
		gfx.TR(gfx.TableRowProps{},
			gfx.TD(gfx.TableCellProps{ColSpan: 2}, kitex.Text("Fresh today")),
		),
	),
)
```

## Image

`Source` accepts any `image.Image`. The widget's default size is the image's pixel size; set `Width` and `Height` in `Style` to scale it. Set `AccessibleLabel` to describe the picture. Changing `Source` uploads the new image.

## Overlay

`Overlay` draws its children above the rest of the window while it is connected. `Config` selects the position:

| Field | Purpose |
| --- | --- |
| `Anchor` | The element the overlay is placed against |
| `Placement` | Preferred side of the anchor: `geom.PlacementTop`, `Bottom`, `Left`, or `Right` |
| `Flip` | Move to the opposite side when the preferred side lacks space |
| `ZIndex` | Stacking order among overlays; higher values draw on top |

The anchor is a DOM element, so read it from a `Ref` after the first render. Overlays shrink to fit their content by default.

## Dialog

A `Dialog` fills the window with a dimmed layer, centers its child, and keeps keyboard focus inside itself. It takes focus when it appears, Tab cycles only through its own controls, and when it goes away focus returns to where it was. Scrolling inside it does not scroll the page behind.

The dialog never closes itself. `OnCancel` runs when the user presses Escape or clicks the dimmed area around the content, and you decide whether to stop rendering the dialog.

```go
var dialog kitex.Node
if open() {
	dialog = gfx.Dialog(gfx.DialogProps{OnCancel: func() { setOpen(false) }},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.Text(gfx.TextProps{}, kitex.Text("Discard changes?")),
			gfx.Button(gfx.ButtonProps{OnPress: func() { setOpen(false) }}, kitex.Text("Discard")),
		),
	)
}
```

Override the dimming with a `Background` in `Style`. `ZIndex` sets the stacking order among overlays and defaults to 1000.

## Work with elements directly

Every tag wraps an imperative element in `gfx/element`. Their constructors accept strings and other elements as children. Use them when you already hold a DOM tree, or when you want to update a widget without re-rendering:

```go
count := 0
button := element.Button("Count: 0")
button.OnClick(func(*event.MouseEvent) {
	count++
	button.SetData(fmt.Sprintf("Count: %d", count))
})
app := gfx.New(gfx.Window())
app.Mount(element.View(button))
err := app.Run(context.Background())
```

`app.Mount` takes the place of `gfx.CreateRoot(app).Render` for an element tree.
