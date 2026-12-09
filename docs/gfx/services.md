---
title: Windows, fonts, and platform services
description: Open a window or browser canvas, register fonts, and use the system clipboard and file launcher from a GFX app.
platforms: [GFX]
---

## Open a window

`gfx.New(host, opts...)` creates an engine, and `gfx.Window(opts...)` configures a native window (or browser canvas). Nothing opens until `app.Run(ctx)`, which blocks on the main OS thread until the window closes, `ctx` cancels, or `app.Close()` runs.

Mount a Kitex root with `gfx.CreateRoot(app).Render(...)` or an imperative tree with `app.Mount(...)`.

| Window option | Effect |
| --- | --- |
| `WithTitle(title)` | The window title. Defaults to `Kite` |
| `WithSize(w, h)` | Initial content size in points. Defaults to 800 × 600 |
| `WithMinSize(w, h)` | Smallest content size the user can resize to |
| `WithResizable(v)` | Whether the user can resize the window. On by default |
| `WithFrameless(v)` | Omit the native title bar and frame |
| `WithClearColor(c)` | Color drawn behind everything each frame. Defaults to `#edf3f5` |
| `WithTitleBarStyle(s)` | Window chrome: `TitleBarNative` (default OS chrome) or `TitleBarCustom` (content extends into the titlebar area for unified headerbars) |
| `WithTransparent(v)` | Opt into a per-pixel transparent window surface so OS or page content shows through (defaults `ClearColor` to `style.Transparent`) |
| `WithOpacity(v)` | Initial whole-window opacity in `[0, 1]`; zero keeps the fully opaque default |
| `WithMacOSConfig(cfg)` / `WithWindowsConfig(cfg)` / `WithLinuxConfig(cfg)` | Typed per-OS overrides: macOS backdrop material & GPU driver preference, Windows DWM backdrop material & corner preference, Linux display backend / Wayland decoration tier / backdrop preference |
| `WithAppMenu(m)` | Initial window application menu (`core/menu.Menu`) |
| `WithContextMenuPreference(p)` | Ephemeral context menu presentation preference (`ContextMenuAuto`, `ContextMenuNative`, or `ContextMenuCustom`) |
| `WithCanvasID(id)` | In a browser, the `<canvas id="...">` to draw into |

Engine options go to `gfx.New` after the host: `WithFontRegistry`, `WithClipboard`, `WithProfiler`, `WithTray`, `WithInitialAppMenu`, `WithHidden`, and `WithScaleFactor` and `WithColorScheme` for hosts without a window.

```go
app := gfx.New(gfx.Window(
	gfx.WithTitle("Notes"),
	gfx.WithSize(960, 640),
	gfx.WithMinSize(480, 320),
	gfx.WithClearColor(style.Hex("#ffffff")),
))
gfx.CreateRoot(app).Render(App())
err := app.Run(ctx)
```

## Where a GFX app runs

Swapping the host is a one-line change:

```go
app := gfx.New(gfx.Window(gfx.WithTitle("Notes"), gfx.WithSize(960, 640)))
app := gfx.New(gfx.Headless(960, 640))
app := gfx.New(gfx.Custom(driver, surface, 960, 640))
```

| Host | How | Notes |
| --- | --- | --- |
| `gfx.Window` (macOS) | `go run .` | Cocoa + Metal (`KITE_GFX_DRIVER=vulkan` opts into Vulkan/MoltenVK) |
| `gfx.Window` (Linux 64-bit) | `go run .` | Wayland with X11 fallback + Vulkan (`KITE_GFX_BACKEND=wayland\|x11`, `KITE_WAYLAND_DECOR=auto\|ssd\|libdecor\|builtin\|none`) |
| `gfx.Window` (Windows 64-bit) | `go run .` | Win32 `HWND` (Per-Monitor DPI v2, `IMM32` IME, dark titlebar) + Direct3D 11 / DXGI (hardware or WARP) |
| `gfx.Window` (Browser) | `GOOS=js GOARCH=wasm go build` | HTML `<canvas>` + WebGL2 via Go's `wasm_exec.js` |
| `gfx.TrayPanel(cfg...)` | `go run .` | Single-call accessory tray item + persistent hidden floating panel (see [Menus, tray, and multi-window apps](menus-and-tray.md)) |
| `gfx.NewApp(cfg...)` | `go run .` | Multi-surface app coordinating multiple windows, floating panels, and trays on one OS loop with a single GPU `Driver`, shared `Atlas`, and shared `FontRegistry` |
| `gfx.Headless(w, h)` | `go run .` | No window or GPU; runs until `ctx` cancels or `app.Close()` |
| `gfx.Custom(driver, surface, w, h)` | `gfx/gfxtest` | Presents to your own `gfx.Driver` and `gfx.Surface` (see [Testing GFX apps](testing.md)) |

To drive frames manually, skip `Run`, mount a tree, and call `StepFrame`.

## Fonts

| Host | Default Registry | Behavior |
| --- | --- | --- |
| `gfx.Window` | `gfx.NewSystemFontRegistry()` | OS sans-serif/monospace + lazy per-rune fallback (CJK, RTL, symbols, `sbix`/`CBDT`/`COLRv1` emoji) with native rasterizers (CoreText, DirectWrite, FreeType) |
| `gfx.Headless`, `gfx.Custom`, `gfxtest` | `gfx.NewFontRegistry()` | Embedded Go sans-serif & monospace fonts for deterministic tests |

Run `go run ./examples/gfx/text` to test multi-script fallback, color emoji, variable weights, and live IME candidate positioning.

Register your own faces and pass the registry as an engine option:

```go
//go:embed Inter-Regular.ttf
var interRegular []byte

func main() {
	fonts := gfx.NewSystemFontRegistry()
	if _, err := fonts.RegisterTTF("Inter", style.FontWeightNormal, false, interRegular); err != nil {
		log.Fatal(err)
	}
	app := gfx.New(gfx.Window(), gfx.WithFontRegistry(fonts))
	gfx.CreateRoot(app).Render(App())
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

Then select the family in a style: `style.S().FontFamily("Inter")`. Call `RegisterTTF` once per weight and italic combination, or `RegisterTTC` for a collection file. Embed font data rather than reading from disk if the same program also builds for the browser.

## Clipboard

`gfx.Window` installs `platform/clipboard`, the operating system's clipboard, so clipboard access works with no setup. `Headless` and `Custom` hosts have no clipboard. Supply your own `core/clipboard.Clipboard` with `gfx.WithClipboard` when you want a fake in tests or a different provider.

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

`WindowConfig.TitleBarStyle` (or `gfx.WithTitleBarStyle`) selects the window chrome: `TitleBarNative` keeps the default OS chrome, while `TitleBarCustom` extends content into the titlebar area so apps can render unified headerbars. macOS keeps native traffic lights and reports their safe inset, Windows removes the top non-client bar via `WM_NCCALCSIZE` (preserving rounded corners and Aero Snap), and Wayland/X11 open frameless windows wired to native move, resize, maximize, and window-menu requests.

`gfx.UseWindowControls()` returns the low-level `gfx.WindowControls` actions (`StartDrag`, `StartResize(edge)`, `Minimize`, `ToggleMaximize`, `Close`, `ShowWindowMenu(x, y)`) plus layout hints (`Maximized`, `ControlsOnLeft`, `SafeInset`, `CustomTitleBar`) so custom titlebars need zero OS-specific APIs. The ready-made `gfx.TitleBar` component (with `Leading`, `Center`, and `Trailing` slots) handles drag-to-move, double-click maximize, right-click window menu, and OS caption buttons, and `gfx.MenuButton` renders a hamburger button that opens a `core/menu.Menu` through Kite's floating popup stack.

`Transparent: true` (or `gfx.WithTransparent(true)`) requests a per-pixel transparent surface without requiring a backdrop, which pairs with root `View` `Background(RGBA)` or `SetClearColor(...)` for Ghostty/Alacritty-style adjustable background opacity. Whole-window opacity is available through `WindowConfig.Opacity` / `gfx.WithOpacity(v)` and the runtime `SetOpacity(float32)` / `Opacity() float32` on `Engine`, `WindowHandle`, and `PanelHandle`; the OS applies it natively where supported (macOS `NSWindow.setAlphaValue:`, Windows `WS_EX_LAYERED`, X11 `_NET_WM_WINDOW_OPACITY`, browser `canvas.style.opacity`) and the engine otherwise fades the rendered scene client-side. Subscribe with `gfx.UseWindowOpacity()` to re-render on changes.

The OS reduce-transparency accessibility signal is exposed as `Theme.ReducedTransparency` (via `gfx.UseTheme()`), and `style.Q().ReducedTransparency()` matches it declaratively inside `Style.Media(...)` so translucent surfaces can swap for solid ones. Optional `gfx.WithMacOSConfig`, `gfx.WithWindowsConfig`, and `gfx.WithLinuxConfig` blocks expose typed, zero-value-safe per-OS overrides (backdrop materials, corner style, display backend, and Wayland decoration tier) as plain Go structs with no build tags. Run `go run ./examples/gfx/capabilities` (Appearance tab, plus the `-custom-titlebar` and `-transparent` flags) for a live showcase.

## Menus, system tray, and multi-window apps

For declarative menu bars, context menus, standalone system trays, and multi-surface `gfx.App` / `gfx.TrayPanel` applications, see [Menus, tray, and multi-window apps](menus-and-tray.md) and the port-neutral [Menus and system tray](../platforms/tray.md) guide. Run `go run ./examples/gfx/capabilities` for a complete showcase.
