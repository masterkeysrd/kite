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

func demoSize(name string) (cols, rows int) {
	switch name {
	case "doc-elements-login":
		return 28, 8
	case "doc-elements-label":
		return 28, 7
	case "doc-elements-dialog":
		return 28, 7
	case "doc-styling-when":
		return 23, 5
	case "doc-styling-borders":
		return 47, 5
	case "doc-styling-scheme":
		return 24, 5
	case "doc-layout-flex":
		return 38, 7
	case "doc-layout-list":
		return 25, 8
	case "doc-events-key":
		return 28, 7
	case "doc-events-focus":
		return 26, 7
	case "doc-animation-color":
		return 27, 5
	case "doc-animation-grid":
		return 34, 5
	case "doc-kitex-card":
		return 24, 11
	case "doc-kitex-ref":
		return 28, 5
	case "doc-kitex-state":
		return 28, 5
	case "doc-kitex-context":
		return 24, 5
	case "doc-trail":
		return 30, 8
	case "doc-flight":
		return 39, 7
	case "doc-stage":
		return 96, 40
	case "forms":
		return demoCols, 9
	case "learn-ui", "learn-state":
		return demoCols, 11
	case "learn-interactive", "learn-async", "learn-navigation":
		return demoCols, 13
	case "learn-form":
		return demoCols, 15
	case "doc-kitex-error-boundary":
		return demoCols, 3
	case "doc-layout-grid":
		return demoCols, 4
	case "doc-animation", "doc-events", "doc-styling":
		return demoCols, 5
	case "doc-kitex-usekey":
		return demoCols, 5
	case "doc-layout-scroll":
		return demoCols, 8
	case "doc-form":
		return demoCols, 7
	case "doc-layout-table":
		return demoCols, 10
	case "doc-elements":
		return demoCols, 13
	default:
		return demoCols, demoRows
	}
}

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

	cols, rows := demoSize(name)
	b, err := wasm.New(
		canvas,
		wasm.WithSize(cols, rows),
		wasm.WithPadding(14),
		wasm.WithDefaultColors(colorText, colorCanvasBg),
		wasm.WithCursorColor(colorAccent),
	)
	if err != nil {
		return nil
	}

	app := kite.New(b, kite.WithMouseMode(kite.MouseModeTrack))

	switch name {
	case "doc-elements-login":
		mountLogin(app)
	case "doc-elements-label":
		mountLabels(app)
	case "doc-elements-dialog":
		mountDialog(app)
	case "doc-styling-when":
		mountWhen(app)
	case "doc-styling-borders":
		mountBorders(app)
	case "doc-styling-scheme":
		mountScheme(app)
	case "doc-layout-flex":
		mountFlex(app)
	case "doc-layout-list":
		mountList(app)
	case "doc-events-key":
		mountKeys(app)
	case "doc-events-focus":
		mountFocus(app)
	case "doc-animation-color":
		mountColor(app)
	case "doc-animation-grid":
		mountTrackTween(app)
	case "doc-kitex-card":
		kitex.CreateRoot(app).Render(taskCard())
	case "doc-kitex-ref":
		kitex.CreateRoot(app).Render(refSearch())
	case "doc-kitex-state":
		kitex.CreateRoot(app).Render(counter())
	case "doc-kitex-context":
		kitex.CreateRoot(app).Render(themePanel())
	case "doc-trail":
		kitex.CreateRoot(app).Render(trailPreview())
	case "doc-flight":
		kitex.CreateRoot(app).Render(inboxStack())
	case "doc-stage":
		kitex.CreateRoot(app).Render(taskStage())
	case "components":
		root := kitex.CreateRoot(app)
		root.Render(PackageCard())
	case "forms":
		root := kitex.CreateRoot(app)
		root.Render(SignupForm())
	case "layout":
		app.Mount(buildGridLayout(app))
	case "table":
		app.Mount(buildTableView(app))
	case "doc-animation":
		mountDocAnimation(app)
	case "doc-elements":
		app.Mount(preferences(func(bool) {}, func(string) {}, func(string) {}))
	case "doc-styling":
		mountDocStyling(app)
	case "doc-layout-grid":
		mountDocLayoutGrid(app)
	case "doc-layout-table":
		mountDocLayoutTable(app)
	case "doc-layout-scroll":
		mountDocLayoutScroll(app)
	case "doc-events":
		mountDocEvents(app)
	case "doc-kitex-error-boundary":
		kitex.CreateRoot(app).Render(previewPane("document", preview(), nil))
	case "doc-kitex-usekey":
		kitex.CreateRoot(app).Render(editorPreview())
	case "doc-form":
		props := DraftEditorProps{Save: func(Draft) error { return nil }}
		kitex.CreateRoot(app).Render(draftEditor.Props(props))
	default:
		node := learnDemo(app, name)
		if node == nil {
			app.Stop()
			return nil
		}
		kitex.CreateRoot(app).Render(node)
	}

	switch name {
	case "forms", "learn-form", "doc-kitex-usekey", "doc-form",
		"doc-elements-login", "doc-elements-label", "doc-kitex-ref", "doc-events-key", "doc-stage":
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
