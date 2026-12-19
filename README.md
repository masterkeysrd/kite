<h1 align="center">🪁 Kite</h1>

<p align="center">
  <strong>A browser-inspired UI framework for Go: one component model, in the terminal and in GPU-drawn windows.</strong>
</p>

<p align="center">
  <a href="https://github.com/masterkeysrd/kite/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/masterkeysrd/kite/actions/workflows/ci.yml/badge.svg" /></a>
  <a href="https://pkg.go.dev/github.com/masterkeysrd/kite"><img alt="Go Reference" src="https://pkg.go.dev/badge/github.com/masterkeysrd/kite.svg" /></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/masterkeysrd/kite" /></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/masterkeysrd/kite" /></a>
</p>

<p align="center">
  <a href="https://masterkeysrd.github.io/kite/">Docs</a> ·
  <a href="https://masterkeysrd.github.io/kite/learn/">Tutorial</a> ·
  <a href="examples/">Examples</a> ·
  <a href="https://pkg.go.dev/github.com/masterkeysrd/kite">API reference</a>
</p>

<p align="center">
  <img width="720" alt="The Kite component gallery in a terminal" src="docs/assets/readme/hero-term.svg" />
  <br /><sub>Terminal port (<a href="examples/term/widgets/">source</a>)</sub>
</p>

<p align="center">
  <img width="720" alt="The Kite component gallery in a GFX window" src="docs/assets/readme/hero-gfx.svg" />
  <br /><sub>GFX port (<a href="examples/gfx/widgets/">source</a>)</sub>
</p>

## Why Kite

- **The web model, in Go.** A logical DOM, a CSS-like cascade with `:hover` and `:focus`,
  Flexbox and Grid layout, and capture/target/bubble events.
- **One component model, two ports.** Write Kitex components (or build the DOM directly) and run them in a **terminal** or in a **GFX** window drawn by the GPU on macOS, Linux, Windows and the browser.
- **Pure Go.** No cgo on any platform; native APIs are called through generated bindings.
- **Built to be tested.** Headless test harnesses for both ports, plus a DevTools inspector for running apps.

Kite sits between TUI libraries such as Bubble Tea and GUI toolkits such as Fyne or Gio: the same app structure and the same ecosystem packages work in both worlds.

## Status

Kite is **pre-1.0**. The API still changes, and breaking changes land without deprecation periods until the first release.

| Port | Runs on | Draws with |
| --- | --- | --- |
| **Terminal** (`term`) | Any terminal on macOS, Linux and Windows; SSH sessions; a browser canvas (`GOOS=js`) | Terminal cells |
| **GFX** (`gfx`) | macOS, Linux (Wayland or X11), Windows; the browser (`GOOS=js`) | Metal (macOS, Vulkan opt-in), Vulkan (Linux), Direct3D 11 (Windows), WebGL2 (browser) |

GFX on Linux needs a Vulkan driver; in the browser it needs WebGL2. [Choose a platform](docs/platforms/index.md) has the full feature matrix.

## Quick start

With Go 1.26.2 or newer:

```bash
go mod init hello-kite
go get github.com/masterkeysrd/kite/gfx   # or .../kite/term for the terminal
```

```go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

// Counter counts button presses.
var Counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)

	increment := func() {
		setCount(count() + 1)
	}

	return ui.Button(ui.ButtonProps{OnPress: increment},
		kitex.Textf("Count: %d", count()),
	)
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
		Title:  "Counter",
		Width:  320,
		Height: 160,
	})

	ui.CreateRoot(w.Body()).Render(Counter())

	app.OnStart(func(ctx context.Context) error {
		_, err := w.Open().Await(ctx)
		return err
	})

	if err := app.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
```

Run it with `go run .`. The terminal version uses `ui.Button` from `term/ui` and a terminal host; follow the [terminal quickstart](docs/getting-started/quickstart.md) or the [GFX quickstart](docs/getting-started/gfx.md), then read [Writing Kite code](docs/getting-started/code-style.md).

## Examples

Every example runs with `go run ./examples/<port>/<name>`.
In either layout example, use **Clip** on the Table tab to compare `BackgroundClip` settings.
See [terminal styling](docs/term/styling.md) and [GFX styling](docs/gfx/styling.md) for the
border, padding, and content box options.

| Example | Terminal | GFX |
| --- | --- | --- |
| Component gallery | [`term/widgets`](examples/term/widgets/) | [`gfx/widgets`](examples/gfx/widgets/) |
| Layout (Flexbox, Grid, tables) | [`term/layout`](examples/term/layout/) | [`gfx/layout`](examples/gfx/layout/) |
| Styling and pseudo-states | [`term/styling`](examples/term/styling/) | [`gfx/styling`](examples/gfx/styling/) |
| Text and editing | [`term/text`](examples/term/text/) | [`gfx/text`](examples/gfx/text/) |
| Desktop or terminal capabilities | [`term/capabilities`](examples/term/capabilities/) | [`gfx/capabilities`](examples/gfx/capabilities/) (menus, tray, titlebars, backdrops) |
| Apps | [`term/kitex`](examples/term/kitex/), [`term/navigation`](examples/term/navigation/) | [`gfx/todo`](examples/gfx/todo/), [`gfx/dashboard`](examples/gfx/dashboard/), [`gfx/counter`](examples/gfx/counter/) |
| Ecosystem | [`kites`](examples/term/kites/), [`wind`](examples/term/wind/), [`flight`](examples/term/flight/), [`form`](examples/term/form/) | [`gfx/form_demo`](examples/gfx/form_demo/), [`gfx/toasts`](examples/gfx/toasts/) |
| Terminal-only | [`trail`](examples/term/trail/) (inline CLI), [`stage`](examples/term/stage/) (component playground), [`animation`](examples/term/animation/) | — |

See [`examples/`](examples/) for the full list and the [docs site](https://masterkeysrd.github.io/kite/) for live browser demos.

## Packages

| Area | Packages |
| --- | --- |
| Components | [`kitex`](kitex/) (reactive components and hooks), [`kitex/kitextest`](kitex/kitextest/) |
| Terminal port | [`term`](term/) (app and terminal services), [`term/ui`](term/ui/) (Kitex tags and hooks), [`term/element`](term/element/), [`term/style`](term/style/), [`term/termtest`](term/termtest/) and [`term/ui/uitest`](term/ui/uitest/) (testing), [`trail`](trail/) (inline CLIs) |
| GFX port | [`gfx`](gfx/) (app and windows), [`gfx/ui`](gfx/ui/) (Kitex tags and hooks), [`gfx/element`](gfx/element/), [`gfx/style`](gfx/style/), [`gfx/chrome`](gfx/chrome/) (menus, titlebar), [`gfx/backend/headless`](gfx/backend/headless/) (no display: tests, previews, capture), [`gfx/gfxtest`](gfx/gfxtest/) and [`gfx/ui/uitest`](gfx/ui/uitest/) (testing) |
| Shared contracts | [`core/dom`](core/dom/), [`core/dom/domtest`](core/dom/domtest/) (DOM queries and assertions for tests), [`core/event`](core/event/), [`core/key`](core/key/), [`core/mouse`](core/mouse/) and [`core/composition`](core/composition/) (input vocabulary), [`core/animation`](core/animation/), [`core/promise`](core/promise/), and the rest of [`core/`](core/) |
| Ecosystem | [`kites`](kites/) (state), [`wind`](wind/) (async data), [`flight`](flight/) (navigation), [`form`](form/) (forms) |
| Tools | [`devtools`](devtools/) (inspector, X-Ray, profiler), [`devtools/kdp`](devtools/kdp/) (Kite DevTools Protocol client), [`x/stage`](x/stage/) (component playground), [`x/osdrive`](x/osdrive/) (real OS keyboard, mouse and input-method automation; experimental) |
| OS services | [`platform/clipboard`](platform/clipboard/), [`platform/open`](platform/open/), [`platform/tray`](platform/tray/) |

## Documentation

- **[Docs site](https://masterkeysrd.github.io/kite/)** with live demos and the [Learn Kite](https://masterkeysrd.github.io/kite/learn/) tutorial.
- Start here: [Core concepts](docs/getting-started/concepts.md) · [Choose a platform](docs/platforms/index.md) · [Writing Kite code](docs/getting-started/code-style.md)
- Guides: [Terminal](docs/term/elements.md) · [GFX](docs/gfx/elements.md) · [Kitex](docs/kitex/components.md) · [Layout](docs/core/layout.md) · [Testing (Terminal)](docs/term/testing.md) · [Testing (GFX)](docs/gfx/testing.md) · [DevTools](docs/tooling/devtools.md)
- Terminal backend conformance: [`termtest.TestBackend`](docs/term/backends-and-terminal.md)
- Deeper: [Architecture](docs/architecture/index.md) · [Performance & benchmarks](docs/tooling/performance.md)

## Contributing

Start with the [contributing guide](CONTRIBUTING.md) for setup, tests and pull requests. Our [code of conduct](CODE_OF_CONDUCT.md) sets expectations for working together. To report a security concern privately, follow the [security policy](SECURITY.md).

## License

Kite is released under the [MIT License](LICENSE).
