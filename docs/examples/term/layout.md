---
title: Layout, Styling, Capabilities & Animation
description: Flexbox, CSS Grid, tables, lists, responsive media queries, RGBA opacity, overlays, borders/scrolling, pseudo-states, terminal protocols (BEL, OSC 9;4, OSC 2, input/mouse), spatial focus navigation, and animations.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Layout Algorithms (`examples/term/layout`)

Run `go run ./examples/term/layout` to explore all six layout subsystems in one interactive showcase: `1: Flex` (live justify, direction, wrap, grow, and order toggles), `2: Grid` (spanning cells, track/gap controls, explicit coordinates, and Holy Grail), `3: Table` (interactive `BorderCollapse` vs. `BorderSeparate`, border styles, `RowSpan`, and grouped `thead`/`tbody`/`tfoot`), `4: List` (live marker switching, item add/remove, and nested lists), `5: Scrollbars` (live palette switching, single- and two-axis thumb dragging, and track paging), and `6: Responsive` (`@media` `MinWidth` layout switching and viewport hooks).

<kite-example name="example-layout" title="examples/term/layout" hint="Click tabs or press 1–6 to switch between Flex, Grid, Table, List, Scrollbars, and Responsive." layout="tabs"></kite-example>

## Styling & Layers (`examples/term/styling`)

Run `go run ./examples/term/styling` to explore terminal styling and layering across five tabs: `1: Opacity` (uniform 4-band RGBA background/foreground color blending with selectable scrim tints, a toggleable `[o]` modal backdrop overlay, subtree `Opacity(v)` cards, and hover alpha blends), `2: Overlays` (top-layer `term.Dialog` + anchored `term.Overlay` with right-edge smart flipping), `3: Borders` (border styles, `BorderCustom` glyphs, per-edge overrides, `BorderCollapse` precedence, and styled scrollbars), `4: Pseudo` (`:hover`, `:focus`, `:focus-visible`, compound `Pseudo()`, `:focus-within`, `:active`, `:disabled`, `:checked`), and `5: Themes` (`kitex.CreateContext` theme provider, `ColorScheme` media rules, and cascade/inheritance).

<kite-example name="example-styling" title="examples/term/styling" hint="Click tabs or press 1–5; press +/- for alpha/opacity, o/e/f for overlays, or switch themes and color schemes." layout="tabs"></kite-example>

## Terminal Capabilities (`examples/term/capabilities`)

Run `go run ./examples/term/capabilities` to exercise true terminal host and protocol capabilities across three tabs: `1: Bell & Progress` (BEL audio/visual bell + all five OSC 9;4 native taskbar/tab progress bar states), `2: Title & Viewport` (live OSC 2 window title presets & editable input, `UseViewportSize`, and backend capability matrix), and `3: Input & Mouse` (live keyboard modifier/rune monitor and mouse click/move/wheel target).

<kite-example name="example-capabilities" title="examples/term/capabilities" hint="Click tabs or press 1–3 to test BEL bell, OSC 9;4 progress states, OSC 2 window title, and keyboard/mouse input." layout="tabs"></kite-example>

## Spatial Navigation (`examples/term/navigation`)

Run `go run ./examples/term/navigation` to move focus geometrically across sidebar links, header tabs, and cards.

<kite-example name="example-navigation" title="examples/term/navigation" hint="Press Tab or Arrow keys to navigate spatially between buttons and cards." layout="tabs"></kite-example>

## Animation (`examples/term/animation`)

Run `go run ./examples/term/animation` to mix easing curves, durations, and width/height/color tweens on a stage box (`1: Box Tweens`), or interpolate CSS Grid column tracks (`2: Grid Tracks`).

<kite-example name="example-animation" title="examples/term/animation" hint="Switch between 1: Box Tweens and 2: Grid Tracks, then run an animation." layout="tabs"></kite-example>
