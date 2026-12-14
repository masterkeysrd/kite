---
title: Windows, fonts, and platform services
description: Open a window or browser canvas, register fonts, and use the system clipboard and file launcher from a GFX app.
platforms: [GFX]
---

## App lifecycle

Register hooks before calling `app.Run(ctx)` once. `app.OnStart(func(context.Context) error)`
runs on the main thread after startup. Keep it short. An error stops the app and returns
through `Run`. The hook context is cancelled at Stop. Kite installs no signal handlers;
pass `signal.NotifyContext` to `Run` to stop on Ctrl+C or SIGTERM.

`AppConfig.QuitPolicy` controls the last window. `gfx.QuitAuto` follows the backend:
macOS stays open, Linux and Windows request a quit. `gfx.QuitAfterLastWindow` requests a
quit on every platform; `gfx.QuitExplicitly` keeps the app running. A tray suppresses
last-window quits under every policy.

`app.Quit()` never waits. It, an OS quit and the last-window policy ask listening documents
for permission. A listener for `event.EventCloseRequest` receives `*event.CloseRequestEvent`
with `Reason == event.CloseReasonQuit`. Calling `PreventDefault` cancels the quit. Silence
counts as consent at `AppConfig.QuitDeadline` (zero uses the backend default of five seconds).
The deadline limits voting, not cleanup. `app.OnQuitRequested(func() gfx.QuitAction)` then
returns `gfx.QuitAllow` (zero) or `gfx.QuitRefuse`. Cancellation and display loss skip voting.

Tray clicks, the final vote and `app.OnStop(func())` run serially on the app goroutine.
After `OnStop`, each remaining window delivers `event.EventClose` on its own loop. The main
thread keeps pumping until native teardown completes, then closes the backend.

## Open a window

Build a backend, pass it to `gfx.New`, describe the window with a `gfx.WindowConfig` and call `App.Run(ctx)`, which owns the main OS thread until the app stops. `App.AddWindow` returns the window's `*gfx.WindowHandle` before the window opens; mount a Kitex root with `gfx.CreateRoot(h.Engine()).Render(...)` or an imperative tree with `h.Engine().Mount(...)`. Every setting lives in a plain struct whose zero value is the default; there are no functional options.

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
| `AppMenu`, `AppMenuConfig`, `ContextMenu` | Initial application menu and who shows menus (`AppMenuConfig.Presentation` and `ContextMenu.Presentation`: `PresentAuto`, `PresentNative` or `PresentManaged`) |
| `CloseAction` | What the close button does: `CloseAllow` (default, closes the window), `CloseHide` (hides it and keeps the app running) or `ClosePrevent`. `WindowHandle.OnCloseRequested` overrides it at runtime |

`PanelConfig` and `TrayConfig` follow the same rules. `WindowConfig` and `PanelConfig` share `Width`, `Height`, `Backdrop`, `ColorSchemePreference`, `MacOS`, `Windows` and `Linux` with identical meaning. Whole-window opacity is live state, not configuration: call `SetOpacity` on the handle.

App-wide services and settings (`Fonts`, `Clipboard`, `ColorSchemePreference`, `Renderer`, `Diagnostics`, `Accessory`) belong to `gfx.AppConfig`, which `gfx.New` validates immediately and returns as an error rather than failing later in `Run`. Settings that only a backend decides (the GPU driver, validation layers, the Linux display server, Wayland decorations, and in a browser the canvas) belong to `skyglow.Config` and `web.Config`. The first browser window draws into the canvas named by `web.Config.Canvas`; further windows get canvases the backend creates.

```go
b, err := skyglow.New(skyglow.Config{})
if err != nil {
	log.Fatal(err)
}
app, err := gfx.New(b, gfx.AppConfig{})
if err != nil {
	log.Fatal(err)
}
win := app.AddWindow(gfx.WindowConfig{
	Title:     "Notes",
	Width:     960,
	Height:    640,
	MinWidth:  480,
	MinHeight: 320,
})
gfx.CreateRoot(win.Engine()).Render(App())
err = app.Run(ctx)
```

## Window handles and state

`WindowHandle` and `PanelHandle` share one set of methods for state, configuration and change notification; `PanelHandle` adds `Toggle`, `ShowAnchored` and `SetPinned`. Everything works without Kitex.

- **Setters** (`SetTitle`, `SetOpacity`, `SetBackdrop`, `SetColorSchemePreference`, `SetTitleBar`, `SetAppMenuPresentation`, `SetContextMenuPresentation`, `Show`, `Hide`, `Maximize`, `ToggleMaximize`, `Minimize`, `Restore`, `SetSize`, `SetMinSize`, `SetMaxSize`, `SetResizable`, `SetPosition`, `Center`, `SetAlwaysOnTop`, `SetFullscreen`, `Focus`, `RequestAttention`) return nothing. They may be called from any goroutine. Native effects run on the main thread, which owns the OS windows; what they change in the document runs on the window's host goroutine, where the document lives. They go through the same validation and capability fallbacks as the config; a fallback or an unsupported operation is recorded as a warning (`App.ResolvedConfig().Warnings`) and an invalid value is ignored.
- **`State() gfx.WindowState`** holds the actual values after fallbacks. **`Config() gfx.SurfaceConfig`** holds what the app asked for. Both are safe to call from any goroutine.
- **`OnStateChange(func(gfx.WindowState, gfx.Changed)) (cancel func())`** runs after every change with the new snapshot and a `Changed` bit mask (`ChangedTitle`, `ChangedSize`, `ChangedOpacity`, ...; test a flag with `c.Has(gfx.ChangedOpacity)`). The same change is dispatched on the window's document as `gfx.EventWindowStateChange` with a `*gfx.WindowStateEvent`.
- **`gfx.WindowOf(n)`** and **`gfx.PanelOf(n)`** return the handle of the window or panel whose document contains a node, so imperative widgets never need the engine.

```go
win := gfx.WindowOf(button)
win.SetOpacity(0.8)
cancel := win.OnStateChange(func(s gfx.WindowState, c gfx.Changed) {
	if c.Has(gfx.ChangedMaximized) {
		log.Printf("maximized = %v", s.Maximized)
	}
})
defer cancel()
```

Values a backend cannot read have a false `...Known` flag. `PositionKnown` is false
on Wayland and the web. `DisplayKnown` describes monitor information. A window's
`backend.RawWindowStateEvent` carries one `backend.DisplayState`; an unknown state
clears both `MinimizedKnown` and `FullscreenKnown`. The [platform table](../platforms/index.md)
lists the states each backend reports. Visibility excludes minimized and fully
occluded windows. Size changes arrive through `State().Size` and may lag the call,
because the OS applies them. `MinSize` and `MaxSize` use a zero axis for "no limit";
a minimum larger than the maximum is ignored with a warning.

Close the window through the user's close button with `win.OnCloseRequested(func() gfx.CloseAction { return gfx.CloseHide })`; return `gfx.ClosePrevent` while an "unsaved changes" dialog is open. `win.Close()` always closes.

In Kitex components, `gfx.UseWindow()` returns the same handle and `gfx.UseWindowState(sel)` re-renders only when the selected part of `State()` changes. Both are thin wrappers: `gfx.WindowOf(document)` plus `OnStateChange`.

## Where a GFX app runs

Every real surface goes through `gfx.App`, and the program picks the backend that runs it. `gfx/offscreen` creates engines that draw nowhere or into your own driver:

```go
// Native windows on macOS, Windows and Linux.
b, err := skyglow.New(skyglow.Config{})

// A browser canvas (GOOS=js GOARCH=wasm).
b, err = web.New(web.Config{Canvas: "app"})

// Several windows, panels and trays on one OS loop.
app, err := gfx.New(b, gfx.AppConfig{})
win := app.AddWindow(gfx.WindowConfig{Title: "Main"})
err = app.Run(ctx)

// No window or GPU, or your own driver and surface.
eng := offscreen.New(offscreen.Config{Width: 960, Height: 640, Driver: driver, Surface: surface})
```

A program that builds for both keeps one `newBackend` function per build: `backend_native.go` (`//go:build !js`) returns `skyglow.New(skyglow.Config{})` and `backend_js.go` returns `web.New(web.Config{})`. The `web` package compiles everywhere, but only runs in a browser.

| Backend | How | Notes |
| --- | --- | --- |
| `skyglow` (macOS) | `go run .` | Cocoa + Metal (`KITE_GFX_DRIVER=vulkan` or `skyglow.Config.Driver` opts into Vulkan/MoltenVK) |
| `skyglow` (Linux 64-bit) | `go run .` | Wayland with X11 fallback + Vulkan (`KITE_GFX_BACKEND=wayland\|x11`, `KITE_WAYLAND_DECOR=auto\|ssd\|libdecor\|builtin\|none`) |
| `skyglow` (Windows 64-bit) | `go run .` | Win32 `HWND` (Per-Monitor DPI v2, `IMM32` IME, dark titlebar) + Direct3D 11 / DXGI (hardware or WARP) |
| `web` | `GOOS=js GOARCH=wasm go build` | HTML `<canvas>` + WebGL2 via Go's `wasm_exec.js`; trays are in-memory (no OS tray) |
| `gfx.New(b, cfg)` | `go run .` | Multi-surface app coordinating multiple windows, floating panels, and trays on one OS loop with a single GPU `Driver`, shared `Atlas`, and shared `FontRegistry`; an accessory app with one tray item and one hidden panel sets `AppConfig.Accessory` (see [Menus, tray, and multi-window apps](menus-and-tray.md)) |
| `offscreen.New(cfg)` | `go run .` | No window or GPU; runs until `ctx` cancels or `eng.Close()` |
| `offscreen.New` with `Frames` | `gfx/gfxtest` | Records through `offscreen.Frames` without a native background (see [Testing GFX apps](testing.md)) |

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
| `offscreen.New`, `gfxtest` | `gfx.NewFontRegistry()` | Embedded Go sans-serif & monospace fonts for deterministic tests |

Run `go run ./examples/gfx/text` to test multi-script fallback, color emoji, variable weights, and live IME candidate positioning.

Register your own faces and pass the registry as `AppConfig.Fonts`:

```go
//go:embed Inter-Regular.ttf
var interRegular []byte

func main() {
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
	gfx.CreateRoot(app.AddWindow(gfx.WindowConfig{}).Engine()).Render(App())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
```

Then select the family in a style: `style.S().FontFamily("Inter")`. Call `RegisterTTF` once per weight and italic combination, or `RegisterTTC` for a collection file. Embed font data rather than reading from disk if the same program also builds for the browser.

## Clipboard

An `App` installs `platform/clipboard`, the operating system's clipboard, so clipboard access works with no setup. Offscreen engines have no clipboard. Supply your own `core/clipboard.Clipboard` with `AppConfig.Clipboard` (or `offscreen.Config.Clipboard`) when you want a fake in tests or a different provider.

For explicit copy and paste buttons, call the provider. Every method returns a promise whose callbacks run back on the main thread, so you can set Kitex state inside them:

```go
board := clipboard.New()

copyText := func() {
	board.WriteText(draft()).Then(func(struct{}) {
		setStatus("Copied.")
	}, func(err error) {
		setStatus("Copy failed: " + err.Error())
	})
}
```

Besides `ReadText` and `WriteText`, `ListFormats`, `Read(mime)`, and `Write(mime, data)` handle other types such as `image/png` and `text/html`. Which formats exist depends on the platform, and a read can fail, so always handle the rejection. See the [Clipboard guide](../platforms/clipboard.md) for paste events and format preference, and run `go run ./examples/gfx/capabilities` (open the **Clipboard** tab) for a working workbench.

## Open links and files

`platform/open` hands a target to the operating system:

| Function | Opens |
| --- | --- |
| `open.URL(url)` | An `http`, `https`, or `mailto` link in the default application |
| `open.Path(path)` | An existing file or folder in its default application |
| `open.Reveal(path)` | An existing item selected in the file manager |

Each has a `Context` variant (`open.URLContext`, and so on) that stops if the context is cancelled. Errors are `open.ErrInvalidTarget` for a malformed URL, an empty path, or an unsupported scheme, and `open.ErrUnsupported` where the host can't do it. In a browser build only `open.URL` works; `Path` and `Reveal` return `ErrUnsupported`. Paths that don't exist return the file system error.

```go
gfx.Button(gfx.ButtonProps{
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

Mount the `gfx.TitleBar` slot (or imperatively `chrome.NewTitleBar`) at the top of the window. It renders nothing while the area is native, so apps can always mount it, and a `gfx.AppMenu` placed in one of its slots becomes a hamburger button that opens the window's application menu.

```go
gfx.TitleBar.Props(gfx.TitleBarProps{
	Title:    "My app",
	Leading:  gfx.AppMenu.Props(gfx.AppMenuProps{}),
	Trailing: gfx.Button(gfx.ButtonProps{OnPress: share}, kitex.Text("Share")),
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

Two renderer interfaces are kept apart. `chrome.TitleBarRenderer` draws the bar frame and leaves room for the controls; `chrome.WindowControlsRenderer` draws the controls and is only called when `Controls` resolves to managed. Always embed the defaults (`chrome.DefaultTitleBarRenderer`, `chrome.DefaultWindowControlsRenderer`; Kitex twins `gfx.DefaultKitexTitleBarRenderer`, `gfx.DefaultKitexWindowControlsRenderer`): the default group builds its controls through the controller, so overriding only `CreateControl` restyles every control.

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
type BrandControls struct{ gfx.DefaultKitexWindowControlsRenderer }

func (*BrandControls) Control(p chrome.WindowControlProps) kitex.Node {
	return gfx.View(gfx.ViewProps{Style: brandControlStyle(p.Kind, p.Hovered)})
}

gfx.TitleBar.Props(gfx.TitleBarProps{Controls: gfx.KitexWindowControls(&BrandControls{})})
```

A renderer that builds its own regions marks them with `p.Regions` (`MarkDrag`, `MarkNoDrag`, `BindControl(el, kind)`); in Kitex, `gfx.NewTitleBarCtl(p)` returns the `DragRegionProps()`, `NoDragProps()` and `ControlProps(kind)` props for a `View`. `ControlsVisibility: ControlsHidden` hides the controls Kite draws. Low-level actions are handle methods: `WindowHandle.StartDrag`, `StartResize(edge)`, `ShowWindowMenu(x, y)`, `RequestClose` and the shared `Minimize`, `Maximize`, `ToggleMaximize` and `Restore`, plus `Close`; The titlebar buttons use the same handle methods, so on a backend without window management they record a warning and leave the window unchanged, and the close button follows `CloseAction` and `OnCloseRequested`; `Close` skips that check. In Kitex, reach the actions through `gfx.UseWindow()`, and read the layout hints (`Maximized`, `ControlsSide`, `SafeInset`, `TitleBar`) with `gfx.UseWindowState`.

## Window background

Frames start fully transparent and the backend never fills them. The engine paints the canvas like a browser: the root element's background (the element you mount) spreads over the whole window, even beyond the root's own box. With no root background, an opaque window (`BackdropOpaque`) paints the theme's canvas color (light or dark, following the resolved color scheme) and a see-through window paints nothing. A transparent root never makes a window see-through; only `Backdrop` does. To change the window color, style the root, for example `gfx.WithContainerStyle(style.S().Width(style.Pct(100)).Height(style.Pct(100)).Background(...))` on `gfx.CreateRoot`.

`Backdrop` is the only see-through setting. A window or panel that cannot do the requested backdrop falls back to `BackdropOpaque` and records a warning (see `App.ResolvedConfig`): X11 without an ARGB visual cannot do `BackdropTransparent`, and a browser canvas can only be see-through when created with it. `style.Q().Backdrop()` matches any value other than `BackdropOpaque`, and `Backdrop(BackdropTransparent)` matches only the unfiltered one.

## Transparency & opacity

`BackdropTransparent` gives a per-pixel transparent window without a material, which pairs with a root `View` `Background(RGBA)` for Ghostty/Alacritty-style adjustable background opacity. Whole-window opacity is live state, set with `SetOpacity(float32)` on `WindowHandle` and `PanelHandle` and read back from `State().Opacity`; the OS applies it natively where supported (macOS `NSWindow.setAlphaValue:`, Windows `WS_EX_LAYERED`, X11 `_NET_WM_WINDOW_OPACITY`, browser `canvas.style.opacity`) and the engine otherwise fades the rendered scene client-side. Select `s.Opacity` with `gfx.UseWindowState` to re-render on changes.

The OS reduce-transparency accessibility signal is exposed as `Theme.ReducedTransparency` (via `gfx.UseTheme()`), and `style.Q().ReducedTransparency()` matches it declaratively inside `Style.Media(...)` so translucent surfaces can swap for solid ones. The optional `MacOS`, `Windows`, and `Linux` fields of `WindowConfig` and `PanelConfig` expose typed, zero-value-safe per-OS overrides (backdrop materials, corner style, display backend, and Wayland decoration tier) as plain Go structs with no build tags. Run `go run ./examples/gfx/capabilities` (Appearance tab, plus the `-custom-titlebar` and `-transparent` flags) for a live showcase.

## Menus, system tray, and multi-window apps

For declarative menu bars, context menus, standalone system trays, and multi-surface and tray-panel `gfx.App` applications, see [Menus, tray, and multi-window apps](menus-and-tray.md) and the port-neutral [Menus and system tray](../platforms/tray.md) guide. Run `go run ./examples/gfx/capabilities` for a complete showcase.
