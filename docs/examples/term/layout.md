---
title: Layout, Focus & Animation
description: Flexbox, CSS Grid, tables, lists, responsive media queries, alpha blending, spatial focus navigation, and animations.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Flex (`examples/term/flex`)

Run `go run ./examples/term/flex` to inspect inline-flex, `space-between`, column alignment, `row-reverse`, `order`, and `flex-wrap`.

<kite-example name="example-flex" title="examples/term/flex" hint="Inspect flex direction, ordering, alignment, and wrapped rows." layout="tabs"></kite-example>

## Grid (`examples/term/grid`)

Run `go run ./examples/term/grid` to cycle through six CSS Grid examples from `1fr` tracks to a Holy Grail layout.

<kite-example name="example-grid" title="examples/term/grid" hint="Press Space or n to cycle through all 6 CSS Grid views." layout="tabs"></kite-example>

## Table (`examples/term/table`)

Run `go run ./examples/term/table` to compare well-formed tables, implicit cell rows, and `thead`/`tbody`/`tfoot` border collapse.

<kite-example name="example-table" title="examples/term/table" hint="Compare well-formed, direct-cell, and grouped tables." layout="tabs"></kite-example>

## List (`examples/term/list`)

Run `go run ./examples/term/list` to inspect unordered, ordered, square-marker, and nested lists with wrapped markers.

<kite-example name="example-list" title="examples/term/list" hint="Inspect virtual disc, decimal, square, and nested list markers." layout="tabs"></kite-example>

## Responsive (`examples/term/responsive`)

Run `go run ./examples/term/responsive` to see `@media` `MinWidth` breakpoints, viewport size hooks, and live progress updates.

<kite-example name="example-responsive" title="examples/term/responsive" hint="Wide viewport (>= 80 cols) activates the green media query background." layout="tabs"></kite-example>

## Opacity (`examples/term/opacity`)

Run `go run ./examples/term/opacity` to test RGBA alpha blending on hover buttons and an adjustable translucent overlay.

<kite-example name="example-opacity" title="examples/term/opacity" hint="Hover buttons, or press o to show the translucent overlay and +/- to tune alpha." layout="tabs"></kite-example>

## Spatial Navigation (`examples/term/spatial_navigation`)

Run `go run ./examples/term/spatial_navigation` to move focus geometrically across sidebar links, header tabs, and cards.

<kite-example name="example-spatial_navigation" title="examples/term/spatial_navigation" hint="Press Tab or Arrow keys to navigate spatially between buttons and cards." layout="tabs"></kite-example>

## Animation (`examples/term/animation`)

Run `go run ./examples/term/animation` to mix easing curves, durations, and width/height/color tweens on a stage box.

<kite-example name="example-animation" title="examples/term/animation" hint="Pick an easing curve, duration, or property, then click Run Animation." layout="tabs"></kite-example>

## Grid Animation (`examples/term/grid_animation`)

Run `go run ./examples/term/grid_animation` to interpolate CSS Grid column widths between `10` and `25` cells.

<kite-example name="example-grid_animation" title="examples/term/grid_animation" hint="Click Animate Grid Tracks to interpolate columns." layout="tabs"></kite-example>
