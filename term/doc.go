// Package term builds terminal user interfaces around a logical DOM. An [App]
// hosts one screen and one document. Input events travel from the app through
// its document to the target and bubble back to the app. [TerminalFrom]
// returns the same app through the [Terminal] interface. The app receives
// resize and activation events, then stop and close on unconditional shutdown.
// There is no quit vote. On the document loop, TerminalFrom(doc).GetComputedStyle(n)
// returns a copy of the resolved style and may refresh pending style and layout.
// Each frame the app resolves styles, lays out elements in cells, and paints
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
// to navigate the document. [New] constructs the app.
// The termtest package runs it without a physical TTY.
//
// The default body fills the viewport. Mount replaces it with an imperative
// tree and resets the focus scope. For Kitex, use ui.CreateRoot(app.Document().Body())
// from [github.com/masterkeysrd/kite/term/ui]. The app unmounts its body
// root on stop. Applications unmount roots on their own elements.
package term
