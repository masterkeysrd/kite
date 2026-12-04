# 🚀 Kite Examples

This directory contains a collection of examples demonstrating various features and components of the Kite terminal UI framework.

## 🏃 Running Examples

To run an example, navigate to its directory and use `go run`:

```bash
cd examples/button
go run main.go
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

### Core Components
- **[button](button/)**: Basic and styled buttons with click handlers.
- **[input](input/)**: Single-line text input fields.
- **[textarea](textarea/)**: Multi-line text areas with scrolling and selection.
- **[checkbox_radio](checkbox_radio/)**: Interactive checkboxes and radio buttons.
- **[select](select/)**: Dropdown-style selection menus.
- **[list](list/)**: Vertical list layouts.
- **[table](table/)**: Data tables with borders and alignment.

### Layouts
- **[flex](flex/)**: Demonstrates the Flexbox layout engine (rows, columns, alignment).
- **[grid](grid/)**: Demonstrates the CSS-style Grid layout engine.

### Advanced Features
- **[animation](animation/)**: Property interpolation and easing.
- **[grid_animation](grid_animation/)**: Animated grid layouts.
- **[overlay](overlay/)**: Using the Top Layer Overlay API for tooltips and floating elements.
- **[dialog](dialog/)**: Modal dialogs with focus management.
- **[spatial_navigation](spatial_navigation/)**: Directional arrow-key spatial focus navigation with a virtual arrow key pad overlay.
- **[clipboard](clipboard/)**: Integration with the system clipboard.
- **[app1](app1/)**: A comprehensive application example combining multiple components.

### ⚛️ Kitex (Reactive) & Extras
- **[kitex_demo](kitex_demo/)**: demonstrates the VDOM reconciler, functional components, and hooks (`UseState`).
- **[kitex_ref_demo](kitex_ref_demo/)**: demonstrates using `UseRef` and `CreateRef` within functional components.
- **[kitex_hooks](kitex_hooks/)**: demonstrates terminal-specific hooks (`UseFocus` and `UseKeyboard`).
- **[kitex_autocomplete_demo](kitex_autocomplete_demo/)**: demonstrates an input-driven autocomplete menu opened with `Ctrl+Space`.
- **[form_demo](form_demo/)**: demonstrates form elements (Inputs, Checkbox, RadioGroup, Select) and VDOM submission handler via `term.Form`.
- **[trail_demo](trail_demo/)**: demonstrates Ink-like inline CLI apps with `trail`, featuring `<Static>` scrollback logging, dynamic frame heights, animated spinners, and keyboard controls.


---

For more information on how to build your own applications, check out the [Quickstart Guide](../docs/getting-started/quickstart.md).
