---
title: Layout
description: Size text, flex rows, grid tracks, and scrolling regions on the terminal and GFX ports.
---

The terminal and GFX ports share the same layout model: block, inline, flex, and grid formatting, with the same property names and semantics. Only the units and a few helpers differ, so those parts use tabs. Live previews run the terminal port, where lengths are in cells.

A requested width or height describes the **border box**. Padding and borders consume space inside it; margins are outside.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

A 20-cell-wide box with single borders on both sides and one cell of horizontal padding on each side has 16 cells left for content.

<kite-platform label="GFX"></kite-platform>

A box with `Width(style.Px(100))`, 10 px of padding, and a 2 px border is still 100 px wide and leaves 76 px for content. See [GFX styling and units](../gfx/styling.md) for the full unit list.

</kite-platforms>

## Choose a layout

- **Block and inline:** Blocks stack vertically. An inline formatting context (IFC) shapes text into grapheme clusters and fits inline items into lines. In the terminal, a glyph can occupy more than one cell. Use `TextOverflow(style.TextOverflowEllipsis)` for truncated, non-wrapping text; use `OverflowWrap` when an otherwise unbreakable run should wrap.
- **Flexbox:** Use `DisplayFlex` for one main axis. Set `FlexDirection` to choose row or column, `JustifyContent` along that axis and `AlignItems` across it. Enable `FlexWrap` if items should start new lines instead of fitting one line.
- **Grid:** Use `DisplayGrid` when multiple rows need the same column boundaries. A fixed track takes its size first; `fr` tracks divide the remaining space proportionally. Unplaced children are auto-placed. Place a child explicitly on a one-based grid line, or span tracks:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
style.S().GridColumn(style.GridLine(2))
style.S().GridColumn(style.Span(2))
```

<kite-platform label="GFX"></kite-platform>

```go
style.S().GridColumn(style.GridPlacement{Start: 2})
style.S().GridColumn(style.GridPlacement{Span: 2})
```

</kite-platforms>

## Size a toolbar along one axis

Set direction, alignment, and spacing on the **container**. Set `Flex` on the **item** that should absorb spare width. Here the status and Publish button divide spare space in a 2:1 ratio:

<kite-example name="doc-layout-flex" title="Flex direction" hint="Switch the main axis and compare the positions."></kite-example>

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

`Flex(1)` means grow by one share, allow shrinking, and start from an automatic basis. To control all three, pass grow, shrink, and a dimension, for example `Flex(0, 0, style.Cells(12))` for a fixed sidebar.

<kite-platform label="GFX"></kite-platform>

`Flex` takes a `style.FlexItem`. `Flex(style.FlexItem{Grow: 1, Shrink: 1})` grows by one share, allows shrinking, and starts from an automatic basis. For a fixed sidebar, use `Flex(style.FlexItem{Basis: style.Px(160)})` with grow and shrink at zero.

</kite-platforms>

## Align rows to shared grid tracks

Reserve a fixed track for names, then divide the remaining track space 2:1 between details and status. A grid line number is **one-based**; a span is a **count**, not a start line.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
style.S().
	Display(style.DisplayGrid).
	GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1))
```

<kite-platform label="GFX"></kite-platform>

```go
style.S().
	Display(style.DisplayGrid).
	GridTemplateColumns([]style.GridTrackSize{style.Px(180), style.Fr(2), style.Fr(1)}).
	GridGap(style.Gap{Column: 12})
```

</kite-platforms>

<kite-example name="doc-layout-grid" title="Shared grid tracks" hint="Compare the fixed name column and the two flexible tracks."></kite-example>

## Share space between table cells and list markers (terminal)

The GFX port has no table or list widgets, and its `View` elements don't lay out as tables. Use a grid for tabular data on GFX. In the terminal port, table columns are sized across all rows. A spanning cell occupies slots in neighboring rows or columns; omit those slots rather than adding empty cells. Touching borders **implicitly collapse** onto one terminal column or row, so two bordered neighbors share one line.

<kite-example name="doc-layout-table" title="Queue" hint="See how the Release and Queue cells span adjacent rows and columns."></kite-example>

Read spans with `ColSpan()` and `RowSpan()`. For a list, layout supplies the marker rather than adding a DOM child; change `ListStyleType` instead of prefixing every item with a bullet:

<kite-example name="doc-layout-list" title="List markers" hint="Cycle through bullets and numbering."></kite-example>

## Clipping and scrolling

For a bounded pane, give it a height and set `OverflowY(style.OverflowAuto)`. Non-visible overflow clips descendants, not the pane's own border. `Scroll()` reads the requested offsets, `ScrollTo(x, y)` sets them, and `ScrollBy(dx, dy)` moves relative to them. Paint clamps translation to the content extent for scroll/auto containers. `ScrollbarX(true)` and `ScrollbarY(true)` enable visual scrollbars on both ports; in the terminal port, `Scrollbar` also styles their appearance.

This build log reserves four rows including its border. The buttons stay outside the pane, so scrolling never moves them:

<kite-example name="doc-layout-scroll" title="Build log" hint="Advance the log one line, then return to the top."></kite-example>

## CSS-in-Kite property reference

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

| CSS concern | `style.S()` builders | Units or behavior |
| --- | --- | --- |
| Display and sizing | `Display`, `Width`, `Height`, `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight` | Dimensions such as `style.Cells(24)` or `style.Percent(50)` |
| Box edges | `Padding`, `Margin`, `Border` | Cell insets and border glyphs |
| Flex layout | `FlexDirection`, `FlexWrap`, `Gap`, `JustifyContent`, `AlignItems`, `AlignContent` | Main and cross axes |
| Flex items | `Flex`, `AlignSelf`, `Order` | Sizing, alignment override, visual order |
| Grid tracks | `GridTemplateColumns`, `GridTemplateRows`, `GridColumnGap`, `GridRowGap` | `GridTrackSize` aliases `Dimension`; `Repeat` builds a track slice |
| Grid placement | `GridColumn`, `GridRow` | `GridLine`, `GridArea`, or `Span` |
| Text layout | `TextAlign`, `WhiteSpace`, `TextWrap`, `WordBreak`, `OverflowWrap`, `TextOverflow` | Alignment, line breaking, truncation |
| Paint and emphasis | `Foreground`, `Background`, `Bold`, `Italic`, `Underline`, `Strikethrough`, `Reverse` | Cell colors and terminal attributes |
| Lists and selection | `ListStyleType`; selection colors via the `Selection` pseudo rule (ADR-036) | Marker and selected-text appearance |
| Overflow and cursor | `OverflowX`, `OverflowY`, `Scrollbar`, `Cursor` | Per-axis clipping and focused cursor appearance |

<kite-platform label="GFX"></kite-platform>

| CSS concern | `style.S()` builders | Units or behavior |
| --- | --- | --- |
| Display and sizing | `Display`, `Width`, `Height`, `MinWidth`, `MaxWidth`, `MinHeight`, `MaxHeight` | Dimensions such as `style.Px(240)`, `style.Percent(50)`, `style.Auto()`, or `style.Content()` |
| Box edges | `Padding`, `Margin`, `Border` | `style.Edges` in pixels; borders are strokes with optional corner radii |
| Flex layout | `FlexDirection`, `FlexWrap`, `Gap`, `JustifyContent`, `AlignItems`, `AlignContent` | Main and cross axes |
| Flex items | `Flex`, `AlignSelf`, `Order` | `style.FlexItem{Grow, Shrink, Basis}`, alignment override, visual order |
| Grid tracks | `GridTemplateColumns`, `GridTemplateRows`, `GridGap` | `GridTrackSize` aliases `Dimension`; build the slice directly |
| Grid placement | `GridColumn`, `GridRow` | `style.GridPlacement{Span, Start, End}` |
| Text layout | `TextAlign`, `WhiteSpace`, `OverflowWrap`, `TextOverflow` | Alignment, wrapping, truncation. `TextWrap` and `WordBreak` are accepted but not applied |
| Typography and paint | `FontFamily`, `FontSize`, `LineHeight`, `FontWeight`, `FontStyle`, `Color`, `Background`, `BoxShadow`, `Opacity` | Pixel sizes, 8-bit RGBA colors |
| Overflow and cursor | `OverflowX`, `OverflowY`, `ScrollbarX`, `ScrollbarY`, `Cursor` | Per-axis clipping and pointer shape |

</kite-platforms>
