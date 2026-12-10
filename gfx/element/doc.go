// Package element builds GFX widget trees from DOM elements. Keep a widget
// reference to update it directly: an event handler can change a field without
// rebuilding the view that contains it.
//
// For example, this button clears a text field when activated:
//
//	func run(ctx context.Context) error {
//		field := element.TextInput("Field notes").WithAccessibleLabel("Notebook title")
//		reset := element.Button("Reset").OnClick(func(*event.MouseEvent) {
//			field.SetValue("")
//		})
//		return gfx.Run(ctx, gfx.WindowConfig{}, func(w *gfx.WindowHandle) {
//			w.Engine().Mount(element.View(field, reset))
//		})
//	}
//
// Constructors such as [View] and [Button] accept widgets and plain strings
// as children; strings become text nodes. Use [NewView], [NewButton], and the
// other New constructors when creating widgets in a specific document.
package element
