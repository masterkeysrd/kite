# AI Agent Rules & Context for Kite (v2)

This document provides guidelines and architectural context for AI assistants and coding agents operating within the Kite repository.

## 🧠 System Context

*   **Project Purpose:** A web-like Terminal UI framework that uses a DOM, Flexbox layout, and standard event propagation to render rich TUIs.
*   **Tech Stack:** Go 1.26.1.
*   **Key Dependencies:** Charmbracelet ecosystem (`github.com/charmbracelet/ultraviolet`, `github.com/charmbracelet/colorprofile`), and `github.com/rivo/uniseg` for text shaping.
*   **Database/Storage:** None. The project operates purely in-memory.

## 🏛 Architectural Rules

1.  **Strict Package Isolation:**
    *   `kitex/` implements components, hooks and host reconciliation. `core/` contains port-neutral contracts. Neither imports ports. `wind`, `kites`, `flight`, `form`, `platform/clipboard`, `platform/open`, and `x/stage` never import `term` or `desktop`, including in tests; port integration suites belong in `tests/` or the port itself. `desktop/element` never imports `internal/layout`, `internal/render`, or `internal/gpu`.
    *   The `/dom` package models the logical tree only. It **must not** contain layout algorithms, computed styles, or drawing logic. Interactivity state (`Focusable()`, `Disabled()`) belongs strictly to the DOM.
    *   The `/style` package owns the TUI styling trait and computed-style lookup. Core DOM and event contracts must not import it.
    *   State bridging happens via `/render` objects. DOM nodes point to a `render.Object`, but they do not own the rendering lifecycle; they only carry structural synchronization flags (`NeedsSync`, `ChildNeedsSync`).
2.  **Synchronize Phase (Pre-Layout):**
    *   The engine performs an explicit Sync Phase at the start of every frame.
    *   It walks the logical DOM tree and projects it into the render tree.
    *   Structural changes (insertions/removals) in the DOM trigger synchronization flags that propagate to the document root.
    *   The engine creates/removes `render.Box` or `render.Text` objects on the fly during this phase. There is no `render.Block` or `render.Flex`—the engine uses a unified `render.Box` which delegates to the appropriate algorithm at layout time based on `ComputedStyle.Display`.
    *   **Custom Render Objects:** The engine supports `render.CustomObjectProvider` for custom render objects. Built-in `term/element/` code never imports `internal/render` or `internal/layout`: the engine creates `render.Overlay` from `dom.AnchoredOverlay` and resolves anchor bounds.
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
    *   **Engine phases use `internaldom.LayoutChildren(n)`** (not `n.ChildNodes()`) to walk the union of public children and UA root's children. This iterator is the single authoritative walker for Sync, Style, Layout, and Paint; it must never be used in author-facing code.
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
    *   `term.Window.RequestAnimationFrame` schedules cancellable one-shot callbacks. The engine snapshots the queue per frame and supplies one host timestamp to the entire batch.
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
| **Desktop showcase styles, widget trees and interaction smoke tests** | `examples/desktop/counter/main.go`, `examples/desktop/form_demo/main.go`, `examples/desktop/dashboard/main.go` and their `main_test.go` files; `examples/desktop/internal/preview/preview.go` handles live windows and headless output. |
| **Desktop platform service examples and headless interaction tests** | `examples/desktop/clipboard/{doc,main,main_test}.go`, `examples/desktop/open/{doc,main,main_test}.go` |
| **Darwin native bindings and ABI** | `internal/darwin/{foundation,mtl,appkit}/msgsend_darwin.go` (typed Objective-C dispatch); `internal/darwin/foundation/{foundation,geometry}_darwin.go` and `foundation_darwin_test.go`; `internal/darwin/mtl/{device,pipeline,resource,command,layer,types,selectors}_darwin.go`; `internal/darwin/appkit/{appkit,window,event,menu_cursor,selectors}_darwin.go` |
| **Desktop window runner and Metal pixel coverage** | `desktop/run.go`, `desktop/driver_darwin.go`, `desktop/driver_other.go`, `internal/desktop/platform/platform.go`, `internal/desktop/platform/cocoa/window_darwin.go`, `internal/gpu/metal/metal_darwin.go`, `internal/gpu/metal/shaders.metal`, `internal/gpu/metal/shaders_test.go`, `tests/integration/desktop/metal_darwin_test.go` |
| **Desktop integration, widget unit tests and steady-state frame benchmark** | `tests/integration/desktop/desktop_integration_test.go`, `tests/integration/desktop/widgets_test.go`, `desktop/element/widgets_test.go`, `desktop/engine_bench_test.go` |
| **Browser desktop window, input and frame loop** | `desktop/driver_js.go`, `internal/desktop/platform/open_js.go`, `internal/desktop/platform/web/{window_js,input_js,events}.go`, `window_js_test.go`, `events_test.go` |
| **WebGL2 renderer, shaders and batch layout** | `internal/gpu/webgl/{webgl_js,handles_js,batch,shaders}.go`, `shaders.vert`, `shaders.frag`, `webgl_js_test.go`, `batch_test.go` |
| **GPU scenes, atlas and driver** | `internal/gpu/scene.go`, `internal/gpu/atlas.go`, `internal/gpu/driver.go`, `internal/gpu/gputest/recorder.go` |
| **Desktop facade and Kitex tags** | `desktop/desktop.go`, `desktop/fonts.go`, `desktop/host.go`, `desktop/elements.go`, `desktop/tags.go` |
| **Imperative desktop widgets** | `desktop/element/element.go`, `desktop/element/containers.go`, `desktop/element/text_input.go`, `desktop/element/image.go`, `desktop/element/button.go`, `desktop/element/overlay.go`, `desktop/element/animate.go` |
| **Desktop style values** | `desktop/style/style.go`, `desktop/style/computed.go`, `desktop/style/decoration.go` |
| **Headless desktop testing** | `desktop/desktoptest/doc.go`, `desktop/desktoptest/environment.go`, `desktop/desktoptest/assertions.go`, `desktop/desktoptest/svg.go`, `desktop/desktoptest/svg_test.go` |
| **Keyboard notation and DOM checks shared by desktoptest and termtest** | `internal/testutil/keys.go`, `internal/testutil/keys_test.go`, `internal/testutil/dom.go`, `internal/testutil/dom_test.go` |
| **Native desktop font discovery and fallback** | `internal/desktop/text/fonts.go`, `internal/desktop/text/system_{darwin,windows,other}.go`, `internal/darwin/appkit/fonts_darwin.go`, `internal/xdg/xdg_linux.go`, `internal/win32/fonts_windows.go` |
| **Desktop scrollbar painting and travel** | `internal/desktop/paint/painter.go`, `desktop/scrollbar_test.go` |
| **Desktop frame pipeline and typography** | `internal/desktop/engine/engine.go`, `internal/desktop/engine/input.go`, `internal/desktop/engine/inspector.go`, `internal/desktop/paint/painter.go`, `internal/desktop/vdom/host.go`, `internal/desktop/vdom/elements.go`, `internal/desktop/vdom/listeners.go`, `internal/desktop/text/shaper.go`, `internal/desktop/style_spec.go` |
| **`term` facade, engine aliases, and constructor options** | `term/kite.go`, `term/doc.go`, `term/kite_test.go`, `tests/integration/term/kite_test.go` |
| **Runnable GoDoc examples** | `term/example_test.go`, `term/style/example_test.go`, `term/element/example_test.go`, `term/component_example_test.go`, `term/termtest/example_test.go`, `core/promise/example_test.go` |
| **DOM tree structure, node lifecycle, and event targets** | `internal/dom/node.go`, `internal/dom/node_test.go`, `internal/dom/element.go`, `core/dom/interfaces.go` |
| **Element IDs and bounding rectangles** | `internal/dom/element.go`, `internal/dom/element_test.go` |
| **DOM document, factory methods, clipboard handling, and typed host access** | `internal/dom/document.go`, `internal/dom/document_test.go`, `core/dom/api.go`, `core/dom/interfaces.go`, `internal/term/terminal/terminal.go` |
| **Document attach/detach callbacks and ID registry** | `internal/dom/document.go`, `internal/dom/document_test.go` |
| **UA shadow subtree primitives** | `internal/dom/ua.go`, `internal/dom/ua_test.go` (ADR-009) |
| **Element scroll state (Scroll/ScrollTo/ScrollBy)** | `internal/dom/scroll_controller.go` (ADR-012) |
| **`outer` back-pointer / identity (ADR-0036)** | `internal/dom/outer.go` |
| **Style Optional[T] wrapper** | `term/style/optional.go` |
| **Preferred color scheme detection, media queries & repaint regression** | `term/backend/uv/caps.go`, `term/backend/wasm/services_js.go`, `term/backend/wasm/color_scheme_js_test.go`, `term/style/style.go`, `tests/regressions/color_scheme_test.go` |
| **TUI styled-element trait, computed-style lookup, property declarations & pseudo-states** | `term/style/style.go`, `term/style/color.go` |
| **Computed style (post-resolver values)** | `term/style/computed.go` |
| **Style cascade & resolver** | `internal/styler/resolver.go`, `internal/styler/resolver_test.go`, `internal/styler/cascade.go`, `internal/term/style_spec.go` (ADR-010, ADR-035) |
| **TUI cascade, cursor inheritance, media rules and scrollbar defaults** | `internal/term/style_spec.go`, `internal/term/style_spec_test.go` |
| **Stylesheet validation and style merging** | `term/style/sheet.go`, `term/style/sheet_test.go`, `term/style/style.go`, `term/style/style_test.go` |
| **Border fluent API & metadata** | `term/style/border.go` |
| **Grid style properties and aliases** | `term/style/grid.go` |
| **Subprocess suspension and TTY hand-off** | `internal/term/engine/terminal.go`, `internal/term/engine/exec_test.go`, `term/backend/uv/backend.go`, `term/backend/uv/console.go`, `term/backend/uv/console_unix.go`, `term/backend/uv/console_windows.go`, `term/backend/uv/console_other.go` |
| **Terminal host context, frame requests, and clipboard configuration** | `internal/term/terminal/terminal.go`, `internal/term/engine/terminal.go`, `internal/term/engine/engine.go` |
| **Render object interfaces & dirty flags** | `internal/render/object.go`, `internal/render/dirty.go` |
| **Render box / text nodes** | `internal/render/box.go`, `internal/render/text.go` |
| **Scale-aware DOM geometry and hit testing** | `internal/engine/view.go`, `internal/engine/view_test.go`, `internal/term/engine/view.go` |
| **Render view (root container)** | `internal/render/view.go` |
| **Custom render object hook** | `internal/render/object.go` (CustomObjectProvider) |
| **Shared geometry and scalar operations** | `core/geom/geometry.go`, `core/geom/geometry_test.go` |
| **Port-agnostic layout style and TUI projection** | `internal/layout/style.go`, `internal/term/style.go`, `internal/term/style_test.go`, `internal/render/view.go` |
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
| **Paint engine & overflow clipping** | `internal/term/paint/engine.go` (ADR-011) |
| **Paint framebuffer & surface** | `internal/term/paint/framebuffer.go`, `internal/term/paint/types.go` |
| **Border intersection resolver** | `internal/term/paint/engine.go` (`ResolveBorders`) |
| **Logical events, key matching, terminal protocol notifications, and OSC 52 targets** | `core/event/events.go`, `core/event/events_test.go`, `term/terminal.go`, `internal/term/terminal/terminal.go`, `term/backend/protocol.go`, `term/backend/event.go` |
| **Public event dispatcher, listener target & propagation tests** | `core/event/dispatcher.go`, `core/event/target.go`, `core/event/dispatcher_test.go` |
| **Host input normalization and semantic event synthesis** | `internal/term/engine/input.go`, `internal/event/input.go`, `internal/event/synthesizer.go`, `internal/event/synthesizer_test.go` |
| **Focus manager & tab navigation** | `internal/focus/focus.go` |
| **Spatial (arrow-key) navigation** | `internal/focus/spatial/spatial.go` |
| **Imperative per-frame cursor API** | `internal/term/terminal/terminal.go`, `internal/term/engine/terminal.go` |
| **Cursor from IFC fragment** | `internal/term/cursor/from_text_fragment.go` |
| **TextHitTester contract, proportional and cell hit testing** | `internal/layout/shaper.go`, `internal/term/cursor/from_text_fragment.go`, `internal/term/cursor/offset_at_point.go`, `internal/term/cursor/offset_at_point_test.go`, `internal/term/engine/view.go`, `internal/term/engine/cursor.go` |
| **Editor buffer (text model)** | `internal/text/buffer.go` |
| **Document overlay registry and z-index ordering** | `internal/dom/document.go`, `internal/dom/document_test.go` |
| **Overlay configuration, render object, and positioning** | `term/element/overlay.go`, `internal/term/engine/engine.go`, `internal/term/engine/view.go`, `internal/render/overlay.go`, `internal/layout/overlay.go` (ADR-008) |
| **Modal Dialogs** | `term/element/dialog.go` |
| **Structured TUI-safe logging & `KITE_LOG_FILE` env init** | `core/log/logger.go` |
| **Shared example logging, exit bindings & shortcut bars** | `examples/term/demoutil/demoutil.go` |
| **Frame loop and delegated frame runners** | `internal/engine/frameloop/doc.go`, `internal/engine/frameloop/loop.go`, `internal/engine/frameloop/loop_test.go`, `internal/term/engine/engine.go` |
| **Layout frame runner and TUI presenter** | `internal/engine/doc.go`, `internal/engine/pipeline.go`, `internal/engine/sync.go`, `internal/term/engine/pipeline.go`, `internal/term/engine/pipeline_test.go` |
| **Shared frame tracing** | `internal/trace/doc.go`, `internal/trace/trace.go`, `internal/trace/trace_test.go` |
| **Animation scheduling, tweens and element styles** | `internal/term/engine/engine_test.go`, `core/animation/animation.go`, `core/animation/play.go`, `term/style/interpolate.go`, `term/style/interpolate_test.go`, `term/element/animate.go`, `term/element/animate_test.go` |
| **Selection-based cursor resolution and per-frame overrides** | `internal/term/engine/cursor.go` |
| **Clipboard contract** | `core/clipboard/clipboard.go` |
| **Shared scheduler, clocks and timers** | `core/scheduler/scheduler.go`, `internal/engine/scheduler.go`, `internal/engine/clock.go`, `internal/term/engine/scheduler.go` |
| **Promise async primitive (`Promise`, `Spawn`)** | `core/promise/promise.go` |
| **Backend interface & capabilities (`ProgramResume`)** | `term/backend/backend.go` |
| **Browser canvas backend, dirty-cell renderer and input** | `term/backend/wasm/backend_js.go`, `renderer_js.go`, `borders_js.go`, `listeners_js.go`, `services_js.go`; portable `surface.go`, `boxdrawing.go`, `color.go`, `events.go`, `options.go` (all under `term/backend/wasm/`) |
| **UV terminal backend, custom session streams and PTY resize hooks** | `term/backend/uv/backend.go`, `term/backend/uv/console.go`, `term/backend/uv/console_unix.go`, `term/backend/uv/console_other.go`, `term/backend/uv/caps.go` |
| **Mock backend (for tests)** | `term/backend/mock/mock.go` |
| **Form control labels and activation** | `term/element/label.go`, `term/element/label_test.go`, `tests/integration/term/label_test.go` |
| **Element base & fluent API** | `term/element/element.go` |
| **Shared text-control mechanics** | `internal/text/controller.go`, `internal/text/controller_test.go`, `internal/text/view.go`, `term/element/text_control.go` (ADR-013) |
| **`<input>` element** | `term/element/input.go` |
| `<textarea>` element | `term/element/textarea.go` |
| `<select>` element | `term/element/select.go` |
| `<box>` / `<span>` elements | `term/element/box.go`, `term/element/span.go` |
| **`<br>` element** | `term/element/br.go` |
| **List elements (ul/ol/li)** | `term/element/list.go` |
| **Table elements (table/tr/td/…)** | `term/element/table.go` |
| **Text element** | `term/element/text.go` |
| **Text shaping (grapheme clusters)** | `internal/layout/shaper.go`, `internal/term/text/shape.go`, `internal/term/text/shaper.go`, `internal/term/metrics.go` |
| **Key codes, `BaseCode`, & modifiers** | `core/key/key.go`, `core/key/mod.go` |
| **Regression test suite** | `tests/regressions/` |
| **ADR documents** | `docs/adrs/` |
| **DevTools Server, inspector & mini-plugin host** | `devtools/devtools.go`, `devtools/server.go`, `devtools/inspector/data.go`, `internal/term/engine/inspector.go`, `devtools/server_test.go`, `tests/regressions/devtools_test.go` |
| **DevTools browser launch and cancellation** | `devtools/browser.go`, `devtools/browser_unix.go`, `devtools/browser_nonunix.go` |
| **DevTools web inspector UI** | `devtools/ui/src/app.tsx`, `devtools/ui/src/app.css`, `devtools/ui/src/components/` (DOM and fragment trees, selected geometry, profiler), `devtools/ui/tests/browser-regressions.mjs` |
| **Headless test environment, text queries & screen assertions** | `term/termtest/testenv.go`, `term/termtest/queries.go`, `term/termtest/assertions.go`, `term/termtest/screen_assertions.go` |
| **Terminal selection interaction integration tests** | `tests/integration/term/selection_interaction_test.go` |
| **Kitex component test harness (`kitextest.Render`)** | `term/termtest/components.go`, `kitex/kitextest/host.go` |
| **Kitex DevTools mini-plugin (`kitexdt`)** | `kitex/kitexdt/bridge.go`, `kitex/kitexdt/plugin.js`, `kitex/devtools.go` |
| **Kitex root lifecycle (`CreateRoot`, `CreateRootIn`, `Root`)** | `kitex/host.go`, `kitex/root.go`, `term/host.go`, `kitex/reconciler.go`, `kitex/root_test.go`, `tests/integration/term/root_test.go`, `tests/integration/term/reconciler_test.go`, `tests/integration/term/scheduler_lifecycle_test.go` |
| **Kitex subtree panic recovery and retry** | `kitex/error_boundary.go`, `kitex/error_boundary_test.go`, `tests/integration/term/error_boundary_test.go` |
| **VDOM primitive wrappers & API** | `kitex/node.go`, `term/elements.go`, `term/props_gen.go`, `term/props_gen_test.go`, `term/tags.go`, `term/tags_test.go`, `internal/term/genprops/main.go`, `kitex/component.go`, `internal/term/vdom/listeners.go`, `internal/term/vdom/elements.go`, `internal/term/vdom/host.go` |
| **Kitex hooks (UseState, UseStateFunc, StateSetter, UseKey, UseRef, UseMemo, UseEffect, UseEffectCleanup, UseEffectEveryRender, UseEffectEveryRenderCleanup, UseAsyncEffect, UseLayoutEffect, UseLayoutEffectCleanup, UseLayoutEffectEveryRender, UseLayoutEffectEveryRenderCleanup, UseReducer, UseCallback, UseKeyboard, UseTimeout, UseInterval, UseProgramResume)** | `kitex/hooks.go`, `term/hooks.go`, `term/hooks_test.go`, `tests/integration/term/hooks_test.go` |
| **Kitex Context System (CreateContext, UseContext, Provider)** | `kitex/context.go`, `kitex/provider.go` |
| **Kitex automatic memoization & prop equality (`complexity`, `isSafelyComparable`, `deepEqualProps`)** | `kitex/memo.go`, `kitex/component.go` |
| **Controlled forms** | `form/form.go`, `form/form_test.go` |
| **Global state store & subscriber API** | `kites/store.go`, `kites/subscribe.go`, `kites/devtools.go` |
| **Kites global state integration hooks & context** | `kites/hooks.go`, `kites/context.go` |
| **Kites DevTools mini-plugin (`kitesdt`)** | `kites/kitesdt/bridge.go`, `kites/kitesdt/plugin.js` |
| **Stack Navigation component & interfaces** | `flight/flight.go`, `flight/stack.go` |
| **Navigation context & hooks** | `flight/hooks.go` |
| **Wind query cache client, lifecycle, predicate invalidation and cancellation (`Where` / `Of`), imperative cache helpers (`GetQueryData`, `SetQueryData`, `UpdateQueryData`), & context** | `wind/client.go`, `wind/devtools.go` |
| **Wind DevTools mini-plugin (`winddt`)** | `wind/winddt/bridge.go`, `wind/winddt/plugin.js`, `internal/inspectortest/` |
| **Wind optional value wrapper (`Optional[T]`)** | `wind/optional.go` |
| **Wind query hook and prefetch (`Use`, `PrefetchQuery`), placeholder results (`KeepPreviousData`, `IsPlaceholderData`), polling (`RefetchInterval`), and backoff (`Retry`, `RetryDelay`)** | `wind/query.go` |
| **Wind stream hook & config (`UseStream`, `Stream`, `Latest`, `RefetchMode`)** | `wind/stream.go` |
| **Wind mutation hook and optimistic lifecycle (`UseMutation`, `OnMutate`, `OnSettled`)** | `wind/mutation.go` |
| **Inline mode & scrollback insertion (`InsertAbove`, `SetInline`)** | `internal/term/engine/engine.go`, `internal/term/engine/pipeline.go`, `internal/render/view.go`, `term/backend/backend.go`, `term/backend/uv/backend.go` |
| **Trail inline CLI runtime & `<Static>` component** | `trail/trail.go`, `trail/components.go`, `trail/hooks.go` |
| **Documentation landing page and live WASM previews** | `website/src/content/docs/index.mdx`, `website/src/components/HomeShowcase.astro`, `website/src/components/KiteDemo.tsx`, `website/src/lib/wasmLoader.ts`, `website/src/styles/custom.css`, `website/wasm/demos/`, `website/wasm/demo/registry.go`, `website/scripts/build-wasm.mjs`, `website/scripts/test-wasm.mjs` |
| **Docs header, section tabs and scoped sidebar** | `website/src/components/Header.astro`, `website/src/components/Sidebar.astro`, `website/src/components/SectionTabs.astro`, `website/src/lib/sections.ts`, `website/src/routeMiddleware.ts` |
| **Astro Starlight site and user guides** | `website/astro.config.mjs`, `website/src/content.config.ts`, `website/tsconfig.json`, `website/package.json`, `website/go.mod`, `docs/`, `website/src/content/docs/` |
| **Opening URLs and files; revealing items** | `platform/open/open.go`, `platform/open/open_{darwin,windows,linux,js,other}.go`, `platform/open/open_test.go`, `platform/open/open_js_test.go` |
| **Windows shell and clipboard bindings** | `internal/win32/shell_windows.go`, `internal/win32/clipboard_windows.go`, `internal/win32/format.go` |
| **Linux desktop dispatch and file URIs** | `internal/xdg/xdg_linux.go`, `internal/xdg/uri.go` |
| **Native and browser multi-MIME clipboard** | `platform/clipboard/clipboard.go`, `platform/clipboard/clipboard_js.go`, `platform/clipboard/clipboard_js_test.go` |
| **Story registry, controls and terminal viewer** | `x/stage/registry.go`, `x/stage/context.go`, `x/stage/term/ui.go`, `x/stage/term/stage.go` |
| **Host-only rendering and integration coverage** | `kitex/kitextest/host.go`, `kitex/host_test.go`, `kitex/kitex_test.go`, `flight/stack_test.go` |
| **Terminal element and props integration tests** | `tests/integration/term/elements_integration_test.go`, `tests/integration/term/props_integration_test.go`, `tests/integration/term/form_test.go` |
| **Full TUI frame allocation benchmark** | `term/engine_bench_test.go` |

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
2.  **Mocking:** Use the `term/backend/mock` package for testing the Render and Paint pipelines without requiring a physical TTY or terminal emulator.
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

- **`internal/gpu`** — GPU scenes, atlas and driver.
- **`desktop`** — Desktop facade and Kitex tags; `desktop/run.go` owns native window and engine lifetimes.
- **`internal/desktop/platform`** — Native window contract and OS selection; `internal/desktop/platform/cocoa` implements the macOS event loop.
- **`internal/darwin/foundation`** — Objective-C object lifetimes, strings, dates, errors, and native geometry.
- **`internal/darwin/mtl`** — Typed Metal devices, resources, command encoding, and presentation layers.
- **`internal/darwin/appkit`** — Typed native windows, views, menus, cursors, and events for Cocoa.
- **`internal/gpu/webgl`** — WebGL2 instanced scene rendering and atlas uploads for WASM.
- **`internal/desktop/platform/web`** — Browser canvas ownership, DPI, input, and animation-frame scheduling.
- **`internal/gpu/metal`** — Metal layer and offscreen rendering, atlas uploads, and RGBA readback.
- **`desktop/element`** — Imperative desktop widgets.
- **`desktop/style`** — Desktop style values.
- **`desktop/desktoptest`** — Headless desktop testing.
- **`internal/desktop`** — Desktop frame pipeline and typography.
- **`internal/win32`** — Windows clipboard formats, shell dispatch, and Explorer selection.
- **`internal/xdg`** — Linux desktop opener, file manager selection, and file URI encoding.
- **`platform/open`** — Port-independent URL, path, and file manager operations; `open_js.go` opens URLs only.

`kitex`, `core`, `wind`, `kites`, `flight`, and `form` are port-neutral. `platform/clipboard` supplies native clipboard access; `trail` builds on `term` for inline CLIs. Only experimental Stage packages live under `x/`. `term` owns the runtime facade, typed props, tags, and terminal hooks. `internal/term/engine` runs frames; `internal/term/vdom` adapts Kitex to the DOM. `x/stage/term` is the terminal viewer for the port-neutral story registry. `devtools` exposes the inspector protocol; `internal` contains shared engine implementation.

- **animation** — Path: `core/animation/`
    - Description: Imperative property interpolation, easing functions, and tweening utilities. (See `core/animation/doc.go`)
    - Key files: `core/animation/doc.go`, `animation.go`, tests

- **backend** — Path: `term/backend/`
    - Description: Defines the `Backend` interface and frame lifecycle hooks; supplies `Surface` for paint engine. (See `term/backend/doc.go`)
    - Key files: `term/backend/doc.go`, `backend.go`, `mock/`, `uv/`, `wasm/` (HTML canvas backend with a portable cell grid and input translators)

- **cursor** — Path: `internal/term/cursor/`
    - Description: Text fragment geometry helpers (`FromTextFragment`) for translating byte offsets to cell coordinates. (See `internal/term/cursor/doc.go`)
    - Key files: `internal/term/cursor/doc.go`, `offset_at_point.go`, `from_text_fragment.go`, tests

- **dom** — Path: `core/dom/`
    - Description: Logical DOM node tree, lifecycle, adoption, UA shadow subtree, and scroll semantics. (See `core/dom/doc.go`)
    - Key files: `core/dom/doc.go`, `core/dom/interfaces.go`, `core/dom/api.go`; implementation in `internal/dom/` (see `internal/dom/doc.go`)

- **core/clipboard** — Asynchronous text and MIME clipboard access: `core/clipboard/clipboard.go`.
- **core/scheduler** — Background workers and main-thread task queues: `core/scheduler/scheduler.go`.

- **internal/text** — Path: `internal/text/`
    - Description: Unicode-aware editing, selection, clipboard events and caret scrolling. (See `internal/text/doc.go`)
    - Key files: `internal/text/buffer.go`, `internal/text/controller.go`, `internal/text/view.go`

- **internal/term/text** — Path: `internal/term/text/`
    - Description: Grapheme segmentation, shaping, cell widths, and line-break classification. (See `internal/term/text/doc.go`)
    - Key files: `internal/layout/shaper.go`, `internal/term/metrics.go`, `internal/term/text/shaper.go`, `internal/term/text/shape.go`

- **kitex** — Host abstraction and per-root scheduling: `kitex/host.go`, `kitex/root.go`, `kitex/reconciler.go`.

- **style** — Style values and interpolation: `term/style/style.go`, `term/style/interpolate.go`.

- **trail** — Path: `trail/`
    - Description: Ink-inspired inline CLI framework for Kite; supports dynamic height rendering and permanent scrollback insertion via `<Static>`. (See `trail/doc.go`)
    - Key files: `trail/doc.go`, `trail.go`, `components.go`, `hooks.go`
    - Inline positioning: the UV renderer uses a relative origin immediately after Static output, not sticky-bottom anchoring. Live growth scrolls naturally; shrink erases trailing rows without moving the origin downward.

- **platform/clipboard** — Path: `platform/clipboard/`
    - Description: Optional OS-native `core/clipboard.Clipboard` implementation supporting multi-MIME `ListFormats`, `Read`, and `Write` on macOS, Linux, Windows, and browsers with the Async Clipboard API. (See `platform/clipboard/doc.go`)
    - Key files: `platform/clipboard/doc.go`, `clipboard.go`, `clipboard_darwin.go`, `clipboard_linux.go`, `clipboard_windows.go`, `clipboard_js.go`, `clipboard_other.go`


### Docs and Project Files

- `docs/`: canonical Markdown guides, design docs, ADRs, and roadmap.
- `website/`: Astro Starlight, interactive MDX, and WASM demos. Run `cd website && npm install && npm run dev`; use `npm run build` and `npm run test:wasm` there to verify changes.
- `logs/`: runtime logs and request dumps (not source code).
- `README.md`, `WORKSPACE.md`, `go.mod`, `go.sum`: project-level metadata and module configuration.

---
