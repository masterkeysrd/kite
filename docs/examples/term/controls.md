---
title: Controls & Text
description: A gallery of every terminal element, plus cell attributes, Unicode/CJK graphemes, wrapping, interactive text editing, and canvas charts.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Component gallery (`examples/term/widgets`)

Run `go run ./examples/term/widgets` to browse one live card for every terminal element:
`Box`, `Span` and `Br`, `Label`, lists, `Button`, `Input`, `TextArea`, `Checkbox`, `RadioGroup`,
`Select`, `Table`, `Overlay`, `Dialog`, and `Canvas`. Pick a category in the sidebar or search
by name. Choose **Display** to see the Braille sparkline. For full charts, see
[Canvas charts](#canvas-charts-examplestermcanvas) below.

Press `Tab` to move between controls, and `Ctrl+C` to quit. For the GFX version, see
[GFX apps](../../../website/src/content/docs/examples/gfx/index.mdx).

<kite-example name="example-widgets" title="examples/term/widgets" hint="Click a category, search for a component, and try each card." layout="tabs"></kite-example>

## Text & Unicode (`examples/term/text`)

Run `go run ./examples/term/text` to inspect terminal text attributes (`Bold`, `Italic`, `Underline`, `Strikethrough`, `Reverse`), `::selection` highlighting, wide CJK/emoji grapheme alignment, `TextAlign`/`TextOverflow`/`WhiteSpace`/`OverflowWrap` modes, and an interactive multi-script editing sandbox.

<kite-example name="example-text" title="examples/term/text" hint="Toggle demo box widths or edit CJK, combining marks, and emoji in the sandbox." layout="tabs"></kite-example>

## Canvas charts (`examples/term/canvas`)

Run `go run ./examples/term/canvas` to see three charts drawn on terminal canvases, one per cell
mode: a block sparkline, a Braille line chart and a half-block bar chart. The charts resize with
the terminal, and moving the mouse over one shows the coordinates under the pointer.

<kite-example name="example-canvas" title="examples/term/canvas" hint="Move the mouse over a chart to read its coordinates." layout="tabs"></kite-example>
