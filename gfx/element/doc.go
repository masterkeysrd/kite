// Package element builds GFX widget trees from DOM elements. Keep a widget
// reference to update it directly: an event handler can change a field without
// rebuilding the view that contains it. Widget listeners run in the callback
// scope of the owning document.
//
// For example, this button clears a text field when activated:
//
//	func run(ctx context.Context, b backend.Backend) error {
//		field := element.TextInput("Field notes").WithAccessibleLabel("Notebook title")
//		reset := element.Button("Reset").OnClick(func(*event.MouseEvent) {
//			field.SetValue("")
//		})
//		app, err := gfx.NewApp(b, gfx.AppConfig{})
//		if err != nil {
//			return err
//		}
//		app.AddWindow(gfx.WindowConfig{}).Engine().Mount(element.View(field, reset))
//		return app.Run(ctx)
//	}
//
// Constructors such as [View] and [Button] accept widgets and plain strings
// as children; strings become text nodes. Use [NewView], [NewButton], and the
// other New constructors when creating widgets in a specific document.
package element
