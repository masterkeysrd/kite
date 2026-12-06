# 🪁 Kite

[Docs & Live Demos](https://masterkeysrd.github.io/kite/) · [Go Reference](https://pkg.go.dev/github.com/masterkeysrd/kite) · [![CI](https://github.com/masterkeysrd/kite/actions/workflows/ci.yml/badge.svg)](https://github.com/masterkeysrd/kite/actions/workflows/ci.yml) · [MIT License](LICENSE) · [Go 1.26.1+](go.mod)

Kite is a DOM-like UI framework for Go. It brings web-inspired development paradigms—such as a logical DOM tree, CSS-style flexbox layout, standard event propagation, and scrolling—to terminal apps and, through its GFX port, to GPU-drawn desktop and browser apps. One component model (Kitex) and one event model run on every port; web view and native ports are planned. See [Choose a platform](docs/platforms/index.md) to compare ports.

<p align="center">
  <img width="1000" height="600" alt="kitex_demo" src="https://github.com/user-attachments/assets/0aab873b-8bb8-4f02-9323-6041bfc301a3" />
</p>

## ✨ Features

- Lay out text, buttons, inputs, and tables in terminal cells with Flexbox or Grid. Style interactive states such as `:hover` and `:focus` separately, and respond to the host’s [preferred color scheme](docs/core/styling.md#preferred-color-scheme).
- Handle keyboard and mouse input through capture, target, and bubble phases. Focus navigation, scrolling, and text editing work on the same DOM tree.
- Run an [interactive editor, pager, or shell](docs/core/backends-and-terminal.md#running-an-interactive-command) with `ExecProcess`, then resume the TUI.
- Update individual nodes directly or describe the UI as a function of state with Kitex. Both use the same rendering pipeline and headless test backend. A Kitex [error boundary](docs/kitex/components.md#error-boundaries) can replace a failed subtree without interrupting its siblings.

The [documentation site](https://masterkeysrd.github.io/kite/) pairs Go snippets with four interactive browser demos, and the [Learn Kite](https://masterkeysrd.github.io/kite/learn/) guide adds six live Task Manager examples. See [Preview the documentation](CONTRIBUTING.md#preview-the-documentation) to run the site locally.

## Choosing Your Layer

Kite has a **Terminal** port (`term`) and a **GFX** port (`gfx`), which draws every pixel itself in a desktop window or a browser canvas. Components, hooks, state packages, and the event model are shared; elements, styles, and hosts belong to each port. [Choose a platform](docs/platforms/index.md) compares them in detail.

| What are you building? | Start here |
| --- | --- |
| Full-screen reactive app | `term` + [`term/backend/uv`](term/backend/uv/) + [`kitex`](kitex/). Mount components with `term.CreateRoot(app)`. See [Kitex hooks](docs/kitex/hooks.md) for lazy state, context, and keyboard shortcuts. |
| Desktop or browser app (GFX) | Create `app := gfx.New(gfx.Window(gfx.WithTitle("My app")))`, render with `gfx.CreateRoot(app).Render(App())` and call `app.Run(ctx)` from `main` to open a native desktop window on macOS (Metal by default, or Vulkan via `KITE_GFX_DRIVER=vulkan`), Linux (Wayland with X11 fallback, rendered with Vulkan), or Windows (Win32 + Direct3D 11 / DXGI flip-model), or a browser WebGL2 canvas. Native windows prefer system UI fonts and load font files on demand; `gfx.Headless`, `gfx.Custom` and `gfxtest` use embedded Go fonts unless given a custom registry. `gfx.NewSystemFontRegistry()` opts into the native selection explicitly. Run `go run ./examples/gfx/dashboard` for a live example or `go run ./examples/gfx/dashboard -out preview.svg` for a headless snapshot. Test input and inspect frames on any supported OS with [`gfx/gfxtest`](gfx/gfxtest/). |
| SSH or custom PTY app | Use [`term/backend/uv`](term/backend/uv/) with [session streams and resize notifications](docs/core/backends-and-terminal.md#custom-io--ssh-embedding). |
| Terminal app in a browser canvas | Build for `GOOS=js GOARCH=wasm` and pass [`wasm.New(canvas)`](term/backend/wasm/doc.go) to `term.New`. The same Kite elements and Kitex components run on the canvas. |
| Inline CLI with permanent scrollback | [`trail`](./trail/) + [`kitex`](kitex/). Use `<Static>` for finished items and keep the current task live below them. |
| Retained-mode DOM or custom widgets | `term` + [`term/backend/uv`](term/backend/uv/) + [`term/element`](term/element/) + [`term/style`](term/style/). Use [`core/dom`](core/dom/) for node identity, traversal, and logical border-box and content-box geometry, [`core/event`](core/event/) for input. |
| Optional app features | [`kites`](kites/) for global state, [`wind`](wind/) for async queries with prefetching, polling, and retries, streams, and optimistic mutations, [`flight`](flight/) for stack routing, [`form`](form/) for typed validation, in-place reset, and cancellable async submission. |
| Optional tools and integrations | [`x/stage`](x/stage/) for a component playground, [`platform/clipboard`](platform/clipboard/) for the OS-native multi-MIME clipboard, [`platform/open`](platform/open/) to open links and files or reveal items in the file manager, [`devtools`](devtools/) for the web inspector, X-Ray, and profiler, [`term/termtest`](term/termtest/) and [`kitex/kitextest`](kitex/kitextest/) for headless TUI and port-free component tests, respectively. |

For a browser GFX build, compile your existing `gfx.Window` entry point with
`GOOS=js GOARCH=wasm go build -o app.wasm` and load it with the matching Go `wasm_exec.js`.
By default Kite uses the first canvas or creates one. Pass `gfx.WithCanvasID("app")` to `gfx.Window`
to select an existing `<canvas id="app">`. The browser must support WebGL2.

GFX guides cover [widgets](docs/gfx/widgets.md), [styling and units](docs/gfx/styling.md), [windows, fonts, and services](docs/gfx/services.md), and [headless testing](docs/gfx/testing.md).

For runnable examples of native services, see the GFX [clipboard workbench](examples/gfx/clipboard/)
and [resource launcher](examples/gfx/open/).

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
| UI and interaction | [`core/dom`](core/dom/) defines the tree; [`term/element`](term/element/) supplies widgets, including [clickable labels for form controls](docs/core/elements.md#label-a-control); [`term/style`](term/style/) describes appearance and layout; [`core/event`](core/event/) defines input and provides `NewTarget()` and `NewDispatcher()` for standalone event propagation. |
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

Trail runs at the terminal cursor without switching to the alternate screen. `trail.Static` writes new items permanently to scrollback; the live UI below can change without rewriting them. Trail handles **Ctrl+C** by default. See the [Trail demo](examples/term/trail_demo/) for a multi-step task list.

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

For native startup, CPU, memory, and frame timing, run the [Go GFX benchmark harness](examples/bench/). The dashboard results below measure headless engine work instead.

**With 10,000 row nodes mounted, a single title update and frame took 0.85 ms on terminal and 1.40 ms on GFX** in a headless benchmark on an Apple M5 Max (Go 1.27.4, macOS, arm64).

### One title update on a 2,000-row dashboard

| Port | Time/update (median) | Range of run averages | Updates/s | Heap bytes/update | Allocs/update |
| :--- | ---: | ---: | ---: | ---: | ---: |
| [Terminal](term/engine_bench_test.go) | 0.85 ms | 0.85–0.90 ms | 1,174 | 74,613 | 54 |
| [GFX](gfx/engine_bench_test.go) | 1.40 ms | 1.35–1.49 ms | 713 | 95,985 | 128 |

<details>
<summary>Experiment: offscreen text clipping versus skipping flex sorting</summary>

Isolated builds from `cd67feb`, identical dashboard fixture, five interleaved serial runs of 2,000 updates per variant. Each number is the median of the run averages; the GFX clip change does not affect terminal.

| Port | Variant | ms/update | B/update | Allocs/update |
| :--- | :--- | ---: | ---: | ---: |
| Terminal | Baseline | 0.908 | 74,549 | 54 |
| Terminal | Flex only | 0.852 | 74,613 | 54 |
| GFX | Baseline | 2.230 | 98,936 | 127 |
| GFX | Flex only | 2.249 | 99,323 | 127 |
| GFX | Clip only | 1.488 | 94,388 | 127 |
| GFX | Both | 1.402 | 95,985 | 128 |

Clipping delivered the clear GFX frame-time win. Flex alone was within timing variation on GFX. In the 256-child flex-order benchmark, the median for default order fell from **6.40 to 5.47 µs**, reordered from **14.62 to 6.64 µs**, and shuffled duplicate orders from **13.10 to 7.72 µs**. All six measurements were **0 B/op, 0 allocs/op** after warmup. Already-ordered items skip sorting; reordered items use stable sorting, with pooled scratch space for larger lists.

**Repaint only:** same 960×640 viewport, two warmup frames, then five runs of 100 clean flushes. GFX skips a whole text run only after proving its actual glyph bitmap bounds miss the viewport or clip. A partially visible run is kept intact.

| Rows | ms/flush, baseline → clip | B/flush | Allocs/flush | Glyphs submitted/frame |
| ---: | ---: | ---: | ---: | ---: |
| 200 | 0.111 → 0.073 | 219 → 220 | 8 → 8 | 3,825 → 341 |
| 2,000 | 1.215 → 0.799 | 217 → 216 | 8 → 8 | 39,025 → 341 |
| 10,000 | 8.820 → 6.073 | 216 → 216 | 8 → 8 | 199,025 → 341 |

A separate untimed counter recorded **386 glyph visits** per warm clean frame at all three sizes. Cold paint still visits every glyph to establish visibility; scrolling or changing the clip can require new checks. The clip cache uses extra memory: with only one warmup frame, the 10,000-row clip case averaged **36,906 B/flush** over 100 flushes while the second cache buffer filled. Constant glyph submission does not mean constant repaint time: the tree is still traversed.

</details>

Intrinsic measurement can read a matching final fragment without overwriting it, and the first inline item no longer needs a cluster copy just to mark a break before itself. These layout changes previously reduced the same workload from **115 to 54 allocations on terminal and 242 to 127 on GFX**.

The layout engine keeps intrinsic measurements separate from final fragments. Before this change, measuring unchanged rows displaced their final layouts and the same update took **8,231 allocations on terminal and 8,306 on GFX**. The extra cache entry trades retained memory for fewer allocations per edit. GFX also keeps each text fragment’s positioned glyphs for repaint; before glyph retention, GFX measured 14.80 ms and 37.24 MB per title update.

Both ports use the [same fixture and timing loop](tests/data): a header, ten sidebar links, and 2,000 five-node rows. After one warmup frame, each iteration changes a title and runs the frame pipeline. Each row is updated once per sample without scrolling. The 120×40-cell terminal and 960×640-pixel GFX viewports each show 12 complete rows, so most updates are offscreen.

Times and allocation counts are medians of five run averages. Updates/s is the reciprocal of median engine time, **not displayed FPS**. Terminal paints to a reusable cell buffer without terminal I/O; GFX builds a scene without GPU submission or presentation. Allocated bytes measure Go heap activity per update, not retained memory.

**Earlier terminal baseline:** The original 240-row benchmark (1,200 row nodes plus the shell) measured about **0.415 ms/update**, **2,410 updates/s**, **147 KB/update**, and **1,189 allocs/update** on the same processor (medians of ten runs). This is a smaller workload, not a previous score for the 2,000-row test.

### Does one edit allocate more as the tree grows?

This separate test alternates two titles on one visible row. It checks before timing that the same-length edit preserves the title box dimensions and the wrapping edit changes its height. Counts are averages over 20 edits and frames per case.

| Mounted rows | Terminal: same length | GFX: same length | Terminal: wrap | GFX: wrap |
| ---: | ---: | ---: | ---: | ---: |
| 200 | 50 | 49 | 136 | 145 |
| 2,000 | 49 | 49 | 135 | 145 |
| 10,000 | 50 | 51 | 135 | 145 |

When one title wraps, subsequent rows move down but can reuse their layout fragments if their assigned size is unchanged. Before this optimization the 10,000-row wrapping edit averaged 20,163 allocations on terminal and 20,170 on GFX. Allocation counts now stay nearly flat in this benchmark; frame time still grows with row count.

```bash
go test -p 1 -timeout 3m ./term ./gfx -run '^$' -bench '^BenchmarkEngine_TitleEditScaling$' -benchmem -benchtime=20x
```

### What happens when nothing changes?

| Port | What the engine does | Time/call | Heap bytes/call | Allocs/call |
| :--- | :--- | ---: | ---: | ---: |
| Terminal | Checks for pending work; can skip the frame | 80 ns | 64 | 3 |
| GFX | Explicitly requests a frame and paints the scene | 0.74 ms | 673 | 8 |

These are averages from one 2,000-call run with one warmup frame. They describe the cost of calling each frame API on a clean tree, **not** idle application resource use or two equivalent repaints. The repaint-scaling benchmark above warms both clip-cache buffers before timing.

### Measure native input CPU on macOS

Use `./trace-dashboard-cpu.sh --seconds 10 > dashboard-cpu.csv` to compare baseline and optimized native windows using your own trackpad. The script builds temporary binaries and guides you through idle, same-row pointer movement, scrolling, and scrolling against the bottom edge. Compare rows with `workload_ok=true` and similar input rates. `process_cpu_ms_per_s` measures the dashboard process, not the GPU or WindowServer. For independent guards use `--order baseline,cursor,input,combined`; reverse the order on a repeat.

In a separate controlled replay (180 app-local inputs per active phase, native Cocoa window and Metal drawables, medians of three runs), same-target motion fell from 180 presentations to zero and from 75 to 33 CPU ms/s. At the bottom edge, presentations fell from 180 to zero and CPU from 98 to 31 ms/s. During actual content movement, all 180 updates still presented and CPU was essentially unchanged (76 versus 77 ms/s). These are replay measurements, not physical trackpad CPU. The native test does not establish a GPU memory reduction.

### Reproduce the measurements

Run the packages serially so they do not compete for CPU during measurement:

```bash
go test -p 1 -timeout 5m ./term ./gfx -run '^$' -bench '^BenchmarkEngine_RealisticApp$/^UpdateOneTitle$' -benchmem -benchtime=2000x -count=5
go test -p 1 -timeout 5m ./term ./gfx -run '^$' -bench '^BenchmarkEngine_RealisticApp$/^Unchanged$' -benchmem -benchtime=2000x -count=1
go test -timeout 2m ./gfx -run '^$' -bench '^BenchmarkEngine_RepaintScaling$' -benchmem -benchtime=100x -count=5
go test -timeout 2m ./internal/layout -run '^$' -bench '^BenchmarkFlexLayout_Order$' -benchmem -benchtime=2000x -count=5
```

## 📖 Documentation & Guides

- [Interactive Docs Site](https://masterkeysrd.github.io/kite/) · [Learn Kite: Quick Start & Task Manager Tutorial](https://masterkeysrd.github.io/kite/learn/)
- Ecosystem guides: [Kites](docs/ecosystem/kites.md) · [Wind](docs/ecosystem/wind.md) · [Flight](docs/ecosystem/flight.md) · [Form](docs/ecosystem/form.md) · [Stage](docs/ecosystem/stage.md) · [Clipboard](docs/ecosystem/clipboard.md) · [WebAssembly](docs/ecosystem/wasm.md)

- [Quickstart: build a counter](docs/getting-started/quickstart.md) · [Core concepts](docs/getting-started/concepts.md)
- [Elements](docs/core/elements.md) · [Styling](docs/core/styling.md) · [Layout](docs/core/layout.md)
- [Kitex components](docs/kitex/components.md) · [Inline CLIs with Trail](docs/inline-cli/trail.md)
- [Testing](docs/tooling/testing.md) · [DevTools](docs/tooling/devtools.md) · [Examples](docs/examples/index.md)
- [Architecture deep dive](./docs/architecture.md)

## 🤝 Contributing

Start with the [contributing guide](CONTRIBUTING.md) for setup, tests, and pull requests. Our [code of conduct](CODE_OF_CONDUCT.md) sets expectations for working together. To report a security concern privately, follow the [security policy](SECURITY.md).

## 📄 License

Kite is released under the [MIT License](LICENSE). Kite source files do not require individual copyright headers. Preserve existing copyright and license notices in third-party code.
