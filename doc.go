// Package kite builds terminal user interfaces around a logical DOM. Input events
// travel through that tree in capture, target, and bubble phases. Each frame,
// the engine resolves styles, lays out elements in terminal cells, and paints
// the result to the application's chosen backend.
//
// For example, to run a mounted element with the backend/uv terminal backend:
//
//	func run(ctx context.Context, root dom.Element) error {
//		b, err := uv.New()
//		if err != nil {
//			return err
//		}
//
//		app := kite.New(b, kite.WithMouseMode(kite.MouseModeTrack))
//		app.Mount(root)
//
//		return app.Run(ctx)
//	}
//
// Applications choose their own exit keys or cancel the context to stop Run.
// Use element and style to build the interface, event to handle input, and dom
// to navigate the document. The engine, backend, and terminal packages expose
// the runtime and its host interfaces; testenv runs it without a physical TTY.
//
// Optional packages include extras/kitex for reactive components, extras/trail
// for inline CLIs, extras/kites for shared state, extras/wind for async data,
// extras/flight for navigation, extras/form for forms, extras/stage for component
// previews, extras/clipboard for native clipboard access, and devtools for inspection.
package kite
