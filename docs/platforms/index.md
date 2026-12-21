---
title: Choose a platform
description: Compare Kite's terminal and GFX ports, see what code you can share between them, and find the guide for each.
---

Kite is one component and event model with several **ports**. A port supplies the elements, style values, layout units, and host (window, terminal, or canvas) for one kind of screen. Everything above the port is shared.

| Port | Package | Renders to | Status |
| --- | --- | --- | --- |
| **Terminal** | `term` | A terminal through `term/backend/uv`, or a browser canvas through `term/backend/wasm` | Available |
| **GFX** | `gfx` | A desktop window on macOS (Metal, or opt-in Vulkan), Linux (Wayland/X11 + Vulkan), and Windows (Win32 + Direct3D 11), or a browser WebGL2 canvas | Available |
| **Web view** | — | An embedded browser view | Planned; no API yet |
| **Native** | — | Platform-native controls | Planned; no API yet |

GFX is the port where Kite draws every pixel itself, with its own layout engine and GPU renderer. A web view port would delegate drawing to an embedded browser, and a native port to the operating system's controls.

## Mouse conventions

GFX reads the double-click interval from `NSEvent.doubleClickInterval` on macOS,
`GetDoubleClickTime` on Windows, and the GNOME mouse `double-click` setting via
portal or `gsettings` on X11 and Wayland. The title bar shares the document interval.
Zero selects 500 ms, also the terminal, web and headless default. Headless tests
can set `Config.Traits.DoubleClickInterval` and `Config.Traits.ContextMenuTiming`.
Secondary-button menus open on release on Windows and on press elsewhere (Auto).

## Headless rendering

`term/backend/headless` records terminal frames. `gfx/backend/headless` uses the
same window and frame lifecycle as desktop GFX without an OS window. `GPUNone`
needs no graphics device. `GPURecord` lends lists to `Config.OnFrame` during
each draw. Set `Config.KeepLast` to retain a copy per window.
`GPUOffscreen` uses Metal on macOS, Vulkan on Linux or Direct3D 11 on Windows.

`Capture` records a fresh display list and supports SVG on every GFX backend.
Only headless `GPUOffscreen` advertises `CapCapture` for device pixels. Native
swapchains and web canvases leave `Frame.Image` nil.

Headless windows advertise `CapOutboundDrag`. `Driver.PendingOutboundDrag`
shows the drag the app handed to the simulated OS and
`Driver.CompleteOutboundDrag` ends it with the effect a receiver performed, so
tests cover the whole path to `dragend`. `Driver.NoOutboundDrag` simulates a
backend without it.

## Live resize

Frames stay at the top left at their recorded scale. Uncovered pixels use the theme
canvas, clear for see-through backdrops.

- macOS: `CAMetalLayer` uses top-left gravity. Cocoa pumps pending presentations in
  the resize transaction for one screen refresh at most while waiting for a frame.
  Only the Metal driver sets `presentsWithTransaction`, so its frames land inside
  that transaction. MoltenVK presents outside it: a frame that misses the step shows
  the canvas strip briefly (top-left anchoring only).
- Windows: `WM_SIZE` waits up to one refresh during interactive sizing. HWND buffers
  use no scaling. DirectComposition uses a buffer-sized visual without a transform.
- Wayland: the committed buffer determines the surface size. There is no resize wait.
- X11: north-west bit gravity preserves content. The server fills exposed pixels
  from the window background without synchronizing with the client.

## GFX display pacing

| Platform | Source | Fallback |
| --- | --- | --- |
| macOS | Per-view `CADisplayLink` (14+) | `CVDisplayLink` on earlier systems |
| Windows | DXGI frame-latency waitable object | Display-rate timer without a usable handle |
| Wayland | `wl_surface.frame` on the default queue | `wp_presentation` if registration fails |
| X11 | X Present `NotifyMSC` completion | RandR-rate timer without Present |
| Browser | `requestAnimationFrame` | None |

A window holding a frame token requests no further ticks. Hidden windows receive none.
The two timer fallbacks use 60 Hz if the display frequency is unknown.

## What you share between ports

These packages never import a port, so the same code runs on every port.

- **Components and hooks:** `kitex` (`FC`, `FCC`, `UseState`, `UseEffect`, context, refs, error boundaries).
- **State and data:** `kites` for application state, `wind` for queries and mutations, `flight` for stack navigation, `form` for validation.
- **Event model:** capture, target, and bubble through `core/dom`, with the same `core/event` key and mouse types.
- **Logical DOM:** `core/dom` nodes, identity, traversal, scrolling, and selection.
- **Colour maths:** `core/color` provides WCAG 2 contrast and source-over compositing.
- **Core services:** `core/promise`, `core/scheduler`, `core/animation`, `core/clipboard`, `core/menu`, `core/theme`, and `core/tray` contracts.

## What belongs to a port

Each port has its own elements and style package, because a terminal cell and a pixel are not interchangeable. Share component logic; keep the view layer per port.

| | Terminal | GFX |
| --- | --- | --- |
| Entry point | `term.New` + `ui.CreateRoot` + `app.Run` | a backend (`skyglow.New`, `web.New`) passed to `gfx.New` |
| Elements and tags | `term/element`, `term/ui` (`ui.Box`), `ui.Button`, … ([Elements](../term/elements.md)) | `gfx/element`, `gfx/ui` (`ui.Box`), `ui.Button`, … ([Elements](../gfx/elements.md)) |
| Style package | `term/style` ([Styling](../term/styling.md)) | `gfx/style` ([GFX styling](../gfx/styling.md)) |
| `BackgroundClip` | Whole cells | Pixel bounds with inner corner radii |
| Layout units | Terminal cells, `%`, `fr` | `style.Px`, `style.Pct`, `style.Fr` |
| Layout modes | Block, inline, flex, grid, table, list | Block, inline, flex, grid, table, list |
| Form controls | Input, textarea, select, checkbox, radio, label | Text input, textarea, select, button, checkbox, radio, label, progress |
| Other elements | Lists, tables, dialogs, overlays, canvas | Lists, tables, dialogs, image, overlay |
| Clipboard | OSC 52 by default; `platform/clipboard` for the OS clipboard; `term.WithStrictClipboard` applies the W3C permission policy; `ui.UseClipboard` ([Clipboard](clipboard.md)) | OS clipboard by default; `AppConfig.Clipboard` overrides it and `AppConfig.StrictClipboard` applies the W3C permission policy ([Services](../gfx/services.md#clipboard)); `ui.UseClipboard` |
| Menus, system tray & tray panels | `core/menu` / `core/tray` contracts; standalone `platform/tray` for OS tray | Native menu bars, context menus (with Kite overlay fallback), system tray, and floating tray panels via `gfx.App` |
| OS theme & native backdrops | `core/theme` contract | Live OS theme/accent/accessibility (`UseTheme`), app-level Light/Dark overrides, `style.Q().Backdrop(...)`, and native backdrops (macOS vibrancy / Liquid Glass, Windows 11 Mica & Acrylic, Wayland `ext-background-effect-v1` / KDE blur) |
| In-window application menu | — | `ui.AppMenu` slot uses `WindowConfig.AppMenu` (Auto, None, Bar, Button or TitleBar); the OS bar follows the focused window's menu; Alt / F10 focus and `&` access keys on Windows and Linux (`Traits.MenuBarAltKeys`), none on macOS ([Menus & tray](../gfx/menus-and-tray.md#the-app-menu-slot)) |
| Custom titlebars & window controls | — | `WindowConfig.TitleBar` (`Area` Native / Overlay / None, `Controls` Auto / Native / Managed): macOS full-size content view with native traffic lights, Win32 `WM_NCCALCSIZE`, frameless Wayland/X11; the `ui.TitleBar` slot with `TitleBarRenderer` / `WindowControlsRenderer`, drag, double-click and right-click conventions from `Traits`, edge resizing for `None`; `WindowHandle.StartDrag` / `StartResize` / `RequestClose` / `ShowWindowMenu`, and the shared `Maximize` / `ToggleMaximize` / `Minimize` / `Restore` ([Services](../gfx/services.md#custom-titlebars-and-window-controls)) |
| Windows Snap Layouts on drawn controls | — | `CapHitTestRegions`: a bound maximize control reports `HTMAXBUTTON` from Win32 `WM_NCHITTEST` (minimize `HTMINBUTTON`, close `HTCLOSE`), so hovering it shows the Snap flyout. Other backends ignore the published regions |
| Native controls under an overlaid titlebar | — | `CapOverlayControls`: macOS keeps the traffic lights; elsewhere `Controls` resolves to Managed |
| Window state | — | [Window handles and state](../gfx/services.md#window-handles-and-state) |
| Window transparency & opacity | — | `BackdropTransparent` (see-through without a material; the root background spreads over the canvas, the theme canvas color shows only on opaque windows), whole-window `SetOpacity` / `WindowState.Opacity` (native where supported, client-side root layer fallback), `Theme.ReducedTransparency` + `style.Q().ReducedTransparency()`, typed per-OS overrides (`MacOS`/`Windows`/`Linux` config fields) ([Services](../gfx/services.md)) |
| Browser build | `backend/wasm` canvas | `gfx.App` on the `web` backend, `GOOS=js GOARCH=wasm` (WebGL2; trays are in-memory) |
| Headless testing | `term/termtest` ([Testing](../term/testing.md)) | `gfx/gfxtest` ([Testing GFX apps](../gfx/testing.md)) |
| Component-only testing | `kitex/kitextest` | `kitex/kitextest` |
| Inline CLI with scrollback | `trail` | — |
| Text rasterization | Terminal emulator fonts (`uniseg` grapheme cell widths) | Native OS rasterizers (macOS CoreText, Windows DirectWrite, Linux FreeType) with pure-Go fallback (`KITE_GFX_RASTERIZER=native\|go`) |
| Web inspector (DevTools) | Supported | Supported |

A dash means the port does not offer the feature today.

### GFX backend capabilities

Platforms expose native drawing targets without importing GPU packages. The backend
pairs the platform with Metal or Vulkan on macOS, Vulkan on Wayland and X11, Direct3D 11
on Windows or WebGL2 in the browser. Skyglow and web both use `Renderer.Compose` to bind
each platform window to a swapchain. `Window.BeginFrame` returns a pooled `backend.Surface`
or nil without a token. `Window.EndFrame` submits the viewport and scale for drawing.

The renderer opens the drawing surface for transparency negotiation or drawing. A native
see-through backdrop stays active while the renderer checks support. The first answer and
changes arrive as `RawCapsChangeEvent`. Unsupported alpha clears `CapBackdrop`, sets the
native backdrop to opaque and restores an opaque canvas without changing the requested
backdrop. Each driver answers from the real capability: Metal from its `CAMetalLayer`,
Vulkan from the surface's `supportedCompositeAlpha`, WebGL2 from the context's alpha
attribute, and Direct3D 11 by building and validating the DirectComposition chain.

Each window calls `Surface.DefineTexture` before its first glyph or image draw by `TextureID`.
Skyglow windows share one device atlas. Each browser canvas has a separate WebGL2 device
and atlas. The renderer retains definitions from discarded frames and applies the hidden
first frame's definitions before show. Pending pixels reach the device before drawing.

Each GFX window reports its optional features through `Window.Capabilities`. The backend
publishes the complete `backend.Caps` snapshot before posting `RawCapsChangeEvent` to that
window's `backend.Inbox`. The window loop uses the event's `Caps` field because the cached
snapshot may already reflect a later change. Tray support changes arrive through
`Backend.PollEvents`.

Two windows of the same app can have different capabilities, fallbacks and warnings. For
example, `SetOpacity` falls back to a client-side root layer where the OS cannot apply it.
Wayland and X11 report application menu support only while a KDE global menu host is active.
When the registrar starts or stops, the window resolves its menu presentation and reports
one `ChangedAppMenu` state change without an app restart.

App popups and managed menus can use overlays on every backend. Browser popups
always use overlays in the parent document, never a separate canvas.

For the first browser window, set `web.Config.Canvas` to a canvas ID or leave it
empty to use the first canvas on the page. Place `<canvas data-kite-window>`
elements where you want additional windows. Each takes the first unused slot in
document order. If no canvas is available, the backend appends one to `<body>`.
Closing a window releases its slot and removes only a canvas the backend created.

| Capability | macOS (Cocoa) | Windows (Win32) | Wayland | X11 | Browser (web) |
| --- | --- | --- | --- | --- | --- |
| Input method (IME) caret | Yes | Yes | Yes | XIM spot location | Yes |
| Inline preedit | Yes | Yes | Yes (`text-input-v3`) | XIM preedit callbacks | Yes |
| IME commit as typing | Yes | Yes | Yes | XIM input context | Yes |
| Application menu | Yes | — | KDE global menu | KDE global menu | — |
| Native context menu | Yes | — | — | — | — |
| Window system menu | — | Yes | Yes | — | — |
| Panels (show/hide, anchor, pin) | Yes | Yes | Yes | Yes | — |
| Client-to-screen coordinates | Yes | Yes | — | Yes | — |
| Window placement | OS | OS | OS | OS | Canvas slots |
| Child popup windows (`WindowOptions.Parent`) | — | — | Yes | — | Overlays only |
| OS theme and color scheme | Yes | Yes | Yes | Yes | Yes |
| Backdrop (`BackdropTransparent` and materials) | Yes | Yes | Yes | `BackdropTransparent` with an ARGB visual | `BackdropTransparent` when created with it |
| Whole-window opacity | Yes | Yes | Yes | Yes | Yes |
| Accessibility (`CapAccessibility`: the ARIA tree and `AriaNotify` announcements reach assistive technology, which can press, focus and scroll nodes back through `RawAccessibilityActionEvent`; the headless backend records `Driver.AccessibilityTree`, `Announcements` and `SendAccessibilityAction`) | Yes (`NSAccessibility`) | Yes (UI Automation COM providers) | Yes (AT-SPI2 over D-Bus) | Yes (AT-SPI2 over D-Bus) | Yes (visually hidden ARIA DOM mirror) |
| External file drop (`RawDropEvent` into the `drag*` / `drop` events) | Yes (`NSDraggingDestination`) | Yes (`WM_DROPFILES`, delivered as one drop) | — (no `wl_data_device` binding yet) | Yes (XDND v5, `text/uri-list`) | Yes (`dragenter` / `dragover` / `drop`) |
| Outbound drag-and-drop (an in-app drag that leaves the window continues in other apps, then fires `dragend`; `CapOutboundDrag`, `Window.StartOutboundDrag`) | Yes (`NSDraggingSession`) | Yes (OLE `DoDragDrop`) | — (needs the input serial) | Yes (XDND v5 source) | — (a canvas cannot drag out of the page) |
| Runtime titlebar style | Yes | Yes | Yes | Yes | — |
| Window controls (drag, resize, min/max) | Yes | Yes | Yes | Yes | — |
| Live size, size limits, resizable | Yes | Yes | Yes | Yes | — |
| Window position and centering | Yes | Yes | — | Yes | — |
| Current monitor (`Display`) | Yes | Yes | — | Yes | — |
| Live always on top | Yes | Yes | — | Yes | — |
| Fullscreen | Yes | Yes | Yes | Yes | — |
| Maximize, minimize, restore | Yes | Yes | Yes | Yes | — |
| Occlusion | AppKit | — | — | — | Page Visibility API |
| Focus and request attention | Yes | Yes | Yes | Yes | — |

A document is visible when shown, not minimized and not fully occluded. Browser
occlusion tracks a hidden page, not a canvas covered by another element.

| Platform | Reported display states |
| --- | --- |
| Cocoa | Normal, minimized, maximized, fullscreen |
| Win32 | Normal, minimized, maximized, fullscreen |
| Wayland | Normal, maximized, fullscreen |
| X11 | Normal, minimized, maximized, fullscreen |
| Web | Normal, fullscreen |

Minimization takes precedence over fullscreen, then maximization. A platform
that cannot read the state reports unknown. Wayland does not confirm minimize
requests or expose window position, so `PositionKnown` stays false. Focus and
attention need `xdg-activation` and compositors may only highlight the window.
On X11 `Display` describes the whole screen, not one monitor, and the window
manager confirms size, position and fullscreen. Browser canvases report their
fullscreen status but do not own a native window.

A presentation setting such as `WindowConfig.ContextMenu` asks for the OS (`PresentNative`) or Kite (`PresentManaged`) to handle a slot, or leaves the choice to the platform (`PresentAuto`). Whether a native menu is available comes only from the capability rows above (for context menus, "Native context menu"), never from the OS name: where it is missing, `PresentNative` falls back to `PresentManaged` and records a warning.

### GFX environment variables

Each entry point reads only its own variables. `skyglow.New` captures the process environment once and resolves the backend variables against `skyglow.Config`; `gfx.New` resolves the app variables against `gfx.AppConfig`. The precedence is **explicit field > environment variable > auto-detect**: a program that sets a specific value cannot be overridden by the user, and a field left at `Auto` may be. An invalid environment value produces a warning and falls back to auto; an invalid explicit field is an error from `skyglow.New` or `gfx.New`. Set `KITE_GFX_DEBUG=1` (or `Diagnostics.Debug: gfx.ToggleOn`) to print the resolved app config, with the source of every value (`option`, `env` or `auto`), and its warnings to stderr. `App.ResolvedConfig()` returns the same data, and `skyglow.Backend.Warnings()` lists the backend's warnings. The browser backend (`gfx/backend/web`) reads no environment variables.

These variables are a diagnostic interface, not stable public API. They choose which backend, driver or diagnostic runs, never how an app looks or behaves.

| Variable | Read by | Maps to | Values |
| --- | --- | --- | --- |
| `KITE_GFX_BACKEND` | `skyglow.New` | `skyglow.Config.DisplayBackend` | `wayland`, `x11` (Linux only) |
| `KITE_GFX_DRIVER` | `skyglow.New` | `skyglow.Config.Driver` | `metal`, `vulkan` (macOS); `vulkan` (Linux); `d3d11` (Windows) |
| `KITE_WAYLAND_DECOR` | `skyglow.New` | `skyglow.Config.WaylandDecoration` | `ssd`, `libdecor`, `builtin`, `none` (Wayland only) |
| `KITE_VULKAN_VALIDATION` | `skyglow.New` | `skyglow.Config.GPUValidation` | `1`/`true`/`on`/`yes` enables, `0`/`false`/`off`/`no` disables |
| `KITE_GFX_RASTERIZER` | `gfx.New` | `AppConfig.Renderer.Rasterizer` | `native`, `go` |
| `KITE_GFX_DEBUG` | `gfx.New` | `AppConfig.Diagnostics.Debug` | `1`/`true`/`on`/`yes` enables, `0`/`false`/`off`/`no` disables |

`DISPLAY`, `WAYLAND_DISPLAY`, `GTK_THEME`, `GDK_SCALE`, `QT_SCALE_FACTOR`, `LIBDECOR_PLUGIN_DIR` and `XDG_CURRENT_DESKTOP` are OS detection inputs captured by `skyglow.New` into the same snapshot and passed to the platform code; they are not configuration.

The glyph rasterizer is process-wide: `AppConfig.Renderer.Rasterizer` (and `KITE_GFX_RASTERIZER`) applies to every app in the process, and the last app created wins. The GPU driver, validation layers, Linux display server and Wayland decorations belong to the backend's config, not to `AppConfig`.

### Creation-time and live window settings

Every `WindowConfig` and `PanelConfig` field is documented as either **creation** (applied when the surface opens, never changed afterwards) or **live** (changeable later through a setter on `WindowHandle` / `PanelHandle`). Live fields: `Title` (`SetTitle`), `Width` / `Height` (`SetSize`), `MinWidth` / `MinHeight` (`SetMinSize`), `MaxWidth` / `MaxHeight` (`SetMaxSize`), `FixedSize` (`SetResizable`), `AlwaysOnTop` (`SetAlwaysOnTop`), `TitleBar` (`SetTitleBar`; the `WindowState.TitleBar` field holds the resolved area and controls presentation), `Backdrop` (`SetBackdrop`), `ColorSchemePreference` (`SetColorSchemePreference`), `Menu` (`SetMenu`), `AppMenu` (`SetAppMenuForm`; `WindowState.AppMenuForm` reports the resolved form and `WindowState.AppMenu` reports OS hosting), `ContextMenu` (`SetContextMenuPresentation`; the `WindowState.ContextMenu` field holds the resolved presentation) and, on panels, `Pinned` (`SetPinned`). Whole-surface opacity has no config field and is live only (`SetOpacity`). Every live field also has a field in `WindowState`, which reports the value in effect after fallbacks; `Config()` returns the value that was asked for. `WindowConfig.CloseAction` is creation-only, and a `closerequest` listener can prevent the default action.

Live setters (backdrop, opacity, color-scheme preference, titlebar style, title, visibility, maximize/minimize) return nothing and may be called from any goroutine; native effects run on the main thread and document changes on the window's host goroutine. They go through the same resolution as creation-time settings, so they get the same checks and capability fallbacks. A fallback (for example `SetBackdrop` on a backend without backdrop support) is applied and recorded as a warning, an operation the backend cannot perform (`Maximize` without window controls) is skipped and recorded as a warning, and an invalid value (NaN opacity, an unknown enum) is ignored and recorded as a warning. The outcome is visible in `State()` and in the `statechange` notification. Warnings show up in `App.ResolvedConfig()` and in the `KITE_GFX_DEBUG` output.

### GFX event loop

GFX separates the OS pump from application callbacks and window work:

| Goroutine | Count | Job |
| --- | --- | --- |
| Main thread | 1 | Poll, app events, one action snapshot and lifecycle |
| Async startup | 1 | `OnStart` can await `Open` and use `app.Update` for app state |
| App loop | 1 | Tray clicks, `quitrequest` and `stop`, with microtask checkpoints |
| Host (window loop) | 1 per window | drains the window's inbox, dispatches input, runs Kitex/DOM work, style, layout and paint into a `DisplayList` (`BeginFrame`/`EndFrame`), paces frames |
| GPU | 1 per backend | open and resize surfaces, upload textures, draw and submit in FIFO order |

`App.Run` owns the main thread and loops on `Backend.PollEvents(until, buf)`, which waits for the OS and returns only app events: `RawQuitRequestEvent` (the OS asks the app to quit: Cmd+Q or the Dock on macOS, a Windows session ending), `RawDisplayLostEvent` (the X11 or Wayland connection is gone) and `RawTraySupportEvent`. The app quits on the first two by default. Every event of a window (input, resize, focus, visibility, close request, window state, capability change, frame token) goes to that window's `backend.Inbox`, posted from OS callbacks (modal loops included) or by the backend's frame state machine. `Inbox.Post` never blocks and does not wake `PollEvents`. `Backend.Wake` ends a wait early. The host owns `BeginFrame`, `EndFrame` and
`SetCanvasColor`. Every window dispatches native commands from any goroutine. Answers run
in call order per window on the thread that calls `Backend.PollEvents`. The app polls until
`Backend.WindowsClosed()` confirms native teardown. `Window.Size` supplies the initial
viewport; the host uses its own resize state for subsequent frames.

`Traits.StayAfterLastWindow` keeps macOS apps alive without windows. Linux, Windows and web
request a quit at the last window. A tray suppresses that policy. OS requests can be refused;
display loss and context cancellation cannot. `Traits.QuitDeadline` defaults to five seconds
for window votes. See [App lifecycle](../gfx/services.md#app-lifecycle).

A display source paces each window. `RawBeginFrameEvent` permits one frame; ticks pause
while the host holds the token. A `Repaint` hint makes a clean document due. The first list
stays undrawn until show, including the first Wayland configure acknowledgement. The backend
revokes recordings across surface changes and defers those changes during drawing.

| Platform | PollEvents waits with | Wake |
| --- | --- | --- |
| macOS | `nextEventMatchingMask:untilDate:` | posts an application-defined `NSEvent` |
| Windows | `MsgWaitForMultipleObjectsEx` + `PeekMessage` | posts a private `WM_APP` message |
| X11, Wayland | `ppoll` on the display fds and a wake eventfd | writes the eventfd |
| Web | an internal channel and a timer | non-blocking channel send |

During live resize, window moves and menu tracking, native callbacks keep delivering
window events even when `PollEvents` cannot return. Windows, X11, Wayland and web
present and complete on the renderer. Cocoa queues a main-thread selector in common
run-loop modes and presents inside a Core Animation transaction. Metal retains the
scheduled drawable until presentation; MoltenVK serializes queue submits and presents.

On quit the app pumps OS events and pending presentations until all asynchronous
window closes complete. The renderer frees each surface before native closure, then
closes the driver as its last job before `Backend.Close` returns.

Nothing on a host loop waits for the main thread. Native window calls (title, cursor, show, hide, close, menus, backdrop, opacity, titlebar style) are queued to the main thread and return at once; what the engine needs to know afterwards comes back as an event or a state change (`State()`, `statechange`). Whether a call is possible is decided up front from the window's `Caps`.

Like a browser page, each window owns its popup menus. The menu stack (open levels, keyboard navigation, dismissal) runs on the window's own host loop. Each level shown in a native popup is an ordinary child window with a host loop of its own, so it keeps drawing during an OS modal loop. Popups never take focus, so keys arrive in the owning window and go straight to its stack. A window that loses focus closes its own menus, and closing a window closes its popup windows first, deepest level first.

## Share logic, write a view per port

Put state and behavior in a plain Kitex function that returns Go values. Each port then supplies a thin view. This hook has no port imports, so both ports use it unchanged:

```go
package counter

import "github.com/masterkeysrd/kite/kitex"

func UseCounter() (count func() int, increment func()) {
	value, setValue := kitex.UseState(0)
	return value, func() { setValue.Update(func(n int) int { return n + 1 }) }
}
```

Your choice of port is remembered across the docs.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
var Counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, increment := counter.UseCounter()
	return ui.Button(ui.ButtonProps{OnPress: increment},
		kitex.Textf("Count: %d", count()),
	)
})

func main() {
	b, err := uv.New()
	if err != nil {
		log.Fatal(err)
	}
	app := term.New(b)
	ui.CreateRoot(app.Document().Body()).Render(Counter())
	if err := app.Run(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
		log.Print(err)
	}
}
```

<kite-platform label="GFX"></kite-platform>

```go
var Counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, increment := counter.UseCounter()

	return ui.Button(ui.ButtonProps{OnPress: increment},
		kitex.Textf("Count: %d", count()),
	)
})

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	
    b, err := skyglow.New(skyglow.Config{})
	if err != nil {
		log.Fatal(err)
	}
	
    app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		log.Fatal(err)
	}
	
    w := app.CreateWindow(gfx.WindowConfig{
        Title: "Counter",
    })

    ui.CreateRoot(w.Body()).Render(Counter())
    app.OnStart(func(ctx context.Context) error {
        _, err := w.Open().Await(ctx)
        return err
    })

	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
```

</kite-platforms>

A GFX window owns its body before `Open`. `Close` retains the document for reopening;
`Destroy` unmounts its body root. Only `FrameKept` triggers `readytoshow`. A revoked
recording returns `FrameDiscarded` and gets a replacement token; `FrameSubmitted`
means queued for drawing. `WindowState.Monitor` describes the monitor, while `Display`
reports the state from window events. Maximize, minimize, restore and fullscreen are
asynchronous commands. Browser windows report browser fullscreen changes but answer
false to all four commands.

Styling and units still differ: a terminal gap of `1` is one cell, while a GFX gap is measured in pixels. Keep style definitions next to each view.

## Pick a port

- **Choose Terminal** for command-line tools, SSH apps, dashboards in a terminal, or inline CLIs that keep finished output in scrollback. Start with the [Terminal quickstart](../getting-started/quickstart.md).
- **Choose GFX** for a desktop-style app that runs in its own window, or in a browser canvas, with pixel layout and system fonts. Start with the [GFX quickstart](../getting-started/gfx.md), then read [Elements](../gfx/elements.md).
- **Need both?** Put state, data fetching, and component logic in port-neutral Kitex components. Keep a thin view layer for each port, and test the shared logic with `kitex/kitextest`.

## Where to read next

- [Thinking in Kite](../getting-started/concepts.md) explains the frame pipeline and event flow.
- GFX guides: [Elements](../gfx/elements.md), [Styling and units](../gfx/styling.md), [Hooks](../gfx/hooks.md), [Windows, fonts, and services](../gfx/services.md), [Menus, tray, and multi-window apps](../gfx/menus-and-tray.md), and [Testing](../gfx/testing.md).
- [Components](../kitex/components.md) and [Hooks](../kitex/hooks.md) cover the shared Kitex model.
- [Choose an ecosystem package](../ecosystem/index.md) lists the state, data, and routing packages.
- Platform services: [Clipboard](clipboard.md), [Open URLs and files](open.md), [Menus and system tray](tray.md), and [WebAssembly](wasm.md).
- [Examples](../examples/index.md) include terminal demos and GFX apps with live browser previews.
