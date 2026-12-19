# Kite Devtools

The `devtools` package provides essential debugging and inspection tools for Kite applications. It bridges the gap between UI rendering and standard web-inspired development workflows, and works with both the Terminal and GFX ports: `devtools.Install` takes a terminal app (`*term.App`), and `devtools.InstallWindow` takes a GFX window.

## Features

- **DOM Inspector**: A web-based inspector that allows real-time visualization of the DOM tree, computed styles, and layout geometry.
- **X-Ray Mode**: A visual debugging mode that highlights layout nodes directly on top of the running UI, in the terminal or in the GFX window, useful for diagnosing padding, margins, and border issues.
- **Floating Inspector Window**: Automatic launching of a Chromium-based browser in app mode to act as an external inspector dashboard.

## Usage

To enable devtools in your Kite application, use the `devtools.Install` function during your application setup:

```go
// Pass the terminal app. For a GFX window call devtools.InstallWindow(win, opts).
func install(app inspector.Target) error {
    _, err := devtools.Install(app, devtools.Options{
        ServerAddr: "127.0.0.1:8080",
    })
    return err
}
```

### Hotkeys

- **F12**: Toggles the web inspector (opens browser).
- **Ctrl+D**: Toggles X-Ray mode.

Use `ToolsHotkey` and `XRayHotkey` to change these shortcuts, or `DisableXRay` to leave Ctrl+D to the application. The server defaults to `localhost:8080` and falls back to an ephemeral loopback port if occupied. Read `insp.ServerAddr()` on the returned inspector for the bound address. `DisableServer: true` skips the listener and F12 shortcut; the inspector remains usable and its address is empty.

## Inspector Dashboard

When enabled, the inspector dashboard provides:
1. **DOM Tree**: Select a logical node and read its identity, viewport origin and size (terminal cells on the Terminal port, logical pixels on GFX) when layout is available.
2. **Computed Styles**: Inspect box models and resolved CSS-style properties.
3. **Fragments**: Compare a fragment’s local offset with its viewport position.
4. **Layout Visualizer**: Inspect the selected element’s box model.
5. **Profiler**: Select a timeline span to inspect its phase and duration.

## Examples

- [`examples/term/kites`](../examples/term/kites/): installs devtools with the Kitex and Kites extensions (`go run ./examples/term/kites`).

## Learn more

- [DevTools guide](../docs/tooling/devtools.md)
- [Performance and benchmarks](../docs/tooling/performance.md)
- [`devtools/inspector`](inspector/)
