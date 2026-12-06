---
title: Kitex
description: Functional components, keyed lists, hooks, context providers, DOM refs, effect cleanup, useReducer, and anchored autocomplete.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Kitex Showcase (`examples/term/kitex`)

Run `go run ./examples/term/kitex` to explore Kitex's core primitives across six tabs: `1: List/Map` (keyed `kitex.Map` list mutations), `2: Hooks` (`UseRef`, `UseFocus`, `UseKeyboard`), `3: Context` (nested `CreateContext` providers), `4: Refs` (mutable refs and DOM `Input` focus refs), `5: Effects` (`UseEffectCleanup` timers and pub/sub subscriptions), and `6: Reducer` (`UseReducer` form state transitions).

<kite-example name="example-kitex" title="examples/term/kitex" hint="Click tabs or press 1–6 to explore List/Map, Hooks, Context, Refs, Effects, and Reducer." layout="tabs"></kite-example>

## Autocomplete (`examples/term/autocomplete`)

Run `go run ./examples/term/autocomplete` to filter commands and select suggestions inside an anchored `term.Overlay`.

<kite-example name="example-autocomplete" title="examples/term/autocomplete" hint="Type a filter like git or go, press Ctrl+Space, then Up/Down and Enter." layout="tabs"></kite-example>
