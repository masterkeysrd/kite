---
title: Kitex
description: Functional components, hooks, context providers, DOM refs, effect cleanup, overlays, and useReducer.
tableOfContents: false
---

← [All examples](../examples.md) · Run any demo natively with `go run ./examples/<name>`.

## Kitex Dashboard (`examples/kitex_demo`)

Run `go run ./examples/kitex_demo` to add, reverse, shuffle, increment, and delete keyed `kitex.Map` list items.

<kite-example name="example-kitex_demo" title="examples/kitex_demo" hint="Click Add Item, Reverse List, Shuffle List, +1, or Delete." layout="tabs"></kite-example>

## Convenience Hooks (`examples/kitex_hooks`)

Run `go run ./examples/kitex_hooks` to test `UseRef`, `UseFocus`, and global `UseKeyboard` input tracking.

<kite-example name="example-kitex_hooks" title="examples/kitex_hooks" hint="Type any key and press Tab to toggle the button's focus border." layout="tabs"></kite-example>

## Context System (`examples/kitex_context_demo`)

Run `go run ./examples/kitex_context_demo` to watch outer, nested, and default consumers react to `kitex.CreateContext` providers.

<kite-example name="example-kitex_context_demo" title="examples/kitex_context_demo" hint="Click Toggle Outer Theme or Toggle Inner Theme to update nested providers." layout="tabs"></kite-example>

## Refs (`examples/kitex_ref_demo`)

Run `go run ./examples/kitex_ref_demo` to compare mutable non-rendering refs with DOM `Input` refs for programmatic focus.

<kite-example name="example-kitex_ref_demo" title="examples/kitex_ref_demo" hint="Click Increment Ref Clicks then Force Render, or click Focus Input Field via Ref." layout="tabs"></kite-example>

## Effect Hooks (`examples/kitex_effects_demo`)

Run `go run ./examples/kitex_effects_demo` to manage background tickers and pub/sub subscriptions with `UseEffectCleanup`.

<kite-example name="example-kitex_effects_demo" title="examples/kitex_effects_demo" hint="Pause/Resume the timer, broadcast phrases, or unmount/mount the subscription." layout="tabs"></kite-example>

## Autocomplete (`examples/kitex_autocomplete_demo`)

Run `go run ./examples/kitex_autocomplete_demo` to filter commands and select suggestions inside an anchored `kitex.Overlay`.

<kite-example name="example-kitex_autocomplete_demo" title="examples/kitex_autocomplete_demo" hint="Type a filter like git or go, press Ctrl+Space, then Up/Down and Enter." layout="tabs"></kite-example>

## Reducer Form (`examples/reducer`)

Run `go run ./examples/reducer` to drive multi-field form state transitions with `kitex.UseReducer`.

<kite-example name="example-reducer" title="examples/reducer" hint="Edit Name/Email, pick a Role button, then click SUBMIT or RESET." layout="tabs"></kite-example>
