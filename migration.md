# Kite Multi-Port Architecture & Migration Plan

This document defines the architectural plan and phased roadmap for evolving Kite from a terminal-only UI framework into a **multi-port reactive UI platform** capable of targeting **Terminal UIs (`term`)**, **Direct-GPU Desktop GUIs (`desktop`)**, **OS-Native Widget UIs (`native`)**, and **Desktop/Browser WebViews (`webview`)**.

Every phase is designed to execute incrementally while keeping the existing TUI test suite, race detector, and `testing.B` benchmarks green at every commit.

---

## 1. Executive Summary & Core Shifts

1. **Organize packages by responsibility:**
   * `core/` holds port-neutral contracts and `kitex/` provides host-independent component reconciliation.
   * `term/` owns terminal rendering. Future targets such as `desktop/` will be separate root packages.
   * `wind/`, `kites/`, `flight/`, and `form/` are port-neutral. `trail/` builds inline terminal apps.
   * `platform/clipboard` implements the core clipboard contract using OS services. Its sibling `platform/open` opens URLs and existing paths and reveals items in the file manager. These packages use platform helpers in `internal/darwin`, `internal/win32`, and `internal/xdg`. `x/` is reserved for experiments: `x/stage` owns stories and `x/stage/term` renders them.
2. **Promote `kitex` to First-Class Core:** Move `extras/kitex` to top-level `kitex` as the primary authoring model (combining component authoring + reconciler in one Go package) behind a minimal `Host` (`HostConfig`) interface.
3. **HTML + React Port Separation (`<port>` + `<port>/element`):** Make declarative `kitex` components on `<port>` (`term.Box`, `term.Input`, `desktop.View`) the primary authoring model, while exposing concrete imperative DOM element types and builders in `<port>/element` (`*element.InputElement`, `element.Box()`)—just like HTML elements beneath React—for typed `UseRef[*element.InputElement](nil)`, custom low-level widgets, and zero-VDOM imperative trees.
4. **Per-Port Styles, Elements & Events:** Give each port its own idiomatic, type-safe `Style`, element catalog, and port-specific events—avoiding leaky "ignored property" compromises—either projecting into `internal/layout.Style` (`term`, `desktop`, `native`) or compiling directly to CSS (`webview`).
5. **Multi-Depth Engine Reuse Across All 4 Ports:** Share `core/dom` and `core/event` across all ports (even `webview` uses the Go-side DOM + bubbling tree as an async IPC mirror), share `internal/styler` + `internal/layout` across `term`, `desktop`, and `native` (acting as Kite's built-in Yoga for positioning OS controls), and swap only the final commit/paint stage per port.
6. **Direct-GPU Desktop Port (`internal/gpu`, Pure Go, No Gio/SDL):** Build a target-neutral 2D GPU engine in `internal/gpu` (`Scene` / `DisplayList` of SDF rounded quads, analytical SDF box shadows, glyph atlas quads, and rounded-clipped image quads; dynamic `Atlas`; `Driver`; and pure-Go `metal`, `vulkan`, and `d3d11` backends), paired with `github.com/go-text/typesetting` (HarfBuzz/BiDi) and `CGO_ENABLED=0` native OS windowing (`cocoa` on macOS, `wayland` + `x11` on Linux, `win32` on Windows).

---

## 2. Target Architecture & Package Layout

### Layer Diagram

```text
┌─────────────────────────────────────────────────────────────────────────┐
│  Shared Reactive & Ecosystem Layer (Zero Port Dependencies)             │
│  • kitex (FC, FCC, Hooks, Context, Memo, ErrorBoundary, Reconciler)     │
│  • kites (Store) · wind (Queries) · flight (Router) · form              │
├─────────────────────────────────────────────────────────────────────────┤
│  core/ — OS-Agnostic Runtime Contracts & Math (100% Non-Generic)        │
│  • core/dom       (Plain Node, Element, TextNode — no Style/Terminal)   │
│  • core/clipboard · core/scheduler (Port-neutral host services)         │
│  • core/event     (Event, BaseEvent, EventTarget, universal events)     │
│  • core/geom      (Plain float32 Point, Size, Rect, Edges)              │
│  • core/key       (Logical Key, Mod, MatchString — no terminal bytes)   │
│  • core/animation (Pure Tween, Easing, Play — no port Style)            │
│  • core/promise   (Async Promise & Spawn) · core/log                    │
├────────────────────────────────────┬────────────────────────────────────┤
│  term                              │  desktop                           │
│  ─────────                         │  ─────────                         │
│  • term.Style + style animation    │  • desktop.Style + style animation │
│  • Re-exports KeyEvent/MouseEvent  │  • Re-exports KeyEvent/MouseEvent  │
│  • Elements: Box, Span, Input,     │  • Elements: View, Text, Image,    │
│    Textarea, Select, Table, UL/OL  │    ScrollView, TextInput, Window   │
│  • Shaper: uniseg East-Asian width │  • Shaper: go-text/typesetting     │
│  • Paint: Cell Surface + Borders   │  • Paint: internal/gpu Scene (SDFs)│
│  • Backends: uv, wasm, mock        │  • Backends: Pure-Go Cocoa,        │
│                                    │    Wayland+X11, Win32 + Metal/Vk/DX│
│  • TUI Events/Hooks: UseKeyboard…  │  • GUI Events/Hooks: FileDrop, IME…│
├────────────────────────────────────┴────────────────────────────────────┤
│  Shared Engine and Platform Services                                    │
│  • internal/dom      — Tree topology, UA shadow roots, outer, scroll    │
│  • internal/event    — Backend input synthesis and hit testing          │
│  • internal/focus    — Focus scopes, Tab traversal, spatial navigation  │
│  • internal/render   — Render tree & dirty-flag propagation             │
│  • internal/styler   — Generic 4-layer cascade (Inherited→Default→Raw→UA)│
│  • internal/layout   — Fixed-point LayoutNG (Block/Flex/Grid/Inline/…)  │
│  • internal/engine   — Composable Pipeline (Tasks→Sync→Style→Layout→…)  │
│  • internal/text     — Editing, selection, clipboard and caret control  │
│  • internal/gpu      — 2D GPU Scene, Atlas, Driver & pure-Go backends   │
│  • platform/clipboard — Native clipboard access                         │
└─────────────────────────────────────────────────────────────────────────┘
```

### Target Module Tree

```text
kite/
├── kitex/                  ← Core reactive framework + Host-agnostic reconciler (+ kitextest/ and kitexdt/)
├── core/                   ← Pure, OS-independent runtime contracts & primitives
│   ├── clipboard/          ← Asynchronous text and MIME clipboard access
│   ├── scheduler/          ← Background work and main-thread task queues
│   ├── dom/                ← Universal non-generic DOM interfaces (Node, Element, TextNode)
│   ├── event/              ← Universal event contracts & base events
│   ├── geom/               ← Plain float32 geometry types (Point, Size, Rect, Edges)
│   ├── key/                ← Logical keyboard codes, modifiers & MatchString
│   ├── animation/          ← Pure tweening, easing curves & frame playback
│   ├── promise/            ← Async Promise & Spawn primitives
│   └── log/                ← Structured TUI/GUI-safe logging
├── term/                   ← Terminal runtime, typed tags, and hooks
│   ├── element/            ← Imperative widget constructors
│   ├── style/              ← Terminal styles
│   ├── backend/            ← uv/, wasm/, mock/
│   └── termtest/           ← Headless terminal test harness
├── desktop/                ← Direct-GPU Desktop runtime, typed tags, and hooks
│   ├── element/            ← Concrete GUI widgets (View, Text, Button, ScrollView, TextInput, Image)
│   ├── style/              ← Subpixel desktop styles, typography, radii & shadows
│   └── desktoptest/        ← Headless desktop & GPU Scene test harness
├── platform/clipboard/     ← OS-native clipboard provider
├── platform/open/          ← Open URLs and paths or reveal items
├── trail/                  ← Inline terminal CLI framework
├── kites/                  ← Global state store (+ kitesdt/)
├── wind/                   ← Async query and stream cache (+ winddt/)
├── flight/                 ← Stack navigation
├── form/                   ← Controlled form state and validation
├── x/stage/                ← Experimental story registry (+ term/ viewer)
├── devtools/               ← Inspector server & UI (port-agnostic InspectorTarget protocol)
└── internal/
    ├── dom/                ← Concrete universal DOM implementation
    ├── event/              ← 3-phase event dispatcher, HitTester & synthesizer
    ├── focus/              ← Focus manager & spatial navigation
    ├── render/             ← Render objects & dirty flags
    ├── styler/             ← Parameterized 4-layer style resolver
    ├── layout/             ← Fixed-point LayoutNG + injected TextShaper & LayoutMetrics
    ├── engine/             ← Composable frame pipeline, scheduler, macro/microtask queues
    ├── text/               ← Shared editing, selection, clipboard and caret controller; Unicode gap buffer
    ├── gpu/                ← Target-neutral 2D GPU Engine (Scene, Atlas, Driver, gputest, metal, vulkan, d3d11)
    ├── trace/              ← Internal frame & pipeline profiling spans
    ├── inspectortest/      ← Shared inspector test helpers
    ├── term/               ← Terminal engine, host adapters, generator, paint and shaping
    └── desktop/            ← Desktop StyleSpec, go-text/typesetting shaper, Scene painter, VDOM & pure-Go OS windowing (cocoa, wayland, x11, win32)
```

### Port Pipeline Matrix

Every port shares the same reactive and logical DOM/event model above, choosing **how far down the Kite engine pipeline** to run before handing off to the host environment:

| Engine Layer | `term` | `desktop` | `native` | `webview` |
| :--- | :---: | :---: | :---: | :---: |
| **`kitex` + `kites`, `wind`, `flight`, `form`** | Yes | Yes | Yes | Yes |
| **`core/dom` + `core/event` (Tree & Bubbling)** | Yes | Yes | Yes | Yes *(Go-side IPC mirror)* |
| **Fluent `Style` Builder** | Yes *(cells)* | Yes *(px / GPU)* | Yes *(px / OS)* | Yes *(compiles → CSS)* |
| **`internal/styler` + `internal/layout` (LayoutNG)** | Yes | Yes | Yes *(Yoga-style)* | No *(Browser CSS engine)* |
| **Final Commit / Paint Step** | Terminal `Cell` Surface | Direct GPU `DisplayList` | OS Widget `setFrame` | Batched DOM/CSS IPC Patch |

---

## 3. Key Architectural Decisions

### 3.1 Scale-Invariant Quantum `layout.Unit` (`type Unit int32`)
Because every geometric equation in CSS layout is **linear and scale-invariant** ($L \pm L$, $L \times \text{scalar} / \text{scalar}$, $(L_1 \times L_2)/L_3$), `internal/layout` does **not** need floating-point numbers, generic type parameters, hardcoded `<< 6` bit-shifts, *or* a `SnapToGrid` boolean flag:
* `internal/layout` defines **`type Unit int32`** as **1 indivisible layout quantum**.
* **Each port chooses its own quantum scale at the boundary:**
  * **`term`:** **`1 cell = Unit(1)`** (since a terminal character cell is physically indivisible). Percentage truncation (`15 * 50 / 100 == 7`), flex remainder distribution (`7` + `8` = `15`), borders, and `uniseg` cell widths (`1` or `2`) produce **bit-for-bit identical** results to today's `int` engine with zero shifts and zero flags.
  * **`desktop` & `native`:** **`1 logical px = Unit(64)`** (6 fractional bits = 1/64px fixed-point, matching Blink's `LayoutUnit` and `go-text/typesetting`'s `fixed.Int26_6`). A `15px` box enters layout as `Unit(960)`, `50%` resolves automatically to `Unit(480)` (`7.5px`), HarfBuzz glyph advances pass straight through as `Unit(adv26_6)` with zero conversion, and `internal/desktop` converts back via `float32(u) / 64.0` at paint time.
* **Why `int32` quantum units win:**
  * Zero `if isTUI` / `SnapToGrid` branches anywhere in `internal/layout`.
  * Exact `==` equality for `ConstraintSpace` layout caching (`internal/render/object.go:60-65`) with zero float drift.
  * Geometry takes four bytes per quantum. Products and shrink-weight totals use `int64` intermediates; `InfiniteBlockSize = math.MaxInt32 / 4` leaves headroom for insets and doubled extents.

### 3.2 Run-Based `TextShaper` (Zero Typography Leakage in `internal/layout`)
`internal/layout` must not call `uniseg` East-Asian cell widths directly (`internal/term/text/shape.go`) or guess port-specific font properties:
* Inject a `TextShaper` interface into `layout.Context`:
  ```go
  type TextShaper interface {
      ShapeRun(text string, node Node) ShapedRun
  }
  ```
* Each port's shaper inspects `node` directly for its own typography (e.g., `term` ignores fonts; `desktop` reads fallback families, weights, sizes, and OpenType features) so `internal/layout` never carries a `FontStyle` struct.
* `ShapedRun` carries cluster/glyph advances in `Unit`, break opportunities, **and vertical metrics (`Ascent`, `Descent`, `LineHeight`)** so `inline.go` can compute per-line heights and baseline alignment when font sizes mix on a single line.
* **TUI implementation:** `internal/term/text.Shaper` returns terminal cell advances with one-row ascent and line height.
* **GUI implementation:** Wraps `github.com/go-text/typesetting` and passes `fixed.Int26_6` advances and font metrics straight through.

### 3.3 `kitex.Host` (`HostConfig`), Multi-Window Scheduling & Two-Tier Testing
Keep authoring APIs (`FC`, `FCC`, hooks, `Context`) and the reconciler **together in one `kitex` package** (avoiding React's `__SECRET_INTERNALS` split), and invert the DOM dependency via an opaque `HostNode` + `Host` adapter:
```go
type HostNode any

type Host interface {
    AppendChild(parent, child HostNode)
    InsertBefore(parent, child, before HostNode)
    RemoveChild(parent, child HostNode)
    ParentOf(node HostNode) HostNode
    NextSiblingOf(node HostNode) HostNode
    Schedule(fn func())
}
```
* **Zero per-node wrappers:** Because `extras/kitex/reconciler.go` relies on only those 5 tree mutations plus macrotask scheduling, each port implements `Host` in ~30 lines.
* **Per-`Root` / multi-window scheduling:** Replace the single process-global `scheduledScheduler` singleton (`extras/kitex/reconciler.go:25`) with per-`Root` / per-`Host` dirty scheduling so desktop apps can run multiple independent windows simultaneously.
* **Two-tier headless testing:** `kitex/kitextest` provides a fast, in-memory `Host` for testing components, hooks, `kites`, `wind`, `flight`, and `form` without any port setup, while each port ships its own visual/integration harness (`term/termtest`, `desktop/desktoptest`).

### 3.4 Zero-Generic `core/` Contracts & Decoupled Input/Animation
Grouping OS-independent runtime contracts under `core/` keeps the repo root uncluttered (reserving `platform` for actual OS services like clipboard and native dialogs) while avoiding infectious Go generics:
* **Shared geometry today:** `geom.Rect` aliases `geom.RectOf[float32]` for logical coordinates; `geom.CellRect` uses `int` for terminal grids; layout aliases `geom.RectOf[Unit]` for quantum safety. Points, sizes, and edges follow the same pattern, without duplicating the geometry implementation.
* **Public `core/geom` (`Point`, `Size`, `Rect`, `Edges`) and `core/event` use plain `float32`** while `internal/layout` uses fixed-point `layout.Unit` (matching Chromium/Blink's `DOMRect` float boundary over internal `LayoutUnit`):
  * Untyped Go literals work naturally everywhere (`el.ScrollTo(0, 10)` means `10` cells in TUI and `10` logical pixels in GUI, avoiding the `10 == 10/64` literal trap of exposing raw fixed-point ints).
  * `float32` represents every integer up to `16,777,216` losslessly for TUI while supporting fractional subpixel coordinates (`12.5`) for GUI.
* **`core/dom` (`Node`, `Element`, `TextNode`) stays lean and 100% non-generic:**
  * Remove `RawStyle()` / `DefaultStyle()` / `IntrinsicStyle()` and `Terminal()` from `dom/interfaces.go` so `focus.Manager`, `flight`, `devtools`, `kitex`, and `UseRef[dom.Element]()` retain full `Element` methods without generic type erasure.
  * Keep only truly universal interactivity traits (`Focusable`, `Disableable`) in `core/dom` (needed by `internal/focus` and `internal/event`). Widget-specific states (`Checked`) stay on toggle controls, and OS accessibility props (`Role`, `AccessibleLabel`) live on `desktop` / `native` elements rather than bloating `core/dom`.
* **Pure `core/key`, `core/event`, and `core/animation`:**
  * **`core/key`:** Normalize raw terminal control bytes (`0x03`, `0x04`, `0x09` in `key/key.go:106-118`) inside `internal/term` before constructing `key.Key`, keeping `core/key` purely logical for both VT sequences and OS scancodes.
  * **`core/event`:** Move `ColorScheme` out of `style` into `core`, move terminal-only events/codes (`ProgramStatusSupportEvent`, OSC 52 `'c'`/`'p'`) into `term` (embedding `event.BaseEvent`), and expose `NewDispatcher` and `NewTarget` directly in `event`, keeping raw-input synthesis and `HitTester` in `internal/event`.
  * **`core/animation`:** Keep pure tweening, easing curves, and `Play` in `core/animation`, moving style property interpolation (`animation/style.go`) into each port (`term.Style` vs. `desktop.Style`).
  * **Ergonomic port aliases:** `term` and `desktop` re-export common aliases (`KeyEvent`, `MouseEvent`, `Rect`, `Key`) so typical user components only import `kitex` + one port package.

### 3.5 Target-Neutral `internal/gpu`, Pure-Go Windowing, Port-Owned `ScaleFactor` & Assets
Rather than adopting a heavy C++ Skia dependency, Gio's immediate-mode stack, or external C shared libraries (`SDL3` / `wgpu-native`), Kite isolates a reusable 2D GPU subsystem in **`internal/gpu`** (zero `core/dom`, `kitex`, or OS windowing knowledge) and pairs it with **100% Pure-Go (`CGO_ENABLED=0`)** platform backends:

* **`internal/gpu` (`Scene`, `Atlas`, `Driver`, `gputest`):**
  1. **SDF Rounded Quad** — solid fill, per-edge/uniform border width & color, and per-corner radii.
  2. **Analytical SDF Box Shadow** — single-pass blurred rounded-rect shadow without multi-pass blur framebuffers.
  3. **Glyph Quad / Run** — sampled from a dynamic shelf-packed `Atlas` (`R8` grayscale alpha for text + `RGBA8` for color emoji).
  4. **Image Quad** — textured quad with SDF rounded-rect clipping, tint, and opacity.
  5. **Clip Stack & Optional Vector Path** — axis-aligned / rounded scissor clips (`PushClip` / `PopClip`), plus phase-2 vector lines/paths.
* **100% Pure-Go (`CGO_ENABLED=0`) Native Windowing & GPU Backends:**
  * **Browser (`js/wasm`, implemented):** `internal/desktop/platform/web` runs the desktop frame loop on a WebGL2 canvas via `internal/gpu/webgl`. `desktop.Run` needs no port-specific mount code. `platform/clipboard` uses the Async Clipboard API; `platform/open` opens URLs, not local paths. This is separate from the proposed CSS WebView port.
  * **macOS (`darwin`):** `internal/desktop/platform/cocoa` (`purego` AppKit `NSWindow`, `CAMetalLayer`, `NSTextInputClient`) + `internal/gpu/metal` (`purego` `Metal.framework`).
  * **Linux (`linux`):** Runtime auto-detected `internal/desktop/platform/wayland` (`WAYLAND_DISPLAY`, native fractional HiDPI via `wp-fractional-scale-v1`) with fallback to `internal/desktop/platform/x11` (`DISPLAY`), both feeding a single shared `internal/gpu/vulkan` 2D pipeline (`VK_KHR_wayland_surface` / `VK_KHR_xcb_surface`) via `purego` against standard system libraries (`libwayland-client.so.0`, `libxcb.so.1`, `libxkbcommon.so.0`, `libvulkan.so.1`).
  * **Windows (`windows`):** `internal/desktop/platform/win32` (`syscall` `user32.dll` `HWND`, Per-Monitor DPI v2, `imm32.dll`) + `internal/gpu/d3d11` (`syscall` COM vtables for `d3d11.dll` + `dxgi.dll` flip-model swapchain).
* **Port-owned HiDPI (`ScaleFactor`):** `kitex`, `core/`, and `internal/layout` operate strictly in logical units and never see DPI scale factors. `internal/desktop` owns monitor `ScaleFactor` completely—applying it only when rasterizing glyphs into `gpu.Atlas` (e.g., `14pt × 2.0 = 28px`) and snapping physical device pixels in the GPU backend.
* **Asset pipeline:** `desktop` provides `io/fs` / `embed.FS` font registration (with embedded Go fonts for deterministic headless fallback), image texture caching, and vector icon primitives.

### 3.6 Multi-Depth Pipeline Handoff (`native` and `webview`)
`FrameLoop` in `internal/engine/frameloop` drains scheduled tasks, runs the animation callback batch with one timestamp, and commits through a typed `FrameRunner`. Delegated ports can use this package without linking the layout or render trees.

Layout-driven ports use `internal/engine.LayoutPipeline[S, C]` as their runner. It synchronizes the DOM and overlays, resolves styles with `styler.Resolver[S, C]`, performs layout, and hands the render view to a port-owned `Presenter`. The TUI presenter paints cells, synchronizes the hardware cursor, and commits to the backend. Both levels record their phase spans through `internal/trace`. DevTools consumes port snapshots through `inspector.Target` rather than depending on the TUI engine.

* **`native` (React Native / Yoga Model):** Because Win32 lacks a layout engine, AppKit uses slow Cassowary AutoLayout, and GTK uses non-Flexbox boxes, `native` reuses `core/dom`, `core/event`, `internal/styler`, and `internal/layout` (`Tasks → Sync → Style → Layout → ApplyOSFrames`). Leaf native controls (`NSButton`, `NSTextField`, `HWND`, `GtkWidget`) supply intrinsic size hooks during layout and receive exact `(x, y, width, height)` frames during the commit step.
* **`webview` (LiveView / Dioxus IPC Model):** Because Blink/WebKit already provides a C++ CSS Flexbox/Grid engine, font shaper, and 120fps compositor, `webview` skips `internal/layout` and `internal/render` completely (`Tasks → Sync → FlushDOMAndCSSPatchOverIPC`). Go maintains the lightweight `core/dom` + `core/event` tree in memory, compiles `webview.Style` directly to CSS, sends a single batched mutation patch per frame over IPC, and dispatches incoming IPC events by node ID through `core/event.Dispatcher` (with Go's linker automatically omitting `internal/layout` from `webview` binaries).

---

## 4. Migration Roadmap & Status Tracker

| ID | Phase | Target Package(s) | Summary | Status |
| :--- | :--- | :--- | :--- | :--- |
| `MIG-001` | Phase 1 | `internal/layout` | Migrate layout math to scale-invariant quantum `Unit` (`int32`) and extract `LayoutMetrics` (eliminating hardcoded `1`-cell assumptions) | `Done` |
| `MIG-002` | Phase 1 | `internal/layout`, `internal/term` | Inject run-based, style-aware `TextShaper` (`Ascent`/`Descent`/`LineHeight`) into `layout.Context` | `Done` |
| `MIG-003` | Phase 1 | `internal/layout`, `cursor` | Decouple `layout.Style` from `kite/style` and abstract text caret/offset hit-testing (`TextHitTester`) | `Done` |
| `MIG-004` | Phase 2 | `core/{dom,event,geom,key,animation,promise,log}` | Consolidate foundational contracts under `core/`, move `geom`/events to `float32`, and strip TUI/style couplings from `dom`, `key`, `event`, and `animation` | `Done` |
| `MIG-005` | Phase 2 | `internal/engine`, `internal/styler`, `devtools`, `internal/trace` | Extract composable `Engine` pipeline stages, generic `styler.Resolver`, port-agnostic `devtools` (`inspector.Target`), and `internal/trace` | `Done` |
| `MIG-006` | Phase 3 | `kitex`, `kites`, `wind`, `flight`, `form`, `x/stage` | Promote `kitex` to root and stable ecosystem libraries to the root; add `kitex.Host`, per-`Root` multi-window scheduling, hook-first `form`, and in-memory `kitextest` | `Done` |
| `MIG-007` | Phase 3 | `term/{.,element,style,backend,termtest}` | Consolidate TUI under `term` with `element/`, `style/`, `backend/{uv,wasm,mock}`, and `termtest` subpackages | `Done` |
| `MIG-008a` | Phase 4 | `internal/gpu`, `desktop/{.,element,style,desktoptest}`, `internal/desktop` | Pure-Go 2D GPU core (`Scene`, `Atlas`, `Driver`, `gputest`), subpixel `desktop/style`, `go-text/typesetting` shaper/hit-tester, `Scene` painter, core GUI elements, and `desktoptest` | `Done` |
| `MIG-008b` | Phase 4 | `internal/desktop/platform/cocoa`, `internal/gpu/metal` | Pure-Go (`CGO_ENABLED=0`, `purego`) macOS Cocoa window/input/IME loop + Metal SDF & glyph-atlas renderer | `Done` |
| `MIG-008c` | Phase 4 | `internal/desktop/platform/{wayland,x11}`, `internal/gpu/vulkan` | Pure-Go (`CGO_ENABLED=0`, `purego`) Linux Wayland + X11 window/input backends sharing a Vulkan 2D renderer | `Planned` |
| `MIG-008d` | Phase 4 | `internal/desktop/platform/win32`, `internal/gpu/d3d11` | Pure-Go (`CGO_ENABLED=0`, `syscall`) Windows Win32 + Direct3D 11 / DXGI flip-model renderer | `Planned` |
| Browser desktop | Phase 4 | `internal/desktop/platform/web`, `internal/gpu/webgl` | WASM canvas window, input, DPI, and WebGL2 scene renderer | `Done` |
| `MIG-009` | Phase 5 | `webview`, `internal/webview` | Optional Desktop/WASM WebView port (`Tasks → Sync → IPC Patch`, `webview.Style` → CSS, zero `internal/layout` link weight) | `Future` |
| `MIG-010` | Phase 5 | `native`, `internal/native` | Optional OS-native widget port (AppKit / Win32 / GTK4 positioned by `internal/layout`) | `Future` |

---

## 5. Detailed Work Items

### `MIG-001` — Quantum `layout.Unit` (`int32`) & `LayoutMetrics` in `internal/layout`
* **Goal:** Replace raw `int` coordinates inside `internal/layout` with scale-invariant `type Unit int32` quantum ticks (`term` passes `1 cell = Unit(1)`; `desktop` passes `1 px = Unit(64)`) and remove all implicit `1`-cell constants.
* **Key Touchpoints:**
  * `internal/layout/geometry.go`, `internal/layout/ng.go`, `internal/layout/resolve.go`
  * `internal/layout/block.go`, `flex.go`, `flex_builder.go`, `grid.go`, `grid_builder.go`, `inline.go`, `list.go`, `table.go`, `table_builder.go`, `overlay.go`
  * `internal/render/object.go` (`CachedBlockSize`, `MinMaxSizes`)
* **Concrete Tasks:**
  1. Introduce `type Unit int32` and `int64` product intermediates and `InfiniteBlockSize = math.MaxInt32 / 4`.
  2. Introduce `LayoutMetrics` on `layout.Context`:
     * `ScrollbarWidth`, `ScrollbarHeight` (replaces `res.Insets.Bottom++` / `Right++` in `internal/layout/ng.go:136-140`).
     * `DefaultLineHeight` (replaces `1`-row fallback on empty lines in `inline.go`).
     * `ListMarkerGap` (replaces `1`-cell gap in `list.go`).
     * `CollapseCellBorders bool` + `BorderOverlapUnit` (isolates TUI's `Unit(1)` / `Unit(-1)` terminal border-collapse rules in `table_builder.go`).
  3. Keep TUI boundary adapters mapping `1 cell ↔ Unit(1)` cleanly and add unit tests verifying subpixel `1 px = Unit(64)` scaling on the same algorithms.
* **Verification:** `go test -timeout 30s -race ./internal/layout/... ./tests/...` + before/after comparison on `grid_bench_test.go`, `list_bench_test.go`, and `table_bench_test.go`.

---

### `MIG-002` — Run-Based, Style-Aware `TextShaper` Injection
* **Goal:** Decouple `internal/layout` (especially `inline.go` and `list.go`) from `internal/term/text` (`uniseg` cell widths) and support proportional font runs with vertical metrics.
* **Key Touchpoints:**
  * `internal/layout/context.go`, `internal/layout/inline.go`, `internal/layout/ng.go`, `internal/layout/list.go`
  * `internal/term/text/shaper.go`, `internal/term/metrics.go`
* **Concrete Tasks:**
  1. Define `ShapedCluster`, `ShapedRun` (`Advance Unit`, `Ascent Unit`, `Descent Unit`, `LineHeight Unit`, break flags, byte slices), and `TextShaper` (`ShapeRun(text, node)`) inside `internal/layout`.
  2. Update `InlineItemsBuilder` and line-breaking in `inline.go` to compute `LineBox.Size.Height` from run `Ascent`/`Descent`/`LineHeight` and align inline children by baseline instead of assuming height `1`.
  3. Implement `text.Shaper` wrapping `internal/term/text.Shape()` with zero extra allocations on the ASCII/short-string fast path.
* **Verification:** All `inline_test.go` cases, including cross-item line breaks, pass + new unit tests in `internal/layout` using a mock proportional `TextShaper` (variable glyph widths and mixed font heights on a single line).

---

### `MIG-003` — Port-Agnostic `layout.Style` & `TextHitTester`
* **Goal:** Break the direct dependency from `internal/layout` to TUI's `style` package (`internal/layout/resolve.go:5`, `ng.go:9`), and decouple text-control cursor hit-testing from terminal cell clusters.
* **Key Touchpoints:**
  * `internal/layout/style.go` (new), `internal/layout/resolve.go`, `internal/layout/ng.go`
  * `cursor/from_text_fragment.go`, `cursor/offset_at_point.go`, `element/text_control.go`
* **Concrete Tasks:**
  1. Create `layout.Style` holding pure layout fields (`Display`, `Flex*`, `Grid*`, `Dimension` in `Unit` / `%` / `Auto` / `MaxContent`, `Padding`/`Margin`/`BorderWidth` as `Edges`, `OverflowX/Y`, `ReserveScrollbarX/Y`, `TextAlign`, `WhiteSpace`, `WordBreak`, `OverflowWrap` — zero font fields).
  2. Have `layout.Node.LayoutStyle()` return `*layout.Style`.
  3. Extract a `TextHitTester` interface (`PositionForOffset`, `OffsetAtPoint`) so `<input>` and `<textarea>` editing mechanics (`internal/text/controller.go`, `internal/text/buffer.go`) work across both cell-grid and proportional-font fragments.
* **Verification:** `internal/layout` compiles with zero imports of `kite/style`, `kite/terminal`, or `kite/backend`; all input/textarea cursor & selection regression tests pass.

---

### `MIG-004` — Consolidate & Decouple `core/` (`dom`, `event`, `geom`, `key`, `animation`, `promise`, `log`)
* **Goal:** Group OS-independent runtime contracts under `core/` to declutter the root directory, and eliminate all TUI, `style`, and engine-internal leaks from `dom`, `event`, `geom`, `key`, and `animation`.
* **Key Touchpoints:**
  * `core/geom/`, `core/dom/`, `core/event/`, `core/key/`, `core/animation/`, `core/promise/`, `core/log/`
  * `internal/dom/`, `internal/event/`, `internal/term/`
* **Concrete Tasks:**
  1. Move `dom`, `event`, `geom`, `key`, `animation`, `promise`, and `log` under `core/` (reserving `platform` for OS host integrations such as `platform/clipboard`).
  2. Migrate `core/geom` (`Point`, `Size`, `Rect`, `Edges`) and coordinate-carrying events (`MouseEvent`, `WheelEvent`, `ScrollEvent`) from `int` to `float32`.
  3. Keep `core/dom` (`Node`, `Element`, `TextNode`) non-generic by removing `style.Style`, `style.Computed`, and `terminal.Terminal` from `dom/interfaces.go`.
  4. Decouple `core/key` by moving raw ASCII control-byte fallbacks (`0x03`, `0x04`, `0x09` in `key/key.go:106-118`) into TUI input decoding (`internal/term`).
  5. Decouple `core/event` by moving `ColorScheme` to `core`, moving TUI-only events/constants (`ProgramStatusSupportEvent`, OSC 52 `'c'`/`'p'`) into `term`, and providing the dispatcher and target directly in `event` without registration; `internal/event` owns raw-input synthesis and `HitTester`.
  6. Decouple `core/animation` by keeping pure tweening/easing/`Play` in `core/animation` and moving style interpolation (`animation/style.go`) into each port.
* **Verification:** Every package under `core/` compiles with zero generics on `dom`/`geom`/`event` and zero imports of `style`, `terminal`, `backend`, or UI port packages; full test suite passes.

---

### `MIG-005` — Composable `internal/engine` Pipeline, `internal/styler`, & Port-Agnostic `devtools`
* **Goal:** Make the frame loop, scheduler, focus manager, animation loop, profiler, and DevTools reusable across layout-driven ports (`term`, `desktop`, `native`) and delegated ports (`webview`).
* **Key Touchpoints:**
  * `engine/engine.go`, `engine/pipeline.go`, `engine/scheduler.go`, `internal/styler/`
  * `devtools/inspector/data.go`, `trace/` → `internal/trace/`
* **Implemented:**
  1. `styler.Resolver[S, C]` caches port styles by pointer identity and reuses its document baseline. `internal/term.StyleSpec` owns the TUI cascade and layout projection; render objects store the port pointer and inline layout style separately.
  2. `FrameLoop` → `FrameRunner` handles scheduling and frame lifetime independently of `LayoutPipeline[S, C]` → `Presenter`. TUI presentation lives in `internal/term/engine`.
  3. `inspector.Target` supplies neutral DOM, fragment, geometry, computed-style and profiling data to DevTools and extensions. Shared trace recording lives in `internal/trace`.
* **Verification:** TUI engine and DevTools inspector (`kitexdt`, `kitesdt`, `winddt`) run on top of the shared core with zero behavioral or benchmark regressions.

---

### `MIG-006` — Promote `kitex` & Promote Stable Ecosystem Libraries (`kites`, `wind`, `flight`, `form`, `stage`)
* **Goal:** Elevate `kitex` to root, publish stable ecosystem libraries at the root, decouple `kitex` via `Host` / `HostNode`, support multi-window scheduling, and make `form` and `stage` port-agnostic.
* **Key Touchpoints:**
  * `kitex/` (+ `kitex/kitextest/`)
  * `kites/`, `wind/`, `flight/`, `form/`, `x/stage/`
* **Concrete Tasks:**
  1. Introduce `HostNode` and `Host` (`AppendChild`, `InsertBefore`, `RemoveChild`, `ParentOf`, `NextSiblingOf`, `Schedule`) in `kitex`, and scope dirty-flush scheduling per `Root`/`Host` instead of the single global `scheduledScheduler` (`extras/kitex/reconciler.go:25`) so multi-window desktop apps work race-free.
  2. Keep `FC`, `FCC`, all core hooks (`UseState`, `UseEffect`, `UseLayoutEffect`, `UseMemo`, `UseRef`, `UseContext`, etc.), `ErrorBoundary`, `NewHostElement[P]`, and an in-memory `kitex/kitextest` harness in `kitex` with **zero UI port imports**.
  3. Promote `kites`, `wind`, `flight`, and `form`, keeping experimental stories in `x/stage`: abstract the focus-scope hook in `flight`, make `form` hook/controlled-state first (TanStack Form / React Native style, with optional `<form>` ref helper on DOM ports), and keep `x/stage`'s story registry port-agnostic with per-port viewer UIs.
* **Verification:** `kitex` and port-neutral ecosystem packages pass `-race` tests via `kitex/kitextest` without importing any UI port package.

---

### `MIG-007` — Consolidate `term` (`element/`, `style/`, `backend/`, `termtest/`)
* **Dependency boundary:** `element/` never imports `internal/layout` or `internal/render`. Elements expose logical overlay properties and request scrollbar dimensions in `geom` cells from the view.
* **Goal:** Package the complete TUI experience cleanly under `term` with an "HTML + React" split between declarative `kitex` tags (`term`) and concrete imperative DOM elements (`term/element`).
* **Key Touchpoints:**
  * `term/` (VDOM tags `Box`, `Span`, `Input`, `Table`, `Dialog`; `CreateRoot`, `New`, `UseKeyboard`, `UseProgramResume`)
  * `term/element/` (concrete imperative elements & builders: `*InputElement`, `*BoxElement`, `element.Box()...` for `UseRef`, custom widgets, and imperative usage)
  * `term/style/` (`style.Style`, `style.S()`, TUI border/color/layout enums)
  * `term/backend/` (`uv`, `wasm`, `mock`) and `term/termtest/` (from `testenv`)
  * `internal/term/` (cell `PaintEngine`, `ResolveBorders`, `uniseg` shaper, TTY `PortDriver`)
* **Concrete Tasks:**
  1. Keep props, tag constructors, hooks and runtime declarations in `term`; move the engine, DOM host and prop generator under `internal/term`. Optional inline CLI components live in `trail` and the terminal story viewer in `x/stage/term`.
  2. Move concrete TUI elements & imperative builders into `term/element` (enabling `kitex.UseRef[*element.InputElement](nil)` directly without parallel wrapper interfaces) and TUI styles into `term/style`.
  3. Move `backend/{uv,wasm,mock}` → `term/backend/...` and `testenv` → `term/termtest`; update examples, `website/` WASM demos, `README.md`, and `AGENTS.md`.
* **Verification:** All TUI unit, regression, `termtest`, and `website` WASM tests pass; `golangci-lint` reports 0 issues.

---

### Pre-GUI cleanup — Pass 1 (complete)

Shared internals do not import ports, including in tests. `internal/engine` owns the scheduler, clock, timers, and quantum-scaled DOM geometry and hit testing. `internal/event` accepts normalized logical input; terminal protocol decoding and cell paint stay in `term` and `internal/term/paint`. The public DOM view exposes geometry and scroll queries. Focus visibility, caret positioning, and hit testing use internal view capabilities.

### `MIG-008` (`MIG-008a`–`MIG-008d`) — Direct-GPU Desktop Port (`internal/gpu` + Pure-Go OS Backends)
* **Goal:** Deliver a 100% Pure-Go (`CGO_ENABLED=0`, zero external C shared libraries) cross-platform direct-GPU Desktop port powered by `internal/gpu` and the shared `kitex`, `core/dom`, `styler`, `layout`, `text`, and `engine` core, mirroring `term`'s subpackage layout (`desktop/{.,element,style,desktoptest}`).
* **Key Touchpoints:**
  * `internal/gpu/` (`Scene`, `Atlas`, `Driver`, `gputest`, `metal/`, `vulkan/`, `d3d11/`)
  * `internal/desktop/` (`StyleSpec`, `text/` with `go-text/typesetting` + embedded Go fallback fonts, `paint/` fragment-to-`Scene` projector + glyph rasterizer, `engine/`, `vdom/`, `platform/{cocoa,wayland,x11,win32}`)
  * `desktop/` (`desktop.Engine`, `desktop.View`, `desktop.Text`, `desktop.Image`, `desktop.ScrollView`, `desktop.TextInput`, `desktop.Button`, `desktop.CreateRoot`)
  * `desktop/element/`, `desktop/style/`, `desktop/desktoptest/`
* **Vertical Slices:**
  1. **`MIG-008a` — Pure-Go `internal/gpu` Core, HarfBuzz Typography, `desktop` Elements & `desktoptest`:**
     * Implement `internal/gpu` (`Scene` primitives: `Quad`, `Shadow`, `GlyphRun`, `Image`, `Clip`; shelf-packed `R8`/`RGBA8` `Atlas`; `Driver`; `gputest.Recorder`).
     * Implement `desktop/style` + `internal/desktop` `StyleSpec` projecting logical `float32` pixels into `layout.Style` at `QuantumScale = 64` (`1px = Unit(64)`).
     * Wire `github.com/go-text/typesetting` into `internal/desktop/text` (`TextShaper` + midpoint-snapping `TextHitTester` + glyph rasterizer into `gpu.Atlas` at `logicalPx * ScaleFactor` + embedded Go fallback fonts).
     * Build `desktop/element` (`View`, `Text`, `Button`, `ScrollView`, `Image`, `TextInput` backed by `internal/text.Controller`), `internal/desktop/{paint,engine,vdom}`, `desktop` VDOM tags, and `desktop/desktoptest` (`Scene` assertions + SVG visual dump).
  2. **`MIG-008b` — macOS Live Window (`platform/cocoa` + `gpu/metal` via `purego`):**
     * Implement `NSApplication` / `NSWindow` / `CAMetalLayer` / `NSTextInputClient` and instanced Metal SDF + atlas pipelines (`CGO_ENABLED=0`).
  3. **`MIG-008c` — Linux Live Window (`platform/wayland` + `platform/x11` + `gpu/vulkan` via `purego`):**
     * Implement runtime auto-detected Wayland (`WAYLAND_DISPLAY`, fractional HiDPI) and X11 (`DISPLAY` fallback) windowing + `xkbcommon` keyboard mapping sharing `internal/gpu/vulkan`.
  4. **`MIG-008d` — Windows Live Window (`platform/win32` + `gpu/d3d11` via `syscall`):**
     * Implement Win32 `HWND` + Per-Monitor DPI v2 + `IMM32` IME + Direct3D 11 / DXGI flip-model swapchain renderer.
* **Verification:** Headless `desktoptest` `gpu.Scene` & `gputest` suites (`go test -race ./...`), layout/text hit-test unit suites, and live 120fps multi-window desktop example apps sharing `kites`, `wind`, `flight`, and `form` logic with companion `term` apps.

---

### `MIG-009` *(Future / Optional)* — `webview` (Delegated Browser/IPC Port)
* **Goal:** Enable lightweight Desktop WebView (`WKWebView` / `WebView2` / `WebKitGTK`) and pure browser WASM apps using `kitex`, `core/dom`, and CSS-compiled `webview.Style` without linking `internal/layout`.
* **Concrete Tasks:**
  1. Implement `webview.Style` → CSS rule serializer and dirty DOM/attribute/style mutation batcher over IPC (and direct `syscall/js` adapter for in-browser WASM).
  2. Route incoming WebView DOM events (`data-kite-id`) through `core/dom` and `core/event.Dispatcher` for standard Go-side Capture → Target → Bubble handling.

---

### `MIG-010` *(Future / Optional)* — `native` (OS-Native Widget Port)
* **Goal:** Enable true OS-native control UIs (AppKit / Win32 / GTK4) laid out consistently across platforms by `internal/layout` (React Native / Yoga model).
* **Concrete Tasks:**
  1. Measure leaf native controls via intrinsic sizing hooks in `internal/layout` and apply resolved `(x, y, width, height)` frames + native visual properties in the `ApplyOSFrames` commit stage.
  2. Bridge native control signals into `core/event` for unified Capture → Target → Bubble propagation.

---

## 6. Open Decisions & Risk Register

| Topic | Options | Recommended Default |
| :--- | :--- | :--- |
| **Quantum `Unit` width (`MIG-001`)** | `int32` vs. `int64` | **Locked:** `type Unit int32` (`1 cell = Unit(1)` in `term`, `1 px = Unit(64)` in `desktop` — `int64` intermediate products, `InfiniteBlockSize = math.MaxInt32 / 4`, zero `SnapToGrid` flags). |
| **Desktop windowing + GPU binding (`MIG-008`)** | **100% Pure Go (`CGO_ENABLED=0`)** native OS backends (`purego` / `syscall`) vs. external `SDL3` + `wgpu-native` | **Locked:** Pure-Go `internal/gpu` (`Scene`, `Atlas`, `Driver` + `metal`, `vulkan`, `d3d11`) and `internal/desktop/platform` (`cocoa` on macOS, runtime auto-detected `wayland` + `x11` on Linux, `win32` on Windows) — zero external C shared libraries to bundle. |
| **Go module boundaries (`MIG-008`–`010`)** | Single `go.mod` at root (`CGO_ENABLED=0`) vs. nested `desktop/go.mod` | **Locked:** Single root `go.mod` with `CGO_ENABLED=0` so `desktop` directly shares `internal/{engine,layout,styler,text,gpu}` and cross-compiles cleanly from any OS. |
| **Backwards compatibility (`MIG-006`/`007`)** | Clean break on dedicated branch vs. legacy alias shims | Work on a dedicated multi-port branch for `MIG-004`+ with clean breaks and no `.go` files at the module root (`MIG-001`–`MIG-003` are 100% internal and non-breaking). |
| **Crisp desktop text quality (`MIG-008`)** | Grayscale alpha atlas vs. subpixel LCD AA / OS-native glyph rasterization (CoreText / DirectWrite) | Start with high-DPI grayscale + fractional horizontal subpixel positioning (standard on Retina/HiDPI), add platform rasterizers later for 1x DPI screens. |

---

## 7. Agent Execution Protocol & Parallel Wave Plan

To run autonomous coding agents in parallel git worktrees without merge conflicts or broken tests, execute the roadmap in these non-overlapping waves:

* **Wave 1 (3 Parallel Agents — Zero File Overlap, Zero Breaking Public Changes):**
  * **Agent 1A (`MIG-001`):** Migrate `internal/layout` (+ `internal/render` boundary) to `type Unit int32` with `int64` products, `InfiniteBlockSize = math.MaxInt32 / 4`, and `LayoutMetrics` (`1 cell = Unit(1)` in TUI). Verify `go test -timeout 30s -race ./internal/layout/... ./tests/...` and `testing.B` benchmarks.
  * **Agent 1B (`MIG-006` prep in-place):** Inside `extras/kitex` and `extras/form`, extract `kitex.Host` / `HostNode`, per-`Root` dirty scheduling, `kitextest` in-memory `Host`, and hook-first `form` *before* any folder moves.
  * **Agent 1C (`MIG-004` prep in-place):** Strip terminal control-byte fallbacks (`0x03`, `0x04`, `0x09`) out of `key/` into TUI input decoding, and decouple `animation/style.go` from pure `animation/`.
* **Wave 2 (Sequential on `internal/layout`):**
  * `MIG-002` (`TextShaper` injection) → `MIG-003` (`layout.Style` decoupling + `TextHitTester`).
* **Wave 3 (Core & Engine Contracts):**
  * `MIG-004` (`float32` `geom` + lean `dom` + `event` cleanup) + `MIG-005` (composable `internal/engine`, generic `internal/styler`, `devtools` `inspector.Target`, `internal/trace`).
* **Wave 4 (Single Atomic Package Move Pass):**
  * Execute `git mv` reorganization into the final layout (`kitex/`, `core/`, `term/{.,element,style,backend,termtest}`, `kites`, `wind`, `flight`, `form`, `x/stage`, `devtools/`, `internal/`), remove root `kite.go`, and update `examples/`, `website/wasm/*.go` (`npm run test:wasm`), `README.md`, and `AGENTS.md` / workspace skills in one pass.
* **Wave 5 (`MIG-008`):**
  * Build `desktop` + `internal/desktop` on top of the battle-tested multi-port core.
