// Package gfx renders Kite components in a native window or, with a supplied
// graphics driver, without a window at all. A component describes a tree of
// widgets; the engine lays it out, draws it, and routes input to the elements in
// that tree.
//
// # Building a window
//
// Compose widgets by passing props followed by child nodes. For example, this
// window asks for a notebook title. The placeholder is a hint, not an initial
// value, and the accessible label names the field even after the user types.
//
//	func run(ctx context.Context) error {
//		form := gfx.View(gfx.ViewProps{},
//			gfx.Text(gfx.TextProps{}, kitex.Text("Notebook title")),
//			gfx.TextInput(gfx.TextInputProps{
//				AccessibleLabel: "Notebook title",
//				Placeholder:     "Field notes",
//			}),
//		)
//		app := gfx.New(gfx.Window(gfx.WithTitle("New notebook"), gfx.WithSize(400, 160)))
//		gfx.CreateRoot(app).Render(form)
//		return app.Run(ctx)
//	}
//
// [New] takes a [Host] that says where frames go. [Window] opens nothing until
// [Engine.Run], which owns the native event loop and returns when the window
// closes, the context is cancelled, or an error occurs. On macOS, call it on
// the main OS thread. If you already have a DOM element rather than a Kitex
// component tree, pass it to [Engine.Mount].
//
// # Rendering without a window
//
// Swap the host to render without a window: [Headless] draws nowhere and
// [Custom] presents each frame to a [Driver] such as a recorder. Both use
// embedded fonts and no clipboard, so output is deterministic. Their
// [Engine.Run] steps frames until its context is cancelled or [Engine.Close]
// is called. To step frames yourself, skip Run and call
// StepFrame on the engine to process a pending frame. For tests, the
// [github.com/masterkeysrd/kite/gfx/gfxtest] package supplies an
// in-memory driver: a test can type into a field, check its value, or inspect
// the glyphs drawn in the last frame without opening a native window.
package gfx
