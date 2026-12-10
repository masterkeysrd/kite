// Package offscreen creates GFX engines that render without a native window:
// into nothing (headless layout and input), or into a caller-supplied
// [gfx.Driver] and [gfx.Surface] such as a recorder that captures frames for
// SVG export, golden tests or GPU read-back.
//
// It is the production counterpart of the [gfxtest] harness, which builds on
// it. Applications that open real windows use [gfx.NewApp], [gfx.Run] or
// [gfx.RunTray] instead.
//
//	eng := offscreen.New(offscreen.Config{Width: 640, Height: 480, ScaleFactor: 2})
//	defer eng.Close()
//	gfx.CreateRoot(eng).Render(ui)
//	eng.Flush()
//
// The engine uses embedded fonts, no clipboard and the default theme unless
// the [Config] says otherwise, so output is deterministic.
package offscreen
