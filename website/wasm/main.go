//go:build js && wasm

package main

import (
	"context"
	"syscall/js"
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/backend/wasm"
	"github.com/masterkeysrd/kite/extras/kitex"
)

const (
	demoCols = 52
	demoRows = 18
)

func main() {
	window := js.Global()
	window.Set("kiteDemos", map[string]any{
		"ready": true,
		"mount": js.FuncOf(mountDemo),
	})

	readyEvent := window.Get("CustomEvent").New("kite-demos-ready")
	window.Call("dispatchEvent", readyEvent)

	select {}
}

func mountDemo(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return nil
	}

	name := args[0].String()
	canvas := args[1]

	b, err := wasm.New(
		canvas,
		wasm.WithSize(demoCols, demoRows),
		wasm.WithPadding(14),
		wasm.WithDefaultColors(colorText, colorCanvasBg),
		wasm.WithCursorColor(colorAccent),
	)
	if err != nil {
		return nil
	}

	app := kite.New(b, kite.WithMouseMode(kite.MouseModeTrack))

	switch name {
	case "components":
		root := kitex.CreateRoot(app)
		root.Render(PackageCard())
	case "forms":
		root := kitex.CreateRoot(app)
		root.Render(SignupForm())
		startCursorBlink(app, canvas)
	case "layout":
		app.Mount(buildGridLayout(app))
	case "table":
		app.Mount(buildTableView(app))
	default:
		node := learnDemo(app, name)
		if node == nil {
			app.Stop()
			return nil
		}
		kitex.CreateRoot(app).Render(node)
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

	return map[string]any{
		"unmount": unmount,
	}
}

func startCursorBlink(app *kite.Engine, canvas js.Value) {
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
