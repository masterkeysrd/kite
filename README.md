# 🪁 Kite

License: [MIT License](LICENSE)

Kite is a modern, DOM-like terminal UI framework for Go. It brings web-inspired development paradigms—such as a logical DOM tree, CSS-style flexbox layout, standard event propagation, and scrolling—to the terminal environment.

<p align="center">
  <img width="1000" height="600" alt="kitex_demo" src="https://github.com/user-attachments/assets/0aab873b-8bb8-4f02-9323-6041bfc301a3" />
</p>

## ✨ Features

- 🌳 **Logical DOM Tree**: Core entities like `Document`, `Element`, and `TextNode` with strict lifecycle hooks.
- 🎨 **Style Engine**: CSS-like styling using an `Optional[T]` pattern for sparse definitions.
- 📐 **Layout Engine**: High-performance, LayoutNG-inspired engine responsible for computing geometry.
- 🏎️ **60FPS Pipeline**: Orchestrated 6-phase pipeline (Sync -> Style -> Layout -> Paint -> Commit).
- 🖱️ **Advanced Events**: Support for capture, target, and bubble phases, plus synthetic event management.
- 🧭 **Spatial & Caret Navigation**: Unified cell-by-cell caret navigation within cursor-navigable elements combined with spatial boundary-crossing focus jumps.
- **Hardware cursor**: A focused, collapsed DOM selection positions the cursor automatically. Custom editors can override it for one frame with `doc.Terminal().Cursor().SetPosition(x, y)`, `SetShape`, or `Hide`.
- 🧪 **Headless Testing**: Simulate user input and assert on DOM state or visual regression (golden files).
- ✨ **Animations**: Imperative property interpolation and tweening system for smooth transitions.
- 🛠️ **Developer Tools**: Web-based DOM inspector, in-terminal X-Ray mode, and performance profiler.
- ⚛️ **Reactive Primitives**: Lightweight Virtual DOM (VDOM) for declarative, type-safe API (via [`extras/kitex`](extras/kitex/)).
- 📦 **Global State Management**: Lightweight, thread-safe external state store with selector-based re-rendering (via [`extras/kites`](extras/kites/)).
- ✈️ **Stack Navigation**: Type-safe stack-based navigation (push/pop) with automated focus isolation (via [`extras/flight`](extras/flight/)).
- 🌀 **Async Fetching & Cache**: Ergonomic data fetching and caching with background refetches and mutations (via [`extras/wind`](extras/wind/)).
- 🔗 **Idiomatic Promises**: Chainable async primitive with main-thread safety guarantees (via [`promise`](promise/)).
- 🎭 **Component Playground**: Interactive component development sandbox with live knobs and action logs (via [`extras/stage`](extras/stage/)).
- 👣 **Inline CLI Mode**: Ink-inspired inline terminal rendering with permanent scrollback flushing via `Static` (via [`extras/trail`](extras/trail/)).
- 📋 **Multi-MIME Clipboard**: Browser-aligned `paste` events with preloaded MIME items and optional OS-native clipboard support (via [`extras/clipboard`](extras/clipboard/)).

Each example shows how to create the backend, mount its UI, install DevTools, and run the engine. [`examples/demoutil`](examples/demoutil/) shares only logging setup, exit-key bindings, and shortcut bars. They discard logs by default to keep the terminal usable. Set `KITE_LOG_FILE` to append both Kite and standard `slog` output to a file; `KITE_LOG_LEVEL` accepts `debug`, `info` (default), `warn`, or `error`. Applications can opt into the same behavior with [`log.InitFromEnv`](log/) and defer the returned cleanup function.

## 🏗 Architecture Overview

Kite is built with a clean separation of concerns, divided into specialized packages that form the rendering pipeline:

- **`dom`**: The logical node tree representing the user interface. It implements strict lifecycle hooks, identity registration, semantic state, and a top-layer overlay API for out-of-flow elements.
- **`style`**: CSS-like styling engine using an `Optional[T]` pattern. It supports a four-layer cascade (inherited values, element-type defaults, author styles, and UA intrinsic styles), CSS-equivalent color constructors (`RGB`, `RGBA`, `Hex`, `HexInt`), conditional merging (`When`), interactive pseudo-states (`:hover`, `:focus`, `:active`, `:disabled`), and a high-performance **Media Queries** matching system for responsive design.
- **`layout`**: The high-performance engine responsible for computing geometry, returning immutable fragment trees.
- **`paint` & `backend`**: The drawing layer and terminal decoupling, allowing for varied output backends.
- **`render`**: The visual bridge mirroring the DOM to the layout engine, carrying lifecycle dirty-flags.
- **`engine`**: The central nervous system orchestrating the pipeline at 60FPS while managing the task scheduler.
- **`event`**: Advanced event dispatcher supporting capture, target, and bubble phases.
- **`animation`**: Imperative property interpolation and tweening system for smooth transitions.

## 🚀 Getting Started

### Prerequisites

- **Go 1.26.1** or higher, as specified in [go.mod](go.mod). Once Kite v0.1+ stabilizes, we aim to support Go’s two most recent minor releases.

### Installation

```bash
go get github.com/masterkeysrd/kite
```

### Usage Example

Construct an engine with `app := kite.New(b)`, passing the backend you choose. Call `app.Mount(ui)` with a declarative UI tree like the one below, then `app.Run(ctx)` to handle input and render frames. Your application owns its exit keys.

```go
package main

import (
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/style"
)

func main() {
	// Build a UI tree declaratively
	ui := element.Box(
		element.Box(
			"Welcome to Kite!",
		).Style(style.S().
			Padding(1, 0).
			Bold(true).
			Foreground(style.Hex("#38bdf8")),
		),

		element.UL(
			element.LI("High Performance"),
			element.LI("Flexbox & Grid Layouts"),
		),

		element.Button("Click Me").
			Style(style.S().Hover(style.S().Background(style.Hex("#1e293b")))).
			OnPress(func() {
				// Handle click or Enter/Space activation
			}),
	)

	// In a real application, mount this to the engine:
	// eng.Mount(ui)
	_ = ui
}
```

## 🧪 Headless Testing

Kite provides a headless testing environment via the `testenv` package. This allows you to simulate user input and assert on the DOM state without a physical terminal.

```go
func TestMyApp(t *testing.T) {
    env := testenv.New(t, 80, 24)
    defer env.Close()

    env.Mount(element.Input("").WithID("my-input"))
    env.Flush()

    env.Type("hello")
    env.Flush()

    input := testenv.ByID[*element.InputElement](t, env, "my-input")
    if input.Value() != "hello" {
        t.Errorf("expected 'hello', got %q", input.Value())
    }

    // Visual Regression Testing (Golden Files)
    env.MatchGolden(t, "input-state")
}
```

## 🛠 Developer Tools

Kite includes a unified developer tools package that provides a web-based DOM inspector, an in-terminal X-Ray mode, and a performance profiler.

```go
import "github.com/masterkeysrd/kite/devtools"

// ... after creating your engine
insp, _ := devtools.Install(eng, devtools.Options{
    ServerAddr: "127.0.0.1:8080",
})
```

### Web-Based DOM Inspector
Open the inspector window in your browser to debug your application's logical tree, computed styles, and layout box model in real-time. It features a live DOM tree, style layer inspection, and a visual box model representation.

### Terminal X-Ray Mode
Toggle colored bounding boxes directly on your running application for immediate layout debugging.
- **Red**: Margin Box
- **Green**: Padding Box
- **Blue**: Content Box

### Performance Profiler
Analyze execution durations for the rendering pipeline phases and asynchronous background jobs with interactive flamecharts and Chrome Trace export.

## Kitex – Declarative Components

Use [`kitex.CreateRoot(app)`](extras/kitex/) to mount a full-viewport container, then call `root.Render(App())` to render or update the UI. Stopping the engine unmounts the tree and runs its effect cleanups. For a subtree in an existing DOM layout, use `kitex.CreateRootIn(container)` and call `root.Unmount()` when done.

## 🎭 Stage – Component Playground

[`extras/stage`](extras/stage/) is an interactive component development sandbox inspired by Storybook. It lets you build, tweak, and preview Kitex components in complete isolation — without running your main application.

<p align="center">
  <img width="1100" height="650" alt="stage" src="https://github.com/user-attachments/assets/20458a5f-17a8-488c-8e16-0c71788b99f4" />
</p>

### Layout

```
┌────────────────────────────────────────────────────────────────────┐
│  📖 SCENES          │                                              │
│  ─────────────────  │         Component Canvas (70%)               │
│  Button / Default   │                                              │
│  Button / Primary   │          ┌─────────────────────┐             │
│  Text Input / Basic │          │   rendered scene    │             │
│  Status Badges / …  │          └─────────────────────┘             │
├─────────────────────┴──────────────────────────────────────────────┤
│  🛠️ CONTROLS              │  📋 ACTION LOG                         │
│  Label      Submit Form  │  12:01:05  Button clicked!              │
│  Disabled   [ ]          │  12:01:07  Button clicked!              │
└───────────────────────────────────────────────────────────────────-┘
```

### Controls

Register interactive knobs in your scene's `Render` function via the `*stage.Context`:

| Method | Control type | Description |
|--------|-------------|-------------|
| `c.Text(name, default)` | Text input | Free-form string value |
| `c.Bool(name, default)` | Toggle button | `true` / `false` |
| `c.Select(name, options, default)` | Cycle button | Cycles through a fixed list of options |

Use `c.Log(msg)` to append entries to the **Action Log** panel at the bottom right.

### Usage

```go
package main

import (
    "github.com/masterkeysrd/kite/extras/kitex"
    "github.com/masterkeysrd/kite/extras/stage"
)

func main() {
    stg := stage.New()

    stg.Register("Button", []stage.Scene{
        {
            Name: "Default",
            Render: func(c *stage.Context) kitex.Node {
                label    := c.Text("Label", "Click Me")
                disabled := c.Bool("Disabled", false)

                return kitex.Button(kitex.ButtonProps{
                    Disabled: disabled,
                    OnPress: func() {
                        c.Log("Button clicked!")
                    },
                }, kitex.Text(label))
            },
        },
    })

    stg.Run()
}
```

Run it:

```bash
go run ./examples/stage
```

See the full working example in [`examples/stage/`](examples/stage/).

### Hotkeys

| Key | Action |
|-----|--------|
| `↑` / `↓` | Navigate between scenes |
| `Tab` | Move focus to the controls panel inputs |
| `Ctrl+C` | Quit |
| `F12` | Toggle web-inspector devtools |

## 👣 Trail – Inline CLI Mode

`extras/trail` is an Ink-inspired inline CLI framework built on top of Kite and `kitex`. Unlike full-screen terminal applications that take over the terminal via an alternate screen buffer (`altscreen`), `trail` apps run directly in the active terminal scrollback, dynamically adjust their viewport height per frame, and allow permanently inserting completed tasks or log items into terminal scrollback above the live active UI via `<Static>`.

The live UI stays immediately after Static output rather than being pinned to the terminal bottom. Growing content scrolls as needed; shrinking content clears the freed rows below it without adding space between Static and live output.

<p align="center">
  <img width="960" height="540" alt="trail_demo" src="https://github.com/user-attachments/assets/2adc3681-c760-4707-84b4-896a47b298fe" />
</p>

### Usage Example

```go
package main

import (
	"context"
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/trail"
)

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	app := trail.UseApp()
	count, setCount := kitex.UseState(0)
	completed, setCompleted := kitex.UseState([]string(nil))

	trail.UseInput(func(input string, k event.KeyEvent) {
		if input == "q" || k.MatchString("q", "esc") {
			app.Exit(nil)
		}
	})

	kitex.UseInterval(func() {
		c := count()
		if c < 5 {
			setCompleted.Update(func(items []string) []string {
				return append(items, fmt.Sprintf("Task %d completed", c+1))
			})
			setCount.Update(func(n int) int { return n + 1 })
		} else {
			app.Exit(nil)
		}
	}, 500*time.Millisecond)

	return kitex.Fragment(
		// Static renders completed items permanently above into terminal scrollback:
		trail.Static(completed(), func(item string, index int) kitex.Node {
			return kitex.Box(kitex.BoxProps{}, kitex.Text("✔ "+item))
		}),
		// Active inline area:
		kitex.Box(kitex.BoxProps{},
			kitex.Textf("Running task %d/5... (press 'q' to quit)", count()+1),
		),
	)
})

func main() {
	inst, err := trail.Render(context.Background(), App())
	if err != nil {
		panic(err)
	}
	if err := inst.WaitUntilExit(); err != nil {
		panic(err)
	}
}
```

`trail` also provides Ink-compatible instance controls (`inst.Rerender`, `inst.Clear`, `inst.Unmount`), log interception (`trail.WithInterceptLog(true)`, `inst.LogWriter()`), stream writers (`trail.UseStdout`, `trail.UseStderr`), element measurement (`trail.MeasureElement`), and focus navigation (`trail.UseFocus`, `trail.UseFocusManager`).

Run the demo:

```bash
go run ./examples/trail_demo
```

See the full working demo in [`examples/trail_demo/`](examples/trail_demo/) and package documentation in [`extras/trail/`](extras/trail/).

## 📋 Multi-MIME Clipboard

Kite's paste pipeline follows the browser `ClipboardEvent` model:

1. Calling `PreventDefault()` on a `Ctrl+V` / `Cmd+V` `KeyDown` event aborts `EventPaste`.
2. Before dispatching `EventPaste` to the focused element, the engine queries `doc.Terminal().Clipboard().ListFormats()` and `Read(mime)` to populate `ce.Items` (including enriching bracketed paste with non-text formats when available).
3. Text controls (`<input>`, `<textarea>`) insert `ce.Text()` as a post-dispatch default action—so calling `ce.PreventDefault()` in a `paste` listener cleanly cancels text insertion (e.g., when handling an image attachment).

By default, Kite uses terminal OSC 52 (`text/plain`, SSH-safe). For local apps that need images, HTML, or URI lists, install the optional OS-native provider from [`extras/clipboard`](extras/clipboard/):

```go
import "github.com/masterkeysrd/kite/extras/clipboard"

eng := engine.New(b, engine.Options{Clipboard: clipboard.New()})

textarea.AddEventListener(event.EventPaste, func(e event.Event) {
    ce, ok := e.(*event.ClipboardEvent)
    if !ok {
        return
    }
    if img, ok := ce.Items["image/png"]; ok {
        ce.PreventDefault() // cancels textarea text insertion
        attachImage(img)
    }
})
```

## ✨ Animations & CSS Grid Layout

Kite features a full 3-phase CSS Grid layout algorithm (explicit tracks, `fr` units, and auto-placement) coupled with an imperative tweening engine (`animation.Tween[T]`) capable of smoothly interpolating layout tracks, dimensions, and colors at 60FPS.

<p align="center">
  <img width="1000" height="560" alt="grid_animation" src="https://github.com/user-attachments/assets/3a3430dd-2d88-4b2f-ab16-40b9a7ec8878" />
</p>

## ⚡ Performance & Benchmarks

Kite is engineered for speed, leveraging a batch-coalesced rendering pipeline and incremental DOM updates to maintain smooth, lag-free terminal interactions even under massive layouts.

We run a realistic benchmark ([`BenchmarkEngine_RealisticApp_1000Nodes`](engine/bench_test.go#L61)) that mounts a complex UI structure containing a header, sidebar, and a scrollable content area with over **1,200 nested nodes** (styled with borders, colors, padding, and Flexbox layouts). On every iteration, we mutate a dynamic text node to trigger dirtiness and force the engine through a complete frame execution (Sync → Style Cascade → Layout Reflow → FrameBuffer Paint).

### Results (Tested on Apple M5 Max)

| Benchmark | Latency / Frame | Frame Rate (FPS) | Memory / Frame | Allocations / Frame |
| :--- | :--- | :--- | :--- | :--- |
| **Realistic App (1,200+ Nodes)** | `~0.43 ms` | **~2,340 FPS** | `0.97 MB` | `7,122` |

To run the benchmark yourself:
```bash
go test -bench=BenchmarkEngine_RealisticApp -benchmem ./engine
```

## 📖 Documentation & Guides

For more detailed information, please refer to the following guides in the `docs/` directory:

- [Quickstart Guide](docs/guides/QUICKSTART.md)
- [API Overview](docs/guides/API_OVERVIEW.md)
- [Architecture Deep Dive](docs/architecture.md)
- [Testing Guide](docs/guides/TESTING.md)
- [Examples](examples/)

## 🤝 Contributing

Start with the [contributing guide](CONTRIBUTING.md) for setup, tests, and pull requests. Our [code of conduct](CODE_OF_CONDUCT.md) sets expectations for working together. To report a security concern privately, follow the [security policy](SECURITY.md).

## 📄 License

Kite is released under the [MIT License](LICENSE). Kite source files do not require individual copyright headers. Preserve existing copyright and license notices in third-party code.
