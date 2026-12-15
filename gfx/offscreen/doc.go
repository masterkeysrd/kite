// Package offscreen creates GFX engines that render without a native window:
// into nothing (headless layout and input), or into a caller-supplied
// [Frames] target such as a recorder that captures commands and texture
// definitions for SVG export, golden tests or GPU read-back.
//
// It is the production counterpart of the [gfxtest] harness, which builds on
// it. Run drives the shared document loop. Applications that open native
// windows use [gfx.New].
//
//	eng := offscreen.New(offscreen.Config{Width: 640, Height: 480, ScaleFactor: 2})
//	defer eng.Close()
//	gfx.CreateRoot(eng.Body()).Render(ui)
//	eng.Flush()
//
// The engine uses embedded fonts, no clipboard and the default theme unless
// the [Config] says otherwise, so output is deterministic.
package offscreen
