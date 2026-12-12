---
title: Overview & Pipeline
description: Layered architecture, the seven-stage frame loop, and how Terminal and GFX share one core engine.
---

Kite is a browser-inspired, in-memory UI framework for Go that shares one logical DOM, layout engine, event system, and reactive component model across multiple rendering **ports**. Today Kite ships a terminal port (`term`) and a GPU-accelerated graphics port (`gfx`), with web view and native ports planned (see [Choose a platform](../platforms/index.md)).

## Layered Architecture

Kite is organized into five layers where dependencies flow downward: shared layers never import a port, and ports sit side by side without importing each other. Adding a future `web` or `native` port simply adds another sibling in the Ports and Output layers.

![Kite layered architecture](../assets/architecture/layers.svg)

- **1. Your Application:** Composes port-neutral components, state, and host services with whichever port (`term`, `gfx`, or a future port) it mounts on.
- **2a. Reactive, Ecosystem & Platform:** `kitex`, the optional ecosystem libraries (`kites`, `wind`, `flight`, `form`, `x/stage`), and `platform/*` services (`platform/clipboard`, `platform/open`). Everything here depends only downward on `core/*` and `kitex`, so application logic runs unchanged across ports.
- **2b. Ports (independent siblings):** Each port (`term`, `gfx`, and future `web`/`native`) registers typed `kitex` tags, defines its own units and public `<port>/element` and `<port>/style` packages, and wires an engine host. Public element and style packages stay above engine internals — they speak `core/dom` and `core/event`, never importing `internal/layout`, `internal/render`, or GPU drivers.
- **3. Core Contracts (`core/*`):** Pure interfaces and geometry/event types (`core/dom`, `core/event`, `core/geom`, `core/scheduler`, `core/animation`, `core/clipboard`) with zero dependency on ports or engine internals.
- **4. Shared Engine (`internal/*`):** Implements the `core/*` contracts with a unit-agnostic frame loop (`internal/engine`), logical DOM implementation (`internal/dom`), 4-layer style cascade (`internal/styler`), and LayoutNG algorithms (`internal/layout`, `internal/text`).
- **5. Port Output:** Translates finished layout fragments into each target's native medium — a cell `FrameBuffer` and `term/backend/{uv,wasm,mock}` on Terminal, or an ordered `backend.Surface` frame, OS-native glyph rasterizers, and `Metal`/`Vulkan`/`Direct3D 11`/`WebGL2` drivers on GFX.

## The Seven-Stage Frame Pipeline

Every Kite application runs through a central **Engine** (`term.Engine` or `gfx.Engine`) built on the shared frame loop in `internal/engine`. Rather than repainting cells or pixels immediately when a property mutates, Kite marks fine-grained dirty flags and batches work into one predictable seven-stage pass per frame.

![Kite seven-stage rendering pipeline](../assets/architecture/pipeline.svg)

The active host decides when a frame begins. On Terminal, a TTY backend wakes `term.Engine` on input, resize, or scheduled timers; on GFX, each window's host goroutine drains its event inbox and steps the engine's frames (at most one frame in flight, paced by the GPU goroutine's frame-done event) while the app's main thread only pumps the OS, so a stalled OS modal loop never stops a window from laying out and drawing, while engines from `gfx/offscreen` step frames explicitly on demand. Once awake, the engine runs seven stages in strict order:

1. **Input & Coalesce:** Raw host events queued between frames are drained and coalesced just before dispatch (ADR-015). Intermediate pointer moves collapse into the latest position and rapid scroll wheel deltas sum together before the port's `Synthesizer` converts them into semantic DOM events and dispatches them through the tree.
2. **Task Drain:** The engine coordinates with `core/scheduler` to drain main-thread queues: budget-capped macrotasks, all pending microtasks (such as resolved `core/promise` callbacks), and a single per-frame snapshot of `RequestAnimationFrame` callbacks sharing one host timestamp. Dirty `kitex` components reconcile here. `UseLayoutEffect` runs synchronously right after reconciliation (before Sync), whereas `UseEffect` is deferred via `PostMacro` to flush at the start of the next frame's Task Drain (ADR-026).
3. **Sync:** The engine walks dirty subtrees of the logical DOM — including closed UA shadow internals — and projects structural insertions and removals into the detached render tree, creating or removing render objects and propagating dirty flags.
4. **Style:** `internal/styler` walks dirty render objects and resolves sparse `Optional[T]` declarations, inheritance, and active pseudo-states into flat `style.Computed` structs.
5. **Layout:** Dirty subtrees run unit-agnostic LayoutNG formatting contexts in `internal/layout`, emitting a fresh tree of immutable `layout.Fragment` nodes while clean subtrees reuse cached fragments.
6. **Paint:** The port's paint engine walks the fragment tree, applying overflow clips, clamped scroll offsets, pre-resolved selection rectangles, and overlays to produce either a terminal cell `FrameBuffer` (`internal/term/paint`) or an ordered `backend.Surface` frame (`internal/gfx/paint`).
7. **Commit:** The finished frame crosses the output boundary. Terminal flushes a generic `backend.Buffer` to `term/backend/{uv,wasm,mock}`; GFX sends dirty texture atlas pages through `Backend.UploadTextures` and submits the frame with `Window.EndFrame`; the backend wraps each window with a swapchain it creates on the first frame, never the platform (Metal, Vulkan, Direct3D 11, or WebGL2).

## Shared Core vs. Terminal vs. GFX

Everything from DOM mutation through LayoutNG runs on the exact same shared engine. Units, typography, paint surfaces, and host bindings are owned cleanly by each port.

| Capability | Shared Core | Terminal (`term`) | GFX (`gfx`) |
| --- | --- | --- | --- |
| **Layout units** | Unit-agnostic quanta (`internal/layout`) | Terminal cells, `%`, `fr` (`term/style`) | Logical pixels (`style.Px`), `%`, `fr`, HiDPI-scaled (`gfx/style`) |
| **Formatting & controls** | Block, Flex, Grid, Inline, Table, List; UA shadow subtrees; `internal/text` | `term/element`: Box, Text, Input, TextArea, Select, Checkbox, Radio, Button, Form, Table, List, Dialog, Overlay | `gfx/element`: View, Text, TextInput, TextArea, Select, Checkbox, Radio, Button, Progress, Image, Table, List, Dialog, Overlay |
| **Typography & rasterization** | Abstract `TextShaper` interface (`internal/layout/shaper.go`) | `uniseg` grapheme segmentation & cell widths (`internal/term/text`); terminal emulator draws glyphs | `CGO_ENABLED=0` OS-native rasterizers (CoreText, DirectWrite, FreeType) + pure-Go `COLRv0`/`COLRv1`/`sbix`/`CBDT`/vector fallback (`internal/gfx/text`) |
| **Paint surface** | Overflow clipping (ADR-011), clamped scroll (ADR-012), scrollbar gutters, selection rects | Cell `FrameBuffer` + single-pass root Unicode border junction resolver (`internal/term/paint`) | Ordered commands drawn into a `backend.Surface` from `Window.BeginFrame` (rects, rounded borders, shadows, images, glyph runs, clips, blends, backdrop filters), recorded by the public `backend.DisplayList`, + texture pages sent through `Backend.UploadTextures` (`internal/gfx/paint`, `gfx/backend`, `internal/gpu`) |
| **Output & hosts** | `internal/engine` frame loop & `core/scheduler` | `term/backend/{uv,wasm,mock}`; alternate screen or inline mode | Native windows (Cocoa, Wayland/X11, Win32) & browser canvas → **Metal**, **Vulkan**, **Direct3D 11**, **WebGL2**; `gfx/offscreen` |
| **Animations** | `core/animation` tweens, easings, `RequestAnimationFrame`, `el.Animate` (ADR-021) | Imperative `el.Animate` (cells, colors, grid tracks) + `OnConnect` replay | Imperative `el.Animate` **plus** declarative paint-only `gfx/style.Animation` & `Transform` (layout-free, pauses when clipped offscreen) |
| **Port hooks** | Core hooks in `kitex` (`UseState`, `UseEffect`, `UseContext`, …) | 13 hooks in [Terminal hooks](../term/hooks.md) (`UseKey`, `UseKeyboard`, `UseFocus`, `UseViewportSize`, `UseColorScheme`, `UseTitle`, …) | [GFX hooks](../gfx/hooks.md): `UseColorScheme` (`event.EventColorSchemeChange`) and `UseDocument` |
| **Inline CLI & scrollback** | — | `term.Options{Inline: true}`, `Engine.InsertAbove`, and `trail` (`<Static>`) | — |
| **Clipboard** | `core/clipboard` & multi-MIME `event.ClipboardEvent` | OSC 52 by default; optional OS clipboard via `platform/clipboard` | OS clipboard by default (`platform/clipboard`); overridable via `AppConfig.Clipboard` |
| **Headless testing** | `kitex/kitextest` (port-free component tests) | `term/termtest` over `term/backend/mock` (ANSI/HTML snapshots) | `gfx/gfxtest` over `internal/gpu/gputest` (scene queries & SVG dumps) |

### Terminal Port Highlights

Because terminal borders occupy whole character cells, Terminal's layout metrics enable **border collapse**: touching cell and row borders overlap onto shared coordinates, and after the entire fragment tree paints onto the root surface, `PaintEngine.resolveBorders` runs one global pass to merge cardinal neighbors into crisp Unicode junctions (`┼`, `├`, `┬`) using a "Heaviest Style Wins" rule (ADR-006). The hardware cursor is style-driven (ADR-031) rather than provider-driven, translating a collapsed `dom.Selection` into physical cell coordinates with the focused element's cursor shape and blink style.

In **inline mode** (`term.Options{Inline: true}`), the viewport grows vertically to fit content without claiming the alternate screen. `Engine.InsertAbove(node)` lays out and commits detached subtrees permanently into terminal scrollback above the live region — the primitive powering `trail` and its Ink-compatible `<Static>` component (ADR-034; see [Inline CLI (Trail)](../term/trail.md)).

### GFX Port Highlights

GFX paints directly into an ordered command surface (`backend.Surface`, recorded by `backend.DisplayList`) paired with an incremental R8/RGBA8 texture atlas whose pages start at 512² per format and double up to 2048² as they fill. Text shaping resolves per-rune OS font fallbacks and rasterizes crisp monochrome masks and color emojis (`COLRv0`/`COLRv1`, `sbix`, `CBDT`) with zero CGO via CoreText on macOS, DirectWrite on Windows, and FreeType on Linux, falling back to a pure-Go vector rasterizer when needed (`KITE_GFX_RASTERIZER=native|go`). Four hardware drivers — `internal/gpu/metal`, `internal/gpu/vulkan`, `internal/gpu/d3d11`, and `internal/gpu/webgl` — consume the exact same scene representation, while native hosts in `internal/gfx/platform` (windowing only; each window exposes its drawing target as an `internal/gfx/handle` surface kind, and `host` pairs them with a driver to form the public `gfx/backend` app) handle HiDPI scaling, dark-mode detection, and caret-anchored IME candidate windows (`IMETarget`).

Alongside Kite's shared imperative `el.Animate` and `core/animation` tweens (see [Animation](../core/animation.md)), `gfx/style` provides paint-only `Transform` and declarative visibility-gated `Animation` values. These animate transforms, opacity, colors, borders, shadows, and outlines without dirtying layout and pause automatically whenever an element is clipped offscreen.

## Explore the Subsystems

Each major stage of the pipeline is covered in its own deep dive:

- **[DOM, Style & Events](./dom-style-events.md)** — Three-tree separation, closed UA shadow subtrees, scroll and overlay semantics, the four-layer style cascade, event propagation, and focus navigation.
- **[Layout Engine (LayoutNG)](./layout.md)** — `ConstraintSpace` propagation, port-defined quanta, immutable fragments, and all six formatting contexts including Terminal border collapse.
- **[Reactive Layer & Tooling](./kitex-and-tooling.md)** — `kitex` reflection-free reconciliation, lock-safe threading, port-neutral ecosystem packages, DevTools, and headless test harnesses.
