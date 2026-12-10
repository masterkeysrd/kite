# offscreen

Package `offscreen` creates GFX engines that render without a native window: into nothing (headless layout and input), or into a caller-supplied `gfx.Driver` and `gfx.Surface` such as a recorder that captures frames for SVG export, golden tests or GPU read-back.

It is the production counterpart of [`gfx/gfxtest`](../gfxtest/), which builds on it. Applications that open real windows use `gfx.NewApp`, `gfx.Run` or `gfx.RunTray` instead.

```go
package main

import (
	"log"
	"os"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/kitex"
)

// snapshot renders ui at 2x and writes the frame to path as SVG.
func snapshot(ui kitex.Node, path string) error {
	rec := new(gfxtest.Recorder)
	eng := offscreen.New(offscreen.Config{
		Width:       640,
		Height:      480,
		ScaleFactor: 2,
		Driver:      rec,
		Surface:     rec,
	})
	defer eng.Close()

	gfx.CreateRoot(eng).Render(ui)
	eng.Flush()

	return os.WriteFile(path, []byte(rec.DumpSVG()), 0o644)
}

func main() {
	ui := kitex.Text("Hello")
	if err := snapshot(ui, "frame.svg"); err != nil {
		log.Fatal(err)
	}
}
```

The engine uses embedded fonts, no clipboard and the default theme unless the `Config` says otherwise, so output is deterministic: the same tree always produces the same frame. To step frames yourself, skip a native loop and call `Flush` or `StepFrame` on the engine. This is how the root README's hero images are rendered; see [`internal/tools/genreadme`](../../internal/tools/genreadme/).

## Learn more

- [GFX headless testing guide](../../docs/gfx/testing.md)
- [`gfx/gfxtest`](../gfxtest/) for input helpers and assertions on top of this package
- [GFX examples](../../examples/gfx/): every demo can export a frame with `-out preview.svg`
