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
//		app, err := gfx.New(b, gfx.AppConfig{})
//		if err != nil {
//			return err
//		}
//		win := app.CreateWindow(gfx.WindowConfig{})
//		win.Post(func() {
//			win.Body().AppendChild(element.View(field, reset))
//		})
//
//		app.OnStart(func(ctx context.Context) error {
//			_, err := win.Open().Await(ctx)
//			return err
//		})
//
//		return app.Run(ctx)
//	}
//
// Constructors such as [View] and [Button] accept widgets and plain strings
// as children; strings become text nodes. Use [NewView], [NewButton], and the
// other New constructors when creating widgets in a specific document.
package element
