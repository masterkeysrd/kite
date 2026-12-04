//go:build js && wasm

package main

import (
	"context"
	"syscall/js"
	"time"

	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/wasm"
	"github.com/masterkeysrd/kite/website/wasm/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/core"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/showcase"
	_ "github.com/masterkeysrd/kite/website/wasm/demos/tutorial"
)

func main() {
	window := js.Global()
	window.Set("kiteDemos", map[string]any{
		"ready": true,
		"mount": js.FuncOf(mountDemo),
		"list":  js.FuncOf(listDemos),
		"meta":  js.FuncOf(demoMeta),
	})
	window.Call("dispatchEvent", window.Get("CustomEvent").New("kite-demos-ready"))
	select {}
}

func mountDemo(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return nil
	}
	spec, ok := demo.Lookup(args[0].String())
	if !ok {
		return nil
	}
	canvas := args[1]
	b, err := wasm.New(
		canvas,
		wasm.WithSize(spec.Cols, spec.Rows),
		wasm.WithPadding(14),
		wasm.WithDefaultColors(demo.Default.Colors.Text, demo.Default.Colors.CanvasBg),
		wasm.WithCursorColor(demo.Default.Colors.Accent),
	)
	if err != nil {
		return nil
	}

	app := tui.New(b, tui.WithMouseMode(tui.MouseModeTrack))
	demo.Mount(spec, app)
	if spec.CursorBlink {
		startCursorBlink(app, canvas)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go app.Run(ctx)

	var unmount js.Func
	unmount = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		cancel()
		app.Stop()
		unmount.Release()
		return nil
	})
	return map[string]any{"unmount": unmount}
}

func listDemos(_ js.Value, _ []js.Value) any {
	names := demo.List()
	out := make([]any, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

func demoMeta(_ js.Value, args []js.Value) any {
	if len(args) != 1 {
		return nil
	}
	spec, ok := demo.Lookup(args[0].String())
	if !ok {
		return nil
	}
	return map[string]any{
		"cols":        spec.Cols,
		"rows":        spec.Rows,
		"cursorBlink": spec.CursorBlink,
	}
}

func startCursorBlink(app *tui.Engine, canvas js.Value) {
	visible := true
	timer := app.SetInterval(func() {
		doc := js.Global().Get("document")
		if !doc.Truthy() || !canvas.Equal(doc.Get("activeElement")) {
			return
		}
		visible = !visible
		if visible {
			app.RequestFrame()
		} else {
			app.Cursor().Hide()
		}
	}, 550*time.Millisecond)
	app.OnStop(timer.Stop)
}
