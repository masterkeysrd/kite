---
title: Reactive Layer & Tooling
description: Kitex component reconciliation, lock-safe threading, port-neutral ecosystem packages, DevTools, and headless test harnesses.
---

Above the imperative DOM and engine pipeline sits `kitex` — Kite's strongly typed, port-neutral reactive layer — along with focused ecosystem packages, a live DevTools inspector, a zero-overhead profiler, and headless test harnesses.

## Kitex Component Model and Reflection-Free Hot Paths

`kitex` provides a React-inspired Virtual DOM that compiles cleanly to any rendering port (ADR-024; see [Components](../kitex/components.md) and [Hooks](../kitex/hooks.md)). Port packages export typed VDOM tags (`term.Box`, `gfx.View`, and so on) paired with a thin host adapter (`internal/term/vdom`, `internal/gfx/vdom`) that turns minimal VDOM diffs into imperative `core/dom` mutations.

Functional components use exactly two generic constructors: `kitex.FC[P]` returns a `Component[P]` for leaf components, and `kitex.FCC[P]` returns a `Container[P]` for components that accept children (using `kitex.NoProps = struct{}` when a component takes no props). Callers invoke `comp()` or `cont(children...)` for zero-value props and `comp.Props(p)` or `cont.Props(p, children...)` when supplying explicit props.

Reconciliation hot paths avoid runtime reflection altogether. At component registration time, `kitex` precomputes a byte-offset `keyFn` for extracting keyed props and a `isSafelyComparable` check (`any(old) == any(new)`) for fast prop equality. Container children arrive directly via `PassedChildren` without reflective struct injection (and bypass memoization whenever non-empty), while a typed `refCarrier` handles element and component refs without reflective setters.

## Hooks and JIT Complexity Memoization

Stateful logic composes through hooks backed by an implicit render stack. `UseLayoutEffect`
runs synchronously after reconciliation, before Sync. `UseEffect` schedules a separate task
through `PostMacro`. Roots own the mounted instance tree. Each instance retains its last
applied descriptor. Unmounting detaches host output, invalidates component references and
unsubscribes consumers. Effects and cleanups run outside the tree lock. See
[Terminal hooks](../term/hooks.md) and [GFX hooks](../gfx/hooks.md).

To keep large reactive trees responsive at 60 FPS without forcing manual memo wrappers everywhere, `kitex` applies automatic **JIT complexity memoization**: once a component subtree is complex enough to benefit, reconciliation skips re-rendering it when its comparable props are unchanged and it has no passed children. Context providers track subscribed consumers directly and bypass memoization whenever a provided value changes, ensuring updates still reach deep descendants.

## Lock-Safe Threading Model

State setters can run on any goroutine, including promise callbacks and timers.

- `renderMutex` serializes whole-tree work. Each root's `flushMu` guards its dirty queue,
  scheduling flag and flush depth so workers can enqueue work during a render.
- Each component atomically clears its dirty flag before rendering. Updates raised during
  the render remain pending.
- The root drops its flush guard under the same `flushMu` lock that establishes the queue
  is empty. A concurrent update either joins the flush or schedules another one.
- Hook values and component references have their own guards. Unmount disconnects the
  reference before the structural instance can be reused.

## Port-Neutral Ecosystem Packages

Five focused packages build on `kitex` and `core/` without importing `term` or `gfx`, so state management, routing, and forms work identically on Terminal and GFX:

- **[`kites`](../ecosystem/kites.md):** External, `sync.RWMutex`-guarded global stores (`kites.Create[T]`) with selector subscriptions (`kites.Use`) that use Go's `comparable` constraint for automatic bailouts when selected slices of state do not change.
- **[`wind`](../ecosystem/wind.md):** Async data fetching and caching built on a `QueryClient` context with type-safe `comparable` cache keys, in-flight request deduplication (`UseQuery`), and targeted cache invalidation (`UseMutation`).
- **[`flight`](../ecosystem/flight.md):** Type-safe stack navigation (`flight.Stack`) representing routes as Go structs and wrapping the active screen in a `focus.Scope` so background screens cannot steal keyboard focus.
- **[`form`](../ecosystem/form.md):** Schema mapping and validation (`form.Use[T]`) bridging raw `dom.FormControl` submission payloads (`map[string]any`) into typed Go structs with validation errors and submission state.
- **[`x/stage`](../ecosystem/stage.md) & [`trail`](../term/trail.md):** `x/stage` supplies a port-neutral component story registry (paired with a terminal viewer in `x/stage/term`), while `trail` builds on Terminal's inline mode to provide an Ink-inspired CLI runtime with `<Static>` permanent scrollback flushes and its own `trail/traildt` DevTools extension.

## DevTools, Profiling, and X-Ray

Kite includes first-class runtime inspection and performance analysis without penalizing production frames (see [DevTools](../tooling/devtools.md) and [Performance](../tooling/performance.md)):

- **Live SSE Inspector (`devtools/inspector`):** An embedded Preact/Vite web interface (ADR-020) streamed over HTTP and Server-Sent Events (SSE) that inspects the logical DOM, computed styles, and declared pseudo-rules. Engines opt into optional inspection capabilities through narrow interfaces: `PseudoTarget` forces `:hov` pseudo-states live; `HighlightTarget` highlights inspected elements and maps keys via `NodeByKey` (implemented by both `term.Engine` and `gfx.Engine`); `GridTarget` toggles GFX's alignment grid (`OverlayTarget` composes both); and `MouseModeTarget` lets Terminal's Picker mode (`Ctrl+Shift+C` / `Alt+P` or `POST /debug/picker`) temporarily enable `MouseModeTrack` for hover-to-highlight and restore the previous mouse mode on exit or SSE disconnect. Third-party and subsystem panels plug in via the `Extension` interface used by `kitex` (ADR-025) and `trail/traildt`.
- **Hybrid Profiler:** Wraps top-level pipeline phases in a decorator while threading an inlineable `TraceContext` through layout and paint with zero heap allocations when disabled (ADR-019). Captured frames render as interactive flamecharts inside DevTools and export directly to Chrome Trace Event JSON.
- **X-Ray Mode:** Both `internal/term/paint` and `internal/gfx/paint` support an X-Ray overlay that visualizes margin, padding, and content boxes directly over the live UI.

## Headless Testing Pyramid

Automated tests run without a TTY or physical GPU window at three clean layers:

| Harness | Layer | What it verifies |
| --- | --- | --- |
| **`kitex/kitextest`** | Port-neutral components | Hooks, state transitions, context propagation, memoization, and effect lifecycles with no port dependency |
| **`term/termtest`** | Terminal apps ([guide](../term/testing.md)) | Full DOM, keyboard/mouse input dispatch, layout, focus, and ANSI/HTML snapshots over `term/backend/mock` |
| **`gfx/gfxtest`** | GFX apps ([guide](../gfx/testing.md)) | Full GFX pipeline over `internal/gpu/gputest` with scene draw-command queries and SVG dumps |

Return to [Overview & Pipeline](./index.md) or review [DOM, Style & Events](./dom-style-events.md) and [Layout Engine (LayoutNG)](./layout.md).
