---
title: DevTools
description: Inspect layout, record frame timings, and expose component or cache state.
platforms: [Terminal, GFX]
---


For GFX, install DevTools on the window before `Open`. For a terminal runtime, use
`devtools.Install(eng, opts)` before entering its loop.

```go
inspector, err := devtools.InstallWindow(win, devtools.Options{
    ServerAddr: "127.0.0.1:0",
})
if err != nil {
    return err
}

kitexdt.Register(inspector)
```

Leave `ServerAddr` unset for the default `localhost:8080`, or request a loopback ephemeral port as above. The inspector exposes live application state; keep it on loopback. Set `DisableServer: true` to use only X-Ray debugging, or `DisableXRay: true` to leave rendered visuals untouched.

## Dashboard connection

The dashboard opens a same-origin [KDP](kdp.md) WebSocket for the selected target and
subscribes with `Inspector.enable`. It reconnects automatically. Pause freezes the view;
Resume displays the latest snapshot. Mini-plugin scripts load over HTTP, while actions
use `Extensions.action`. The profiler uses `Tracing.start` and `Tracing.stop`. If the
recording exceeds the 16 MiB response limit, record a shorter interaction.

## Multiple windows

Call `devtools.InstallWindows` during setup to share a listener across named GFX
windows and panels. Cancel the context when the app exits. Each returned inspector
has its own extensions, snapshots, picker and profiling state.

```go
targets, err := devtools.InstallWindows(ctx, map[string]gfx.Window{
    "Main": mainWin,
    "Custom": customWin,
    "Tray": panel,
}, devtools.Options{})
if err != nil {
    return err
}
for _, target := range targets {
    kitexdt.Register(target)
}
```

In the native capabilities example, **F12** opens the dashboard for the window or
panel receiving the key. Use the target selector to switch documents. Floating Kite
menus appear while their popup documents exist. Non-activating menus leave keyboard
focus with their parent. In-document overlays belong to the parent target; OS-native
menus have no Kite document. `GET /targets` lists names and dashboard paths without
querying the document loops.

## Window responsiveness

GFX and terminal inspectors post requests to the document loop. The loop handles node
lookups, overlay changes, profiling and extension actions, then sends a buffered reply.
HTTP requests that receive no reply within one second return 504 `not responding`.
The dashboard checks the loop while connected and shows `not responding` without losing
the last snapshot. Other windows and the dashboard remain available. Keep extension
callbacks short: they run on the inspected loop, not on an HTTP goroutine.

With `-tags kitestrict`, initial setup and `InTask` permit DOM reads and writes.
`Sync`, `Style`, `Layout` and `Paint` permit reads only. `Idle` rejects both.
A closed GFX window keeps its document but is idle. Do not read it from an
inspector goroutine. `win.Post` and `win.Update` queue work for the next successful
`Open`; expired inspection requests do not apply changes when the window reopens.

## Desktop automation

Use the [Kite DevTools Protocol](./kdp.md) for target discovery, WebSocket commands,
input injection and event notifications without OS automation permissions.

Native preview examples accept `-devtools 127.0.0.1:9222`. An explicit address
must bind successfully. Without it, an occupied default port falls back to a
loopback port. Only loopback listeners are accepted. Keep the listener private:
queries and event streams can reveal sensitive text.

- `DOM.query` returns handles for public matches in document order. Pass a
  `domtest.Queries.QueryAll` expression as `q`: `role=textbox name="Interactive IME input"`,
  `role=button`, `label="Full name"`, `text="Save"` or `id=ime-input`. Double-quote
  spaces and escape quotes as in Go strings. Invalid syntax returns `-32602`.
- `DOM.describe` returns identity, attributes, focus and disabled states. For text
  controls, `text` includes the committed `value`, `selection` pair, `caret` and
  nullable `preedit` with `text`, `start`, `end`, `targets` and `caretHidden`.
  Offsets count UTF-8 bytes; marked ranges refer to display text.
- `DOM.getBoxModel` returns a `window` rectangle in logical points or terminal
  cells and a `screen` rectangle when mapping is available, otherwise null.
- `Window.get` returns `screenOrigin` (content origin or null), `size`, `scale`,
  `focused` and numeric `caps` for GFX. Terminals return `-32002`.
- `Document.waitIdle` requests a repaint and returns `{"idle":true}` after a
  new frame commit and an idle loop, not necessarily on-screen presentation.
  `timeoutMs` defaults to 1000 and is capped there. Timeout returns `-32000`.
- `Events.enable` takes an explicit list of event names such as `keydown` and
  `input`. Drain `Events.dispatched` notifications promptly to avoid disconnection.

See [Desktop end-to-end tests](./e2e.md) for permission setup and real input.

## Diagnose a frame

1. Press **Ctrl+D** in the app (or click **X-Ray** in the inspector) to toggle X-Ray mode. Inspect margin, padding, border, and content bounds directly on top of the live UI.
2. Press **Ctrl+G** in GFX apps (or click **Grid** in the inspector) to cycle the translucent alignment grid overlay (`Off` → `8px` → `16px` → `Off`).
3. Press **Ctrl+Shift+C** (or **Alt+P** in Terminal apps where terminals intercept `Ctrl+Shift+C` for copy), or click **Pick** in the inspector, to enter click-to-inspect mode on **both GFX and Terminal** apps: hover any element to highlight its box model live (with full-viewport edge guides in GFX and box-model cell tinting in Terminal, temporarily enabling mouse motion tracking while picking), click to select it in the Web Inspector without triggering controls, or press **Escape** to cancel. Hovering rows in the DOM tree highlights the matching element live in the app window.
4. Press **F12** to open the Web Inspector. Compare the selected logical element with its layout fragments and style cascade (`Default`, `Raw`, `Intrinsic`, `Computed`): a missing node and an off-screen node need different fixes.
5. In **Styles**, inspect pseudo-rule blocks (`element:hover`, `default:focus-visible`,
   `element:checked`, `element::selection`) alongside state badges in the node header.
   Click **`:hov`** in the Styles filter bar to open **Force element state**. Toggle
   `:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:disabled`,
   `:checked`, or `:indeterminate` on Terminal and GFX with `Overlay.forcePseudo`.
   Disabling or disconnecting the last `Inspector` subscriber clears all forced states and
   debug overlays and restores terminal mouse tracking.
6. For a slow interaction, record it in the Performance Profiler. Inspect the frame's flamechart to see which phase took time. Export a Chrome Trace to examine the recording outside the inspector.

## Mini-plugins

Register the plugins for the layers your app uses, passing the inspector returned by `Install`: `kitexdt.Register(inspector)` for component state, `kitesdt.Register(inspector)` for stores, `winddt.Register(inspector, client)` for a Wind cache, and `traildt.Register(inspector, inst)` for inline `trail` frame metrics and `<Static>` scrollback flushes. Their import paths are `kitex/kitexdt`, `kites/kitesdt`, `wind/winddt`, and `trail/traildt` under the Kite module.
