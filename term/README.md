# term

Package `term` is the Terminal port of Kite, and it is terminal-only by design: it builds terminal user interfaces around a logical DOM, laid out and painted in terminal cells. For GPU-drawn windows and browser canvases use the sibling [`gfx`](../gfx/) port; Kitex components, hooks and state packages are shared by both.

Input events travel through the DOM in capture, target and bubble phases. Each frame, the engine resolves styles, lays out elements in cells and paints the result to the backend you chose. Applications choose their own exit keys, or cancel the context to stop `Run`.

## Package layout

| Package | What lives there |
| --- | --- |
| `term` | The engine (`term.New`), Kitex tags such as `Box` and `Button`, hooks, `CreateRoot`, and host services such as the cursor, clipboard and `ExecProcess`. |
| [`term/element`](element/) | Imperative widgets built on `core/dom`: `Box`, `Input`, `Table` and the rest. |
| [`term/style`](style/) | The sparse `Style` value, colors, cell units and media queries. |
| [`term/backend`](backend/) | The backend interface, with [`uv`](backend/uv/) for real terminals and SSH sessions, [`wasm`](backend/wasm/) for a browser canvas, and `mock` for tests. |
| [`term/termtest`](termtest/) | A headless test harness over the mock backend, with golden-file helpers and ANSI, HTML and SVG dumps. |

## Running an app

Mount a Kitex component with `term.CreateRoot`, or a plain element tree with `Engine.Mount`:

```go
package main

import (
	"context"
	"log"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
)

// runElement runs an already built element tree until ctx is cancelled.
func runElement(ctx context.Context, root dom.Element) error {
	b, err := uv.New()
	if err != nil {
		return err
	}

	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	app.Mount(root)

	return app.Run(ctx)
}

// runComponent runs a Kitex component until ctx is cancelled.
func runComponent(ctx context.Context, ui kitex.Node) error {
	b, err := uv.New()
	if err != nil {
		return err
	}

	app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
	term.CreateRoot(app).Render(ui)

	return app.Run(ctx)
}

func main() {
	err := runComponent(context.Background(), kitex.Text("Hello"))
	if err != nil {
		log.Fatal(err)
	}
	_ = runElement
}
```

`CreateRootIn` manages an existing element instead of the whole document. `term.TerminalFrom(doc)` returns the host services of a document, such as `Clipboard()`.

## Related packages

- [`trail`](../trail/) builds inline CLIs on this port, writing finished items to scrollback.
- [`x/stage/term`](../x/stage/) hosts the Stage component playground in a terminal.
- The shared packages [`kitex`](../kitex/), [`kites`](../kites/), [`wind`](../wind/), [`flight`](../flight/) and [`form`](../form/) work on both ports.

## Learn more

- [Terminal quickstart](../docs/getting-started/quickstart.md) and [Writing Kite code](../docs/getting-started/code-style.md)
- [Elements](../docs/term/elements.md), [styling](../docs/term/styling.md), [hooks](../docs/term/hooks.md) and [testing](../docs/term/testing.md)
- [Backends and the terminal](../docs/term/backends-and-terminal.md)
- [Live demos](https://masterkeysrd.github.io/kite/) and the [terminal examples](../examples/term/)
