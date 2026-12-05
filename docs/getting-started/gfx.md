---
title: GFX quickstart
description: Build a reactive Kitex counter in a native macOS window.
platforms: [GFX]
---

This guide covers Kite's GFX port, which draws every pixel itself in a desktop window or a browser canvas. To compare it with the terminal port, see [Choose a platform](../platforms/index.md).

Use Go **1.26.1+** and macOS to run this example in a native window. In an empty directory, create a module:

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

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
)

var counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	return gfx.Button(gfx.ButtonProps{
		OnPress: func() {
			setCount.Update(func(n int) int { return n + 1 })
		},
	}, kitex.Textf("Count: %d", count()))
})

func main() {
	app := gfx.New(gfx.Window(gfx.WithTitle("Counter"), gfx.WithSize(320, 160)))
	gfx.CreateRoot(app).Render(counter())
	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

Run `go mod tidy`, then `go run .`. Click the button to increment the count. Kitex re-renders the component when the state changes. Close the window to exit.

## Native, browser, and headless

- **Native:** `gfx.Window` opens a Cocoa window rendered with Metal on macOS when you call `app.Run`. Call it from `main` on the main OS thread. Native builds for other operating systems return `gfx.ErrUnsupportedPlatform` from `Run`.
- **Browser:** Build the same entry point with `GOOS=js GOARCH=wasm go build -o app.wasm .` and load it in a browser with the Go toolchain's matching `wasm_exec.js`. `gfx.Window` renders to an HTML canvas using WebGL2; it does not open a native window.
- **Headless:** Use `gfx/gfxtest` to send input and inspect frames without opening a window. To run the same app with no window, replace `gfx.Window(...)` with `gfx.Headless(w, h)`.

## Next steps

- Build screens with the [GFX widgets](../gfx/widgets.md), style them in [pixels](../gfx/styling.md), set up [windows, fonts, and services](../gfx/services.md), and [test without a window](../gfx/testing.md).
- Learn the shared Kitex APIs in [Components](../kitex/components.md) and [Hooks](../kitex/hooks.md), or build a TUI with the [Terminal quickstart](quickstart.md).
- From the Kite checkout, run `go run ./examples/gfx/counter` for a more complete GFX demo (`examples/gfx/counter/main.go`). Add `-out preview.svg` to save a headless snapshot instead.
