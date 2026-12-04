# 🚀 Kite Examples

Explore the [terminal examples](term/), [desktop examples](desktop/), and [native performance harness](bench/).

## 🏃 Running Examples

Run a terminal example from the repository root:

```bash
go run ./examples/term/button
```

## 📋 Available Examples

### Desktop GPU showcases

Start with `App` in each demo’s `main.go` to see how its Kitex components fit together.
The counter, for example, passes session state and two action buttons to `SessionCard`.
Component definitions and the named `Styles` struct live in the same file;
only window startup and headless export are shared.

Run a demo from the repository root to open a native macOS window; on other platforms it prints a headless summary.
Pass `-headless` for a summary on any platform, or export a frame without a window:

```sh
go run ./examples/desktop/dashboard -out preview.svg
```

| Example | Command | Features |
| --- | --- | --- |
| [Focus sessions](desktop/counter/) | `go run ./examples/desktop/counter` | Reactive Kites counter, theme switch, hover and keyboard focus |
| [Profile editor](desktop/form_demo/) | `go run ./examples/desktop/form_demo` | Controlled fields, masked passphrase, text selection and submit validation |
| [Station overview](desktop/dashboard/) | `go run ./examples/desktop/dashboard` | Grid metric cards, proportional and monospace type, image badge and scrollable station list |

### Desktop platform services

Run these examples from the repository root on macOS to try the native actions:

- **[Clipboard](desktop/clipboard/)** — `go run ./examples/desktop/clipboard`.
  Copy the editable draft, paste text into a separate preview, or list the MIME types
  offered by the clipboard. Copy replaces the current clipboard contents; Paste
  leaves the draft unchanged.
- **[Resource launcher](desktop/open/)** — `go run ./examples/desktop/open`.
  Open the Kite documentation in your browser, open a local file in its default app,
  or reveal it in the file manager. The initial file is the repository’s `README.md`.

Both support `-headless` and `-out preview.svg`. Rendering a preview does not read
or write the system clipboard, open a browser, or launch a file handler.

### Core Components
- **[button](term/button/)**: Basic and styled buttons with click handlers.
- **[input](term/input/)**: Single-line text input fields.
- **[textarea](term/textarea/)**: Multi-line text areas with scrolling and selection.
- **[checkbox_radio](term/checkbox_radio/)**: Interactive checkboxes and radio buttons.
- **[select](term/select/)**: Dropdown-style selection menus.
- **[list](term/list/)**: Vertical list layouts.
- **[table](term/table/)**: Data tables with borders and alignment.

### Layouts
- **[flex](term/flex/)**: Demonstrates the Flexbox layout engine (rows, columns, alignment).
- **[grid](term/grid/)**: Demonstrates the CSS-style Grid layout engine.

### Advanced Features
- **[animation](term/animation/)**: Property interpolation and easing.
- **[grid_animation](term/grid_animation/)**: Animated grid layouts.
- **[overlay](term/overlay/)**: Using the Top Layer Overlay API for tooltips and floating elements.
- **[dialog](term/dialog/)**: Modal dialogs with focus management.
- **[spatial_navigation](term/spatial_navigation/)**: Directional arrow-key spatial focus navigation with a virtual arrow key pad overlay.
- **[clipboard](term/clipboard/)**: Integration with the system clipboard.
- **[app1](term/app1/)**: A comprehensive application example combining multiple components.

### ⚛️ Kitex (Reactive) & Extras
- **[kitex_demo](term/kitex_demo/)**: demonstrates the VDOM reconciler, functional components, and hooks (`UseState`).
- **[kitex_ref_demo](term/kitex_ref_demo/)**: demonstrates using `UseRef` and `CreateRef` within functional components.
- **[kitex_hooks](term/kitex_hooks/)**: demonstrates terminal-specific hooks (`UseFocus` and `UseKeyboard`).
- **[kitex_autocomplete_demo](term/kitex_autocomplete_demo/)**: demonstrates an input-driven autocomplete menu opened with `Ctrl+Space`.
- **[form_demo](term/form_demo/)**: demonstrates form elements (Inputs, Checkbox, RadioGroup, Select) and VDOM submission handler via `term.Form`.
- **[trail_demo](term/trail_demo/)**: demonstrates Ink-like inline CLI apps with `trail`, featuring `<Static>` scrollback logging, dynamic frame heights, animated spinners, and keyboard controls.


---

For more information on how to build your own applications, check out the [Quickstart Guide](../docs/getting-started/quickstart.md).
