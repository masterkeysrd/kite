# 🚀 Kite Examples

Explore the [terminal examples](term/), [GFX examples](gfx/), and [native performance harness](bench/).

## 🏃 Running Examples

Run a terminal example from the repository root:

```bash
go run ./examples/term/widgets
```

## 📋 Available Examples

### GFX GPU showcases

Start with `App` in each demo’s `main.go` to see how its Kitex components fit together.
The counter, for example, passes session state and two action buttons to `SessionCard`.
Component definitions and the named `Styles` struct live in the same file;
only window startup and headless export are shared.

Run a demo from the repository root to open a native macOS window; on other platforms it prints a headless summary.
Pass `-headless` for a summary on any platform, or export a frame without a window:

```sh
go run ./examples/gfx/dashboard -out preview.svg
```

| Example | Command | Features |
| --- | --- | --- |
| [Focus sessions](gfx/counter/) | `go run ./examples/gfx/counter` | Reactive Kites counter, theme switch, hover and keyboard focus |
| [Profile editor](gfx/form_demo/) | `go run ./examples/gfx/form_demo` | Controlled fields, masked passphrase, text selection and submit validation |
| [Station overview](gfx/dashboard/) | `go run ./examples/gfx/dashboard` | Grid metric cards, proportional and monospace type, image badge and scrollable station list |
| [Notifications](gfx/toasts/) | `go run ./examples/gfx/toasts` | Stacked overlay toasts, fade-in animation, auto-dismiss timers and a reducer |
| [Todo list](gfx/todo/) | `go run ./examples/gfx/todo` | Keyed rows, inline editing, filters, scrolling list and keyboard-only use |
| [Gallery](gfx/gallery/) | `go run ./examples/gfx/gallery` | Generated images, wrapped thumbnail grid, filter, full-window viewer overlay, zoom and panning |
| [Component gallery](gfx/widgets/) | `go run ./examples/gfx/widgets` | A card for every GFX element: sidebar categories, search, wrapped scrolling grid, forms, lists, table, progress, image, overlay and dialog |
| [Layout engine](gfx/layout/) | `go run ./examples/gfx/layout` | Interactive playground for Flexbox, CSS Grid, Table `BorderCollapse`, Lists, `Classic`/`Overlay` scrollbars, and Responsive `@media` + `gfx.UseViewport` |
| [Styling & compositing](gfx/styling/) | `go run ./examples/gfx/styling` | GPU `BackdropFilter` (Gaussian blur + 7 color-matrix ops), all 12 CSS `MixBlendMode` values, `Opacity`, shadows/outlines, frosted modal dialog, `gfx.UseTheme()` OS theme/accent/accessibility, transforms, and animations |
| [Desktop capabilities](gfx/capabilities/) | `go run ./examples/gfx/capabilities` | Menu bar & shortcuts, context menus, dynamic system tray icon, native OS window/panel backdrops (`BackdropWindow`/`BackdropPanel`) & app-wide theme sync, auto-height tray panel, `--tray-only` accessory mode, plus dedicated **Clipboard** (multi-MIME copy/paste & paste event inspector) and **Launcher** (`platform/open` URL/path/reveal) tabs |

### GFX platform services

The **Clipboard** workbench and **Resource launcher** live inside [Desktop capabilities](gfx/capabilities/) (`go run ./examples/gfx/capabilities`):

- **Clipboard tab** — Copy the editable draft, paste text into a separate preview, list MIME formats, read/write custom MIME payloads, and inspect `ClipboardEvent` paste items.
- **Launcher tab** — Open URLs (`open.URL`), open local files/folders (`open.Path`), or reveal items in the file manager (`open.Reveal`) with editable targets and presets.

Opening the showcase does not read or write the system clipboard, open a browser, or launch a file handler until you click an action.

### Terminal Controls & Text
- **[widgets](term/widgets/)**: A component gallery with a live card for every element: `Box`, `Span`, `Br`, `Label`, lists, `Button`, `Input`, `TextArea`, `Checkbox`, `RadioGroup`, `Select`, `Table`, `Overlay`, and `Dialog`.
- **[text](term/text/)**: Cell attributes, inline spans, `::selection` styling, Unicode/CJK/emoji grapheme alignment, wrapping/overflow modes, and an interactive text sandbox.

### Terminal Layouts, Styling, Capabilities & Animation
- **[layout](term/layout/)**: Unified tabbed showcase of Flexbox, CSS Grid presets, Tables, Lists, and Responsive `@media` breakpoints.
- **[styling](term/styling/)**: Unified 7-tab showcase of uniform 4-band RGBA color blending and subtree `Opacity`, top-layer `Dialog` and anchored `Overlay` smart flipping, border presets/`BorderCustom`/`BorderCollapse`/custom scrollbars, pseudo-states, theme contexts with `ColorScheme` media rules, `BackdropFilter`/`MixBlendMode` compositing, and paint-only `Transform` + declarative `style.Animation` motion.
- **[capabilities](term/capabilities/)**: Interactive showcase of terminal host and protocol capabilities: BEL bell, OSC 9;4 native progress bar states, OSC 2 window title, live viewport dimensions, backend capability summary, and keyboard/mouse input inspection.
- **[navigation](term/navigation/)**: Directional arrow-key spatial focus navigation with a virtual arrow pad.
- **[animation](term/animation/)**: Property interpolation, easing curves, and animated CSS Grid track interpolation (`Box Tweens` and `Grid Tracks`).

### ⚛️ Kitex & Ecosystem (Terminal)
- **[kitex](term/kitex/)**: Unified tabbed showcase of `kitex.Map` keyed lists, `UseFocus`/`UseKeyboard` hooks, nested `CreateContext` providers, mutable & DOM refs, `UseEffectCleanup`, and `UseReducer`.
- **[autocomplete](term/autocomplete/)**: Input-driven command palette autocomplete menu anchored via `term.Overlay` and toggled with `Ctrl+Space`.
- **[form](term/form/)**: Declarative form validation, selects, radios, checkboxes, and submission payloads via `form`.
- **[kites](term/kites/)**: Selector-sliced global state store via `kites`.
- **[wind](term/wind/)**: Async queries, background refetches, and cache-invalidating mutations via `wind`.
- **[flight](term/flight/)**: Stack-based route navigation via `flight`.
- **[stage](term/stage/)**: Component workbench (`x/stage`) for isolated terminal component stories.
- **[trail](term/trail/)**: Ink-like inline CLI app with `trail`, featuring `<Static>` scrollback logging, dynamic frame heights, animated spinners, and keyboard controls.
- **[clipboard](term/clipboard/)**: Integration with the OS-native multi-MIME `platform/clipboard` provider.

---

For more information on how to build your own applications, check out the [Quickstart Guide](../docs/getting-started/quickstart.md).
