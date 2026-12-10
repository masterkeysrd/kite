# AI Agent Rules & Context for Kite (v2)

This document provides guidelines and architectural context for AI assistants and coding agents operating within the Kite repository.

## 🧠 System Context

*   **Project Purpose:** A web-like UI framework that uses a DOM, Flexbox layout, and standard event propagation. It ships a terminal port (`term`) and a GFX port (`gfx`); web view and native ports are planned. Documentation must stay port-neutral for shared packages and name the port wherever behavior is port-specific (see `docs/platforms/index.md`).
*   **Tech Stack:** Go 1.26.1.
*   **Key Dependencies:** Charmbracelet ecosystem (`github.com/charmbracelet/ultraviolet`, `github.com/charmbracelet/colorprofile`), and `github.com/rivo/uniseg` for text shaping.
*   **Database/Storage:** None. The project operates purely in-memory.

## 🏛 Architectural Rules

1.  **Layered Architecture:**
    *   **Shared layers never import any port:** `core/*`, `kitex`, `platform/*`, and ecosystem packages (`kites`, `wind`, `flight`, `form`, `x/stage`) depend only on `core/*` and `kitex` — never on `term`, `gfx`, or any future port (`web`, `native`), including in tests; port integration suites live in `tests/` or the port itself.
    *   **Ports are independent siblings:** Each port (`term`, `gfx`, future `web`/`native`) implements `core/*` and `kitex` host contracts independently without importing another port; ports never import `platform/tray` (they depend on `core/menu` and `core/tray` and share native event loops via `internal/`).
    *   **Public widgets stay above engine internals:** `<port>/element` and `<port>/style` never import `internal/layout`, `internal/render`, or a port's paint/GPU/driver layer.
    *   **Pure DOM & Style contracts:** `core/dom` models the logical tree and interactivity (`Focusable()`, `Disabled()`) only — never layout, computed styles, or drawing. State bridging happens via `/render` objects; DOM nodes only carry structural sync flags (`NeedsSync`, `ChildNeedsSync`).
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
    *   Sparse `style.Style` declarations distinguish explicitly unset fields from explicit zero/false/nil values via per-feature inline bitmask groups (`box`, `flex`, `visual`, plus `text` on GFX) and copy-on-write cold pointer groups (`*gridStyle`, `*effectsStyle`, `*Scrollbar`, `*pseudoStyles` / `*Border`, `*Cursor`), while exposing `Optional[T]` on `*Opt()` getters. Keep `gfx/style.Style <= 280 B` and `term/style.Style <= 368 B` (`TestHotStructSizeBudgets`).
    *   The bridge to the rendering layer is `style.Computed`, which contains raw values (no optionals) after the resolver applies inheritance.
    *   The `style.Resolver` applies four cascade layers in order (weakest → strongest): inherited values, element-type defaults (`DefaultStyle()`), author styles (`RawStyle()`), UA-intrinsic styles (`IntrinsicStyle()`). See ADR-010.
    *   **Pseudo-states & DevTools `:hov` forcing:** Both `term/style` and `gfx/style` support `PseudoState` (`uint16`) covering `:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:checked`, `:indeterminate`, and `:disabled` (plus `::selection`), serialize declared pseudo-rules under `"Pseudo"` in `Style.MarshalJSON()`, and resolve pseudo-rules on both `DefaultStyle()` and `RawStyle()`. Both `term.Engine` and `gfx.Engine` implement `inspector.PseudoTarget` for live DevTools `:hov` forcing via `POST /debug/pseudo`, automatically cleared when the last SSE client disconnects.
    *   **DevTools Pick & Highlight:** `devtools/inspector` splits optional visual-debug capabilities into `HighlightTarget` (single-element highlight + `NodeByKey`, implemented by both `term.Engine` and `gfx.Engine`) and `GridTarget` (alignment grid, implemented by `gfx.Engine`), with `OverlayTarget` composing both. `term.Engine` also implements `MouseModeTarget` so Picker mode (`Ctrl+Shift+C` / `Alt+P` or `POST /debug/picker`) temporarily enables `MouseModeTrack` for hover-to-highlight and restores the prior mouse mode on exit or SSE disconnect.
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
    *   All mutable state for the two passes lives in `TableFragmentBuilder` (`table_builder.go`), which handles section grouping, the `tableGrid` (including per-junction `Unit` border-overlap tracking), column min/max sizing, `DistributeSpan`, `ResolveWidths`, `AdjustRowOffset`, and `computeCellHorizontalGeometry`.
    *   Cells act as independent block formatting contexts constrained by the rigid widths dictated by the parent table.
    *   Table routing is strictly driven by `style.DisplayTable`, `style.DisplayTableRow`, and `style.DisplayTableCell`. No specialized render nodes exist.
    *   **Port-Agnostic Border Collapse (`BorderCollapse`)** — Controlled by the inherited CSS `BorderCollapse` style property (`BorderSeparate` default = 0 everywhere, `BorderCollapse` = 1 opt-in) rather than `LayoutMetrics`. When `BorderCollapse` is active:
        *   Touching borders collapse by `min(widthA, widthB)` in layout `Unit`s (`ColJunctionOverlap []Unit`, `LeftEdgeOverlap Unit`, `RightEdgeOverlap Unit`, `AdjustRowOffset`, and `interRowShifts`).
        *   Cells are placed at `(X=0, Y=0)` within the row (`tableRowInsets` omits row borders when collapsed), and `computeCellHorizontalGeometry` subtracts internal `ColJunctionOverlap[j]`s for `ColSpan > 1` cells.
        *   The table width and distributable column budget subtract/add only *actual* overlapping junctions (`ColJunctionOverlap`, `LeftEdgeOverlap`, `RightEdgeOverlap`), never unconditionally, and `sectionInsetX` / `childAvailWidthBase` adjust for `LeftEdgeOverlap` / `RightEdgeOverlap`.
        *   CSS conflict resolution (wider border wins -> higher `BorderPrecedence` wins -> cell beats table/row -> top/left cell wins ties) populates `Fragment.SuppressedBorders` (`EdgeMask`). Both GFX and Term painters suppress losing edges (and inset drawn quad/fill bounds on suppressed cell sides) so seams never double-blend or get overwritten by a losing cell's background, while preserving Term's `resolveBorders` junction merging.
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

## 📋 Task Workflow

At the **end** of every task the agent must:

1. **Keep `README.md` consistent** with any user-visible API or package changes.
2. **Keep `AGENTS.md` consistent** with any architectural or coding convention changes.
3. **Keep `docs/platforms/index.md` accurate** when a port gains or loses a feature, or when a new port is added.
4. **Keep `docs/*` accurate** when a new package is added, or when a package's responsibilities change.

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

- **`internal/blend`** — Port-neutral CSS Compositing Level 1 separable blend modes (12 modes) and CSS Filter Effects Level 1 4×5 RGBA color-matrix math shared by `term` and `gfx`.
- **`internal/gpu`** — GPU scenes, glyph/image `Atlas`, and split `Driver` (`UploadAtlas`, `Close`) vs. `Surface` (`Resize`, `Render`, `Close`) contracts.
- **`internal/gpu/batch`** — Shared GPU scene batcher (`Batcher`, 176-byte `Instance`, `ViewportUniform`, `DrawBatch`, `RenderStep`, bounds-scoped backdrop-filter & mix-blend-mode passes, `FloatTail` encoding for WebGL2 `RGBA32F`) used by Metal, Vulkan, Direct3D 11, and WebGL2.
- **`gfx`** — GFX facade and Kitex tags. Configuration is plain structs whose zero value is the default (no `With*` options): `gfx/config.go` defines `AppConfig`, `WindowConfig`, `PanelConfig` and `TrayConfig` (the shared appearance fields `Width`/`Height`/`ClearColor`/`Backdrop`/`ColorSchemePreference`/`Transparent`/`MacOS`/`Windows`/`Linux` have identical names and types in windows and panels, enforced by `config_test.go`; windows are visible unless `Hidden`, panels hidden unless `StartVisible`; `ClearColor` zero means "use the theme"; opacity is live state via `SetOpacity`) and converts both roles to one internal `surfaceSpec`; `gfx/os_config.go` defines the per-OS `MacOSWindowConfig`/`WindowsWindowConfig`/`LinuxWindowConfig` structs. `gfx/app.go` owns `App` — the only way to run: `NewApp(cfg) (*App, error)` validates settings immediately, `AddWindow`/`AddPanel`/`AddTray` take one config, and `App.Run` drives the platform loop; `gfx/run.go` adds the thin shortcuts `Run(ctx, WindowConfig, mount)` and `RunTray(ctx, TrayConfig, PanelConfig, mount)`. `NewAppOnBackend` (typed on `host.Backend`) is the single seam through which `gfxtest` injects a fake platform. `gfx/titlebar.go` provides the ready-made `gfx.TitleBar` headerbar and hamburger `gfx.MenuButton`, `gfx/hooks_menu_tray.go`, `gfx/window_controls.go`, `gfx/opacity.go`, and `gfx/menu_overlay.go` provide reactive hooks (`UseAppMenu`, `UseAppMenuHosted`, `UseTray*`, `UseVisible`, `UseWindowControls`, `UseWindowOpacity`, with structural diffing and live callback indirection) and OS-styled `gfx.MenuBar` / `BackdropPanel` floating popups (`ContextMenuPreference`: `ContextMenuAuto`/`Native`/`Custom`; `SetOpacity`/`Opacity` apply natively where supported and fall back to client-side scene alpha otherwise), `gfx/driver_darwin.go` selects Metal by default or Vulkan via `AppConfig.Renderer.Driver`/`KITE_GFX_DRIVER=vulkan`, `gfx/driver_linux.go` wires Wayland and X11 surfaces to Vulkan, `gfx/driver_windows.go` wires Win32 `HWND` surfaces to Direct3D 11, and `App.Run(ctx)` drives the native loop (`Engine.Run` only drives `gfx/offscreen` engines).
- **`internal/gfx/platform`** — Native window and multi-surface `App` contracts (`Window`, `App`, optional `IMETarget`, `AppMenuTarget`, `ContextMenuTarget`, `WindowMenuTarget`, `PanelTarget`, `ChildPopupTarget`, `FrameSyncTarget`, `ThemeTarget`, `BackdropTarget`), the `Caps` bit set with `CapsOf(Window)` and optional `CapsReporter` (`caps.go`; computed once per bound window, exposed as `Engine.Caps()`, and used instead of pure-detection type assertions), and behaviour-level `Traits` (`traits.go`); `platform.Environment` is the once-captured snapshot of every `KITE_*` and OS-detection env var; `internal/gfx/platform/host` also accepts an injected `host.Backend` (in-process `platform.App`, optional `gpu.Driver` and surface factory) that it selects like a native backend, which is how `gfxtest` runs apps on a fake platform; it is the only place that reads the process environment (`host.Open(cfg)` / `host.New(State)` build a `Host` holding Environment, Traits, Caps and resolved app settings with precedence explicit field > env var > auto and per-value sources; `h.Resolve(SurfaceSpec)` is the pure per-surface resolver returning fallback warnings; `env_guard_test.go` enforces the rule); backend selection (`backend_select.go` / `host_linux.go` auto-detect Wayland with X11 fallback or `KITE_GFX_BACKEND`, `host_windows.go` opens Win32) and `DefaultTraits` (declared beside each opener in `host_darwin.go`, `host_linux.go`, `host_windows.go`, `host_js.go`, `host_other.go`, over the untagged `traits.go` logic) live in `internal/gfx/platform/host`, and shared code must not branch on `runtime.GOOS` — it reads resolved `Traits` instead; `internal/gfx/platform/cocoa` implements macOS (`NSTextInputClient` IME, `NSMenu`, `NSStatusItem` tray, floating panels, shared `NSApplication` loop), `internal/gfx/platform/wayland` implements Linux Wayland (`xdg-shell` v3 popups, `zwlr_layer_shell_v1` panels, `zwp_text_input_v3` IME, `org_kde_kwin_appmenu` global menu bar, 3-tier decorations, fractional HiDPI, XDG portal color-scheme, SNI trays), `internal/gfx/platform/x11` implements Linux X11/Xlib (panels, KDE AppMenu, SNI trays, XDG portal color-scheme), and `internal/gfx/platform/win32` implements Windows (`HWND`, Per-Monitor DPI v2, `IMM32` IME, DWM dark titlebar, `BackdropWindow`/`BackdropPanel` Mica & Acrylic, floating panels, `CGO_ENABLED=0` via `syscall`; Win32 `HMENU` is scoped strictly to `platform/tray`).
- **`internal/linux/dbus`** — Pure-Go (`CGO_ENABLED=0`, zero external deps) Linux D-Bus wire codec, SASL `EXTERNAL` session bus transport, and multiplexed request/reply + signal `Conn`.
- **`internal/linux/dbusmenu`** — `com.canonical.dbusmenu` server, monochrome template icon tinting, and KDE `AppMenu` (`org_kde_kwin_appmenu` on Wayland, `_KDE_NET_WM_APPMENU_*` / `com.canonical.AppMenu.Registrar` on X11).
- **`internal/linux/sni`** — `org.kde.StatusNotifierItem` Linux system tray (`core/tray.Tray` implementation composing `internal/linux/dbus` and `internal/linux/dbusmenu`).
- **`internal/linux/xkb`** — XKB keysym translation (`keysym.go`) and pure-Go `libxkbcommon.so.0` bindings (`xkb_linux.go`) shared by Wayland and X11.
- **`internal/linux/freetype`** — Pure-Go (`CGO_ENABLED=0`, `purego`) `libfreetype.so.6` native glyph rasterizer (`FT_LOAD_TARGET_LIGHT`, variable `wght`/`opsz` axes, color `BGRA`->`RGBA8`) with graceful fallback if unavailable.
- **`internal/linux/wake`** — Coalescing wake batch (`batch.go`) and Linux `eventfd`/`ppoll` loop waker (`waker_linux.go`).
- **`internal/darwin/foundation`** — Objective-C object lifetimes, strings, dates, errors, and native geometry.
- **`internal/darwin/mtl`** — Typed Metal devices, resources, command encoding, and presentation layers.
- **`internal/darwin/appkit`** — Typed native windows, views, menus, cursors, and events for Cocoa.
- **`internal/darwin/coretext`** — Pure-Go (`CGO_ENABLED=0`, `purego`) macOS CoreText + CoreGraphics native glyph rasterizer (TTC descriptor parity via `CTFontManager`, variable `wght`/`opsz` axes, `srgbSpace` grayscale masks, and native `Apple Color Emoji` `RGBA8`).
- **`internal/gpu/webgl`** — WebGL2 instanced scene rendering and atlas uploads for WASM.
- **`internal/gfx/platform/web`** — Browser canvas ownership, DPI, input, animation-frame scheduling, and an in-memory `tray.MemoryTray` fallback for `OpenTray` (browsers have no OS tray).
- **`internal/gpu/metal`** — Metal `Driver` (shared `MTLDevice`, `MTLCommandQueue`, compiled MSL pipelines, sampler, and atlas `MTLTexture` pages) and per-window/offscreen `Surface` (`CAMetalLayer`, reused render pass descriptor, 2-slot frame buffer ring, and RGBA readback).
- **`internal/gpu/vulkan`** — Vulkan `Driver` (single `VkInstance`, `VkPhysicalDevice`, `VkDevice`, `VkQueue`, compiled SPIR-V pipeline cache, shared atlas pages, and transfer queue) and per-window/offscreen `Surface` (`VkSurfaceKHR`, `MinImageCount + 1` swapchains, per-surface descriptor pool/commands/fence, and RGBA readback on 64-bit macOS and Linux; `vk_abi.go` and `vk_api.go` generated from headers by `internal/tools/genvulkan` + `genvulkan/abi` — pointer-free API wrappers reuse `api.args` for zero-alloc `purego.SyscallN` dispatch, while pointer-taking wrappers pass `uintptr(unsafe.Pointer(p))` directly for Go Rule 4 safety; `vk_abi_layout.go` clang-measured ground truth; `vk_generate_test.go` verifies both in memory when headers exist; `vk_entry.go` loader; `surface_darwin.go` (`VK_EXT_metal_surface` / `NewMetalLayerDriver` + `NewMetalLayerSurface`), `surface_linux.go` (`VK_KHR_wayland_surface` / `NewWaylandDriver` + `NewWaylandSurface`, `VK_KHR_xlib_surface` / `NewXlibDriver` + `NewXlibSurface`)). GLSL 450 sources and committed SPIR-V live in `internal/gpu/vulkan/shaders/` (`go:generate` via `internal/tools/genvulkan shaders` + `glslc`, with `shaders_test.go` drift and `spirv-val` checks); `vulkan_other.go` stubs other platforms. App-level smoke test: `tests/integration/gfx/vulkan_test.go`.
- **`internal/gpu/d3d11`** — Pure-Go (`CGO_ENABLED=0`, `syscall`) Windows Direct3D 11 `Driver` (shared `ID3D11Device`, `ID3D11DeviceContext`, compiled SM 5.0 `shaders.hlsl` via inbox `d3dcompiler_47.dll`, atlas SRVs, and shared `IDCompositionDevice`) + per-HWND/offscreen `Surface` (triple-buffered `BufferCount: 3` DXGI flip-model swapchains, `SetSyncInterval`, hardware + WARP fallback, offscreen `ReadRGBA`, and `d3d11_other.go` stub on non-Windows). App-level smoke test: `tests/integration/gfx/d3d11_windows_test.go`.
- **`gfx/element`** — Imperative GFX widgets.
- **`gfx/style`** — GFX style values, responsive `@media` queries (`Q`/`Media`/`MediaFunc`, `And`/`Or`/`Not`, `Dark`/`Light`, `Portrait`/`Landscape`, `Backdrop`, `ReducedTransparency`), `BackdropFilter`/`MixBlendMode`, paint-only `Transform` (`Translate`/`TranslateX`/`TranslateY`), and declarative visibility-gated `Animation`.
- **`gfx/offscreen`** — Production (non-test) engines that draw nowhere or into a caller-supplied `Driver`/`Surface` (`offscreen.New(Config{Width, Height, ScaleFactor, Fonts, Clipboard, ColorScheme, Theme, Backdrop, ClearColor, Driver, Surface, …})`), used by `gfxtest`, the SVG exporters, preview tools and GPU integration tests.
- **`gfx/gfxtest`** — Headless GFX testing built on `gfx/offscreen` (`gfxtest.New` with `Option`s such as `WithScaleFactor`/`WithConfig`), an in-memory `FakePlatform` (recorded `FakeWindow`s, trays via `BindTray`, `HostAppMenu`) injected through `host.Backend` by `NewApp(t, cfg, fp)`, simulated window controls (`Maximized`/`SetMaximized`, `Minimized`, `ControlsOnLeft`, `SafeInset`, `CustomTitleBar`, `DragCount`, `LastResizeEdge`, `CloseRequested`, `WindowMenuCalls`), whole-window opacity (`Opacity`/`SetOpacity`, `ClientOpacityActive`, `SetNativeOpacitySupported`), and the OS reduce-transparency flag (`ReducedTransparency`/`SetReducedTransparency`).
- **`internal/gfx`** — GFX frame pipeline, IME caret tracking (`Engine.IMECaretRect`), and typography (`internal/gfx/text`: lazy per-rune OS fallback shaping, OS-native glyph rasterization via CoreText/DirectWrite/FreeType with `KITE_GFX_RASTERIZER=native|go` toggle and pure-Go `x/image/vector` + `sbix`/`CBDT`/`COLR` fallback into `FormatR8`/`FormatRGBA8`).
- **`internal/win32`** — Windows clipboard formats, shell dispatch, Explorer selection, system font discovery (`fonts.go`/`fonts_windows.go`, preferring `Segoe UI Variable` and `Cascadia Mono`/`Consolas` with strict style-suffix matching), and **`internal/win32/dwrite`** (`CGO_ENABLED=0` COM DirectWrite glyph rasterizer using `syscall.SyscallN` on `amd64` and `purego.RegisterFunc` float-register trampoline on `arm64`).
- **`internal/xdg`** — XDG base directories (`ConfigHome`, `DataHome`, `CacheHome`, `RuntimeDir`), desktop environment helpers (`CurrentDesktop`, `IsKDE`, `IsGNOME`), XDG Desktop Portal `org.freedesktop.portal.Settings` color-scheme detection (`DetectColorScheme`, `QueryPortalColorScheme`, `ParsePortalColorSchemeSignal`), Linux desktop opener, file manager selection, and file URI encoding.
- **`internal/tools/codegen`** — Lightweight `protogen`-style Go source emitter (`File`, `Qual`, `Comment`, `HeaderComment`, `WriteOrCheck`, AST helpers) shared by Kite's code generators.
- **`internal/tools/puregogen`** — `CGO_ENABLED=0` FFI emitter built on `codegen`: Go Rule 4 `SyscallN` dispatch (scratch-array pointer-free vs inline `unsafe.Pointer`), `purego.RegisterFunc` float-ABI trampolines, `syscall.SyscallN` Windows backend, and C `sizeof`/`offsetof` layout probes.
- **`internal/tools/genprops`** — Unified AST-driven VDOM `*Props` generator shared by `term` and `gfx` (and future ports): reads each port's `ElementProps` (`tags.go`) and `//go:build ignore` custom-field specs (`props_spec.go`) to generate `<port>/props_gen.go` and `internal/<port>/vdom/props_gen.go` (`-check` for CI drift detection).
- **`internal/tools/genref`** — Extensible Go AST reference generator (`Generator` registry, cached `PackageLoader`, marker patcher) that patches `<!-- genref:start ... -->` blocks in `docs/**/*.md` (`elements` and `props` generators; `-check` for CI drift detection).
- **`internal/tools/genvulkan`** — Vulkan C-header ABI (`abi/`) and GLSL→SPIR-V (`shaders`) generator for `internal/gpu/vulkan`.
- **`internal/tools/gencom`** — Windows COM interface, vtable layout (with `//gencom:slots` assertions), IID GUID, and Rule-4 `syscall.SyscallN` method wrapper generator (`com_spec.go` → `com_gen_windows.go`, used by `internal/win32/dwrite` and `internal/gpu/d3d11`; `-check` for CI drift detection).
- **`internal/tools/genobjc`** — macOS Objective-C selector registry (with arity colon-count validation), class lookup table, `RegisterMsgSend`/`RegisterMsgSendStret` trampoline, and typed wrapper generator (`objc_spec.go` → `objc_gen_darwin.go`, used by `internal/darwin/mtl` and `internal/darwin/appkit`; `-check` for CI drift detection).
- **`internal/tools/gencabi`** — `CGO_ENABLED=0` C shared-library / framework loader, `RegisterFunc`, Rule-4 `SyscallN`, raw `dlsym` address, and global-pointer-deref generator (`cabi_spec.go` → `cabi_gen_<os>.go`, used by `internal/linux/xkb`, `internal/linux/freetype`, `internal/darwin/coretext`, `internal/gfx/platform/wayland`, and `internal/gfx/platform/x11`; `-check` for CI drift detection).
- **`internal/tools/genwayland`** — Wayland XML protocol parser (`protocols.xml` → `protocol_gen_linux.go`) generating `wlInterface` descriptors, exact `wayland-scanner` signatures, request opcode constants, and `initInterfaces()` for `internal/gfx/platform/wayland` (`-check` for CI drift detection).
- **`platform/open`** — Port-independent URL, path, and file manager operations; `open_js.go` opens URLs only.
- **`platform/tray`** — Standalone, port-independent OS system tray (`core/tray.Tray`) backed by `NSStatusItem` (macOS), `Shell_NotifyIconW` (Windows), and pure-Go DBus `StatusNotifierItem`/`dbusmenu` (Linux). Never imported by UI ports.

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
- **core/menu** — Port-neutral declarative menu model, roles, icon descriptors, and portable shortcut parsing/formatting (`core/menu/menu.go`, `core/menu/shortcut.go`).
- **core/scheduler** — Background workers and main-thread task queues: `core/scheduler/scheduler.go`.
- **core/theme** — Port-neutral OS appearance, app color-scheme `Preference` (`System`/`Light`/`Dark`), resolved `Scheme`, `Accent` (`color.RGBA`), `ReducedMotion`, `HighContrast`, `ReducedTransparency` (informational OS reduce-transparency accessibility signal), and semantic `Backdrop` (`None`/`Panel`/`Window`/`Sidebar`) contracts (`core/theme/theme.go`).
- **core/tray** — Port-neutral system tray contract, click events, and headless `MemoryTray` (`core/tray/tray.go`, `core/tray/memory.go`).

- **internal/text** — Path: `internal/text/`
    - Description: Unicode-aware editing, selection, clipboard events and caret scrolling. (See `internal/text/doc.go`)
    - Key files: `internal/text/buffer.go`, `internal/text/controller.go`, `internal/text/view.go`

- **internal/term/text** — Path: `internal/term/text/`
    - Description: Grapheme segmentation, shaping, cell widths, and line-break classification. (See `internal/term/text/doc.go`)
    - Key files: `internal/layout/shaper.go`, `internal/term/metrics.go`, `internal/term/text/shaper.go`, `internal/term/text/shape.go`

- **kitex** — Host abstraction and per-root scheduling: `kitex/host.go`, `kitex/root.go`, `kitex/reconciler.go`.

- **style** — Style values, responsive `@media` queries, `BackdropFilter`/`MixBlendMode`, paint-only `Transform`, declarative visibility-gated `Animation`, and interpolation: `term/style/style.go`, `term/style/transform.go`, `term/style/animation.go`, `term/style/backdrop_filter.go`, `term/style/interpolate.go`.

- **trail** — Path: `trail/`
    - Description: Ink-inspired inline CLI framework for Kite; supports dynamic height rendering and permanent scrollback insertion via `<Static>`. Includes the `trail/traildt` DevTools mini-plugin (`traildt.Register(inspector, inst)`) for inspecting live inline metrics and captured scrollback flushes. (See `trail/doc.go`, `trail/traildt/doc.go`)
    - Key files: `trail/doc.go`, `trail.go`, `components.go`, `hooks.go`, `trail/traildt/traildt.go`, `trail/traildt/plugin.js`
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
