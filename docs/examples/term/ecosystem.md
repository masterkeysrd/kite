---
title: Ecosystem & Apps
description: Demos for form, kites, wind, flight, and x/stage.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Form (`examples/term/form`)

Run `go run ./examples/term/form` to test `form` validation, selects, radios, checkboxes, and submission payloads.

<kite-example name="example-form" title="examples/term/form" hint="Edit Username, pick Access Class or Visual Spectrum, and click Initialize Profile." layout="tabs"></kite-example>

## Kites Global State (`examples/term/kites`)

Run `go run ./examples/term/kites` to watch selector-sliced components re-render independently on sync and async `kites` actions.

<kite-example name="example-kites" title="examples/term/kites" hint="Click Increment A, Increment B, +10 B, or Async +10 B and compare render counts." layout="tabs"></kite-example>

## Wind Async Data (`examples/term/wind`)

Run `go run ./examples/term/wind` to exercise `wind` queries, background refetches, and cache-invalidating mutations.

<kite-example name="example-wind" title="examples/term/wind" hint="Wait for initial load, then click Restart Pod or Manual Refetch." layout="tabs"></kite-example>

## Flight Navigation (`examples/term/flight`)

Run `go run ./examples/term/flight` to push and pop screens on a `flight` navigation stack.

<kite-example name="example-flight" title="examples/term/flight" hint="Click View Details to push a screen, then go back." layout="tabs"></kite-example>

## Stage Component Workbench (`examples/term/stage`)

Run `go run ./examples/term/stage` to browse isolated component stories, toggle global theme/border controls, and inspect live logs.

<kite-example name="example-stage" title="examples/term/stage" hint="Browse scenes in the sidebar and tweak live controls in the workbench." layout="tabs"></kite-example>
