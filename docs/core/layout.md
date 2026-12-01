---
title: Layout
description: Size text, flex rows, grid tracks, and scrolling regions in terminal cells.
---

# Layout in terminal cells

A requested width or height describes the **border box**. Padding and borders consume space inside it; margins are outside. A 20-cell-wide box with single borders on both sides and one cell of horizontal padding on each side has 16 cells left for content.

## Choose a layout

- **Block and inline:** Blocks stack vertically. An inline formatting context (IFC) shapes text into grapheme clusters and fits inline items into lines. A glyph can occupy more than one cell. Use `TextOverflow(style.TextOverflowEllipsis)` for truncated, non-wrapping text; use `OverflowWrap` when an otherwise unbreakable run should wrap.
- **Flexbox:** Use `DisplayFlex` for one main axis. Set `FlexDirection` to choose row or column, `JustifyContent` along that axis and `AlignItems` across it. Enable `FlexWrap` if items should start new lines instead of fitting one line.
- **Grid:** Use `DisplayGrid` when multiple rows need the same column boundaries. A fixed track takes cells first; `fr` tracks divide the remaining space proportionally. Unplaced children are auto-placed. Place a child explicitly with `GridColumn(style.GridLine(2))` or span tracks with `style.Span(2)`.

```go
columns := style.S().
    Display(style.DisplayGrid).
    GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
    GridColumnGap(1)
```

- **Tables:** Column sizing considers cells in all rows. Touching borders implicitly collapse onto one terminal column or row. Set spans with `SetColSpan` and `SetRowSpan`; read them with `ColSpan` and `RowSpan`.
- **Lists:** Markers are virtual fragments, not DOM children. Use `ListStyleType` to change the marker rather than inserting a bullet into every item.

## Clipping and scrolling

For a bounded pane, give it a height and set `OverflowY(style.OverflowAuto)`. Non-visible overflow clips descendants, not the pane's own border. `Scroll()` reads the requested offsets, `ScrollTo(x, y)` sets them, and `ScrollBy(dx, dy)` moves relative to them. Paint clamps translation to the content extent for scroll/auto containers. `ScrollbarX(true)` and `ScrollbarY(true)` enable visual scrollbars; `Scrollbar` styles their appearance.

## CSS-in-Kite property reference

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
| Lists and selection | `ListStyleType`, `SelectionForeground`, `SelectionBackground` | Marker and selected-text appearance |
| Overflow and cursor | `OverflowX`, `OverflowY`, `Scrollbar`, `Cursor` | Per-axis clipping and focused cursor appearance |
