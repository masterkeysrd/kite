---
title: Examples
description: Browse and run runnable Kite examples for each port, from 30 terminal demos to three GFX apps, all with live browser previews.
---

Every example is a standalone Go program you can run from the repository root. The browser previews on this site compile the same source to WebAssembly, so what you see here is what `go run` opens locally.

## Terminal

Run `go run ./examples/term/<name>` in an interactive terminal. Each browser-enabled terminal demo is a program whose `App` entry point is also compiled to WebAssembly directly from `examples/term/<name>/main.go`.

| Category | Examples | Focus |
| --- | --- | --- |
| [Controls & Overlays](term/controls.md) | 8 demos (`button`, `input`, `textarea`, `checkbox_radio`, `select`, `dialog`, `overlay`, `overlay_tweaks`) | Form inputs, selections, modal dialogs, and anchored overlays |
| [Layout, Focus & Animation](term/layout.md) | 9 demos (`flex`, `grid`, `table`, `list`, `responsive`, `opacity`, `spatial_navigation`, `animation`, `grid_animation`) | Flex, CSS Grid, tables, lists, media queries, alpha blending, focus navigation, and tweens |
| [Kitex](term/kitex.md) | 7 demos (`kitex_demo`, `kitex_hooks`, `kitex_context_demo`, `kitex_ref_demo`, `kitex_effects_demo`, `kitex_autocomplete_demo`, `reducer`) | Functional components, hooks, context providers, refs, effects, overlays, and reducers |
| [Ecosystem & Apps](term/ecosystem.md) | 6 demos (`form_demo`, `kites_demo`, `wind_demo`, `flight_demo`, `stage`, `app1`) | `form`, `kites`, `wind`, `flight`, `x/stage`, and full-layout showcases |

Two programs under `examples/term/` need a host terminal or OS desktop environment, so they run natively and have no browser preview:

- `go run ./examples/term/clipboard` reads and writes multi-MIME clipboard contents through the OS-native `platform/clipboard` provider.
- `go run ./examples/term/trail_demo` streams completed task lines above a live inline region on a real TTY scrollback buffer.

### Debug without overwriting the UI

```sh
KITE_LOG_FILE=/tmp/kite.log KITE_LOG_LEVEL=debug go run ./examples/term/stage
```

Read the log in another terminal while interacting with the demo. `examples/term/demoutil` shares startup and exit behavior across examples: `SetupLogging` initializes logging from the environment and returns cleanup; `ExitContext` binds configured keys to context cancellation. `ExitBar` and `KitexExitBar` display shortcut hints but do not bind the keys themselves. For geometry and frame timing, use [DevTools](../tooling/devtools.md).

## GFX

Run `go run ./examples/gfx/<name>` to open a native window on macOS. Add `-out preview.svg` to save a snapshot without opening a window. The browser previews draw with WebGL2.

| Page | Examples | Focus |
| --- | --- | --- |
| [GFX apps](../../website/src/content/docs/examples/gfx/index.mdx) | 8 apps (`dashboard`, `counter`, `form_demo`, `toasts`, `todo`, `theme`, `gallery`, `widgets`) | Component composition, reactive state, forms, overlays, animation, lists, system color scheme, images, and a gallery of every element |

Two more programs under `examples/gfx/` use native platform services, so they run only in a window and have no browser preview:

- `go run ./examples/gfx/clipboard` is a workbench for the OS clipboard.
- `go run ./examples/gfx/open` launches URLs and files and reveals items in the file manager.
