---
title: DevTools
description: Inspect layout, record frame timings, and expose component or cache state.
platforms: [Terminal, GFX]
---


For GFX, install DevTools on the window before `Open`. For a terminal engine, use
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

- `GET /debug/query?q=` returns a JSON array of public matches. URL-encode the
  `domtest.Queries.QueryAll` expression: `role=textbox name="Interactive IME input"`,
  `role=button`, `label="Full name"`, `text="Save"` or `id=ime-input`. Double-quote
  spaces and escape quotes as in Go strings. Invalid syntax returns 400.
  Rows contain `role`, `name`, `id`, `focused`, `disabled`, `rect` and `screen`.
  Rectangles use `Origin.{X,Y}` and `Size.{Width,Height}` in logical points or
  terminal cells. `screen` is null when screen mapping is unavailable.
  Text controls add committed `value`, `selection` (a pair), `caret` and nullable
  `preedit` with `text`, `start`, `end`, `targets` (range pairs) and `caretHidden`.
  Offsets count UTF-8 bytes; marked ranges are in display text. `MarkedText.PreeditText`
  returns the provisional text on the GFX document loop.
- `GET /debug/window` returns `origin` (content origin or null), `size`, `scale`,
  `focused` and numeric `caps` for GFX. Terminals return 404.
- `GET /debug/idle?timeout=500ms` requests a repaint and returns `{"idle":true}`
  after a new frame is committed and immediate document work is drained. The
  positive Go duration defaults to one second and is capped there. Timeout is 408.
- `GET /debug/events?types=keydown,input` streams SSE JSON with `type` and `target`
  (ID, tag or document). Keys add `key` and `isComposing`, composition adds `data`,
  `cursor`, `clauses` and `caretHidden`, and input adds `input`. Omit `types` for
  key down/up, composition start/update/end, input and click. Slow readers can lose
  events rather than blocking the document loop.

See [Desktop end-to-end tests](./e2e.md) for permission setup and real input.

## Diagnose a frame

1. Press **Ctrl+D** in the app (or click **X-Ray** in the inspector) to toggle X-Ray mode. Inspect margin, padding, border, and content bounds directly on top of the live UI.
2. Press **Ctrl+G** in GFX apps (or click **Grid** in the inspector) to cycle the translucent alignment grid overlay (`Off` → `8px` → `16px` → `Off`).
3. Press **Ctrl+Shift+C** (or **Alt+P** in Terminal apps where terminals intercept `Ctrl+Shift+C` for copy), or click **Pick** in the inspector, to enter click-to-inspect mode on **both GFX and Terminal** apps: hover any element to highlight its box model live (with full-viewport edge guides in GFX and box-model cell tinting in Terminal, temporarily enabling mouse motion tracking while picking), click to select it in the Web Inspector without triggering controls, or press **Escape** to cancel. Hovering rows in the DOM tree highlights the matching element live in the app window.
4. Press **F12** to open the Web Inspector. Compare the selected logical element with its layout fragments and style cascade (`Default`, `Raw`, `Intrinsic`, `Computed`): a missing node and an off-screen node need different fixes.
5. In the **Styles** tab, inspect declared pseudo-rule blocks (`element:hover`, `default:focus-visible`, `element:checked`, `element::selection`, etc.) alongside live active state badges in the node header. Click **`:hov`** in the Styles filter bar to open the **Force element state** panel and toggle `:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:disabled`, `:checked`, or `:indeterminate` live on both Terminal and GFX engines (`POST /debug/pseudo`). Disconnecting the last Web Inspector client automatically clears all forced states and debug overlays.
6. For a slow interaction, record it in the Performance Profiler. Inspect the frame's flamechart to see which phase took time. Export a Chrome Trace to examine the recording outside the inspector.

## Mini-plugins

Register the plugins for the layers your app uses, passing the inspector returned by `Install`: `kitexdt.Register(inspector)` for component state, `kitesdt.Register(inspector)` for stores, `winddt.Register(inspector, client)` for a Wind cache, and `traildt.Register(inspector, inst)` for inline `trail` frame metrics and `<Static>` scrollback flushes. Their import paths are `kitex/kitexdt`, `kites/kitesdt`, `wind/winddt`, and `trail/traildt` under the Kite module.
