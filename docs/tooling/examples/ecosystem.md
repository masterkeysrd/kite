---
title: Ecosystem & Apps
description: Demos for extras/form, extras/kites, extras/wind, extras/flight, extras/stage, and full-layout showcases.
tableOfContents: false
---

← [All examples](../examples.md) · Run any demo natively with `go run ./examples/<name>`.

## Form (`examples/form_demo`)

Run `go run ./examples/form_demo` to test `extras/form` validation, selects, radios, checkboxes, and submission payloads.

<kite-example name="example-form_demo" title="examples/form_demo" hint="Edit Username, pick Access Class or Visual Spectrum, and click Initialize Profile." layout="tabs"></kite-example>

## Kites Global State (`examples/kites_demo`)

Run `go run ./examples/kites_demo` to watch selector-sliced components re-render independently on sync and async `extras/kites` actions.

<kite-example name="example-kites_demo" title="examples/kites_demo" hint="Click Increment A, Increment B, +10 B, or Async +10 B and compare render counts." layout="tabs"></kite-example>

## Wind Async Data (`examples/wind_demo`)

Run `go run ./examples/wind_demo` to exercise `extras/wind` queries, background refetches, and cache-invalidating mutations.

<kite-example name="example-wind_demo" title="examples/wind_demo" hint="Wait for initial load, then click Restart Pod or Manual Refetch." layout="tabs"></kite-example>

## Flight Navigation (`examples/flight_demo`)

Run `go run ./examples/flight_demo` to push and pop screens on a `extras/flight` navigation stack.

<kite-example name="example-flight_demo" title="examples/flight_demo" hint="Click View Details to push a screen, then go back." layout="tabs"></kite-example>

## Stage Component Workbench (`examples/stage`)

Run `go run ./examples/stage` to browse isolated component stories, toggle global theme/border controls, and inspect live logs.

<kite-example name="example-stage" title="examples/stage" hint="Browse scenes in the sidebar and tweak live controls in the workbench." layout="tabs"></kite-example>

## Layout Engine Showcase (`examples/app1`)

Run `go run ./examples/app1` to inspect inline spans, inline-block atoms, lists, wrapped flex items, and tables in one tree.

<kite-example name="example-app1" title="examples/app1" hint="Inspect inline flow, lists, wrapped flex cards, and table layout together." layout="tabs"></kite-example>
