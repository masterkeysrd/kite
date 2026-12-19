//go:build js && wasm

package main

import (
	"context"
	"syscall/js"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/wasm"
	_ "github.com/masterkeysrd/kite/website/wasm/term/core"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
	_ "github.com/masterkeysrd/kite/website/wasm/term/ecosystem"
	_ "github.com/masterkeysrd/kite/website/wasm/term/examples"
	_ "github.com/masterkeysrd/kite/website/wasm/term/kitex"
	_ "github.com/masterkeysrd/kite/website/wasm/term/showcase"
	_ "github.com/masterkeysrd/kite/website/wasm/term/tutorial"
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

	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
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

func startCursorBlink(app *term.Engine, canvas js.Value) {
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
	app.AddEventListener(event.EventStop, func(event.Event) { timer.Stop() })
}
