---
title: Windows, fonts, and platform services
description: Open a window or browser canvas, register fonts, and use the system clipboard and file launcher from a GFX app.
platforms: [GFX]
---

## App lifecycle

Register hooks before calling `app.Run(ctx)` once. `app.OnStart(func(context.Context) error)`
runs in its own goroutine after backend startup. An error stops the app and returns
through `Run`. The hook context is cancelled at Stop. Kite installs no signal handlers;
pass `signal.NotifyContext` to `Run` to stop on Ctrl+C or SIGTERM.

`AppConfig.QuitPolicy` controls the last window. `gfx.QuitAuto` follows the backend:
macOS stays open, Linux and Windows request a quit. `gfx.QuitAfterLastWindow` requests a
quit on every platform; `gfx.QuitExplicitly` keeps the app running. A tray suppresses
last-window quits under every policy.

`app.Quit()` never waits. It, an OS quit and the last-window policy send `closerequest`
to every open host. Each host dispatches a `*event.CloseRequestEvent` with
`Reason == event.CloseReasonQuit`. Calling `PreventDefault` cancels the quit. A host
without listeners allows as soon as it dispatches the event. A host that does not answer
allows at `AppConfig.QuitDeadline` (zero uses the backend's `Traits.QuitDeadline`,
which defaults to five seconds).
The deadline limits host voting, not cleanup. Only if no host refuses does the app receive
`event.EventQuitRequest`. Prevent its default action to keep running. Cancellation and display
loss skip voting. `OnStart` receives a context and returns an error, so it is a hook, not an event.

Register app listeners before `Run` or on the app loop via `app.Update`. Tray clicks, the
final vote, `event.EventTrayChange` (support), `event.EventAppMenuChange` (default menu)
and `event.EventStop` run there. After `stop`, remaining hosts receive `event.EventClose`. The main
thread keeps pumping until native teardown completes, then closes the backend.

`App.OnQuitRequested` and `App.OnStop` register ordinary event listeners. Concrete
handles also offer `OnReadyToShow`, `OnCloseRequested` and `OnStateChange`. The last
passes `(WindowState, Changed)` and returns a cancellation function. Use `AddEventListener`
through interfaces. These shortcuts use the same registration and loop rules.

## Failures

Register `app.OnError(func(w gfx.Window, err error) { ... })` before `Run`. A surface,
swapchain or document host failure closes that window, dispatches `event.EventClose`,
and posts a `*backend.WindowError` to the handler on the app loop. The usual last-window
policy applies. Use `errors.As` for the category and `errors.Is` for the cause.

Device or display loss stops the app without a quit vote. `stop` fires and `Run` returns
an error containing `*backend.BackendError`. Invalid live settings and supported fallbacks
produce resolver warnings, not window failures.

## Loop ownership

Use the window, panel or popup handle to schedule document work. `Post` queues a
callback, `Update` lets the caller await the result, and `Pause` suspends tasks and
frames until `Resume`. Listen for `close` on the handle and `stop` on the app.

Setup before the first `Open` permits direct DOM access. `Close` retains the document,
not setup access. While closed, queue work with `win.Post` or `win.Update`. The next
successful `Open` runs queued tasks in order before `load`. Start reopening before
awaiting an update queued while closed.

With `-tags kitestrict`, DOM access while the document loop is idle panics, including
between openings. Setup and `InTask` permit reads and mutations. `Sync`, `Style`,
`Layout` and `Paint` permit reads only; mutation panics name the phase.
The check does not identify the caller. Use `-race` for concurrent
access during a task. Release builds omit the check.

The OS pump runs no user callbacks. Each window has a document loop. The app loop runs
tray actions, quit voting, bound actions and shutdown. `ui.UseWindow()` controls
the component's window. `ui.UseApp()` and `win.App()` provide a window-bound bridge:
`Invoke(fn)` runs an app action and returns its result to the window; `Post(fn)` sends work
without a result. `app.Bind(settings.Open)` produces an action shareable by many windows:

```go
openSettings := kitex.UseAsync(func(ctx context.Context) {
    if _, err := p.OpenSettings(ctx).Await(ctx); err != nil {
        setStatus(err.Error())
    }
})
```

`UseAsync` starts each invocation on its own goroutine and cancels it on unmount.
`Await` blocks that goroutine, not a loop. State setters work directly. After a wait,
use `win.Update(ctx, fn)` for window or DOM changes and `app.Update(ctx, fn)` for app
state. These queue `fn` in order with other tasks and return a promise to the caller.

```go
promise.Go(ctx, func(ctx context.Context) error {
    notes, err := promise.New(ctx, loadNotes).Await(ctx)
    if err != nil {
        return err
    }
    render := func() { renderNotes(win.Body(), notes) }
    _, err = win.Update(ctx, render).Await(ctx)
    return err
})
```

`Bind` and `Invoke` run their actions on the app loop. An action returns a promise;
the caller's promise follows it. `Await` with a loop task context immediately returns
`promise.ErrAwaitOnLoop`. Inside a `UseAsync` handler, use the window bridge like this:

```go
open := func(context.Context) *promise.Void {
    return settings.Open()
}
_, err := bridge.Invoke(open).Await(ctx)
```

`Then` and `Catch` run on the creator's loop. Without a loop, callbacks run inline.

## Open a window

`app.CreateWindow(cfg)` returns a closed `*gfx.WindowHandle` with a document and body.
It creates no native window. `ui.CreateRoot(win.Body()).Render(node)` queues the initial
render. `Open` starts the document loop, which commits the tree and runs layout effects
before `load` and the first frame. For an imperative tree, use `win.Post` to call
`win.Body().AppendChild(el)` on the document loop. `ui.CreateRoot(container)` can also render into one element of that tree;
the application unmounts that root before removing its container. Each window's root owns its
mounted instances. Reusing one Kitex node across windows does not share hook state.

`win.Open()` returns a promise without waiting. An open window returns success immediately.
Invalid configuration, a stopped app or a destroyed window rejects immediately. Native
creation failure rejects the promise and dispatches `openerror`. Stop rejects pending opens.
Only `load` targets the document. Listen on the handle for `openerror`, `readytoshow`,
`visibilitychange`, `statechange`, `resize`, `activate`, `deactivate`, `themechange`,
`colorschemechange`, `backdropchange`, `closerequest` and `close`. Listeners survive reopen.
Register or cancel during setup, on the host loop when open, or via `app.Update` while closed.

`readytoshow` follows the first kept frame. Register with
`win.AddEventListener(event.EventReadyToShow, handler)`. Preventing the default or setting
`WindowConfig.Hidden` suppresses
automatic showing. An early `Show` waits for the kept frame. Showing or hiding fires
`visibilitychange`. Hidden windows process tasks but do not draw. `Pause` suspends tasks
and frames; `Resume` wakes the loop. Use `win.Post(fn)` for document work from another
goroutine. `win.Focused()` and `app.FocusedWindow()` report focus; the latter returns nil
when no window has focus.

| `WindowConfig` field | Effect |
| --- | --- |
| `Title` | The window title. Defaults to `Kite`. Change it later with `WindowHandle.SetTitle` |
| `Width`, `Height` | Initial content size in points. Default 800 × 600 |
| `MinWidth`, `MinHeight` | Smallest content size the user can resize to |
| `FixedSize` | Prevent the user from resizing the window |
| `Hidden` | Open hidden; show it with `WindowHandle.Show` |
| `TitleBar` | Who owns the titlebar area (`Area`: `TitleBarAreaNative`, `TitleBarAreaOverlay` or `TitleBarAreaNone`) and who draws the window controls (`Controls`: `PresentAuto`, `PresentNative` or `PresentManaged`). Change it later with `WindowHandle.SetTitleBar` ([Custom titlebars and window controls](#custom-titlebars-and-window-controls)) |
| `Backdrop`, `ColorSchemePreference` | Whether anything shows through the window, and the light/dark override; both can change later through `WindowHandle` setters. `BackdropOpaque` (the zero value) is an opaque window, `BackdropTransparent` shows the desktop unfiltered where the content paints nothing, and `BackdropPanel`, `BackdropWindow` and `BackdropSidebar` show it through a native material ([Window background](#window-background)) |
| `MacOS`, `Windows`, `Linux` | Typed per-OS overrides: macOS backdrop material, Windows DWM backdrop material & corner preference, Linux display backend / Wayland decoration tier / backdrop mode |
| `Menu` | Window override; empty inherits the app menu |
| `AppMenu` | In-window form: Auto, None, Bar, Button or TitleBar |
| `AppMenuConfig` | Dropdown surface preference |
| `ContextMenu` | Context-menu presentation and popup surface |
| `CloseAction` | What the close button does: `CloseAllow` (default, closes the window), `CloseHide` (hides it and keeps the app running) or `ClosePrevent`. `closerequest` listeners can prevent the action |

`PanelConfig` and `TrayConfig` follow the same rules. `WindowConfig` and `PanelConfig` share `Width`, `Height`, `Backdrop`, `ColorSchemePreference`, `MacOS`, `Windows` and `Linux` with identical meaning. Whole-window opacity is live state, not configuration: call `SetOpacity` on the handle.

App-wide services and settings (`Fonts`, `Clipboard`, `StrictClipboard`, `ColorSchemePreference`, `Renderer`, `Diagnostics`, `Accessory`) belong to `gfx.AppConfig`, which `gfx.New` validates immediately and returns as an error rather than failing later in `Run`. Settings that only a backend decides (the GPU driver, validation layers, the Linux display server, Wayland decorations, and in a browser the canvas) belong to `skyglow.Config` and `web.Config`. The first browser window draws into the canvas named by `web.Config.Canvas`; further windows get canvases the backend creates.

```go
b, err := skyglow.New(skyglow.Config{})
if err != nil {
	log.Fatal(err)
}
app, err := gfx.New(b, gfx.AppConfig{})
if err != nil {
	log.Fatal(err)
}
win := app.CreateWindow(gfx.WindowConfig{
	Title:     "Notes",
	Width:     960,
	Height:    640,
	MinWidth:  480,
	MinHeight: 320,
})
ui.CreateRoot(win.Body()).Render(App())

app.OnStart(func(ctx context.Context) error {
    _, err := win.Open().Await(ctx)
    return err
})

err = app.Run(ctx)
```

## Window handles and state

`WindowHandle` and `PanelHandle` share one set of methods for state, configuration and change notification; `PanelHandle` adds `Toggle`, `ShowAnchored` and `SetPinned`. Everything works without Kitex.

- **Setters** (`SetTitle`, `SetOpacity`, `SetBackdrop`, `SetColorSchemePreference`, `SetTitleBar`, `SetMenu`, `SetAppMenuForm`, `SetContextMenuPresentation`, `Show`, `Hide`, `Maximize`, `ToggleMaximize`, `Minimize`, `Restore`, `SetSize`, `SetMinSize`, `SetMaxSize`, `SetResizable`, `SetPosition`, `Center`, `SetAlwaysOnTop`, `SetFullscreen`, `Focus`, `RequestAttention`) return nothing. They may be called from any goroutine. Native effects run on the main thread, which owns the OS windows; what they change in the document runs on the window's host goroutine, where the document lives. They go through the same validation and capability fallbacks as the config; a fallback or an unsupported operation is recorded as a warning (`App.ResolvedConfig().Warnings`) and an invalid value is ignored.
- **`State() gfx.WindowState`** holds the actual values after fallbacks. **`Config() gfx.SurfaceConfig`** holds what the app asked for. Both are safe to call from any goroutine.
- **`event.EventStateChange`** carries a `*gfx.WindowStateEvent` on the handle with the
  `State` snapshot and a `Changed` mask. Test flags with `Changed.Has(gfx.ChangedOpacity)`.
- **`gfx.HostOf(n)`** returns the `gfx.Host` presenting a node's document. This GFX form of `dom.Host` works across windows, panels and popups. Use **`gfx.WindowOf(n)`** for window-only features and **`gfx.PanelOf(n)`** for panel-only features.
- **`doc.Host().RequestAnimationFrame(fn)`** schedules one callback on the document loop.
  Look up the host during setup or on that loop. A standalone document has no host.
  With a handle, request or cancel from any goroutine. Use the handle's `Post` or `Update`
  for ordinary tasks.
- **`win.ViewportSize()`** returns the viewport in logical pixels on the host loop.
  Query geometry on elements: `el.GetBoundingClientRect()` returns the scrolled,
  transformed border box in logical pixels, and `el.GetClientRects()`, `el.ClientWidth()`,
  `el.ScrollHeight()` and `el.ScrollIntoView(opts)` follow CSSOM View.
- **`doc.Host().NewMutationObserver`, `NewResizeObserver` and `NewIntersectionObserver`**
  create observers on the host loop. `ResizeObserver` reports device-pixel boxes using the
  window's scale factor.

```go
win := gfx.WindowOf(button)
win.SetOpacity(0.8)
sub := win.AddEventListener(event.EventStateChange, func(ev event.Event) {
	change := ev.(*gfx.WindowStateEvent)
	if change.Changed.Has(gfx.ChangedDisplay) {
		log.Printf("display state = %v", change.State.Display)
	}
})
defer sub.Cancel()
```

Values a backend cannot read have a false `...Known` flag. `PositionKnown` is false
on Wayland and the web. `MonitorKnown` indicates whether `Monitor` is available;
`ChangedMonitor` signals a change. `Display` is a `gfx.DisplayState` (Unknown, Normal,
Minimized, Maximized or Fullscreen) from `backend.RawWindowStateEvent`. `Maximize`,
`Minimize`, `Restore` and `SetFullscreen` are asynchronous. Their backend callbacks run
in call order on the `PollEvents` thread and answer false when unsupported. Web reports
browser fullscreen but cannot execute these commands. The [platform table](../platforms/index.md)
lists the states each backend reports. Visibility excludes minimized and fully
occluded windows. Size changes arrive through `State().Size` and may lag the call,
because the OS applies them. `MinSize` and `MaxSize` use a zero axis for "no limit";
a minimum larger than the maximum is ignored with a warning.

The close button, Alt+F4 and `win.Close()` dispatch `closerequest` with `CloseReasonUser`.
Quit votes use `CloseReasonQuit`. Use `win.AddEventListener(event.EventCloseRequest, fn)` and call
`e.PreventDefault()` to refuse. Otherwise a user request follows `CloseAction`.
Closing dispatches `close`, stops the loop and releases the native window. `Open` reuses
its document and configuration. `Destroy` skips the vote, closes an open window and
unmounts the body root. Afterwards `Body` returns nil and `Open` returns `gfx.ErrDestroyed`.

In Kitex components, `ui.UseWindow()` returns the same handle and `ui.UseWindowState(sel)` re-renders only when the selected part of `State()` changes. Both are thin wrappers: `gfx.WindowOf(document)` plus `event.EventStateChange`.

## Where a GFX app runs

Every real surface goes through `gfx.App`, and the program picks the backend that runs it. Use `gfx/backend/headless` for a simulated desktop:

```go
// Native windows on macOS, Windows and Linux.
b, err := skyglow.New(skyglow.Config{})

// A browser canvas (GOOS=js GOARCH=wasm).
b, err = web.New(web.Config{Canvas: "app"})

// Several windows, panels and trays on one OS loop.
app, err := gfx.New(b, gfx.AppConfig{})
win := app.CreateWindow(gfx.WindowConfig{Title: "Main"})

app.OnStart(func(ctx context.Context) error {
    _, err := win.Open().Await(ctx)
    return err
})

err = app.Run(ctx)

// For headless apps, choose this backend instead before calling gfx.New.
b = headless.New(headless.Config{})
```

A program that builds for both keeps one `newBackend` function per build: `backend_native.go` (`//go:build !js`) returns `skyglow.New(skyglow.Config{})` and `backend_js.go` returns `web.New(web.Config{})`. The `web` package compiles everywhere, but only runs in a browser.

| Backend | How | Notes |
| --- | --- | --- |
| `skyglow` (macOS) | `go run .` | Cocoa + Metal (`KITE_GFX_DRIVER=vulkan` or `skyglow.Config.Driver` opts into Vulkan/MoltenVK) |
| `skyglow` (Linux 64-bit) | `go run .` | Wayland with X11 fallback + Vulkan (`KITE_GFX_BACKEND=wayland\|x11`, `KITE_WAYLAND_DECOR=auto\|ssd\|libdecor\|builtin\|none`) |
| `skyglow` (Windows 64-bit) | `go run .` | Win32 `HWND` (Per-Monitor DPI v2, `IMM32` IME, dark titlebar) + Direct3D 11 / DXGI (hardware or WARP) |
| `web` | `GOOS=js GOARCH=wasm go build` | HTML `<canvas>` + WebGL2 via Go's `wasm_exec.js`; trays are in-memory (no OS tray) |
| `gfx.New(b, cfg)` | `go run .` | Multi-surface app coordinating multiple windows, floating panels, and trays on one OS loop with a single GPU `Driver`, shared `Atlas`, and shared `FontRegistry`; an accessory app with one tray item and one hidden panel sets `AppConfig.Accessory` (see [Menus, tray, and multi-window apps](menus-and-tray.md)) |
| `headless.New(cfg)` | `go run .` | No display required. Use `Capture` for [SVG or pixels](testing.md). |

### Implementing a backend

`Backend.CreateWindow` returns a hidden `Window`. Its methods are commands, reads and
frame methods. Reads return cached values and make no native call: `ID` and
`Capabilities` work on any goroutine, while `Size` and `ColorScheme` give the initial
metadata on the app thread. `Capabilities` is the only source of a window's feature set;
publish a new snapshot before posting `RawCapsChangeEvent`, so a read made on receiving
the event is current. The host alone calls `BeginFrame` and `EndFrame`. Every other method
is a command: it accepts calls from any goroutine, returns nothing and never waits.
Callbacks run in per-window call order on the `Backend.PollEvents` thread, and commands
accepted before a `PollEvents` call have run on the window system's thread when it returns.
Test backends follow the same rule: they enqueue commands and answers, call `Wake` and drain
them inside `PollEvents`. Only a value never reachable
through a `Backend` (a frame-only target, a unit-test stub used without an app) answers
inline, and says so in its doc comment. Caps alone decide support; an unsupported operation
answers false.

`EndFrame` returns a `FrameOutcome` and an error. `FrameKept` holds the first recording
undrawn until `Show`; `FrameSubmitted` queues drawing. `FrameDiscarded` still applies
texture definitions. Revocation provides a replacement token; the discarded recording
does not trigger `readytoshow` or count as a presentation.

Use `MapPoint` and `ShowAtScreen` with `CapScreenCoords`, or `PlaceChild` with
`CapChildPopupWindow`. `ChildPlacement` carries the parent-relative anchor, size and
menu depth. Only depth zero takes the grab.

The host calls `SetCanvasColor` at binding and on canvas changes. Dispatch the frame fill
and native background to their owners without waiting. `SetBackdrop` answers true only
when the effect is active and actually see-through. The backend window owns alpha: it
switches its swapchain to an alpha mode when the backdrop or the panel role needs one, and
sets the native backdrop back to opaque when the GPU cannot composite alpha. A capability
lost later (a composition chain that fails while the device still works) falls back to an
opaque chain, redraws the retained frame, sends `RawCapsChangeEvent` and
`RawBackdropActiveEvent`; it is a warning. A lost GPU device is an error that stops the
app. During shutdown keep polling until `WindowsClosed` reports
that requested native closes have completed.

To drive frames manually, skip `Run`, mount a tree, and call `Flush` or `StepFrame`.

## Fonts

| Host | Default Registry | Behavior |
| --- | --- | --- |
| `gfx.App` | `gfx.NewSystemFontRegistry()` | OS sans-serif/monospace + lazy per-rune fallback (CJK, RTL, symbols, `sbix`/`CBDT`/`COLRv1` emoji) with native rasterizers (CoreText, DirectWrite, FreeType) |
| `gfxtest.New` | `gfx.NewFontRegistry()` | Embedded Go sans-serif & monospace fonts for deterministic tests |

Run `go run ./examples/gfx/text` to test multi-script fallback, color emoji, variable weights, and live IME candidate positioning.

Register your own faces and pass the registry as `AppConfig.Fonts`:

```go
//go:embed Inter-Regular.ttf
var interRegular []byte

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fonts := gfx.NewSystemFontRegistry()
	if _, err := fonts.RegisterTTF("Inter", style.FontWeightNormal, false, interRegular); err != nil {
		log.Fatal(err)
	}

	b, err := newBackend()
	if err != nil {
		log.Fatal(err)
	}

	app, err := gfx.New(b, gfx.AppConfig{Fonts: fonts})
	if err != nil {
		log.Fatal(err)
	}

	win := app.CreateWindow(gfx.WindowConfig{})
	ui.CreateRoot(win.Body()).Render(App())

	app.OnStart(func(ctx context.Context) error {
        _, err := win.Open().Await(ctx)
        return err
    })

	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
```

Then select the family in a style: `style.S().FontFamily("Inter")`. Call `RegisterTTF` once per weight and italic combination, or `RegisterTTC` for a collection file. Embed font data rather than reading from disk if the same program also builds for the browser.

## Clipboard

`host.Platform()` returns the same `gfx.Platform` for every host of the app.
`Clipboard()` supplies the provider, `Traits()` supplies OS conventions, and
`SupportsTray()` reads native tray availability published by the polling thread.
The app owns the tray registrations, independently of that capability.

An `App` installs `platform/clipboard`, the operating system's clipboard, so clipboard access works with no setup. The [GFX test harness](testing.md) installs a private memory clipboard instead, both for stepped windows and for live test apps. Supply your own `core/clipboard.Clipboard` with `AppConfig.Clipboard` or `gfxtest.WindowConfig.Clipboard` to override the default.

Before `event.EventPaste` bubbles, the host snapshots the provider's formats into the
event's read-only `ClipboardData()`. Canvas input carries text but no image data.
For user copy and cut, call `SetData` for each format and `PreventDefault()` to
substitute that data for the document selection. The host writes once. Without
`PreventDefault()`, a selection with formatting is written as `text/plain` plus
`text/html`.

By default the app is trusted and every clipboard call is granted. Set
`AppConfig.StrictClipboard` to apply the W3C permission model to every window and
panel: calls need system focus, `Read` and `Write` need user activation within the last
five seconds, and `clipboardchange` needs sticky activation. A refused call rejects with
`dom.NotAllowedError`. The setting is fixed when the app is created.

For explicit copy and paste buttons, call the clipboard from an asynchronous handler.
Each result settles on the loop of the window that owns the clipboard.

```go
board := ui.UseClipboard()

copyText := kitex.UseAsync(func(ctx context.Context) {
	if err := board.WriteText(draft()).Wait(ctx); err != nil {
		setStatus("Copy failed: " + err.Error())
		return
	}
	setStatus("Copied.")
})
```

Use `Read()` for rich data: it lists lazy items, and `item.GetType(mime)` loads one
format. `Write(items...)` replaces the clipboard with the items you pass, and
`WriteText(text)` with one `text/plain` item. Include `text/plain` with HTML for text-only
providers. Handle read and write rejections. Listen for `event.EventClipboardChange` on the
clipboard to follow changes made by other programs. See the
[Clipboard guide](../platforms/clipboard.md) for platform support, sanitized HTML and
`"web "` custom formats. To try them, run `go run ./examples/gfx/capabilities` (add
`-strict-clipboard` for the strict policy) and open **Clipboard**.

## Open links and files

`platform/open` hands a target to the operating system:

| Function | Opens |
| --- | --- |
| `open.URL(url)` | An `http`, `https`, or `mailto` link in the default application |
| `open.Path(path)` | An existing file or folder in its default application |
| `open.Reveal(path)` | An existing item selected in the file manager |

Each has a `Context` variant (`open.URLContext`, and so on) that stops if the context is cancelled. Errors are `open.ErrInvalidTarget` for a malformed URL, an empty path, or an unsupported scheme, and `open.ErrUnsupported` where the host can't do it. In a browser build only `open.URL` works; `Path` and `Reveal` return `ErrUnsupported`. Paths that don't exist return the file system error.

```go
ui.Button(ui.ButtonProps{
	OnPress: func() {
		if err := open.URL("https://masterkeysrd.github.io/kite/"); err != nil {
			setStatus(err.Error())
		}
	},
}, kitex.Text("Documentation"))
```

Validate user-provided input before calling these functions, and don't pass untrusted strings to `Path`. Run `go run ./examples/gfx/capabilities` (open the **Launcher** tab) for a resource launcher that shows each outcome.

## Custom titlebars and window controls

`WindowConfig.TitleBar` is plain data with two choices:

| Field | Values |
| --- | --- |
| `Area` | `TitleBarAreaNative` (zero, the OS titlebar), `TitleBarAreaOverlay` (content under the titlebar; native controls stay where the OS keeps them, such as the macOS traffic lights) or `TitleBarAreaNone` (no OS frame at all) |
| `Controls` | `PresentAuto` (zero), `PresentNative` or `PresentManaged`. Auto picks the native controls where the backend keeps them under an overlaid titlebar (`CapOverlayControls`, macOS) and otherwise Kite's. Providing a controls renderer makes Auto resolve to managed. Requesting native where the OS keeps none falls back to managed with a warning |

`WindowState.TitleBar` holds the resolved area and controls. The OS draws the controls of a native area, so `Controls` only matters for `Overlay` and `None`. Panels and popups stay frameless through an internal path; they have no `TitleBar` field. `WindowHandle.SetTitleBar` changes the config live, except that an open window cannot gain or lose its OS frame (switching to or from `None` is ignored with a warning).

Mount the `ui.TitleBar` slot (or imperatively `chrome.NewTitleBar`) at the top of the window. It renders nothing while the area is native, so apps can always mount it, and a `ui.AppMenu` placed in one of its slots becomes a hamburger button that opens the window's application menu.

```go
ui.TitleBar.Props(ui.TitleBarProps{
	Title:    "My app",
	Leading:  ui.AppMenu.Props(ui.AppMenuProps{}),
	Trailing: ui.Button(ui.ButtonProps{OnPress: share}, kitex.Text("Share")),
})
```

```go
bar := chrome.NewTitleBar(win, chrome.TitleBarOptions{
	Title:   "My app",
	Leading: chrome.NewAppMenu(win, chrome.AppMenuOptions{}).Element(),
})
root.AppendChild(bar.Element())
```

The bar owns the behaviour, so renderers only draw:

- The empty parts of the bar start a window drag. Elements that are focusable, have an interactive role, or are marked `MarkNoDrag` never do; `MarkDrag` opts an element back in.
- A double press and a right press follow the platform conventions in `Traits` (`TitleBarDoubleClick`: maximize, minimize or nothing; `TitleBarRightClick`: window menu or nothing). The bar dims while `WindowState.Focused` is false.
- A window with `TitleBarAreaNone` resizes from its edges and corners.
- Controls Kite draws are bound to the window actions and published to the backend as hit-test regions (`CapHitTestRegions`). On Windows 11 the maximize control reports `HTMAXBUTTON`, so hovering it shows the Snap Layouts flyout.

Two renderer interfaces are kept apart. `chrome.TitleBarRenderer` draws the bar frame and leaves room for the controls; `chrome.WindowControlsRenderer` draws the controls and is only called when `Controls` resolves to managed. Always embed the defaults (`chrome.DefaultTitleBarRenderer`, `chrome.DefaultWindowControlsRenderer`; Kitex twins `ui.DefaultKitexTitleBarRenderer`, `ui.DefaultKitexWindowControlsRenderer`): the default group builds its controls through the controller, so overriding only `CreateControl` restyles every control.

```go
type BrandControls struct{ chrome.DefaultWindowControlsRenderer }

func (*BrandControls) CreateControl(p chrome.WindowControlProps) dom.Element {
	btn := element.NewButton(p.Env.Document) // clicks, hit testing and the drag opt-out are bound for you
	btn.SetStyle(brandControlStyle(p.Kind, p.Hovered))
	return btn
}

chrome.NewTitleBar(win, chrome.TitleBarOptions{Controls: &BrandControls{}})
```

```go
type BrandControls struct{ ui.DefaultKitexWindowControlsRenderer }

func (*BrandControls) Control(p chrome.WindowControlProps) kitex.Node {
	return ui.Box(ui.BoxProps{Style: brandControlStyle(p.Kind, p.Hovered)})
}

ui.TitleBar.Props(ui.TitleBarProps{Controls: ui.KitexWindowControls(&BrandControls{})})
```

A renderer that builds its own regions marks them with `p.Regions` (`MarkDrag`, `MarkNoDrag`, `BindControl(el, kind)`); in Kitex, `ui.NewTitleBarCtl(p)` returns the `DragRegionProps()`, `NoDragProps()` and `ControlProps(kind)` props for a `Box`. `ControlsVisibility: ControlsHidden` hides the controls Kite draws. Low-level actions are handle methods: `WindowHandle.StartDrag`, `StartResize(edge)`, `ShowWindowMenu(x, y)`, `RequestClose` and the shared `Minimize`, `Maximize`, `ToggleMaximize` and `Restore`, plus `Close`; The titlebar buttons use the same handle methods, so on a backend without window management they record a warning and leave the window unchanged, and the close button follows `CloseAction` and `closerequest`, as does `Close`. In Kitex, reach the actions through `ui.UseWindow()`, and read the layout hints (`Display`, `ControlsSide`, `SafeInset`, `TitleBar`) with `ui.UseWindowState`.

## Window background

The body fills the viewport. Auto-height panels use full width and content height.
The body's background covers the canvas even beyond its box. Set the background on
`win.Body()` using the GFX element's `SetStyle` method. Without a body background,
an opaque window uses the theme's canvas color and a see-through window paints nothing.
Only `Backdrop` makes a window see-through.

`Backdrop` is the only see-through setting. A window or panel that cannot do the requested backdrop falls back to `BackdropOpaque` and records a warning (see `App.ResolvedConfig`): X11 without an ARGB visual cannot do `BackdropTransparent`, and a browser canvas can only be see-through when created with it. `style.Q().Backdrop()` matches any value other than `BackdropOpaque`, and `Backdrop(BackdropTransparent)` matches only the unfiltered one.

## Transparency & opacity

`BackdropTransparent` gives a per-pixel transparent window without a material, which pairs with a root `Box` `Background(RGBA)` for Ghostty/Alacritty-style adjustable background opacity. Whole-window opacity is live state, set with `SetOpacity(float32)` on `WindowHandle` and `PanelHandle` and read back from `State().Opacity`; the OS applies it natively where supported (macOS `NSWindow.setAlphaValue:`, Windows `WS_EX_LAYERED`, X11 `_NET_WM_WINDOW_OPACITY`, browser `canvas.style.opacity`) and the engine otherwise fades the rendered scene client-side. Select `s.Opacity` with `ui.UseWindowState` to re-render on changes.

The OS reduce-transparency accessibility signal is exposed as `Theme.ReducedTransparency` (via `ui.UseTheme()`), and `style.Q().ReducedTransparency()` matches it declaratively inside `Style.Media(...)` so translucent surfaces can swap for solid ones. The optional `MacOS`, `Windows`, and `Linux` fields of `WindowConfig` and `PanelConfig` expose typed, zero-value-safe per-OS overrides (backdrop materials, corner style, display backend, and Wayland decoration tier) as plain Go structs with no build tags. Run `go run ./examples/gfx/capabilities` (Appearance tab, plus the `-custom-titlebar` and `-transparent` flags) for a live showcase.

## Menus, system tray, and multi-window apps

For declarative menu bars, context menus, standalone system trays, and multi-surface and tray-panel `gfx.App` applications, see [Menus, tray, and multi-window apps](menus-and-tray.md) and the port-neutral [Menus and system tray](../platforms/tray.md) guide. Run `go run ./examples/gfx/capabilities` for a complete showcase.
