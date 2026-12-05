---
title: Controls & Overlays
description: Interactive form controls, selections, modal dialogs, and anchored overlays.
tableOfContents: false
platforms: [Terminal]
---

← [All examples](../index.md) · Run any demo natively with `go run ./examples/term/<name>`.

## Button (`examples/term/button`)

Run `go run ./examples/term/button` to test click counters, reset actions, disabled controls, and hover styles.

<kite-example name="example-button" title="examples/term/button" hint="Click Click Me or DANGER, or hover Hover Me." layout="tabs"></kite-example>

## Input (`examples/term/input`)

Run `go run ./examples/term/input` to test single-line text fields, placeholders, `Tab` focus movement, and live change echoes.

<kite-example name="example-input" title="examples/term/input" hint="Click Username or Password, type text, and use Tab to switch fields." layout="tabs"></kite-example>

## TextArea (`examples/term/textarea`)

Run `go run ./examples/term/textarea` to explore multi-line editing, soft-wrapping, and live caret coordinates.

<kite-example name="example-textarea" title="examples/term/textarea" hint="Click the editor and type multi-line text with Enter and Arrow keys." layout="tabs"></kite-example>

## Checkbox & Radio (`examples/term/checkbox_radio`)

Run `go run ./examples/term/checkbox_radio` to toggle a checkbox and switch selections inside a radio group.

<kite-example name="example-checkbox_radio" title="examples/term/checkbox_radio" hint="Click the checkbox or radio options, or press Tab and Space." layout="tabs"></kite-example>

## Select (`examples/term/select`)

Run `go run ./examples/term/select` to open a dropdown overlay and pick an option with keyboard or mouse.

<kite-example name="example-select" title="examples/term/select" hint="Click the select box to open options, then choose a language." layout="tabs"></kite-example>

## Dialog (`examples/term/dialog`)

Run `go run ./examples/term/dialog` to open and dismiss a modal `element.Dialog` with focus trapping.

<kite-example name="example-dialog" title="examples/term/dialog" hint="Press d to open the modal dialog, then Enter or Esc to close it." layout="tabs"></kite-example>

## Overlay (`examples/term/overlay`)

Run `go run ./examples/term/overlay` to toggle a centered top-layer overlay via `doc.ShowOverlay` and `doc.HideOverlay`.

<kite-example name="example-overlay" title="examples/term/overlay" hint="Press o to show or hide the top-layer overlay." layout="tabs"></kite-example>

## Overlay Tweaks (`examples/term/overlay_tweaks`)

Run `go run ./examples/term/overlay_tweaks` to switch `element.Overlay` anchor placement (`Top`, `Bottom`, `Left`, `Right`) and toggle edge flipping.

<kite-example name="example-overlay_tweaks" title="examples/term/overlay_tweaks" hint="Press 1–4 to change placement around ANCHOR, and f to toggle flipping." layout="tabs"></kite-example>
