---
title: Examples
description: Browse and run runnable Kite examples for each port, from 14 terminal browser previews to ten GFX apps.
---

Every example is a standalone Go program you can run from the repository root. The browser previews on this site compile the same source to WebAssembly, so what you see here is what `go run` opens locally.

## Terminal

Run `go run ./examples/term/<name>` in an interactive terminal. Each browser-enabled terminal demo is a program whose `App` entry point is also compiled to WebAssembly directly from `examples/term/<name>/main.go`.

| Category | Examples | Focus |
| --- | --- | --- |
| [Controls & Text](term/controls.md) | 2 demos (`widgets`, `text`) | Component gallery of every element, plus cell attributes, Unicode/CJK graphemes, wrapping, and interactive text editing |
| [Layout, Styling, Capabilities & Animation](term/layout.md) | 5 demos (`layout`, `styling`, `capabilities`, `navigation`, `animation`) | Flexbox, CSS Grid, tables, lists, responsive `@media`, RGBA opacity, overlays, borders/scrolling, pseudo-states, terminal protocols (BEL, OSC 9;4, OSC 2, input/mouse), spatial focus, and tweens |
| [Kitex](term/kitex.md) | 2 demos (`kitex`, `autocomplete`) | Functional components, keyed lists, hooks, context providers, refs, effects, reducers, and anchored autocomplete |
| [Ecosystem & Apps](term/ecosystem.md) | 5 demos (`form`, `kites`, `wind`, `flight`, `stage`) | `form`, `kites`, `wind`, `flight`, and `x/stage` |

Two programs under `examples/term/` need a host terminal or OS desktop environment, so they run natively and have no browser preview:

- `go run ./examples/term/clipboard` shows `ClipboardEvent.ClipboardData()` for copy, cut and paste, live `clipboardchange` updates and `"web "` custom formats through the OS-native `platform/clipboard` provider (`-strict-clipboard` applies the W3C permission policy).
- `go run ./examples/term/trail` streams completed task lines above a live inline region on a real TTY scrollback buffer.

### Debug without overwriting the UI

```sh
KITE_LOG_FILE=/tmp/kite.log KITE_LOG_LEVEL=debug go run ./examples/term/stage
```

Read the log in another terminal while interacting with the demo. `examples/term/demoutil` shares startup, exit, and showcase chrome behavior across examples: `SetupLogging` initializes logging from the environment and returns cleanup; `ExitContext` binds configured keys to context cancellation; `Showcase` and `DOMShowcase` provide the unified header, tab bar, and card surfaces; `ExitBar` and `KitexExitBar` display shortcut hints. For geometry and frame timing, use [DevTools](../tooling/devtools.md).

## GFX

Run `go run ./examples/gfx/<name>` to open a native window on macOS, Linux, or Windows. Add `-out preview.svg` to save a snapshot without opening a window. The browser previews draw with WebGL2.

| Page | Examples | Focus |
| --- | --- | --- |
| [GFX apps](../../website/src/content/docs/examples/gfx/index.mdx) | 10 apps (`dashboard`, `counter`, `form_demo`, `toasts`, `todo`, `theme`, `gallery`, `widgets`, `layout`, `styling`) | Component composition, reactive state, forms, overlays, animation, lists, system color scheme, images, layout/responsive `@media`, GPU compositing, and a gallery of every element |

Two more programs under `examples/gfx/` exercise OS-native platform services or system font stacks, so they run natively and have no browser preview:

- `go run ./examples/gfx/capabilities` showcases multi-surface `gfx.App`, application menu presentation (`OS Global Bar` vs the in-window `ui.AppMenu` slot, a bar at the top and a button in the titlebar), the context menu presentation (`Auto`/`Native`/`Managed`) with a declarative `ui.ContextMenu` trigger, system tray, auto-height floating tray panels, native backdrops & theme sync, plus the **Clipboard** workbench (`clipboardchange` badge, sanitized vs unsanitized HTML, delayed read), **Pointer & DnD** (element pointer capture with live pointer ID, type, position and pressure; cards dragged between two buckets with `DataTransfer` and Escape cancel; a drop zone that previews files dragged in from the desktop) and **Launcher** (`platform/open`) tabs (supports `-tray-only`, `-custom-menus` and `-strict-clipboard`).
- `go run ./examples/gfx/text` showcases per-rune OS font fallback, BiDi shaping, color emoji (`sbix`/`CBDT`/`COLRv1`), variable weights, and native IME candidate positioning.
