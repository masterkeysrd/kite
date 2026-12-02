---
title: Layout
description: Size text, flex rows, grid tracks, and scrolling regions in terminal cells.
---


A requested width or height describes the **border box**. Padding and borders consume space inside it; margins are outside. A 20-cell-wide box with single borders on both sides and one cell of horizontal padding on each side has 16 cells left for content.

## Choose a layout

- **Block and inline:** Blocks stack vertically. An inline formatting context (IFC) shapes text into grapheme clusters and fits inline items into lines. A glyph can occupy more than one cell. Use `TextOverflow(style.TextOverflowEllipsis)` for truncated, non-wrapping text; use `OverflowWrap` when an otherwise unbreakable run should wrap.
- **Flexbox:** Use `DisplayFlex` for one main axis. Set `FlexDirection` to choose row or column, `JustifyContent` along that axis and `AlignItems` across it. Enable `FlexWrap` if items should start new lines instead of fitting one line.
- **Grid:** Use `DisplayGrid` when multiple rows need the same column boundaries. A fixed track takes cells first; `fr` tracks divide the remaining space proportionally. Unplaced children are auto-placed. Place a child explicitly with `GridColumn(style.GridLine(2))` or span tracks with `style.Span(2)`.

## Size a toolbar along one axis

Set direction, alignment, and spacing on the **container**. Set `Flex` on the **item** that should absorb spare width. Here the status and Publish button divide spare space in a 2:1 ratio:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountFlex(eng *kite.Engine) {
	direction := style.FlexRow
	track := style.S().Display(style.DisplayFlex).Width(style.Cells(34)).Gap(1)
	status := element.Text("All changes saved")
	summary := element.Box(status).Style(style.S().Flex(2).Background(colorAccentSoft))
	publish := element.Button("Publish").Style(primaryButtonStyle.Flex(1)).OnPress(func() {
		status.SetData("Published")
	})
	toolbar := element.Box(summary, publish).Style(track.FlexDirection(direction))
	toggle := element.Button("Switch axis").Style(buttonStyle).OnPress(func() {
		if direction == style.FlexRow {
			direction = style.FlexColumn
		} else {
			direction = style.FlexRow
		}
		toolbar.Style(track.FlexDirection(direction))
	})
	eng.Mount(element.Box(toolbar, toggle).Style(columnStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-layout-flex" title="Flex direction" hint="Switch the main axis and compare the positions."></kite-demo>

</div>
</div>

`Flex(1)` means grow by one share, allow shrinking, and start from an automatic basis. To control all three, pass grow, shrink, and a dimension, for example `Flex(0, 0, style.Cells(12))` for a fixed sidebar.

## Align rows to shared grid tracks

Reserve 18 cells for names, then divide the remaining track space 2:1 between details and status. `GridLine` takes a **one-based start line**; `Span` specifies a **count**, not a start line.

<div class="doc-split">
<div class="doc-split-code">

```go
func mountDocLayoutGrid(eng *kite.Engine) {
	columns := style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
		GridColumnGap(1)
	jobs := element.Box(
		element.Box("Job"),
		element.Box("Details").Style(style.S().GridColumn(style.GridLine(2))),
		element.Box("Status"),
		element.Box("Build"),
		element.Box("Waiting for a runner").Style(style.S().GridColumn(style.Span(2))),
	).Style(columns)
	eng.Mount(element.Box(jobs).Style(demoContainerStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-layout-grid" title="Shared grid tracks" hint="Compare the fixed name column and the two flexible tracks."></kite-demo>

</div>
</div>

## Share space between table cells and list markers

Table columns are sized across all rows. A spanning cell occupies slots in neighboring rows or columns; omit those slots rather than adding empty cells. Touching borders **implicitly collapse** onto one terminal column or row, so two bordered neighbors share one line.

<div class="doc-split">
<div class="doc-split-code">

```go
func mountDocLayoutTable(eng *kite.Engine) {
	cell := func(text string) *element.TableCellElement {
		return element.TD(text).Style(style.S().
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCardBg).
			Foreground(colorText).
			Padding(0, 1))
	}
	runs := element.Table(element.TBody(
		element.TR(cell("Queue").SetColSpan(2)),
		element.TR(cell("Release").SetRowSpan(2), cell("Build")),
		element.TR(cell("Publish")),
	))
	eng.Mount(element.Box(runs).Style(demoContainerStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-layout-table" title="Queue" hint="See how the Release and Queue cells span adjacent rows and columns."></kite-demo>

</div>
</div>

Read spans with `ColSpan()` and `RowSpan()`. For a list, layout supplies the marker rather than adding a DOM child; change `ListStyleType` instead of prefixing every item with a bullet:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountList(eng *kite.Engine) {
	kinds := []style.ListStyleType{style.ListStyleDisc, style.ListStyleCircle, style.ListStyleDecimal}
	index := 0
	checks := func(kind style.ListStyleType) dom.Node {
		lint, test := element.LI("Lint"), element.LI("Test")
		if kind == style.ListStyleDecimal {
			return element.OL(lint, test)
		}
		return element.UL(lint, test).Style(style.S().ListStyleType(kind))
	}
	list := element.Box(checks(kinds[index]))
	truncate := style.S().Width(style.Cells(17)).
		WhiteSpace(style.WhiteSpaceNoWrap).TextOverflow(style.TextOverflowEllipsis)
	title := element.Box("Continuous integration checks").Style(truncate)
	toggle := element.Button("Next marker").Style(buttonStyle).OnPress(func() {
		index = (index + 1) % len(kinds)
		list.RemoveChild(list.FirstChild())
		list.AddChild(checks(kinds[index]))
	})
	eng.Mount(element.Box(title, list, toggle).Style(columnStyle))
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-layout-list" title="List markers" hint="Cycle through bullets and numbering."></kite-demo>

</div>
</div>

## Clipping and scrolling

For a bounded pane, give it a height and set `OverflowY(style.OverflowAuto)`. Non-visible overflow clips descendants, not the pane's own border. `Scroll()` reads the requested offsets, `ScrollTo(x, y)` sets them, and `ScrollBy(dx, dy)` moves relative to them. Paint clamps translation to the content extent for scroll/auto containers. `ScrollbarX(true)` and `ScrollbarY(true)` enable visual scrollbars; `Scrollbar` styles their appearance.

This build log reserves four rows including its border. The buttons stay outside the pane, so scrolling never moves them:

<div class="doc-split">
<div class="doc-split-code">

```go
func mountDocLayoutScroll(eng *kite.Engine) {
	logPane := element.Box(
		element.Box("Queued"), element.Box("Building"),
		element.Box("Testing"), element.Box("Done"),
	).Style(style.S().
		Height(style.Cells(4)).
		Border(style.SingleBorder().Color(colorBorder)).
		Background(colorCardBg).
		Foreground(colorText).
		Padding(0, 1).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true))
	viewer := element.Box(
		logPane,
		element.Box(
			element.Button("Next line").Style(primaryButtonStyle).OnPress(func() { logPane.ScrollBy(0, 1) }),
			element.Button("Back to top").Style(buttonStyle).OnPress(func() { logPane.ScrollTo(0, 0) }),
		).Style(buttonRowStyle),
	).Style(demoContainerStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(1, 0))
	eng.Mount(viewer)
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-layout-scroll" title="Build log" hint="Advance the log one line, then return to the top."></kite-demo>

</div>
</div>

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
