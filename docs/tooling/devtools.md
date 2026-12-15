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

## Diagnose a frame

1. Press **Ctrl+D** in the app (or click **X-Ray** in the inspector) to toggle X-Ray mode. Inspect margin, padding, border, and content bounds directly on top of the live UI.
2. Press **Ctrl+G** in GFX apps (or click **Grid** in the inspector) to cycle the translucent alignment grid overlay (`Off` → `8px` → `16px` → `Off`).
3. Press **Ctrl+Shift+C** (or **Alt+P** in Terminal apps where terminals intercept `Ctrl+Shift+C` for copy), or click **Pick** in the inspector, to enter click-to-inspect mode on **both GFX and Terminal** apps: hover any element to highlight its box model live (with full-viewport edge guides in GFX and box-model cell tinting in Terminal, temporarily enabling mouse motion tracking while picking), click to select it in the Web Inspector without triggering controls, or press **Escape** to cancel. Hovering rows in the DOM tree highlights the matching element live in the app window.
4. Press **F12** to open the Web Inspector. Compare the selected logical element with its layout fragments and style cascade (`Default`, `Raw`, `Intrinsic`, `Computed`): a missing node and an off-screen node need different fixes.
5. In the **Styles** tab, inspect declared pseudo-rule blocks (`element:hover`, `default:focus-visible`, `element:checked`, `element::selection`, etc.) alongside live active state badges in the node header. Click **`:hov`** in the Styles filter bar to open the **Force element state** panel and toggle `:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:disabled`, `:checked`, or `:indeterminate` live on both Terminal and GFX engines (`POST /debug/pseudo`). Disconnecting the last Web Inspector client automatically clears all forced states and debug overlays.
6. For a slow interaction, record it in the Performance Profiler. Inspect the frame's flamechart to see which phase took time. Export a Chrome Trace to examine the recording outside the inspector.

## Mini-plugins

Register the plugins for the layers your app uses, passing the inspector returned by `Install`: `kitexdt.Register(inspector)` for component state, `kitesdt.Register(inspector)` for stores, `winddt.Register(inspector, client)` for a Wind cache, and `traildt.Register(inspector, inst)` for inline `trail` frame metrics and `<Static>` scrollback flushes. Their import paths are `kitex/kitexdt`, `kites/kitesdt`, `wind/winddt`, and `trail/traildt` under the Kite module.
