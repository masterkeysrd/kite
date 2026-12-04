# AI Agent Rules & Context for Kite (v2)

This document provides guidelines and architectural context for AI assistants and coding agents operating within the Kite repository.

## 🧠 System Context

*   **Project Purpose:** A web-like Terminal UI framework that uses a DOM, Flexbox layout, and standard event propagation to render rich TUIs.
*   **Tech Stack:** Go 1.26.1.
*   **Key Dependencies:** Charmbracelet ecosystem (`github.com/charmbracelet/ultraviolet`, `github.com/charmbracelet/colorprofile`), and `github.com/rivo/uniseg` for text shaping.
*   **Database/Storage:** None. The project operates purely in-memory.

## 🏛 Architectural Rules

1.  **Strict Package Isolation:**
    *   The `/dom` package models the logical tree only. It **must not** contain layout algorithms, computed styles, or drawing logic. Interactivity state (`Focusable()`, `Disabled()`) belongs strictly to the DOM.
    *   The `/style` package owns the TUI styling trait and computed-style lookup. Core DOM and event contracts must not import it.
    *   State bridging happens via `/render` objects. DOM nodes point to a `render.Object`, but they do not own the rendering lifecycle; they only carry structural synchronization flags (`NeedsSync`, `ChildNeedsSync`).
2.  **Synchronize Phase (Pre-Layout):**
    *   The engine performs an explicit Sync Phase at the start of every frame.
    *   It walks the logical DOM tree and projects it into the render tree.
    *   Structural changes (insertions/removals) in the DOM trigger synchronization flags that propagate to the document root.
    *   The engine creates/removes `render.Box` or `render.Text` objects on the fly during this phase. There is no `render.Block` or `render.Flex`—the engine uses a unified `render.Box` which delegates to the appropriate algorithm at layout time based on `ComputedStyle.Display`.
    *   **Custom Render Objects:** The engine supports `render.CustomObjectProvider` for custom render objects. Built-in `element/` code never imports `internal/render` or `internal/layout`: the engine creates `render.Overlay` from `dom.AnchoredOverlay` and resolves anchor bounds.
3.  **Element Identity & Adoption:**
    *   Every `dom.Element` carries an `outer` back-pointer. This pointer ensures that when widgets wrap standard elements, functions like `event.Target()`, `GetElementByID()`, and `RenderObject.Node()` always return the outermost, user-visible wrapper.
    *   Do not reset the `outer` pointer to `nil` on detach. The identity must remain stable.
4.  **Styling Paradigm:**
    *   Always use the `Optional[T]` wrapper (e.g., `style.Some(val)`) when defining properties in `style.Style`. This distinguishes between a field that is explicitly unset versus a zero-value.
    *   The bridge to the rendering layer is `style.Computed`, which contains raw values (no optionals) after the resolver applies inheritance.
    *   The `style.Resolver` applies four cascade layers in order (weakest → strongest): inherited values, element-type defaults (`DefaultStyle()`), author styles (`RawStyle()`), UA-intrinsic styles (`IntrinsicStyle()`). See ADR-010.
    *   **UA-mandated styles must live on the element via `IntrinsicStyle()`. They must not be hard-coded in render objects.** Replaced and compound elements (e.g. `<input>`, `<textarea>`) override `IntrinsicStyle()` to return a sparse `style.Style` with properties such as `Display: InlineBlock` or `OverflowX: Clip` that authors cannot override.
5.  **Event Bubbling:**
    *   Events must strictly follow the Capture -> Target -> Bubble sequence. 
    *   Avoid introducing "IntentEvents" (a deprecated concept from v1). Rely on the `Synthesizer` to convert raw inputs into semantic events.
6.  **Inline Layout (LayoutNG):**
    *   Inline formatting contexts (IFC) must use a flat representation of `InlineItem`s rather than a recursive tree walk during line breaking.
    *   Text nodes must be collapsed and shaped before layout.
    *   `inline-block` elements are treated as atomic inlines that run their own block layout internally.
7.  **Flex Layout (LayoutNG):**
    *   Flex layout utilizes a two-pass approach (`FlexAlgorithm`): a measure pass to determine flex base sizes and a layout pass to resolve flexible lengths and alignment.
    *   All mutable state for the algorithm lives in `FlexLineBuilder` (`flex_builder.go`), which handles item collection, line chunking, flexible length resolution (freeze and restart), and axis alignment.
    *   The algorithm must use logical geometry (`MainSize`, `CrossSize`) to remain agnostic of the `flex-direction`.
    *   To maintain performance, the resolution loop must utilize the "freeze and restart" strategy for items hitting their min/max constraints, ensuring $O(N)$ or near-$O(N)$ complexity.
8.  **Focus Management:**
    *   Focus state and navigation logic operate strictly on the logical `dom.Node` tree.
    *   The `focus.Manager` uses the `dom.Focusable` and `dom.Disableable` interfaces to determine interactivity.
    *   Spatial navigation queries physical geometry by accessing the `RenderObject().Fragment()` of the logical nodes, rather than using the render tree as the primary source of truth for focus.
9.  **List Layout (Virtual Markers):**
    *   `ListAlgorithm` implements the `DisplayListItem` layout using a specialized two-column row layout.
    *   The marker is synthesized as a virtual, transient text fragment directly during layout (based on `ListStyleType`) to avoid creating phantom nodes in the render tree.
    *   Ordinal calculation for numbered lists uses an $O(N)$ sibling walk of the logical tree.
10. **Table Layout:**
    *   Table layout utilizes a two-pass approach (`TableAlgorithm`): a measurement pass to determine intrinsic grid column sizing (accounting for `ColSpan` and `RowSpan`), followed by a layout pass to resolve rows and place cells.
    *   All mutable state for the two passes lives in `TableFragmentBuilder` (`table_builder.go`), which handles section grouping, the `tableGrid` (including per-junction border-overlap flags), column min/max sizing, `DistributeSpan`, `ResolveWidths`, `AdjustRowOffset`, and `GetCellShift`.
    *   Cells act as independent block formatting contexts constrained by the rigid widths dictated by the parent table.
    *   Table routing is strictly driven by `style.DisplayTable`, `style.DisplayTableRow`, and `style.DisplayTableCell`. No specialized render nodes exist.
    *   **Terminal Border Collapse** — The default TUI layout metrics collapse touching borders by one quantum. Ports can disable collapse or supply a different overlap. The TUI coordinate rules are:
        *   Cells are placed at `(X=0, Y=0)` within the row (the `BoxFragmentBuilder`'s automatic `border.Top` inset is reset to `0`). This makes cell borders physically overlap with row borders at the same terminal pixel, allowing the paint engine's junction resolver to merge them.
        *   `GetCellShift` returns `1` when a cell's left border and the previous cell's right border both exist, shifting the new cell left by 1 so both borders share one terminal column.
        *   For **spanning cells** (`ColSpan > 1`), each `ColJunctionOverlap[j] == true` inside the span reduces `cellWidth` by 1 (the junction column does not exist inside a spanning cell).
        *   `AdjustRowOffset` returns `-1` when consecutive rows both have touching borders, collapsing them onto a single shared terminal row.
        *   The table width and distributable column budget are adjusted only for *actual* overlapping junctions (tracked in `tableGrid.ColJunctionOverlap`, `LeftEdgeHasOverlap`, `RightEdgeHasOverlap`), never unconditionally.
        *   When `LeftEdgeHasOverlap` is true, sections are placed at `X = padding.Left` (no left-border gap) and `childAvailWidth` is expanded so column 0 can share the table's left border column.
11. **UA Shadow Subtree (ADR-009):**
    *   Host elements (replaced or compound widgets) attach a closed UA shadow subtree via `Element.AttachUARoot(root)` in their constructor.
    *   **Public traversal APIs must never expose UA-subtree nodes.** `ChildNodes()`, `FirstChild()`, `LastChild()`, `Children()`, and `GetElementByID()` are always UA-invisible; author code has no path to reach UA internals.
    *   **Engine phases use `dom.LayoutChildren(n)`** (not `n.ChildNodes()`) to walk the union of public children and UA root's children. This iterator is the single authoritative walker for Sync, Style, Layout, and Paint; it must never be used in author-facing code.
    *   Every node in the UA subtree has its `self` back-pointer set to the host element (`setOuterRecursive`) so `event.Target()` and identity queries always collapse to the host (reuses ADR-0036).
    *   UA nodes must never implement `dom.Focusable`. `focus.Manager` uses the public `Children()` iterator and therefore inherently skips UA nodes — no focus-engine changes are needed.
    *   `dom.IsUANode(n)` reports `true` for any node stamped by `AttachUARoot`. O(1) via the `inUASubtree` flag on `baseNode`.
12. **Paint — Overflow Clipping (ADR-011):**
    *   `paint/engine.go::paintFragment` checks `ComputedStyle.OverflowX` / `OverflowY` after painting a fragment's own background and border. If either axis is non-`Visible`, it calls `surface.Clip(contentBoxRect)` and passes the returned sub-surface to the child recursion.
    *   A fragment's own background fill and border decoration are always painted onto the **unclipped** parent surface — a node's overflow property never clips its own border-box.
    *   For asymmetric overflow (one axis `Visible`, the other clipped), the clip rect spans the full surface extent on the `Visible` axis so that axis remains truly unconstrained.
    *   **`resolveBorders` invariant:** `PaintEngine.resolveBorders` is called exactly once, on the **root** `Surface`, after the full fragment tree has been painted. It must never be called on a clipped sub-surface, because the junction resolver must see the complete set of border cells across the entire viewport.
13. **Scroll Model (ADR-012):**
    *   Every `dom.Element` exposes `Scroll()`, `ScrollTo(x, y)`, and `ScrollBy(dx, dy)`.
    *   Scroll state is held in a lazy `*scrollState` pointer on the element, allocated only when needed.
    *   Programmatic scroll is valid on any element; however, paint only applies translation if the computed style indicates the element is a scroll container (`overflow: scroll` or `overflow: auto`).
    *   Paint **clamps on read**: the stored scroll offset is the raw author intent, which paint clamps to the actual content extent at render time.
    *   Mutating scroll marks the render object `DirtyScroll`. Paint clears this flag.
14. **Overlay System (ADR-008):**
    *   The `dom.Document` maintains an explicit list of overlays via `ShowOverlay` and `HideOverlay`. Overlays are sorted by `zIndex`.
    *   `element.Overlay` uses a custom layout algorithm (`OverlayAlgorithm`) that positions itself relative to an `Anchor` element using `GetBoundingClientRect`.
    *   **Smart Flipping:** Overlays automatically flip to the opposite side if they overflow the viewport. If they overflow both sides, they use **Best Fit** logic, choosing the side with the most available space.
    *   Overlays must default to `Display: InlineBlock` to ensure they shrink-wrap to their content, preventing false-positive horizontal overflows.
    *   `element.Dialog` provides a full-screen modal that uses the overlay system and traps keyboard focus via `focus.Scope`.
    *   The engine respects the calculated physical offsets of overlays during the paint phase. Standard elements used as overlays (without a custom positioner) fall back to margin-based absolute positioning relative to the viewport.
15. **Animation System (ADR-021):**
    *   `terminal.Window.RequestAnimationFrame` schedules cancellable one-shot callbacks. The engine snapshots the queue per frame and supplies one host timestamp to the entire batch.
    *   `animation.Play(win, animator)` drives custom tweens from frame timestamps. The engine does not own animator state.
    *   Elements expose `Animate(from, to, opts)` for sparse style interpolation; it preserves unrelated author styles and stops when disconnected.
16. **Kitex Component Model & Reconciler Threading Model:**
    *   Functional components use only two constructors: `FC[P]` returning `Component[P]` and `FCC[P]` returning `Container[P]` (with `NoProps = struct{}` for zero-prop components). Call `comp()` / `cont(children...)` for zero-value `P` and `comp.Props(p)` / `cont.Props(p, children...)` for explicit props. Hot paths are reflection-free: `keyFn` (byte-offset read) and `isSafelyComparable` (`any(old) == any(new)`) are precomputed once at registration time, `PassedChildren` are passed directly without struct injection (and bypass memoization when non-empty), and `refCarrier` replaces `getRefSetter` reflection.
    *   Components are flagged dirty from arbitrary goroutines (promise callbacks, stream iterators, timers), so all global reconciler state must be mutex- or atomic-guarded. Never assume a `MarkDirty` call runs on the main thread.
    *   `renderMutex` serializes whole-tree work (`Render`, dirty flushes). Each root’s `flushMu` guards its dirty queue, scheduling flag, and flush depth. Keep them separate so a worker goroutine can queue work while the main thread renders.
    *   The flush guard must be cleared **inside** the critical section that proves the dirty queue is empty (`finishFlush`). Clearing it after unlocking lets a concurrent `MarkDirty` observe an in-progress flush, skip scheduling, and have its update dropped.
    *   `ClearDirty` must run **before** `ReRender`. Clearing afterwards erases any flag raised by a worker during the render and silently loses that update.
    *   Per-component mutable state reachable from callbacks (`ComponentNode.dirty`, `hookState.value`, `componentRef.node`) is individually guarded. Do not widen the surface by caching those values in unsynchronized locals shared across goroutines.

## 🗺️ Concern → File Map

Use this table as the first lookup before grepping. It maps the most common engineering concerns to the authoritative source file(s).

| Concern | Primary File(s) |
|---|---|
| **Root `kite` facade, engine aliases, and constructor options** | `kite.go`, `doc.go`, `kite_test.go` |
| **Runnable GoDoc examples** | `example_test.go`, `style/example_test.go`, `element/example_test.go`, `extras/kitex/example_test.go`, `testenv/example_test.go`, `promise/example_test.go` |
| **DOM tree structure & node lifecycle** | `internal/dom/node.go`, `internal/dom/element.go`, `dom/interfaces.go` |
| **DOM document, factory methods, typed host access & clipboard contract** | `internal/dom/document.go`, `dom/api.go`, `dom/interfaces.go`, `terminal/terminal.go` |
| **UA shadow subtree primitives** | `internal/dom/ua.go` (ADR-009) |
| **Element scroll state (Scroll/ScrollTo/ScrollBy)** | `internal/dom/scroll_controller.go` (ADR-012) |
| **`outer` back-pointer / identity (ADR-0036)** | `internal/dom/outer.go` |
| **Style Optional[T] wrapper** | `style/optional.go` |
| **Preferred color scheme detection, media queries & repaint regression** | `backend/uv/caps.go`, `backend/wasm/services_js.go`, `backend/wasm/color_scheme_js_test.go`, `style/style.go`, `tests/regressions/color_scheme_test.go` |
| **TUI styled-element trait, computed-style lookup, property declarations & pseudo-states** | `style/style.go`, `style/color.go` |
| **Computed style (post-resolver values)** | `style/computed.go` |
| **Style cascade & resolver** | `internal/styler/resolver.go`, `internal/styler/resolver_test.go`, `internal/styler/cascade.go`, `internal/tui/style_spec.go` (ADR-010, ADR-035) |
| **TUI cascade, cursor inheritance, media rules and scrollbar defaults** | `internal/tui/style_spec.go`, `internal/tui/style_spec_test.go` |
| **Stylesheet validation and style merging** | `style/sheet.go`, `style/sheet_test.go`, `style/style.go`, `style/style_test.go` |
| **Border fluent API & metadata** | `style/border.go` |
| **Grid style properties and aliases** | `style/grid.go` |
| **Subprocess suspension and TTY hand-off** | `engine/terminal.go`, `engine/exec_test.go`, `backend/uv/backend.go`, `backend/uv/console.go`, `backend/uv/console_unix.go`, `backend/uv/console_windows.go`, `backend/uv/console_other.go` |
| **Terminal host context, frame requests, and clipboard configuration** | `terminal/terminal.go`, `engine/terminal.go`, `engine/engine.go` |
| **Render object interfaces & dirty flags** | `internal/render/object.go`, `internal/render/dirty.go` |
| **Render box / text nodes** | `internal/render/box.go`, `internal/render/text.go` |
| **Render view (root container)** | `internal/render/view.go` |
| **Custom render object hook** | `internal/render/object.go` (CustomObjectProvider) |
| **Shared geometry and scalar operations** | `geom/geometry.go`, `geom/geometry_test.go` |
| **Port-agnostic layout style and TUI projection** | `internal/layout/style.go`, `internal/tui/style.go`, `internal/tui/style_test.go`, `internal/render/view.go` |
| **Quantum layout geometry, port metrics, and scale-invariance tests** | `internal/layout/geometry.go`, `internal/layout/geometry_test.go`, `internal/layout/context.go`, `internal/layout/metrics_scale_test.go` |
| **Block layout and scrollbar space reservation** | `internal/layout/block.go`, `internal/layout/block_test.go` |
| **Inline layout / IFC and cross-item line breaks** | `internal/layout/inline.go`, `internal/layout/inline_test.go` |
| **Flex layout algorithm** | `internal/layout/flex.go`, `internal/layout/flex_builder.go`, `internal/layout/flex_test.go` |
| **Grid layout algorithm** | `internal/layout/grid.go` |
| **Grid layout builder** | `internal/layout/grid_builder.go` |
| **List layout (virtual markers)** | `internal/layout/list.go` |
| **Table layout algorithm** | `internal/layout/table.go`, `internal/layout/table_builder.go` |
| **Layout entry-point (NG dispatcher)** | `internal/layout/ng.go` |
| **Layout child constraint space builder** | `internal/layout/resolve.go`, `internal/layout/resolve_test.go` (BuildChildSpace, ADR-018) |
| **Paint engine & overflow clipping** | `internal/paint/engine.go` (ADR-011) |
| **Paint framebuffer & surface** | `internal/paint/framebuffer.go`, `internal/paint/types.go` |
| **Border intersection resolver** | `internal/paint/engine.go` (`ResolveBorders`) |
| **Logical events, terminal protocol notifications, and OSC 52 targets** | `event/events.go`, `terminal/terminal.go`, `backend/event.go` |
| **Public event dispatcher, listener target & propagation tests** | `event/dispatcher.go`, `event/target.go`, `event/dispatcher_test.go` |
| **Raw-input → semantic event synthesis** | `internal/event/synthesizer.go` |
| **Focus manager & tab navigation** | `internal/focus/focus.go` |
| **Spatial (arrow-key) navigation** | `internal/focus/spatial/spatial.go` |
| **Imperative per-frame cursor API** | `terminal/terminal.go`, `engine/terminal.go` |
| **Cursor from IFC fragment** | `cursor/from_text_fragment.go` |
| **TextHitTester contract, proportional and cell hit testing** | `internal/layout/shaper.go`, `cursor/from_text_fragment.go`, `cursor/offset_at_point.go`, `cursor/offset_at_point_test.go`, `engine/view.go`, `engine/cursor.go` |
| **Editor buffer (text model)** | `internal/text/buffer.go` |
| **Overlay configuration, render object, and positioning** | `element/overlay.go`, `engine/engine.go`, `engine/view.go`, `internal/render/overlay.go`, `internal/layout/overlay.go` (ADR-008) |
| **Modal Dialogs** | `element/dialog.go` |
| **Structured TUI-safe logging & `KITE_LOG_FILE` env init** | `log/logger.go` |
| **Shared example logging, exit bindings & shortcut bars** | `examples/demoutil/demoutil.go` |
| **Frame loop and delegated frame runners** | `internal/engine/frameloop/doc.go`, `internal/engine/frameloop/loop.go`, `internal/engine/frameloop/loop_test.go`, `engine/engine.go` |
| **Layout frame runner and TUI presenter** | `internal/engine/doc.go`, `internal/engine/pipeline.go`, `internal/engine/sync.go`, `engine/pipeline.go`, `engine/pipeline_test.go` |
| **Shared frame tracing** | `internal/trace/doc.go`, `internal/trace/trace.go`, `internal/trace/trace_test.go` |
| **Animation scheduling, tweens and element styles** | `engine/engine_test.go`, `animation/animation.go`, `animation/play.go`, `style/interpolate.go`, `style/interpolate_test.go`, `element/animate.go`, `element/animate_test.go` |
| **Selection-based cursor resolution and per-frame overrides** | `engine/cursor.go` |
| **Scheduler (Background, Spawn & Tasks)** | `engine/scheduler.go` |
| **Promise async primitive (`Promise`, `Spawn`)** | `promise/promise.go` |
| **Backend interface & capabilities (`ProgramResume`)** | `backend/backend.go` |
| **Browser canvas backend, dirty-cell renderer and input** | `backend/wasm/backend_js.go`, `renderer_js.go`, `borders_js.go`, `listeners_js.go`, `services_js.go`; portable `surface.go`, `boxdrawing.go`, `color.go`, `events.go`, `options.go` (all under `backend/wasm/`) |
| **UV terminal backend, custom session streams and PTY resize hooks** | `backend/uv/backend.go`, `backend/uv/console.go`, `backend/uv/console_unix.go`, `backend/uv/console_other.go`, `backend/uv/caps.go` |
| **Mock backend (for tests)** | `backend/mock/mock.go` |
| **Form control labels and activation** | `element/label.go`, `element/label_test.go`, `extras/kitex/label_test.go` |
| **Element base & fluent API** | `element/element.go` |
| **Shared text-control mechanics** | `element/text_control.go` (ADR-013) |
| **`<input>` element** | `element/input.go` |
| `<textarea>` element | `element/textarea.go` |
| `<select>` element | `element/select.go` |
| `<box>` / `<span>` elements | `element/box.go`, `element/span.go` |
| **`<br>` element** | `element/br.go` |
| **List elements (ul/ol/li)** | `element/list.go` |
| **Table elements (table/tr/td/…)** | `element/table.go` |
| **Text element** | `element/text.go` |
| **Text shaping (grapheme clusters)** | `internal/layout/shaper.go`, `internal/tui/text/shape.go`, `internal/tui/text/shaper.go`, `internal/tui/metrics.go` |
| **Key codes, `BaseCode`, & modifiers** | `key/key.go`, `key/mod.go` |
| **Regression test suite** | `tests/regressions/` |
| **ADR documents** | `docs/adrs/` |
| **DevTools Server, inspector & mini-plugin host** | `devtools/devtools.go`, `devtools/server.go`, `devtools/inspector/data.go`, `engine/inspector.go`, `devtools/server_test.go`, `tests/regressions/devtools_test.go` |
| **DevTools browser launch and cancellation** | `devtools/browser.go`, `devtools/browser_unix.go`, `devtools/browser_nonunix.go` |
| **DevTools web inspector UI** | `devtools/ui/src/app.tsx`, `devtools/ui/src/app.css`, `devtools/ui/src/components/` (DOM and fragment trees, selected geometry, profiler), `devtools/ui/tests/browser-regressions.mjs` |
| **Headless test environment, text queries & screen assertions** | `testenv/testenv.go`, `testenv/queries.go`, `testenv/assertions.go`, `testenv/screen_assertions.go` |
| **Kitex component test harness (`kitextest.Render`)** | `extras/kitex/kitextest/kitextest.go`, `extras/kitex/kitextest/host.go` |
| **Kitex DevTools mini-plugin (`kitexdt`)** | `extras/kitex/kitexdt/bridge.go`, `extras/kitex/kitexdt/plugin.js`, `extras/kitex/devtools.go` |
| **Kitex root lifecycle (`CreateRoot`, `CreateRootIn`, `Root`)** | `extras/kitex/host.go`, `extras/kitex/root.go`, `extras/kitex/reconciler.go`, `extras/kitex/root_test.go` |
| **Kitex subtree panic recovery and retry** | `extras/kitex/error_boundary.go`, `extras/kitex/error_boundary_test.go` |
| **VDOM primitive wrappers & API** | `extras/kitex/node.go`, `extras/kitex/elements.go`, `extras/kitex/props_gen.go`, `extras/kitex/internal/genprops/main.go`, `extras/kitex/component.go`, `extras/kitex/listeners.go`, `extras/kitex/form.go` |
| **Kitex hooks (UseState, UseStateFunc, StateSetter, UseKey, UseRef, UseMemo, UseEffect, UseEffectCleanup, UseEffectEveryRender, UseEffectEveryRenderCleanup, UseAsyncEffect, UseLayoutEffect, UseLayoutEffectCleanup, UseLayoutEffectEveryRender, UseLayoutEffectEveryRenderCleanup, UseReducer, UseCallback, UseKeyboard, UseTimeout, UseInterval, UseProgramResume)** | `extras/kitex/hooks.go` |
| **Kitex Context System (CreateContext, UseContext, Provider)** | `extras/kitex/context.go`, `extras/kitex/provider.go` |
| **Kitex automatic memoization & prop equality (`complexity`, `isSafelyComparable`, `deepEqualProps`)** | `extras/kitex/memo.go`, `extras/kitex/component.go` |
| **Controlled forms** | `extras/form/form.go`, `extras/form/form_test.go` |
| **Global state store & subscriber API** | `extras/kites/store.go`, `extras/kites/subscribe.go`, `extras/kites/devtools.go` |
| **Kites global state integration hooks & context** | `extras/kites/hooks.go`, `extras/kites/context.go` |
| **Kites DevTools mini-plugin (`kitesdt`)** | `extras/kites/kitesdt/bridge.go`, `extras/kites/kitesdt/plugin.js` |
| **Stack Navigation component & interfaces** | `extras/flight/flight.go`, `extras/flight/stack.go` |
| **Navigation context & hooks** | `extras/flight/hooks.go` |
| **Wind query cache client, lifecycle, predicate invalidation and cancellation (`Where` / `Of`), imperative cache helpers (`GetQueryData`, `SetQueryData`, `UpdateQueryData`), & context** | `extras/wind/client.go`, `extras/wind/devtools.go` |
| **Wind DevTools mini-plugin (`winddt`)** | `extras/wind/winddt/bridge.go`, `extras/wind/winddt/plugin.js` |
| **Wind optional value wrapper (`Optional[T]`)** | `extras/wind/optional.go` |
| **Wind query hook and prefetch (`Use`, `PrefetchQuery`), placeholder results (`KeepPreviousData`, `IsPlaceholderData`), polling (`RefetchInterval`), and backoff (`Retry`, `RetryDelay`)** | `extras/wind/query.go` |
| **Wind stream hook & config (`UseStream`, `Stream`, `Latest`, `RefetchMode`)** | `extras/wind/stream.go` |
| **Wind mutation hook and optimistic lifecycle (`UseMutation`, `OnMutate`, `OnSettled`)** | `extras/wind/mutation.go` |
| **Inline mode & scrollback insertion (`InsertAbove`, `SetInline`)** | `engine/engine.go`, `engine/pipeline.go`, `internal/render/view.go`, `backend/backend.go`, `backend/uv/backend.go` |
| **Trail inline CLI runtime & `<Static>` component** | `extras/trail/trail.go`, `extras/trail/components.go`, `extras/trail/hooks.go` |
| **Documentation landing page and live WASM previews** | `website/src/content/docs/index.mdx`, `website/src/components/HomeShowcase.astro`, `website/src/components/KiteDemo.tsx`, `website/src/lib/wasmLoader.ts`, `website/src/styles/custom.css`, `website/wasm/demos/`, `website/wasm/demo/registry.go`, `website/scripts/build-wasm.mjs`, `website/scripts/test-wasm.mjs` |
| **Docs header, section tabs and scoped sidebar** | `website/src/components/Header.astro`, `website/src/components/Sidebar.astro`, `website/src/components/SectionTabs.astro`, `website/src/lib/sections.ts`, `website/src/routeMiddleware.ts` |
| **Astro Starlight site and user guides** | `website/astro.config.mjs`, `website/src/content.config.ts`, `website/tsconfig.json`, `website/package.json`, `website/go.mod`, `docs/`, `website/src/content/docs/` |
| **OS-native multi-MIME clipboard provider** | `extras/clipboard/clipboard.go` |

## 📋 Task Workflow

At the **end** of every task the agent must:

1. **Update the Concern → File Map** in this file if the task introduced a new file, deleted a file, renamed a file, or moved a concern to a different file. Every row in the map must remain accurate after the task completes.
2. **Keep `README.md` consistent** with any user-visible API or package changes.

## 🧑‍💻 Coding Conventions

1.  **Declarative UI API:**
    *   **Always** use the declarative functional constructors in the `element` package (e.g., `element.Box()`, `element.UL()`, `element.Span()`) when constructing UI trees.
    *   Avoid using manual `NewBox(doc)` or `AppendChild` calls unless you are implementing a new custom element type or low-level DOM logic.
    *   Leverage variadic children and automatic string boxing for concise UI code.
2.  **Continuous Documentation Maintenance:**
    *   **Always** keep `README.md` and `AGENTS.md` up-to-date. If you introduce new packages, modify core architectural patterns, or change significant dependencies, you must update these files to reflect the new state of the project.
3.  **Modern Go Features:** 
    *   Utilize Go 1.24+ standard library features.
    *   Use iterators (`iter.Seq[T]`) for traversing collections, such as `Node.Children()`.
4.  **Interfaces and Embedding:** 
    *   Favor small, composable interfaces (e.g., `dom.Node`, `dom.Element`, `dom.TextNode`).
    *   When creating internal implementations, use unexported structs (e.g., `element`) and assert compile-time interface compliance (`var _ Element = (*element)(nil)`).
    *   **Stable interface assertions are mandatory for every public interface implementor.** Every concrete type that satisfies a public interface must carry a `var _ InterfaceName = (*ConcreteType)(nil)` guard at package scope — not just the ones that seem tricky. This ensures the compiler catches broken contracts immediately rather than at the call site.
5.  **Documentation:** 
    *   All packages must contain a `doc.go` file summarizing the package's responsibility.
    *   Reference ADRs (Architecture Decision Records) in docstrings when touching core mechanics (e.g., `ADR-0036` for DOM adoption).

## 🧪 Testing Strategy

1.  **Table-Driven Tests:** Prefer table-driven structures using the standard `testing` package.
2.  **Mocking:** Use the `backend/mock` package for testing the Render and Paint pipelines without requiring a physical TTY or terminal emulator.
3.  **Benchmarks:** Any changes to `/layout`, `/style` resolving, or `/paint` logic must be accompanied by `testing.B` benchmarks, as performance is critical in a 60FPS UI loop.
4.  **No Panics:** Ensure test assertions do not result in raw panics. Handled disconnected/nil states gracefully in DOM manipulation tests.
5.  **Always run tests with a timeout:** Use `go test -timeout 30s ./...` (or a per-package equivalent) so that a deadlock or hung goroutine causes a clean failure instead of blocking the terminal indefinitely. Never invoke `go test` without `-timeout`.
6.  **Regression file headers:** Every file under `tests/regressions/` must begin with a package-level comment that states which component(s) it covers and the originating task or bug. Use this format:
    ```go
    // Regression tests for <ComponentName> — covers <TSK-XXX / brief description>.
    ```
This makes it immediately clear which source files are relevant without reading the test bodies.



## Source Map

This source map summarises the repository packages, their responsibilities, and key files.

### Packages

- **animation** — Path: `animation/`
    - Description: Imperative property interpolation, easing functions, and tweening utilities. (See `animation/doc.go`)
    - Key files: `animation/doc.go`, `animation.go`, tests

- **backend** — Path: `backend/`
    - Description: Defines the `Backend` interface and frame lifecycle hooks; supplies `Surface` for paint engine. (See `backend/doc.go`)
    - Key files: `backend/doc.go`, `backend.go`, `mock/`, `uv/`, `wasm/` (HTML canvas backend with a portable cell grid and input translators)

- **cursor** — Path: `cursor/`
    - Description: Text fragment geometry helpers (`FromTextFragment`) for translating byte offsets to cell coordinates. (See `cursor/doc.go`)
    - Key files: `cursor/doc.go`, `offset_at_point.go`, `from_text_fragment.go`, tests

- **dom** — Path: `dom/`
    - Description: Logical DOM node tree, lifecycle, adoption, UA shadow subtree, and scroll semantics. (See `dom/doc.go`)
    - Key files: `dom/doc.go`, `dom/interfaces.go`, `dom/api.go`; implementation in `internal/dom/` (see `internal/dom/doc.go`)

- **internal/text** — Path: `internal/text/`
    - Description: Unicode-aware gap buffer for editing text. (See `internal/text/doc.go`)
    - Key file: `internal/text/buffer.go`

- **internal/tui/text** — Path: `internal/tui/text/`
    - Description: Grapheme segmentation, shaping, cell widths, and line-break classification. (See `internal/tui/text/doc.go`)
    - Key files: `internal/layout/shaper.go`, `internal/tui/metrics.go`, `internal/tui/text/shaper.go`, `internal/tui/text/shape.go`

- **extras/kitex** — Host abstraction and per-root scheduling: `extras/kitex/host.go`, `extras/kitex/root.go`, `extras/kitex/reconciler.go`.

- **style** — Style values and interpolation: `style/style.go`, `style/interpolate.go`.

- **extras/trail** — Path: `extras/trail/`
    - Description: Ink-inspired inline CLI framework for Kite; supports dynamic height rendering and permanent scrollback insertion via `<Static>`. (See `extras/trail/doc.go`)
    - Key files: `extras/trail/doc.go`, `trail.go`, `components.go`, `hooks.go`
    - Inline positioning: the UV renderer uses a relative origin immediately after Static output, not sticky-bottom anchoring. Live growth scrolls naturally; shrink erases trailing rows without moving the origin downward.

- **extras/clipboard** — Path: `extras/clipboard/`
    - Description: Optional OS-native `terminal.Clipboard` implementation supporting multi-MIME `ListFormats`, `Read`, and `Write` on macOS, Linux, and Windows. (See `extras/clipboard/doc.go`)
    - Key files: `extras/clipboard/doc.go`, `clipboard.go`, `clipboard_darwin.go`, `clipboard_linux.go`, `clipboard_windows.go`, `clipboard_other.go`


### Docs and Project Files

- `docs/`: canonical Markdown guides, design docs, ADRs, and roadmap.
- `website/`: Astro Starlight, interactive MDX, and WASM demos. Run `cd website && npm install && npm run dev`; use `npm run build` and `npm run test:wasm` there to verify changes.
- `logs/`: runtime logs and request dumps (not source code).
- `README.md`, `WORKSPACE.md`, `go.mod`, `go.sum`: project-level metadata and module configuration.

---
