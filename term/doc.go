// Package term builds terminal user interfaces around a logical DOM. Input events
// travel through that tree in capture, target, and bubble phases. Each frame,
// the engine resolves styles, lays out elements in terminal cells, and paints
// the result to the application's chosen backend. The document loop delivers
// discrete input as tasks and combines motion, wheel and resize per frame.
//
// For example, to run a mounted element with the backend/uv terminal backend:
//
//	func run(ctx context.Context, root dom.Element) error {
//		b, err := uv.New()
//		if err != nil {
//			return err
//		}
//
//		app := term.New(b, term.WithMouseMode(term.MouseModeTrack))
//		app.Mount(root)
//
//		return app.Run(ctx)
//	}
//
// Applications choose their own exit keys or cancel the context to stop Run.
// Use element and style to build the interface, event to handle input, and dom
// to navigate the document. New constructs the engine; TerminalFrom retrieves its host services.
// The termtest package runs it without a physical TTY.
// [Canvas] exposes a retained bitmap through a ref to *element.CanvasElement.
// Draw in kitex.UseLayoutEffect on the owning window loop.
//
// CreateRoot mounts a Kitex component tree; CreateRootIn manages an existing
// element. Box, Input and other typed tags create virtual nodes for that host.
package term
