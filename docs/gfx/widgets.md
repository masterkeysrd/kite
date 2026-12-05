---
title: GFX widgets
description: Compose windows from View, Text, Button, TextInput, ScrollView, Image, and Overlay, and learn which props and events each one supports.
platforms: [GFX]
---

The `gfx` package provides seven widgets as Kitex tags. Each tag takes a props struct followed by child nodes. Use `kitex.Text` or `kitex.Textf` for text.

| Tag | Props | Use it for |
| --- | --- | --- |
| `gfx.View` | `ViewProps` | A box that groups and lays out other widgets (`gfx.Div` is an alias) |
| `gfx.Text` | `TextProps` | Inline text (`gfx.Span` is an alias) |
| `gfx.Button` | `ButtonProps` | A focusable control activated by click, Space, or Enter |
| `gfx.TextInput` | `TextInputProps` | A single-line editable field |
| `gfx.ScrollView` | `ScrollViewProps` | A box that scrolls vertically when its content is taller than it is |
| `gfx.Image` | `ImageProps` | A bitmap from any Go `image.Image` |
| `gfx.Overlay` | `OverlayProps` | Content drawn above the window, positioned against an anchor |

For a checkbox, radio group, select, multi-line field, dialog, or table, compose the widgets above. The GFX port doesn't provide those elements yet; the terminal port does.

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

Events follow the same capture, target, and bubble phases as in the terminal port. Call `StopPropagation` on the event to stop it bubbling.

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

## ScrollView

A `ScrollView` scrolls on the vertical axis (`OverflowY: Auto`) and clips on the horizontal axis. Give it a height or a flex constraint, otherwise it grows to fit its content and has nothing to scroll. To scroll horizontally, or to make any other widget a scroll container, set `OverflowX` or `OverflowY` on its style.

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
