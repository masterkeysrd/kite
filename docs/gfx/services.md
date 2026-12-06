---
title: Windows, fonts, and platform services
description: Open a window or browser canvas, register fonts, and use the system clipboard and file launcher from a GFX app.
platforms: [GFX]
---

## Open a window

`gfx.New(host, opts...)` creates an engine. `gfx.Window(opts...)` is the host for a window, or a canvas in a browser. It holds configuration only: nothing opens, and nothing can fail, until `app.Run(ctx)`. Opening the window, main-thread requirements and `gfx.ErrUnsupportedPlatform` all surface from `Run`, which blocks until the window closes, `ctx` is cancelled or `app.Close()` is called. On desktop operating systems, call `Run` from `main` on the main OS thread.

Mount an element tree with `app.Mount`, a Kitex component with `gfx.CreateRoot(app).Render`, or both.

| Window option | Effect |
| --- | --- |
| `WithTitle(title)` | The window title. Defaults to `Kite` |
| `WithSize(w, h)` | Initial content size in points. Defaults to 800 × 600 |
| `WithMinSize(w, h)` | Smallest content size the user can resize to |
| `WithResizable(v)` | Whether the user can resize the window. On by default |
| `WithFrameless(v)` | Omit the native title bar and frame |
| `WithClearColor(c)` | Color drawn behind everything each frame. Defaults to `#edf3f5` |
| `WithCanvasID(id)` | In a browser, the `<canvas id="...">` to draw into |

Engine options go to `gfx.New` after the host: `WithFontRegistry`, `WithClipboard`, `WithProfiler`, and `WithScaleFactor` and `WithColorScheme` for hosts without a window.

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
app := gfx.New(gfx.Custom(driver, 960, 640))
```

| Host | How | Notes |
| --- | --- | --- |
| `gfx.Window` on macOS | `go run .` | A Cocoa window rendered with Metal (`KITE_GFX_DRIVER=vulkan` opts into Vulkan/MoltenVK) |
| `gfx.Window` on Linux (64-bit) | `go run .` | Auto-detects Wayland (`WAYLAND_DISPLAY`) with X11 (`DISPLAY`) fallback, rendered with Vulkan (`CGO_ENABLED=0`). Override with `KITE_GFX_BACKEND=wayland\|x11`; on Wayland, decorations negotiate server-side (`zxdg_decoration_manager_v1`) → `libdecor-0` → built-in Adwaita-styled CSD (`KITE_WAYLAND_DECOR=auto\|ssd\|libdecor\|builtin\|none`) |
| `gfx.Window` on Windows (64-bit) | `go run .` | A Win32 `HWND` window (Per-Monitor DPI v2, `IMM32` IME, DWM dark titlebar) rendered with Direct3D 11 / DXGI flip-model (`CGO_ENABLED=0`, hardware with WARP fallback) |
| `gfx.Window` in a browser | `GOOS=js GOARCH=wasm go build -o app.wasm .` | The same `main` draws on a canvas with WebGL2. Load it with the Go toolchain's `wasm_exec.js` |
| `gfx.Window` elsewhere | — | `Run` returns `gfx.ErrUnsupportedPlatform` |
| `gfx.Headless(w, h)` | `go run .` | Draws nowhere. `Run` behaves like a window that never closes, until `ctx` is cancelled or `app.Close()` is called |
| `gfx.Custom(driver, w, h)` | `gfx/gfxtest` | Presents frames to your `gfx.Driver`, such as a recorder. See [Testing GFX apps](testing.md) |

A cancelled context or `app.Close()` ends `Run` without an error. To drive the engine yourself, skip `Run`, mount a tree and call `StepFrame` when a frame is due.

## Fonts

A `FontRegistry` resolves a font family, weight, and italic flag to a face. The registry you get depends on how the app starts:

- `gfx.Window` uses `gfx.NewSystemFontRegistry()`, which prefers the operating system's sans-serif and monospace fonts, discovers OS fallback fonts (CJK, RTL, symbols, and color emoji via `sbix`/`CBDT`/`COLR`) lazily on demand, and loads font files only when a rune needs them.
- `gfx.Headless`, `gfx.Custom` and `gfxtest.New` use `gfx.NewFontRegistry()`, which holds only the embedded Go sans-serif and monospace fonts. Tests then render identically on every machine.
- Run `go run ./examples/gfx/text` to inspect multi-script fallback, inline color emoji, weights, and live IME candidate positioning across macOS (`NSTextInputClient`), Windows (`IMM32`), and Linux Wayland (`zwp_text_input_v3`).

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

Besides `ReadText` and `WriteText`, `ListFormats`, `Read(mime)`, and `Write(mime, data)` handle other types such as `image/png` and `text/html`. Which formats exist depends on the platform, and a read can fail, so always handle the rejection. See the [Clipboard guide](../ecosystem/clipboard.md) for paste events and format preference, and run `go run ./examples/gfx/clipboard` for a working workbench.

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

Validate user-provided input before calling these functions, and don't pass untrusted strings to `Path`. Run `go run ./examples/gfx/open` for a resource launcher that shows each outcome.
