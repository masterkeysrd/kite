// Package desktop renders Kite components in a native window or, with a supplied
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
//	func run() error {
//		form := desktop.View(desktop.ViewProps{},
//			desktop.Text(desktop.TextProps{}, kitex.Text("Notebook title")),
//			desktop.TextInput(desktop.TextInputProps{
//				AccessibleLabel: "Notebook title",
//				Placeholder:     "Field notes",
//			}),
//		)
//		return desktop.Run(form, desktop.WithTitle("New notebook"), desktop.WithSize(400, 160))
//	}
//
// [Run] owns the native event loop and returns when the window closes or an
// error occurs. On macOS, call it on the main OS thread. If you already have
// a DOM element rather than a Kitex component tree, pass it to [RunElement].
//
// # Rendering without a window
//
// Use [New] with a [Driver] when the caller, rather than a window, controls
// when frames are drawn. Mount a component tree with [CreateRoot] and call
// StepFrame on the engine to process a pending frame. For tests, the
// [github.com/masterkeysrd/kite/desktop/desktoptest] package supplies an
// in-memory driver: a test can type into a field, check its value, or inspect
// the glyphs drawn in the last frame without opening a native window.
package desktop
