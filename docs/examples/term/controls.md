---
title: Controls & Text
description: A gallery of every terminal element, plus cell attributes, Unicode/CJK graphemes, wrapping, and interactive text editing.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Component gallery (`examples/term/widgets`)

Run `go run ./examples/term/widgets` to browse one live card for every terminal element:
`Box`, `Span` and `Br`, `Label`, lists, `Button`, `Input`, `TextArea`, `Checkbox`, `RadioGroup`,
`Select`, `Table`, `Overlay`, `Dialog`, and `Canvas`. Pick a category in the sidebar or search
by name. Choose **Display** to see the Braille sparkline. For full charts, run
`go run ./examples/term/canvas`.

Press `Tab` to move between controls, and `Ctrl+C` to quit. For the GFX version, see
[GFX apps](../../../website/src/content/docs/examples/gfx/index.mdx).

<kite-example name="example-widgets" title="examples/term/widgets" hint="Click a category, search for a component, and try each card." layout="tabs"></kite-example>

## Text & Unicode (`examples/term/text`)

Run `go run ./examples/term/text` to inspect terminal text attributes (`Bold`, `Italic`, `Underline`, `Strikethrough`, `Reverse`), `::selection` highlighting, wide CJK/emoji grapheme alignment, `TextAlign`/`TextOverflow`/`WhiteSpace`/`OverflowWrap` modes, and an interactive multi-script editing sandbox.

<kite-example name="example-text" title="examples/term/text" hint="Toggle demo box widths or edit CJK, combining marks, and emoji in the sandbox." layout="tabs"></kite-example>
