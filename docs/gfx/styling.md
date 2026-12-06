---
title: GFX styling and units
description: Style GFX widgets with sparse styles measured in pixels, including layout, typography, borders, shadows, and interaction states.
platforms: [GFX]
---

GFX styles use the same sparse-style model as the terminal port, but every length is a **logical pixel** instead of a terminal cell. Import `github.com/masterkeysrd/kite/gfx/style`, start with `style.S()`, and chain one setter per property:

```go
card := style.S().
	Padding(style.EdgesAll(16)).
	Background(style.White).
	Border(style.BorderRounded(1, style.Hex("#d0d7de"), 8))

selected := card.Border(style.BorderRounded(2, style.Hex("#116f73"), 8))
```

Each setter returns a new `Style`, so a base style can be reused. A style holds only the properties you set: `card.Opacity(0)` sets opacity to zero, while leaving `Opacity` out keeps the inherited or default value. `Merge` overlays one style on another; properties the second style leaves unset keep the first style's values.

## Units

| Value | Meaning |
| --- | --- |
| `style.Px(v)` | A fixed length in logical pixels |
| `style.Percent(v)` | A percentage of the reference size (`50` means half) |
| `style.Fr(v)` | A share of the remaining space in a grid track |
| `style.Auto()` | Let layout choose the size |
| `style.Content()` | Size to the content |
| `style.MaxContent()` | The intrinsic size without soft line breaks |

Widths, heights, and min and max sizes take a `Dimension`. Padding and margin take `style.Edges`: build one with `EdgesAll(v)`, `EdgesXY(x, y)`, or `EdgesTRBL(t, r, b, l)`. `Gap` takes `style.Gap{Row: r, Column: c}`. Font sizes, border widths, radii, and shadow offsets are plain pixel values.

A logical pixel is independent of the display. On a high-density screen the engine multiplies by the **scale factor** (device pixels per logical pixel). `gfx.Window` reads the factor from the window. With `gfx.Headless` or `gfx.Custom`, set it with `gfx.WithScaleFactor` or `gfxtest.WithScaleFactor`.

## Layout

`Display` supports block, inline, inline-block, flex, inline-flex, grid, list-item, and table (`DisplayTable`, `DisplayTableRow`, `DisplayTableCell`), or `DisplayNone` to remove an element from layout. The flex and grid properties follow the same model as the terminal port:

- **Flex:** `FlexDirection`, `FlexWrap`, `JustifyContent`, `AlignItems`, `AlignContent`, `AlignSelf`, `Gap`, `Order`, and `Flex(style.FlexItem{Grow, Shrink, Basis})`.
- **Grid:** `GridTemplateColumns`, `GridTemplateRows`, `GridColumn`, `GridRow`, and `GridGap`. Tracks are `style.Fr`, `style.Px`, and the other dimensions.
- **Sizing:** `Width`, `Height`, `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight`.
- **Spacing:** `Padding` and `Margin`.

```go
dashboard := style.S().
	Display(style.DisplayGrid).
	GridTemplateColumns([]style.GridTrackSize{style.Px(240), style.Fr(1)}).
	GridGap(style.Gap{Row: 12, Column: 12})
```

By default a box is `DisplayBlock`, `MaxWidth` and `MaxHeight` are `Content()`, and items stretch on the cross axis.

## Overflow and scrolling

`OverflowX` and `OverflowY` take `OverflowVisible`, `OverflowHidden`, `OverflowClip`, `OverflowScroll`, or `OverflowAuto`. The `Scroll` and `Auto` modes make the element a scroll container. `ScrollbarX` and `ScrollbarY` (both on by default) control whether a scrollbar is drawn in those modes. Any `View` with a constrained height and `OverflowY(style.OverflowAuto)` scrolls; there is no separate scroll widget.

## Typography

`FontFamily`, `FontSize`, `LineHeight`, `FontWeight` (`FontWeightNormal`, `Bold`, and so on), `FontStyle`, `Color`, `TextAlign`, `TextOverflow`, `WhiteSpace`, and `OverflowWrap` style text. The defaults are the `sans-serif` family at 14 px in near-black, and a non-positive `LineHeight` uses the font's own metrics.

Typography properties are **inherited**. Set them once on a parent `View` and children pick them up. `TextWrap` and `WordBreak` are accepted but GFX layout doesn't apply them; use `WhiteSpace` and `OverflowWrap` to control wrapping. Font families resolve through the [font registry](services.md#fonts).

## Decoration

- `Background(color)`; build colors with `style.Hex("#116f73")`, `style.RGB(r, g, b)`, `style.RGBA(r, g, b, a)`, or `style.White`, `style.Black`, and `style.Transparent`. `Color.WithAlpha(0.5)` changes only the opacity.
- `Border(style.Border{Widths, Color, Radius})`, or the shortcuts `BorderAll(width, color)` and `BorderRounded(width, color, radius)`.
- `BoxShadow(style.BoxShadow{OffsetX, OffsetY, Blur, Spread, Color})`.
- `Outline(style.Outline{Width, Offset, Color})` draws a ring outside the border edge, following its corner radii. Unlike a border it takes no layout space, so showing or hiding one never moves the element or its neighbors. Use it for focus and selection rings.
- `Transform(style.Translate(x, y))` (or `TranslateX`, `TranslateY`) shifts an element at paint time without affecting layout. `style.Percent` resolves against the element's own border box width and height, matching CSS `transform: translate()`.
- `Opacity(v)` between 0 and 1 applies to the element and its descendants.
- `Cursor` selects the pointer: `CursorDefault`, `CursorPointer`, `CursorText`, `CursorNotAllowed`, `CursorGrab`, `CursorResizeEW`, or `CursorResizeNS`.

## Interaction states

`Hover`, `FocusWithin`, `Focus`, `FocusVisible`, `Active`, `Checked`, `Indeterminate`, and `Disabled` each take a pointer to a style that overlays the base style while that state applies. They apply in that order (on both `DefaultStyle()` and `RawStyle()`), so a later state wins when two set the same property.

`Focus` applies whenever the element has focus, however it got it. `FocusVisible` applies only when focus came from the keyboard (Tab, Shift+Tab, or arrow-key navigation), like CSS `:focus-visible`. It doesn't apply after a mouse click, after a programmatic `Focus()` call, or to the element focused when the window first opens. Use `FocusVisible` for focus rings on buttons and other controls that don't take text. Keep `Focus` for text inputs, which show their focus state on click too. `FocusWithin` applies whenever the element or any of its descendants holds focus, matching CSS `:focus-within`. `Checked` applies to toggleable controls whose `Checked()` or `IsChecked()` reports true, and `Indeterminate` applies to controls whose `Indeterminate()` reports true.

```go
var (
	hover = style.S().Background(style.Hex("#0a5559"))
	focus = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
)

action := style.S().
	Background(style.Hex("#116f73")).
	Color(style.White).
	Cursor(style.CursorPointer).
	Hover(&hover).
	FocusVisible(&focus)
```

Don't change a border's width in a state override. Borders take part in layout: an auto-sized element grows by the difference and pushes its neighbors, and a fixed-size element's content shifts inward. Change the border's color, or add an outline, instead.

When you `Merge` two styles, the second style's state override replaces the first's entirely instead of combining with it, so repeat every property you want in that state.

## Animate

### Declarative paint-only animations (`style.Animation`)

For repeating or paint-only motion (such as progress sweeps, shimmer indicators, or smooth opacity fades), attach a `*style.Animation` directly to a style. It interpolates paint-only properties (`Transform`, `Opacity`, `Color`, `Background`, `Border` color/radius, `BoxShadow`, and `Outline`) without triggering layout, and the painter automatically pauses it whenever the element is clipped outside the viewport:

```go
var sweep = &style.Animation{
	From:      style.S().Transform(style.TranslateX(style.Percent(0))),
	To:        style.S().Transform(style.TranslateX(style.Percent(150))),
	Duration:  900 * time.Millisecond,
	Ease:      animation.EaseInOutCubic,
	Direction: style.AnimationAlternate,
	Infinite:  true,
}

bar := style.S().Width(style.Percent(40)).Animation(sweep)
```

### Imperative element animations (`el.Animate`)

Every element also has `Animate(from, to, opts)`. It blends width, height, min and max sizes, padding, margin, colors, borders, shadows, outlines, transforms, font size, and opacity when both styles set them with matching units. Other properties switch halfway through. Unrelated author styles are preserved. It stops if the element is disconnected, and needs a mounted element in a running engine:

```go
card.Animate(
	style.S().Opacity(0),
	style.S().Opacity(1),
	animation.Options{Duration: 200 * time.Millisecond},
)
```

## What GFX styles don't have

- **Media queries.** The GFX style has no media rules, so styles can't query the host's color scheme. Read it in a component with `gfx.UseColorScheme()`, which re-renders when the user switches between light and dark mode, and build the styles from the result. See the `theme` example. `gfx.Window` passes the window's scheme to the engine, and `gfx.WithColorScheme` sets it for `Headless` and `Custom` hosts.
- **Terminal cells.** There are no cell-based borders. Borders are stroked shapes with optional corner radii.
