---
title: Overview & Pipeline
description: The shared document event loop and rendering pipeline for Terminal and GFX.
---

Kite is a browser-inspired, in-memory UI framework for Go that shares one logical DOM, layout engine, event system, and reactive component model across multiple rendering **ports**. Today Kite ships a terminal port (`term`) and a GPU-accelerated graphics port (`gfx`), with web view and native ports planned (see [Choose a platform](../platforms/index.md)).

## Layered Architecture

Kite is organized into five layers where dependencies flow downward: shared layers never import a port, and ports sit side by side without importing each other. Adding a future `web` or `native` port simply adds another sibling in the Ports and Output layers.

![Kite layered architecture](../assets/architecture/layers.svg)

- **1. Your Application:** Composes port-neutral components, state, and host services with whichever port (`term`, `gfx`, or a future port) it mounts on.
- **2a. Reactive, Ecosystem & Platform:** `kitex`, the optional ecosystem libraries (`kites`, `wind`, `flight`, `form`, `x/stage`), and `platform/*` services (`platform/clipboard`, `platform/open`). Everything here depends only downward on `core/*` and `kitex`, so application logic runs unchanged across ports.
- **2b. Ports (independent siblings):** Each port (`term`, `gfx`, and future `web`/`native`) registers typed `kitex` tags in its `ui` subpackage, defines its own units and public `<port>/element` and `<port>/style` packages, and connects the document host to its engine. Public elements use `core/dom` and `core/event`; styles use neither. Neither package imports `internal/layout`, `internal/render`, or GPU drivers.
- **3. Core Contracts (`core/*`):** Interfaces, values and portable maths (`core/dom`,
  `core/mouse`, `core/composition`, `core/geom`, `core/color`, `core/scheduler`, `core/animation`,
  `core/clipboard`, `core/blob`, `core/datatransfer`) have no port dependencies. `core/event` uses the event base from
  `internal/dom`, which depends on `core/dom`, not on `core/event`.
- **4. Shared Engine (`internal/*`):** Implements the `core/*` contracts with a unit-agnostic frame loop (`internal/engine`), logical DOM implementation (`internal/dom`), 4-layer style cascade (`internal/styler`), and LayoutNG algorithms (`internal/layout`, `internal/text`).
- **5. Port Output:** Translates finished layout fragments into each target's native medium — a cell `FrameBuffer` and `term/backend/{uv,wasm,headless}` on Terminal, or an ordered `backend.Surface` frame, OS-native glyph rasterizers, and `Metal`/`Vulkan`/`Direct3D 11`/`WebGL2` drivers on GFX.

## The document event loop

`internal/term/runtime.Terminal` and `internal/gfx/runtime.Window` each own an
`internal/engine.Loop` and a rendering pipeline. The loop calls its `FrameDriver`
to run a frame. The terminal presents its document directly; GFX presents it
through a window, panel or popup handle.
Each native window, including each popup, runs its own loop. The app thread pumps OS events
and executes scheduled native calls. Offscreen windows can also step the loop explicitly.

`Post` queues raw input and `PostMacro` queues work from any goroutine. Neither waits for
execution. Buffered terminal input enters the same inbox in bounded batches. The loop takes
one discrete input in FIFO order, or one timer or message if no input is waiting. Each task
ends with a microtask checkpoint.

Both ports use `core/mouse` for `RawMouseEvent.Button` and `RawMouseEvent.Action`.
The `mouse.Action` values are `mouse.ActionDown` (zero), `mouse.ActionUp`, `mouse.ActionMove`
and `mouse.ActionWheel`. The action distinguishes dragging from a press and
identifies wheel input even when opposite deltas cancel. Both ports report focus through
`RawFocusEvent.Focused`, paste through `RawPasteEvent.Text` and key release through
`RawKeyEvent.Up`. GFX reports the color scheme in `RawThemeEvent.Theme`; terminals report
`RawColorSchemeEvent` and keep clipboard replies separate from pasted text.

**Author code** means any callback the loop invokes, including Kite's own element listeners.
Each listener, timer, posted task, animation frame callback and microtask enters a callback
scope. When the outermost callback returns, the loop performs a checkpoint. Checkpoints do
not nest: the active checkpoint drains the queue, including newly queued microtasks, to
exhaustion.

For native input, microtasks run between listeners, even on the same target. A direct
`DispatchEvent` outside a callback, including a call from a test, behaves the same way.
A `DispatchEvent` inside a listener or posted task runs its listeners without intervening
checkpoints. Their microtasks run after the outer callback returns. Dispatch borrows
buffers, callback scope and context from the owning loop. A document's immutable runtime
link provides that state for node events. The application uses its own loop. Neither loop
runs listeners on the OS pump.

Selection changes take effect immediately. The document loop queues one `selectionchange`
task while a notification is pending and clears the flag before invoking listeners. Scroll
notifications run after resize steps instead.

`Loop.frameDue` requires work and permission from the port. The terminal supplies its own
minimum frame interval. GFX keeps one backend token until work arrives. Token hints merge in
the inbox, preserving any repaint request. Each backend window pauses its display source while
a token is outstanding and remembers a tick during drawing. Hidden windows run tasks and
timers without animation frames. Pausing stops the loop until resume requests a repaint.

The first GFX display list is recorded while hidden. Its texture definitions enter the device
atlas without acquiring a drawable. Show presents the retained list first, after the platform
is ready. Surface changes revoke unused tokens and invalidate recordings by generation.
Discarded recordings still define their textures in the device atlas, but never draw.
Once drawing starts, the backend defers the native change until presentation finishes.
A shown surface with no retained list receives a repaint token immediately. This lets
Wayland commit a mapping buffer before the first compositor callback. All platforms
follow the same rule. `backend.ErrFrameNotShown` requests another full repaint without
waiting for a refresh. The third consecutive miss waits for a new tick and records the
error for the next `EndFrame`. A successful presentation resets the count. Other draw
errors do not trigger immediate retries.
See [display sources](../platforms/index.md#gfx-display-pacing).

## Update the rendering

1. **Continuous input:** Deliver the latest motion and summed wheel deltas for each compatible
   stream. `Loop.Coalesced()` exposes the original samples in arrival order during dispatch.
2. **Document updates:** Apply the latest resize and scale, deliver queued scroll events,
   account for media changes and advance animations. Run a snapshot of `RequestAnimationFrame`
   callbacks with one timestamp. Requests from those callbacks belong to a later frame.
   `Pipeline.Render` runs the following stages:
3. **Sync:** The engine walks dirty subtrees of the logical DOM — including closed UA shadow internals — and projects structural insertions and removals into the detached render tree, creating or removing render objects and propagating dirty flags.
4. **Style:** `internal/styler` walks dirty render objects and resolves sparse `Optional[T]` declarations, inheritance, and active pseudo-states into flat `style.Computed` structs.
5. **Layout:** Dirty subtrees run unit-agnostic LayoutNG formatting contexts in `internal/layout`, emitting a fresh tree of immutable `layout.Fragment` nodes while clean subtrees reuse cached fragments.
6. **Paint:** The port's paint engine walks the fragment tree, applying overflow clips, clamped scroll offsets, pre-resolved selection rectangles, and overlays to produce either a terminal cell `FrameBuffer` (`internal/term/paint`) or an ordered `backend.Surface` frame (`internal/gfx/paint`).
7. **Commit:** Terminal flushes a `backend.Buffer`. GFX submits a display list with
   `Window.EndFrame`. The renderer prepares textures and size, then calls `Draw`.
   The platform window presents the buffer and reports completion. A draw error
   also releases the frame. Surface changes wait as state until completion.

During GFX shutdown the app keeps polling until each window has presented its
last submitted frame, released its surface on the renderer and closed natively.
`Backend.WindowsClosed` reports this on the app thread. `Backend.Close` then
queues driver closure and joins the renderer.

The host sends canvas changes through `Window.SetCanvasColor`. The composed
window orders the fill before subsequent GPU draws and queues the native
background on the platform thread. Offscreen targets only record frames.

## GFX window commands

`platform.WindowSystem` starts, creates windows and polls synchronously on the app thread.
Each `platform.Window` queues native commands in call order, returning answers through
callbacks or events. Cocoa uses a common-mode selector, Windows a private message on
the hidden window, X11 and Wayland an eventfd, and web the browser event loop.
Published snapshots and native handles need no round trip. `Present` bypasses commands:
Cocoa uses its own presentation queue and other platforms present on the renderer.
The swapchain orders show, hide, role changes and close against outstanding frames.

Skyglow and web use `Renderer.Compose` to bind the platform window to a swapchain.
The composed window delivers callbacks in call order on the polling thread, even if a
backdrop answer needs GPU work. It negotiates alpha for the backdrop or window role,
reports capability changes and restores an opaque native backdrop on loss of support.
On Windows the GPU builds the composition chain without presenting and attaches it
just before the first present. Composition failures on a healthy device fall back to
an opaque HWND chain, redrawing the retained list if attachment failed. Device loss
and failures of the opaque chain remain errors.

## Live resize

Event loop rule, exception 2: the main thread may hold an interactive resize step
for the resizing window's successful presentation at the requested size and scale.
Posting geometry before a refresh opportunity lets an idle host draw immediately.
The deadline is one period at the screen's maximum refresh rate on macOS or the
window DC's vertical refresh rate on Windows, with 60 Hz as the fallback. A missed
frame leaves the old pixels anchored over the theme canvas. This bound releases a
window loop waiting for a native open. It does not interrupt native presentation.

Cocoa services only its private presentation queue inside the resize transaction.
Inside and outside resize, Cocoa tries the Vulkan queue lock without waiting.
A miss keeps the frame queued. Registration rechecks the lock so a concurrent
release cannot strand the frame. Unlock signals one coalesced retry when needed.
Windows presents on the renderer during the message.

## Shared Core vs. Terminal vs. GFX

Everything from DOM mutation through LayoutNG runs on the exact same shared engine. Units, typography, paint surfaces, and host bindings are owned cleanly by each port.

| Capability | Shared Core | Terminal (`term`) | GFX (`gfx`) |
| --- | --- | --- | --- |
| **Layout units** | Unit-agnostic quanta (`internal/layout`) | Terminal cells, `%`, `fr` (`term/style`) | Logical pixels (`style.Px`), `%`, `fr`, HiDPI-scaled (`gfx/style`) |
| **Formatting & controls** | Block, Flex, Grid, Inline, Table, List; UA shadow subtrees; `internal/text` | `term/element`: Box, Text, Input, TextArea, Select, Checkbox, Radio, Button, Form, Table, List, Dialog, Overlay | `gfx/element`: Box, Text, TextInput, TextArea, Select, Checkbox, Radio, Button, Progress, Image, Table, List, Dialog, Overlay |
| **Typography & rasterization** | Abstract `TextShaper` interface (`internal/layout/shaper.go`) | `uniseg` grapheme segmentation & cell widths (`internal/term/text`); terminal emulator draws glyphs | `CGO_ENABLED=0` OS-native rasterizers (CoreText, DirectWrite, FreeType) + pure-Go `COLRv0`/`COLRv1`/`sbix`/`CBDT`/vector fallback (`internal/gfx/text`) |
| **Paint surface** | Overflow clipping (ADR-011), clamped scroll (ADR-012), scrollbar gutters, selection rects | Cell `FrameBuffer` + single-pass root Unicode border junction resolver (`internal/term/paint`) | Ordered commands drawn into a `backend.Surface` from `Window.BeginFrame` (rects, rounded borders, shadows, images, glyph runs, clips, blends, backdrop filters), recorded by the public `backend.DisplayList` with first-use `Surface.DefineTexture` records and draws by `TextureID` (`internal/gfx/paint`, `gfx/backend`, `internal/gpu`) |
| **Output & hosts** | `internal/engine` frame loop & `core/scheduler` | `term/backend/{uv,wasm,headless}`; alternate screen or inline mode | Native windows (Cocoa, Wayland/X11, Win32) & browser canvas → **Metal**, **Vulkan**, **Direct3D 11**, **WebGL2**; `gfx/backend/headless` |
| **Animations** | `core/animation` tweens, easings, `RequestAnimationFrame`, `el.Animate` (ADR-021) | Imperative `el.Animate` (cells, colors, grid tracks) + `OnConnect` replay | Imperative `el.Animate` **plus** declarative paint-only `gfx/style.Animation` & `Transform` (layout-free, pauses when clipped offscreen) |
| **Port hooks** | Core hooks in `kitex` (`UseState`, `UseEffect`, `UseContext`, …) | 14 hooks in [Terminal hooks](../term/hooks.md) (`UseKey`, `UseKeyboard`, `UseFocus`, `UseViewportSize`, `UseColorScheme`, `UseTitle`, `UseClipboard`, …) | [GFX hooks](../gfx/hooks.md): `UseColorScheme` (`event.EventColorSchemeChange`) and `UseDocument` |
| **Inline CLI & scrollback** | — | `term.Options{Inline: true}`, `term.App.InsertAbove`, and `trail` (`<Static>`) | — |
| **Clipboard** | `core/clipboard` (Async Clipboard API: lazy `Read`/`ReadWith`, variadic `Write`, `clipboardchange`), `core/datatransfer` behind `event.ClipboardEvent.ClipboardData()`, `core/blob`, sanitized `text/html` | OSC 52 by default; optional OS clipboard via `platform/clipboard`; `term.WithStrictClipboard` and `ui.UseClipboard` | OS clipboard by default (`platform/clipboard`); overridable via `AppConfig.Clipboard`; `AppConfig.StrictClipboard` and `ui.UseClipboard` |
| **Headless testing** | `kitex/kitextest` (port-free component tests) | `term/termtest` over `term/backend/headless` (ANSI/HTML snapshots) | `gfx/gfxtest` over `internal/gpu/gputest` (scene queries & SVG dumps) |

### Terminal Port Highlights

Only table layout overlaps touching borders into shared seams under `BorderCollapse`.
After the tree paints, `PaintEngine.resolveBorders` runs once on the root surface. It joins
compatible cardinal neighbors (`┼`, `├`, `┬`) only when both cells were painted under computed
`BorderCollapse`. For ordinary boxes this changes glyphs, not layout. Border conflicts retain
"heaviest style wins" precedence. The hardware cursor is style-driven rather than provider-driven,
translating a collapsed `dom.Selection` into physical cell coordinates with the focused element's
cursor shape and blink style.

In **inline mode** (`term.Options{Inline: true}`), the viewport grows vertically to fit content without claiming the alternate screen. `term.App.InsertAbove(node)` lays out and commits detached subtrees permanently into terminal scrollback above the live region — the primitive powering `trail` and its Ink-compatible `<Static>` component (ADR-034; see [Inline CLI (Trail)](../term/trail.md)).

### GFX Port Highlights

GFX paints directly into an ordered command surface (`backend.Surface`, recorded by `backend.DisplayList`) paired with an incremental R8/RGBA8 texture atlas whose pages start at 512² per format and double up to 2048² as they fill. Text shaping resolves per-rune OS font fallbacks and rasterizes crisp monochrome masks and color emojis (`COLRv0`/`COLRv1`, `sbix`, `CBDT`) with zero CGO via CoreText on macOS, DirectWrite on Windows, and FreeType on Linux, falling back to a pure-Go vector rasterizer when needed (`KITE_GFX_RASTERIZER=native|go`). Four hardware drivers — `internal/gpu/metal`, `internal/gpu/vulkan`, `internal/gpu/d3d11`, and `internal/gpu/webgl` — consume the exact same scene representation, while native hosts in `internal/gfx/platform` (windowing only; each window exposes its drawing target as an `internal/gfx/handle` surface kind, and `host` pairs them with a driver to form the public `gfx/backend` app) handle HiDPI scaling, dark-mode detection, and caret-anchored IME candidate windows (`IMETarget`).

Alongside Kite's shared imperative `el.Animate` and `core/animation` tweens (see [Animation](../core/animation.md)), `gfx/style` provides paint-only `Transform` and declarative visibility-gated `Animation` values. These animate transforms, opacity, colors, borders, shadows, and outlines without dirtying layout and pause automatically whenever an element is clipped offscreen.

## Explore the Subsystems

Each major stage of the pipeline is covered in its own deep dive:

- **[DOM, Style & Events](./dom-style-events.md)** — Three-tree separation, closed UA shadow subtrees, scroll and overlay semantics, the four-layer style cascade, event propagation, and focus navigation.
- **[Layout Engine (LayoutNG)](./layout.md)** — `ConstraintSpace` propagation, port-defined quanta, immutable fragments, and all six formatting contexts including Terminal border collapse.
- **[Kitex Reconciler](./kitex-reconciler.md)** — Instances, scheduling, commit and effects.
- **[Reactive Layer & Tooling](./kitex-and-tooling.md)** — Components, ecosystem packages,
  DevTools and headless test harnesses.
