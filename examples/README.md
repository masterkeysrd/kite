# 🚀 Kite Examples

Kite has two ports, and each has its own set of runnable examples: [terminal examples](term/), [GFX examples](gfx/), and a [native performance harness](bench/) that measures both. Run everything from the repository root.

## 🏃 Running Examples

| Port | Command | Where it runs |
| --- | --- | --- |
| Terminal | `go run ./examples/term/widgets` | Your terminal. Most demos show their quit key in a bar at the bottom. |
| GFX | `go run ./examples/gfx/widgets` | A native window on macOS, Linux and Windows. |

Every GFX demo also renders headlessly. Pass `-headless` for a one-frame summary on any platform, or `-out` to export that frame as an SVG without opening a window. On a platform without native windows the demo falls back to the headless frame by itself:

```sh
go run ./examples/gfx/dashboard -out preview.svg
```

## 📋 Terminal examples

Run any of them with `go run ./examples/term/<name>`.

| Example | Command | Features |
| --- | --- | --- |
| [widgets](term/widgets/) | `go run ./examples/term/widgets` | A live card for every element: `Box`, `Span`, `Br`, `Label`, lists, `Button`, `Input`, `TextArea`, `Checkbox`, `RadioGroup`, `Select`, `Table`, `Overlay`, and `Dialog` |
| [text](term/text/) | `go run ./examples/term/text` | Cell attributes, inline spans, `::selection` styling, Unicode/CJK/emoji grapheme alignment, wrapping/overflow modes, and an interactive text sandbox |
| [layout](term/layout/) | `go run ./examples/term/layout` | Tabbed showcase of Flexbox, CSS Grid presets, Tables, Lists, and responsive `@media` breakpoints |
| [styling](term/styling/) | `go run ./examples/term/styling` | RGBA blending and subtree `Opacity`, `Dialog` and anchored `Overlay` flipping, border presets and `BorderCollapse`, custom scrollbars, pseudo-states, `ColorScheme` media rules, `BackdropFilter`/`MixBlendMode`, `Transform` and `style.Animation` |
| [capabilities](term/capabilities/) | `go run ./examples/term/capabilities` | Host and protocol capabilities: BEL bell, OSC 9;4 progress bar, OSC 2 window title, live viewport size, backend capability summary, and keyboard/mouse inspection |
| [navigation](term/navigation/) | `go run ./examples/term/navigation` | Directional arrow-key spatial focus navigation with a virtual arrow pad |
| [animation](term/animation/) | `go run ./examples/term/animation` | Property interpolation, easing curves, and animated Grid track interpolation |
| [kitex](term/kitex/) | `go run ./examples/term/kitex` | `kitex.Map` keyed lists, `UseFocus`/`UseKeyboard`, nested `CreateContext` providers, refs, `UseEffectCleanup`, and `UseReducer` |
| [autocomplete](term/autocomplete/) | `go run ./examples/term/autocomplete` | Command-palette autocomplete menu anchored with `ui.Overlay` and toggled with `Ctrl+Space` |
| [form](term/form/) | `go run ./examples/term/form` | Declarative validation, selects, radios, checkboxes, and submission payloads via `form` |
| [kites](term/kites/) | `go run ./examples/term/kites` | Selector-sliced global state store via `kites` |
| [wind](term/wind/) | `go run ./examples/term/wind` | Async queries, background refetches, and cache-invalidating mutations via `wind` |
| [flight](term/flight/) | `go run ./examples/term/flight` | Stack-based route navigation via `flight` |
| [stage](term/stage/) | `go run ./examples/term/stage` | Component workbench (`x/stage`) for isolated component stories |
| [trail](term/trail/) | `go run ./examples/term/trail` | Inline CLI with `trail`: `<Static>` scrollback logging, dynamic frame heights, animated spinners, and keyboard controls |
| [clipboard](term/clipboard/) | `go run ./examples/term/clipboard` | The OS-native multi-MIME `platform/clipboard` provider |

## 🖼️ GFX examples

Run any of them with `go run ./examples/gfx/<name>`. Start with `App` in each demo's `main.go` to see how its Kitex components fit together. Component definitions and the named `Style` structs live in the same file; only window startup and headless export are shared.

| Example | Command | Features |
| --- | --- | --- |
| [Focus sessions](gfx/counter/) | `go run ./examples/gfx/counter` | Reactive Kites counter, theme switch, hover and keyboard focus |
| [Profile editor](gfx/form_demo/) | `go run ./examples/gfx/form_demo` | Controlled fields, masked passphrase, text selection and submit validation |
| [Station overview](gfx/dashboard/) | `go run ./examples/gfx/dashboard` | Grid metric cards, proportional and monospace type, image badge and scrollable station list |
| [Notifications](gfx/toasts/) | `go run ./examples/gfx/toasts` | Stacked overlay toasts, fade-in animation, auto-dismiss timers and a reducer |
| [Todo list](gfx/todo/) | `go run ./examples/gfx/todo` | Keyed rows, inline editing, filters, scrolling list and keyboard-only use |
| [Gallery](gfx/gallery/) | `go run ./examples/gfx/gallery` | Generated images, wrapped thumbnail grid, filter, full-window viewer overlay, zoom and panning |
| [Component gallery](gfx/widgets/) | `go run ./examples/gfx/widgets` | A card for every GFX element: sidebar categories, search, wrapped scrolling grid, forms, lists, table, progress, image, overlay and dialog |
| [Typography](gfx/text/) | `go run ./examples/gfx/text` | Per-rune multi-script and BiDi fallback, color emoji across sizes, font weights and styles, and an IME and editing sandbox |
| [Layout engine](gfx/layout/) | `go run ./examples/gfx/layout` | Playground for Flexbox, CSS Grid, Table `BorderCollapse`, Lists, `Classic`/`Overlay` scrollbars, and responsive `@media` with `ui.UseViewport` |
| [Styling & compositing](gfx/styling/) | `go run ./examples/gfx/styling` | `BackdropFilter` (Gaussian blur and color-matrix ops), all 12 `MixBlendMode` values, `Opacity`, shadows and outlines, frosted modal dialog, `ui.UseTheme()`, transforms, and animations |
| [Desktop capabilities](gfx/capabilities/) | `go run ./examples/gfx/capabilities` | Menu bar and shortcuts, context menus, system tray icon and auto-height tray panel, native window/panel backdrops, custom titlebars, window opacity, `--tray-only` accessory mode, plus **Clipboard** and **Launcher** tabs |

The **Clipboard** workbench and **Resource launcher** live inside [Desktop capabilities](gfx/capabilities/):

- **Clipboard tab**: copy the editable draft, paste text into a separate preview, list MIME formats, write an item with several formats, read custom MIME payloads, and inspect the formats in a pasted `ClipboardEvent.Item`.
- **Launcher tab**: open URLs (`open.URL`), open local files and folders (`open.Path`), or reveal items in the file manager (`open.Reveal`) with editable targets and presets.

Opening the showcase does not read or write the system clipboard, open a browser, or launch a file handler until you click an action.

## ⏱️ Benchmarks

[`bench/`](bench/) holds the native harness: `kite-gfx` draws the GPU workloads and `kite-term` is its terminal-port counterpart, both driven by the same `harness`. See its README for the commands.

---

For more information on how to build your own applications, check out the [Quickstart Guide](../docs/getting-started/quickstart.md).
