---
title: Layout, Focus & Animation
description: Flexbox, CSS Grid, tables, lists, responsive media queries, alpha blending, spatial focus navigation, and animations.
tableOfContents: false
---

← [All examples](../examples.md) · Run any demo natively with `go run ./examples/<name>`.

## Flex (`examples/flex`)

Run `go run ./examples/flex` to inspect inline-flex, `space-between`, column alignment, `row-reverse`, `order`, and `flex-wrap`.

<kite-example name="example-flex" title="examples/flex" hint="Inspect flex direction, ordering, alignment, and wrapped rows." layout="tabs"></kite-example>

## Grid (`examples/grid`)

Run `go run ./examples/grid` to cycle through six CSS Grid examples from `1fr` tracks to a Holy Grail layout.

<kite-example name="example-grid" title="examples/grid" hint="Press Space or n to cycle through all 6 CSS Grid views." layout="tabs"></kite-example>

## Table (`examples/table`)

Run `go run ./examples/table` to compare well-formed tables, implicit cell rows, and `thead`/`tbody`/`tfoot` border collapse.

<kite-example name="example-table" title="examples/table" hint="Compare well-formed, direct-cell, and grouped tables." layout="tabs"></kite-example>

## List (`examples/list`)

Run `go run ./examples/list` to inspect unordered, ordered, square-marker, and nested lists with wrapped markers.

<kite-example name="example-list" title="examples/list" hint="Inspect virtual disc, decimal, square, and nested list markers." layout="tabs"></kite-example>

## Responsive (`examples/responsive`)

Run `go run ./examples/responsive` to see `@media` `MinWidth` breakpoints, viewport size hooks, and live progress updates.

<kite-example name="example-responsive" title="examples/responsive" hint="Wide viewport (>= 80 cols) activates the green media query background." layout="tabs"></kite-example>

## Opacity (`examples/opacity`)

Run `go run ./examples/opacity` to test RGBA alpha blending on hover buttons and an adjustable translucent overlay.

<kite-example name="example-opacity" title="examples/opacity" hint="Hover buttons, or press o to show the translucent overlay and +/- to tune alpha." layout="tabs"></kite-example>

## Spatial Navigation (`examples/spatial_navigation`)

Run `go run ./examples/spatial_navigation` to move focus geometrically across sidebar links, header tabs, and cards.

<kite-example name="example-spatial_navigation" title="examples/spatial_navigation" hint="Press Tab or Arrow keys to navigate spatially between buttons and cards." layout="tabs"></kite-example>

## Animation (`examples/animation`)

Run `go run ./examples/animation` to mix easing curves, durations, and width/height/color tweens on a stage box.

<kite-example name="example-animation" title="examples/animation" hint="Pick an easing curve, duration, or property, then click Run Animation." layout="tabs"></kite-example>

## Grid Animation (`examples/grid_animation`)

Run `go run ./examples/grid_animation` to interpolate CSS Grid column widths between `10` and `25` cells.

<kite-example name="example-grid_animation" title="examples/grid_animation" hint="Click Animate Grid Tracks to interpolate columns." layout="tabs"></kite-example>
