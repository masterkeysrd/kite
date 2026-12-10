---
title: Windows, fonts, and platform services
description: Open a window or browser canvas, register fonts, and use the system clipboard and file launcher from a GFX app.
platforms: [GFX]
---

## Open a window

`gfx.Run(ctx, cfg, mount)` opens one window (or browser canvas) described by a `gfx.WindowConfig` and blocks on the main OS thread until the window closes or `ctx` cancels. `mount` receives the window's `*gfx.WindowHandle` before the window opens; mount a Kitex root with `gfx.CreateRoot(h.Engine()).Render(...)` or an imperative tree with `h.Engine().Mount(...)`.

`Run` is a thin wrapper over `gfx.NewApp`, `App.AddWindow` and `App.Run`. Every setting lives in a plain struct whose zero value is the default; there are no functional options.

| `WindowConfig` field | Effect |
| --- | --- |
| `Title` | The window title. Defaults to `Kite`. Change it later with `WindowHandle.SetTitle` |
| `Width`, `Height` | Initial content size in points. Default 800 × 600 |
| `MinWidth`, `MinHeight` | Smallest content size the user can resize to |
| `FixedSize` | Prevent the user from resizing the window |
| `Frameless` | Omit the native title bar and frame |
| `Hidden` | Open hidden; show it with `WindowHandle.Show` |
| `ClearColor` | Color drawn behind everything each frame. The zero value means "use the theme" |
| `TitleBarStyle` | Window chrome: `TitleBarNative` (default OS chrome) or `TitleBarCustom` (content extends into the titlebar area for unified headerbars) |
| `Transparent` | Opt into a per-pixel transparent surface so OS or page content shows through (the clear color becomes transparent unless `ClearColor` is set) |
| `Backdrop`, `ColorSchemePreference` | Native translucent material and light/dark override; both can change later through `WindowHandle` setters |
| `MacOS`, `Windows`, `Linux` | Typed per-OS overrides: macOS backdrop material, Windows DWM backdrop material & corner preference, Linux display backend / Wayland decoration tier / backdrop mode |
| `AppMenu`, `AppMenuPreference`, `ContextMenuPreference` | Initial application menu and how menus are presented (`Auto`, `Native` or `Custom`) |
| `CanvasID` | In a browser, the `<canvas id="...">` to draw into |

`PanelConfig` and `TrayConfig` follow the same rules. `WindowConfig` and `PanelConfig` share `Width`, `Height`, `ClearColor`, `Backdrop`, `ColorSchemePreference`, `Transparent`, `MacOS`, `Windows` and `Linux` with identical meaning. Whole-window opacity is live state, not configuration: call `SetOpacity` on the handle.

App-wide services and settings (`Fonts`, `Clipboard`, `ColorSchemePreference`, `Renderer`, `Diagnostics`, `Linux`, `Accessory`) belong to `gfx.AppConfig`, which `gfx.NewApp` validates immediately and returns as an error rather than failing later in `Run`.

```go
err := gfx.Run(ctx, gfx.WindowConfig{
	Title:     "Notes",
	Width:     960,
	Height:    640,
	MinWidth:  480,
	MinHeight: 320,
	ClearColor: style.Hex("#ffffff"),
}, func(w *gfx.WindowHandle) {
	gfx.CreateRoot(w.Engine()).Render(App())
})
```

## Where a GFX app runs

Every real surface goes through `gfx.App`. `Run` and `RunTray` are shortcuts for the common shapes, and `gfx/offscreen` creates engines that draw nowhere or into your own driver:

```go
// One window.
err := gfx.Run(ctx, gfx.WindowConfig{Title: "Notes"}, mount)

// A menu-bar utility: tray item + floating panel, left click toggles the panel.
err := gfx.RunTray(ctx, gfx.TrayConfig{Title: "Notes"}, gfx.PanelConfig{Width: 320}, mountPanel)

// Anything else: several windows, panels and trays on one OS loop.
app, err := gfx.NewApp(gfx.AppConfig{})
win := app.AddWindow(gfx.WindowConfig{Title: "Main"})
err = app.Run(ctx)

// No window or GPU, or your own driver and surface.
eng := offscreen.New(offscreen.Config{Width: 960, Height: 640, Driver: driver, Surface: surface})
```

| Host | How | Notes |
| --- | --- | --- |
| `gfx.App` (macOS) | `go run .` | Cocoa + Metal (`KITE_GFX_DRIVER=vulkan` or `AppConfig.Renderer.Driver` opts into Vulkan/MoltenVK) |
| `gfx.App` (Linux 64-bit) | `go run .` | Wayland with X11 fallback + Vulkan (`KITE_GFX_BACKEND=wayland\|x11`, `KITE_WAYLAND_DECOR=auto\|ssd\|libdecor\|builtin\|none`) |
| `gfx.App` (Windows 64-bit) | `go run .` | Win32 `HWND` (Per-Monitor DPI v2, `IMM32` IME, dark titlebar) + Direct3D 11 / DXGI (hardware or WARP) |
| `gfx.App` (Browser) | `GOOS=js GOARCH=wasm go build` | HTML `<canvas>` + WebGL2 via Go's `wasm_exec.js`; trays are in-memory (no OS tray) |
| `gfx.Run(ctx, cfg, mount)` | `go run .` | One window on an `App` |
| `gfx.RunTray(ctx, tray, panel, mount)` | `go run .` | Accessory app with one tray item and one persistent hidden floating panel (see [Menus, tray, and multi-window apps](menus-and-tray.md)) |
| `gfx.NewApp(cfg)` | `go run .` | Multi-surface app coordinating multiple windows, floating panels, and trays on one OS loop with a single GPU `Driver`, shared `Atlas`, and shared `FontRegistry` |
| `offscreen.New(cfg)` | `go run .` | No window or GPU; runs until `ctx` cancels or `eng.Close()` |
| `offscreen.New` with `Driver`/`Surface` | `gfx/gfxtest` | Presents to your own `gfx.Driver` and `gfx.Surface` (see [Testing GFX apps](testing.md)) |

To drive frames manually, skip `Run`, mount a tree, and call `Flush` or `StepFrame`.

## Fonts

| Host | Default Registry | Behavior |
| --- | --- | --- |
| `gfx.App` / `gfx.Run` | `gfx.NewSystemFontRegistry()` | OS sans-serif/monospace + lazy per-rune fallback (CJK, RTL, symbols, `sbix`/`CBDT`/`COLRv1` emoji) with native rasterizers (CoreText, DirectWrite, FreeType) |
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
	app, err := gfx.NewApp(gfx.AppConfig{Fonts: fonts})
	if err != nil {
		log.Fatal(err)
	}
	gfx.CreateRoot(app.AddWindow(gfx.WindowConfig{}).Engine()).Render(App())
	if err := app.Run(context.Background()); err != nil {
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

## Custom titlebars, transparency & opacity

`WindowConfig.TitleBarStyle` selects the window chrome: `TitleBarNative` keeps the default OS chrome, while `TitleBarCustom` extends content into the titlebar area so apps can render unified headerbars. macOS keeps native traffic lights and reports their safe inset, Windows removes the top non-client bar via `WM_NCCALCSIZE` (preserving rounded corners and Aero Snap), and Wayland/X11 open frameless windows wired to native move, resize, maximize, and window-menu requests.

`gfx.UseWindowControls()` returns the low-level `gfx.WindowControls` actions (`StartDrag`, `StartResize(edge)`, `Minimize`, `ToggleMaximize`, `Close`, `ShowWindowMenu(x, y)`) plus layout hints (`Maximized`, `ControlsOnLeft`, `SafeInset`, `CustomTitleBar`) so custom titlebars need zero OS-specific APIs. The ready-made `gfx.TitleBar` component (with `Leading`, `Center`, and `Trailing` slots) handles drag-to-move, double-click maximize, right-click window menu, and OS caption buttons, and `gfx.MenuButton` renders a hamburger button that opens a `core/menu.Menu` through Kite's floating popup stack.

`Transparent: true` requests a per-pixel transparent surface without requiring a backdrop, which pairs with root `View` `Background(RGBA)` or `SetClearColor(...)` for Ghostty/Alacritty-style adjustable background opacity. Whole-window opacity is live state, available through the runtime `SetOpacity(float32)` / `Opacity() float32` on `Engine`, `WindowHandle`, and `PanelHandle`; the OS applies it natively where supported (macOS `NSWindow.setAlphaValue:`, Windows `WS_EX_LAYERED`, X11 `_NET_WM_WINDOW_OPACITY`, browser `canvas.style.opacity`) and the engine otherwise fades the rendered scene client-side. Subscribe with `gfx.UseWindowOpacity()` to re-render on changes.

The OS reduce-transparency accessibility signal is exposed as `Theme.ReducedTransparency` (via `gfx.UseTheme()`), and `style.Q().ReducedTransparency()` matches it declaratively inside `Style.Media(...)` so translucent surfaces can swap for solid ones. The optional `MacOS`, `Windows`, and `Linux` fields of `WindowConfig` and `PanelConfig` expose typed, zero-value-safe per-OS overrides (backdrop materials, corner style, display backend, and Wayland decoration tier) as plain Go structs with no build tags. Run `go run ./examples/gfx/capabilities` (Appearance tab, plus the `-custom-titlebar` and `-transparent` flags) for a live showcase.

## Menus, system tray, and multi-window apps

For declarative menu bars, context menus, standalone system trays, and multi-surface `gfx.App` and `gfx.RunTray` applications, see [Menus, tray, and multi-window apps](menus-and-tray.md) and the port-neutral [Menus and system tray](../platforms/tray.md) guide. Run `go run ./examples/gfx/capabilities` for a complete showcase.
