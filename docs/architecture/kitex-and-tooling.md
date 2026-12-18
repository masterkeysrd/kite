---
title: Reactive Layer & Tooling
description: Kitex component reconciliation, lock-safe threading, port-neutral ecosystem packages, DevTools, and headless test harnesses.
---

Above the imperative DOM and engine pipeline sits `kitex` — Kite's strongly typed, port-neutral reactive layer — along with focused ecosystem packages, a live DevTools inspector, a zero-overhead profiler, and headless test harnesses.

## Kitex components

Use `FC` for a leaf and `FCC` for a component that accepts children. Registration computes
key offsets and comparability. A sufficiently complex component can skip rendering when its
props match, it has no passed children and it is clean. See [Components](../kitex/components.md)
and [Hooks](../kitex/hooks.md) for the public API.

The [Kitex reconciler](./kitex-reconciler.md) owns instance matching, host commit, context
resolution and effect ordering. `term/ui` and `gfx/ui` supply typed tags, props, hooks and roots.
They use `internal/vdom` to translate host operations into logical DOM changes. The `term`
and `gfx` runtimes do not depend on Kitex.

## Port-Neutral Ecosystem Packages

Five focused packages build on `kitex` and `core/` without importing `term` or `gfx`, so state management, routing, and forms work identically on Terminal and GFX:

- **[`kites`](../ecosystem/kites.md):** External, `sync.RWMutex`-guarded global stores (`kites.Create[T]`) with selector subscriptions (`kites.Use`) that use Go's `comparable` constraint for automatic bailouts when selected slices of state do not change.
- **[`wind`](../ecosystem/wind.md):** Async data fetching and caching built on a `QueryClient` context with type-safe `comparable` cache keys, in-flight request deduplication (`UseQuery`), and targeted cache invalidation (`UseMutation`).
- **[`flight`](../ecosystem/flight.md):** Type-safe stack navigation (`flight.Stack`) representing routes as Go structs and wrapping the active screen in a `dom.FocusScope` so background screens cannot steal keyboard focus.
- **[`form`](../ecosystem/form.md):** Schema mapping and validation (`form.Use[T]`) bridging raw `dom.FormControl` submission payloads (`map[string]any`) into typed Go structs with validation errors and submission state.
- **[`x/stage`](../ecosystem/stage.md) & [`trail`](../term/trail.md):** `x/stage` supplies a port-neutral component story registry (paired with a terminal viewer in `x/stage/term`), while `trail` builds on Terminal's inline mode to provide an Ink-inspired CLI runtime with `<Static>` permanent scrollback flushes and its own `trail/traildt` DevTools extension.

## DevTools, Profiling, and X-Ray

Kite includes first-class runtime inspection and performance analysis without penalizing production frames (see [DevTools](../tooling/devtools.md) and [Performance](../tooling/performance.md)):

- **Live SSE Inspector (`devtools/inspector`):** An embedded Preact/Vite web interface (ADR-020) streamed over HTTP and Server-Sent Events (SSE) that inspects the logical DOM, computed styles, and declared pseudo-rules. Engines opt into optional inspection capabilities through narrow interfaces: `PseudoTarget` forces `:hov` pseudo-states live; `HighlightTarget` highlights inspected elements and maps keys via `NodeByKey` (implemented by both `term.Engine` and `gfx.Engine`); `GridTarget` toggles GFX's alignment grid (`OverlayTarget` composes both); and `MouseModeTarget` lets Terminal's Picker mode (`Ctrl+Shift+C` / `Alt+P` or `POST /debug/picker`) temporarily enable `MouseModeTrack` for hover-to-highlight and restore the previous mouse mode on exit or SSE disconnect. Third-party and subsystem panels plug in via the `Extension` interface used by `kitex` (ADR-025) and `trail/traildt`.
- **Hybrid Profiler:** Wraps top-level pipeline phases in a decorator while threading an inlineable `TraceContext` through layout and paint with zero heap allocations when disabled (ADR-019). Captured frames render as interactive flamecharts inside DevTools and export directly to Chrome Trace Event JSON.
- **X-Ray Mode:** Both `internal/term/paint` and `internal/gfx/paint` support an X-Ray overlay that visualizes margin, padding, and content boxes directly over the live UI.

[KDP](../tooling/kdp.md) provides a WebSocket per target for automation.
`internal/kitedrive` sends physical input through `x/osdrive` and uses KDP to
read node state, observe event delivery and wait for an idle frame commit.

## Headless Testing Pyramid

Choose the smallest harness that exercises the behavior under test:

| Harness | What it verifies |
| --- | --- |
| `core/dom/domtest` | Public DOM state, focus, text and ID queries, and event delivery |
| `kitex/kitextest` | Hooks, context and effects on a memory host without either port |
| [`term/termtest`](../term/testing.md) | Terminal input, layout, cells and snapshots on `term/backend/headless` |
| [`gfx/gfxtest`](../gfx/testing.md) | Window input, recorded scenes, textures and SVG output |
| `term/ui/uitest`, `gfx/ui/uitest` | Kitex rendering and updates through the corresponding runtime |

Both runtime environments expose `domtest` queries without importing Kitex.
`uitest.Render(t, node, cfg)` takes the same config as the port's runtime constructor,
creates a body root and flushes. `Rerender` preserves the root; cleanup unmounts it.

Return to [Overview & Pipeline](./index.md) or review [DOM, Style & Events](./dom-style-events.md) and [Layout Engine (LayoutNG)](./layout.md).
