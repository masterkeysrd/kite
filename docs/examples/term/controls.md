---
title: Controls & Overlays
description: A gallery of every terminal element, plus modal and anchored overlay demos.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Component gallery (`examples/term/widgets`)

Run `go run ./examples/term/widgets` to browse one live card for every terminal element: `Box`, `Span` and `Br`, `Label`, lists, `Button`, `Input`, `TextArea`, `Checkbox`, `RadioGroup`, `Select`, `Table`, `Overlay`, and `Dialog`. Pick a category in the sidebar or search by name. Press `Tab` to move between controls, and `Ctrl+C` to quit. For the GFX version, see [GFX apps](../../../website/src/content/docs/examples/gfx/index.mdx).

<kite-example name="example-widgets" title="examples/term/widgets" hint="Click a category, search for a component, and try each card." layout="tabs"></kite-example>

## Overlay (`examples/term/overlay`)

Run `go run ./examples/term/overlay` to toggle a centered top-layer overlay via `doc.ShowOverlay` and `doc.HideOverlay`.

<kite-example name="example-overlay" title="examples/term/overlay" hint="Press o to show or hide the top-layer overlay." layout="tabs"></kite-example>

## Overlay Tweaks (`examples/term/overlay_tweaks`)

Run `go run ./examples/term/overlay_tweaks` to switch `element.Overlay` anchor placement (`Top`, `Bottom`, `Left`, `Right`) and toggle edge flipping.

<kite-example name="example-overlay_tweaks" title="examples/term/overlay_tweaks" hint="Press 1–4 to change placement around ANCHOR, and f to toggle flipping." layout="tabs"></kite-example>
