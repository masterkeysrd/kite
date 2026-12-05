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

`Display` supports block, inline, inline-block, flex, inline-flex, and grid, or `DisplayNone` to remove an element from layout. The style package defines table and list-item display modes too, but there are no table or list widgets, and plain `View` elements don't lay out as tables, so build tabular data with grid. The flex and grid properties follow the same model as the terminal port:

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

`OverflowX` and `OverflowY` take `OverflowVisible`, `OverflowHidden`, `OverflowClip`, `OverflowScroll`, or `OverflowAuto`. The `Scroll` and `Auto` modes make the element a scroll container. `ScrollbarX` and `ScrollbarY` (both on by default) control whether a scrollbar is drawn in those modes. `gfx.ScrollView` sets vertical auto-scroll for you.

## Typography

`FontFamily`, `FontSize`, `LineHeight`, `FontWeight` (`FontWeightNormal`, `Bold`, and so on), `FontStyle`, `Color`, `TextAlign`, `TextOverflow`, `WhiteSpace`, and `OverflowWrap` style text. The defaults are the `sans-serif` family at 14 px in near-black, and a non-positive `LineHeight` uses the font's own metrics.

Typography properties are **inherited**. Set them once on a parent `View` and children pick them up. `TextWrap` and `WordBreak` are accepted but GFX layout doesn't apply them; use `WhiteSpace` and `OverflowWrap` to control wrapping. Font families resolve through the [font registry](services.md#fonts).

## Decoration

- `Background(color)`; build colors with `style.Hex("#116f73")`, `style.RGB(r, g, b)`, `style.RGBA(r, g, b, a)`, or `style.White`, `style.Black`, and `style.Transparent`. `Color.WithAlpha(0.5)` changes only the opacity.
- `Border(style.Border{Widths, Color, Radius})`, or the shortcuts `BorderAll(width, color)` and `BorderRounded(width, color, radius)`.
- `BoxShadow(style.BoxShadow{OffsetX, OffsetY, Blur, Spread, Color})`.
- `Opacity(v)` between 0 and 1 applies to the element and its descendants.
- `Cursor` selects the pointer: `CursorDefault`, `CursorPointer`, `CursorText`, `CursorNotAllowed`, `CursorGrab`, `CursorResizeEW`, or `CursorResizeNS`.

## Interaction states

`Hover`, `Focus`, `Active`, and `Disabled` each take a pointer to a style that overlays the base style while that state applies:

```go
var (
	hover = style.S().Background(style.Hex("#0a5559"))
	focus = style.S().Border(style.BorderRounded(2, style.Hex("#f1ae58"), 7))
)

action := style.S().
	Background(style.Hex("#116f73")).
	Color(style.White).
	Cursor(style.CursorPointer).
	Hover(&hover).
	Focus(&focus)
```

When you `Merge` two styles, the second style's state override replaces the first's entirely instead of combining with it, so repeat every property you want in that state.

## Animate

Every element has `Animate(from, to, opts)`. It blends width, height, min and max sizes, padding, margin, colors, borders, shadows, font size, and opacity when both styles set them with matching units. Other properties switch halfway through. Unrelated author styles are preserved. It stops if the element is disconnected, and needs a mounted element in a running engine:

```go
card.Animate(
	style.S().Opacity(0),
	style.S().Opacity(1),
	animation.Options{Duration: 200 * time.Millisecond},
)
```

## What GFX styles don't have

- **Media queries.** The GFX style has no media rules, and no hook reports the host's color scheme yet. `gfx.Window` passes the window's scheme to the engine (`gfx.WithColorScheme` sets it for `Headless` and `Custom` hosts), but styles can't query it. Keep the theme in Kitex state.
- **Terminal cells.** There are no cell-based borders. Borders are stroked shapes with optional corner radii.
