# 🪁 Kite

[Docs & Live Demos](https://masterkeysrd.github.io/kite/) · [Go Reference](https://pkg.go.dev/github.com/masterkeysrd/kite) · [![CI](https://github.com/masterkeysrd/kite/actions/workflows/ci.yml/badge.svg)](https://github.com/masterkeysrd/kite/actions/workflows/ci.yml) · [MIT License](LICENSE) · [Go 1.26.1+](go.mod)

Kite is a DOM-like UI framework for Go. It brings web-inspired development paradigms—such as a logical DOM tree, CSS-style flexbox layout, standard event propagation, and scrolling—to terminal apps and, through its GFX port, to GPU-drawn desktop and browser apps. One component model (Kitex) and one event model run on every port; web view and native ports are planned. See [Choose a platform](docs/platforms/index.md) to compare ports.

<p align="center">
  <img width="1000" height="600" alt="kitex_demo" src="https://github.com/user-attachments/assets/0aab873b-8bb8-4f02-9323-6041bfc301a3" />
</p>

## ✨ Features

- Lay out text, buttons, inputs, and tables in terminal cells with Flexbox or Grid. Style interactive states such as `:hover` and `:focus` separately, and respond to the host’s [preferred color scheme](docs/term/styling.md#preferred-color-scheme).
- Handle keyboard and mouse input through capture, target, and bubble phases. Focus navigation, scrolling, and text editing work on the same DOM tree.
- Run an [interactive editor, pager, or shell](docs/term/backends-and-terminal.md#running-an-interactive-command) with `ExecProcess`, then resume the TUI.
- Update individual nodes directly or describe the UI as a function of state with Kitex. Both use the same rendering pipeline and headless test backend. A Kitex [error boundary](docs/kitex/components.md#error-boundaries) can replace a failed subtree without interrupting its siblings.

The [documentation site](https://masterkeysrd.github.io/kite/) pairs Go snippets with four interactive browser demos, and the [Learn Kite](https://masterkeysrd.github.io/kite/learn/) guide adds six live Task Manager examples. See [Preview the documentation](CONTRIBUTING.md#preview-the-documentation) to run the site locally.

## Choosing Your Layer

Kite has a **Terminal** port (`term`) and a **GFX** port (`gfx`), which draws every pixel itself in a desktop window or a browser canvas. Components, hooks, state packages, and the event model are shared; elements, styles, and hosts belong to each port. [Choose a platform](docs/platforms/index.md) compares them in detail.

| What are you building? | Start here |
| --- | --- |
| Full-screen reactive app | `term` + [`term/backend/uv`](term/backend/uv/) + [`kitex`](kitex/). Mount components with `term.CreateRoot(app)`. See [Kitex hooks](docs/kitex/hooks.md) for lazy state, context, and keyboard shortcuts. |
| Desktop or browser app (GFX) | Call `gfx.Run(ctx, gfx.WindowConfig{Title: "My app"}, func(w *gfx.WindowHandle) { gfx.CreateRoot(w.Engine()).Render(App()) })` from `main` (or build a multi-surface `gfx.NewApp`) to open a native desktop window on macOS (Metal by default, or Vulkan via `KITE_GFX_DRIVER=vulkan`), Linux (Wayland with X11 fallback, rendered with Vulkan), or Windows (Win32 + Direct3D 11 / DXGI flip-model), or a browser WebGL2 canvas. Native windows prefer system UI fonts and load font files on demand; `gfx/offscreen` and `gfxtest` use embedded Go fonts unless given a custom registry. `gfx.NewSystemFontRegistry()` opts into the native selection explicitly. Run `go run ./examples/gfx/dashboard` for a live example or `go run ./examples/gfx/dashboard -out preview.svg` for a headless snapshot. Test input and inspect frames on any supported OS with [`gfx/gfxtest`](gfx/gfxtest/). |
| SSH or custom PTY app | Use [`term/backend/uv`](term/backend/uv/) with [session streams and resize notifications](docs/term/backends-and-terminal.md#custom-io--ssh-embedding). |
| Terminal app in a browser canvas | Build for `GOOS=js GOARCH=wasm` and pass [`wasm.New(canvas)`](term/backend/wasm/doc.go) to `term.New`. The same Kite elements and Kitex components run on the canvas. |
| Inline CLI with permanent scrollback | [`trail`](./trail/) + [`kitex`](kitex/). Use `<Static>` for finished items and keep the current task live below them. |
| Retained-mode DOM or custom widgets | `term` + [`term/backend/uv`](term/backend/uv/) + [`term/element`](term/element/) + [`term/style`](term/style/). Use [`core/dom`](core/dom/) for node identity, traversal, and logical border-box and content-box geometry, [`core/event`](core/event/) for input. |
| Optional app features | [`kites`](kites/) for global state, [`wind`](wind/) for async queries with prefetching, polling, and retries, streams, and optimistic mutations, [`flight`](flight/) for stack routing, [`form`](form/) for typed validation, in-place reset, and cancellable async submission. |
| Optional tools and integrations | [`x/stage`](x/stage/) for a component playground, [`platform/clipboard`](platform/clipboard/) for the OS-native multi-MIME clipboard, [`platform/open`](platform/open/) to open links and files or reveal items in the file manager, [`platform/tray`](platform/tray/) for a standalone OS system tray (`core/tray`), [`devtools`](devtools/) for the web inspector, X-Ray, and profiler, [`term/termtest`](term/termtest/) and [`kitex/kitextest`](kitex/kitextest/) for headless TUI and port-free component tests, respectively. |

For a browser GFX build, compile your existing `gfx.Run` entry point with
`GOOS=js GOARCH=wasm go build -o app.wasm` and load it with the matching Go `wasm_exec.js`.
By default Kite uses the first canvas or creates one. Set `WindowConfig.CanvasID` to `"app"`
to select an existing `<canvas id="app">`. The browser must support WebGL2.

GFX guides cover [elements](docs/gfx/elements.md), [styling and units](docs/gfx/styling.md), [windows, fonts, and services](docs/gfx/services.md), [menus and tray](docs/gfx/menus-and-tray.md), and [headless testing](docs/gfx/testing.md).

For runnable examples of native services and desktop capabilities, see the GFX [desktop capabilities showcase](examples/gfx/capabilities/) (menus, context menus, system tray, tray panels, native backdrops, custom titlebars, window opacity, Clipboard workbench, and Resource Launcher).

## 🚀 Getting Started

With **Go 1.26.1 or newer**, start in an empty directory:

```bash
go mod init hello-kite
go get github.com/masterkeysrd/kite/term
```

Save **either** example below as `main.go`, then run `go mod tidy` and `go run .` in your terminal. Hover over the button to highlight it, click to increment the count, and press **Ctrl+C** to quit.

### Reactive component app

Kitex calls `App` again when the count changes. The root mounts a full-viewport container and unmounts the component tree when the engine stops.

```go
package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
)

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	hover := style.S().Background(style.Hex("#334155"))

	return term.Button(term.ButtonProps{
		Style: style.S().Hover(hover),
		OnPress: func() {
			setCount(count() + 1)
		},
	}, kitex.Textf("Count: %d", count()))
})

func main() {
	b, err := uv.New()
	if err != nil {
		log.Fatal(err)
	}

	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	root := term.CreateRoot(app)
	root.Render(App())

	app.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		if k, ok := e.(*event.KeyEvent); ok && k.MatchString("ctrl+c") {
			app.Stop()
		}
	}, event.Capture())

	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

### Low-level retained DOM

Here the button is created once. Its press handler updates the existing label rather than rendering a component again.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/style"
)

func main() {
	b, err := uv.New()
	if err != nil {
		log.Fatal(err)
	}

	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	count := 0
	hover := style.S().Background(style.Hex("#334155"))
	button := element.Button("Count: 0").Style(style.S().Hover(hover))
	button.OnPress(func() {
		count++
		button.SetData(fmt.Sprintf("Count: %d", count))
	})

	ui := element.Box(button)
	app.Mount(ui)
	app.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		if k, ok := e.(*event.KeyEvent); ok && k.MatchString("ctrl+c") {
			app.Stop()
		}
	}, event.Capture())

	if err := app.Run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
```

## 🏗 Architecture Overview

`kitex/` reconciles components through a host interface. `core/` defines shared contracts, including [`core/scheduler`](core/scheduler/) for background work and foreground task queues. `term/` supplies terminal rendering, elements, tags, and input hooks. `wind/`, `kites/`, `flight/`, and `form/` are port-independent. `trail/` builds on `term/` for inline CLIs. `platform/clipboard` supplies native clipboard access or the permission-gated browser clipboard. `platform/open` provides synchronous `URL` (HTTP, HTTPS, or mailto), `Path` (open an existing file or directory), and `Reveal` (select it in the file manager), each with a `Context` variant. On the web, `URL` requests a new tab (subject to popup policy); `Path` and `Reveal` return `open.ErrUnsupported`. On Linux, `Reveal` opens the parent directory when selection is unavailable. `x/` contains only the experimental Stage registry and viewer, `devtools/` exposes inspection, and `internal/` implements the shared engine.

**Public packages** are the interfaces to build against:

| Concern | Packages |
| --- | --- |
| Application lifecycle and terminal I/O | `term` creates and configures the app; [`internal/term/engine`](internal/term/engine/) runs frames and schedules work; [`term/backend`](term/backend/) supplies input and receives frames; [`term`](term/) exposes host services such as the cursor and clipboard. |
| UI and interaction | [`core/dom`](core/dom/) defines the tree; [`term/element`](term/element/) supplies widgets, including [clickable labels for form controls](docs/term/elements.md#label); [`term/style`](term/style/) describes appearance and layout; [`core/event`](core/event/) defines input and provides `NewTarget()` and `NewDispatcher()` for standalone event propagation. |
| Supporting tools | [`core/animation`](core/animation/) interpolates properties; [`core/promise`](core/promise/) represents async results; [`core/log`](core/log/) supports TUI-safe logging; [`term/termtest`](term/termtest/) runs headless tests; [`devtools`](devtools/) inspects a running app. |

**Internal pipeline packages** are implementation details, not application imports. Public geometry uses the float32 logical types `geom.Point`, `geom.Size`, `geom.Rect`, and `geom.Edges`; cell buffers use integer `geom.CellPoint`, `geom.CellSize`, and `geom.CellRect`. Layout uses the same operations with its own quantum type. Elements expose logical overlay configuration through `dom.AnchoredOverlay` and query `dom.View.ScrollbarSize` for scrollbar space. `internal/engine/frameloop` schedules tasks and animations independently of rendering. Layout-driven ports use `internal/engine.LayoutPipeline` and a port-specific presenter; delegated ports supply their own frame runner. DevTools accepts an `inspector.Target`, including the TUI engine. Each layout frame, `internal/render` bridges the DOM to visual objects, `internal/styler` resolves the style cascade, `internal/layout` computes geometry in integer quanta using an injected shaper and metrics. Render objects cache a port-independent `layout.Style`, and caret and byte-offset hit tests use shaped fragment geometry. `internal/term` projects resolved styles into layout values and supplies terminal cell metrics and cached Unicode grapheme shaping, and `internal/paint` draws cells for the backend. `internal/focus` handles focus navigation; `internal/text` provides the editing buffer.

## 🧪 Headless Testing

For GFX apps, [`gfxtest`](gfx/gfxtest/doc.go) records draw commands without opening a window. Its package example uses `Play` to edit a text field and `Expect` to check the result. Use `LastScene` for draw-order assertions or `DumpSVG` to inspect the frame visually.

For terminal apps, save this as `input_test.go` alongside either quickstart. `Flush` paints the pending frame. The first run creates `testdata/input.golden`; review and commit it so subsequent runs compare against a known frame.

```go
package main

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestInput(t *testing.T) {
	env := termtest.New(t, 32, 4)
	env.Mount(element.Input("").WithID("name"))
	env.Flush()

	input := termtest.ByID[*element.InputElement](t, env, "name")
	input.Focus()
	env.Type("Kite")
	env.Flush()

	if got := input.Value(); got != "Kite" {
		t.Fatalf("input value = %q, want Kite", got)
	}
	env.MatchGolden(t, "input")
}
```

## 🛠 Developer Tools

Call this helper before `app.Run` in a development build and handle the returned error. **F12** opens the Web Inspector for the DOM tree, computed styles, and frame profiler. **Ctrl+D** toggles X-Ray Mode to show layout boxes in the terminal.

```go
package main

import (
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/devtools"
)

func installTools(app *term.Engine) error {
	_, err := devtools.Install(app, devtools.Options{
		ServerAddr: "127.0.0.1:8080",
	})
	return err
}
```

## 🎭 Stage – Component Playground

Preview a component without starting the rest of your application. Change the label in the controls panel, then press the button to see its action in the log. See the [Stage demo](examples/term/stage/) for more scenes.

<p align="center">
  <img width="1100" height="650" alt="stage" src="https://github.com/user-attachments/assets/20458a5f-17a8-488c-8e16-0c71788b99f4" />
</p>

```go
package main

import (
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/x/stage"
	termstage "github.com/masterkeysrd/kite/x/stage/term"
)

func main() {
	playground := stage.New()
	playground.Register("Button", []stage.Scene{
		{
			Name: "Default",
			Render: func(c *stage.Context) kitex.Node {
				label := c.Text("Label", "Save")
				return term.Button(term.ButtonProps{
					OnPress: func() {
						c.Log("Save pressed")
					},
				}, kitex.Text(label))
			},
		},
	})
	termstage.Run(playground)
}
```

## 👣 Trail – Inline CLI Mode

Trail runs at the terminal cursor without switching to the alternate screen. `trail.Static` writes new items permanently to scrollback; the live UI below can change without rewriting them. Trail handles **Ctrl+C** by default. See the [Trail demo](examples/term/trail/) for a multi-step task list.

<p align="center">
  <img width="960" height="540" alt="trail_demo" src="https://github.com/user-attachments/assets/2adc3681-c760-4707-84b4-896a47b298fe" />
</p>

```go
package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/trail"
)

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	return kitex.Fragment(
		trail.Static([]string{"Configuration loaded"}, func(item string, _ int) kitex.Node {
			return kitex.Text(item)
		}),
		kitex.Text("Ready. Press Ctrl+C to quit."),
	)
})

func main() {
	if err := trail.Run(context.Background(), App()); err != nil {
		log.Fatal(err)
	}
}
```

## 📋 Multi-MIME Clipboard

The default terminal clipboard uses OSC 52 for plain text. For local apps that accept images, HTML, or URI lists, configure the [native provider](platform/clipboard/) when creating the engine. The `core/clipboard.Clipboard` contract is also available as `term.Clipboard` and `platform/clipboard.Clipboard`. Widgets access it through their document's terminal:

```go
package main

import (
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/platform/clipboard"
	"github.com/masterkeysrd/kite/core/promise"
)

func newApp(b term.Backend) *term.Engine {
	return term.New(b, term.WithClipboard(clipboard.New()))
}

func readPNG(doc dom.Document) *promise.Promise[[]byte] {
	return term.TerminalFrom(doc).Clipboard().Read("image/png")
}
```

In a paste listener, `event.ClipboardEvent.Items` contains the available MIME payloads. Call `PreventDefault()` when you handle an image yourself; otherwise a focused text control inserts the plain-text payload.

## ✨ Animations & CSS Grid Layout

Grid supports explicit tracks, `fr` units, and auto-placement. Use `el.Animate(from, to, animation.Options{Duration: time.Second})` for grid tracks, dimensions, and colors, or `animation.Play(win, tween)` for custom values. Register entrance animations with `el.OnConnect(replay)` and cleanup with `el.OnDisconnect(cleanup)`.

<p align="center">
  <img width="1000" height="560" alt="grid_animation" src="https://github.com/user-attachments/assets/3a3430dd-2d88-4b2f-ab16-40b9a7ec8878" />
</p>

## ⚡ Performance & Benchmarks

Measured on an **Apple M5 Max (`darwin/arm64`, Go 1.27.4, `CGO_ENABLED=0`)**. See the full **[Performance & Benchmarks guide](docs/tooling/performance.md)** for scaling tables, subsystem microbenchmarks, methodology, and reproduction commands across macOS, Linux, Windows, and WebAssembly.

### Native Desktop (`examples/bench`, Metal)

| Scenario | Workload | FPS | p99 Frame | CPU | Ready Time |
| :--- | :--- | ---: | ---: | ---: | ---: |
| `startup` | First submitted frame (5-run median) | — | — | — | `134.1 ms` |
| `idle` | 10,000 mounted rows, no animations | `0` | — | `0.01%` | `914 ms` |
| `animate` | 100 staggered paint-only meters (3-run median) | `109.0 FPS` | `9.76 ms` | `14.8%` | `148 ms` |
| `scroll` | 10,000 unvirtualized rows at 3,000 pt/s (3-run median) | `73.8 FPS` | `15.34 ms` | `101.7%` | `900 ms` |

### Headless Frame Pipeline & Hot Paths

| Benchmark | Time | Heap / op | Allocs / op |
| :--- | ---: | ---: | ---: |
| 2,000-row dashboard title update ([Terminal](term/engine_bench_test.go)) | `0.78 ms` | `76.0 KB` | `46` |
| 2,000-row dashboard title update ([GFX](gfx/engine_bench_test.go)) | `1.30 ms` | `97.9 KB` | `117` |
| Clean repaint flush, 2,000 rows (`BenchmarkEngine_RepaintScaling`) | `0.68 ms` | `0 B` | `0` |
| Clean frame check, 2,000 rows (Terminal `Unchanged`) | `61.8 ns` | `0 B` | `0` |
| GFX `Painter` (16 clipped cards + text, warm atlas) | `872 ns` | `0 B` | `0` |
| GPU batchers (`Metal` / `WebGL2` WASM) | `105 ns` / `295 ns` | `0 B` | `0` |
| Native glyph rasterizers (CoreText / DirectWrite / FreeType) | `1.53 µs` / `1.68 µs` / `2.00 µs` | `408–640 B` | `2–9` |

Run the native desktop harness with `examples/bench/` or see **[docs/tooling/performance.md](docs/tooling/performance.md)** for full scaling results and commands.

## 📖 Documentation & Guides

- [Interactive Docs Site](https://masterkeysrd.github.io/kite/) · [Learn Kite: Quick Start & Task Manager Tutorial](https://masterkeysrd.github.io/kite/learn/)
- Ecosystem guides: [Kites](docs/ecosystem/kites.md) · [Wind](docs/ecosystem/wind.md) · [Flight](docs/ecosystem/flight.md) · [Form](docs/ecosystem/form.md) · [Stage](docs/ecosystem/stage.md) · Platform guides: [Clipboard](docs/platforms/clipboard.md) · [Open](docs/platforms/open.md) · [Menus & Tray](docs/platforms/tray.md) · [WebAssembly](docs/platforms/wasm.md)

- [Quickstart: build a counter](docs/getting-started/quickstart.md) · [Core concepts](docs/getting-started/concepts.md) · [GFX menus, tray & multi-window](docs/gfx/menus-and-tray.md)
- [Elements](docs/term/elements.md) · [Styling](docs/term/styling.md) · [Layout](docs/core/layout.md)
- [Kitex components](docs/kitex/components.md) · [Inline CLIs with Trail](docs/term/trail.md)
- [Testing](docs/term/testing.md) · [DevTools](docs/tooling/devtools.md) · [Performance](docs/tooling/performance.md) · [Examples](docs/examples/index.md)
- [Architecture deep dive](docs/architecture/index.md)

## 🤝 Contributing

Start with the [contributing guide](CONTRIBUTING.md) for setup, tests, and pull requests. Our [code of conduct](CODE_OF_CONDUCT.md) sets expectations for working together. To report a security concern privately, follow the [security policy](SECURITY.md).

## 📄 License

Kite is released under the [MIT License](LICENSE). Kite source files do not require individual copyright headers. Preserve existing copyright and license notices in third-party code.
