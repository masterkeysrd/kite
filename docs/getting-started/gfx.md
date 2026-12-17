---
title: GFX quickstart
description: Build a reactive Kitex counter in a native desktop window or browser canvas.
platforms: [GFX]
---

This guide covers Kite's GFX port, which draws every pixel itself in a desktop window or a browser canvas. To compare it with the terminal port, see [Choose a platform](../platforms/index.md).

Use Go **1.26.2+** on macOS, Linux (64-bit), or Windows (64-bit) to run this example in a native window. In an empty directory, create a module:

```sh
go mod init example.com/gfx-counter
go get github.com/masterkeysrd/kite/gfx
```

Save this as `main.go`:

```go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/kitex"
)

var counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	
    return ui.Button(ui.ButtonProps{
		OnPress: func() {
			setCount.Update(func(n int) int { return n + 1 })
		},
	}, kitex.Textf("Count: %d", count()))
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
        Width: 320,
        Height: 160,
    })

    ui.CreateRoot(w.Body()).Render(counter())
    app.OnStart(func(ctx context.Context) error {
        _, err := w.Open().Await(ctx)
        return err
    })
	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
```

Run `go mod tidy`, then `go run .`. Click the button to increment the count. Kitex re-renders the component when the state changes. Closing the last window requests a quit on Windows and Linux. On macOS use Cmd+Q.
Ctrl+C cancels the context on all three platforms.

## Native, browser, and headless

You choose where the app runs by building a backend and passing it to `gfx.New`: `skyglow` for native windows, `web` for a browser canvas. A program that targets both keeps one `newBackend` function per build, in a `backend_native.go` file (`//go:build !js`, calling `skyglow.New`) and a `backend_js.go` file (calling `web.New`). Every desktop backend builds with `CGO_ENABLED=0` and runs from `main` on the main OS thread:

| Target | Window & GPU | Notes |
| --- | --- | --- |
| **macOS** | Cocoa + Metal (`skyglow.Config.Driver` or `KITE_GFX_DRIVER=vulkan` for Vulkan) | Native CoreText rasterization & `NSTextInputClient` IME |
| **Linux (64-bit)** | Wayland / X11 + Vulkan (`KITE_GFX_BACKEND=wayland\|x11`) | Needs `libvulkan1`, `libxkbcommon0`, and `libwayland-client0` or `libx11-6` |
| **Windows (64-bit)** | Win32 `HWND` + Direct3D 11 / DXGI (hardware or WARP) | Per-Monitor DPI v2, DirectWrite rasterization, `IMM32` IME |
| **Browser** | HTML `<canvas>` + WebGL2 (`GOOS=js GOARCH=wasm`) | Build the app on `web.New(web.Config{Canvas: "app"})` instead of `skyglow.New`, loaded via Go's `wasm_exec.js` |
| **Headless** | `gfx/backend/headless` or `gfx/gfxtest` | No window or GPU required |

## Next steps

- Build screens with the [GFX elements](../gfx/elements.md), style them in [pixels](../gfx/styling.md), set up [windows, fonts, and services](../gfx/services.md), and [test without a window](../gfx/testing.md).
- Learn the shared Kitex APIs in [Components](../kitex/components.md) and [Hooks](../kitex/hooks.md), or build a TUI with the [Terminal quickstart](quickstart.md).
- From the Kite checkout, run `go run ./examples/gfx/counter` for a more complete GFX demo (`examples/gfx/counter/main.go`). Add `-out preview.svg` to save a headless snapshot instead.
