// Package gfx renders Kite components in native windows, floating panels and
// browser canvases. A component describes a tree of widgets; the engine lays it
// out, draws it, and routes input to the elements in that tree. Each window
// has a document loop independent of the app thread and other windows.
//
// # Building a window
//
// Compose widgets by passing props followed by child nodes. For example, this
// window asks for a notebook title. The placeholder is a hint, not an initial
// value, and the accessible label names the field even after the user types.
//
//	func run(ctx context.Context) error {
//		form := ui.Box(ui.BoxProps{},
//			ui.Text(ui.TextProps{}, kitex.Text("Notebook title")),
//			ui.TextInput(ui.TextInputProps{
//				AccessibleLabel: "Notebook title",
//				Placeholder:     "Field notes",
//			}),
//		)
//		b, err := skyglow.New(skyglow.Config{})
//		if err != nil {
//			return err
//		}
//		app, err := gfx.New(b, gfx.AppConfig{})
//		if err != nil {
//			return err
//		}
//		cfg := gfx.WindowConfig{Title: "New notebook", Width: 400, Height: 160}
//		w := app.CreateWindow(cfg)
//		ui.CreateRoot(w.Body()).Render(form)
//		app.OnStart(func(ctx context.Context) error {
//			_, err := w.Open().Await(ctx)
//			return err
//		})
//		return app.Run(ctx)
//	}
//
// Settings are plain structs whose zero value is the default: [AppConfig],
// [WindowConfig], [PanelConfig] and [TrayConfig]. The program chooses where
// the app runs by building a backend: skyglow
// ([github.com/masterkeysrd/kite/gfx/backend/skyglow]) for native windows on
// macOS, Windows and Linux, or web
// ([github.com/masterkeysrd/kite/gfx/backend/web]) for a browser canvas, and
// passes it to [New]. [New] coordinates any mix of windows, panels and
// trays with [App.CreateWindow], [App.CreatePanel] and [App.CreateTray].
// Open each window and panel explicitly. For a tray panel set Hidden and
// install [TrayHandle.TogglePanel] with [TrayHandle.OnClick]. Panels hide
// on blur unless pinned or configured with KeepOpenOnBlur.
// [App.SetMenu] updates windows without a [WindowHandle.SetMenu] override.
// The OS bar follows focus. [AppMenuForm] selects the in-window slot's look.
// [App.Run] starts the backend and starts [App.OnStart] asynchronously.
// A tray suppresses the last-window [QuitPolicy]. [App.Quit]
// and OS quit requests ask listening documents, then [App.OnQuitRequested].
// Context cancellation and display loss bypass voting. The app loop runs tray
// clicks, the final vote and [App.OnStop]. Run keeps polling until all windows
// close, closes the backend and cannot run again. On macOS, call it on
// the main OS thread. Append imperative elements to the window body.
//
// # Window handles and state
//
// [WindowHandle] and [PanelHandle] share one set of methods. State returns the
// [WindowState] in effect after capability fallbacks and Config returns the
// values that were requested. Setters return nothing, may be called from any
// goroutine and are applied on the platform thread; [WindowHandle.OnStateChange]
// reports every change, also as [EventWindowStateChange] on the document.
// [ViewOf] finds the window, panel or popup that owns a node, like the browser's
// document.defaultView. Use [WindowOf] or [PanelOf] for role-specific features.
//
// [App.CreatePopup] creates a child document with a fixed parent. Mount content
// on [PopupHandle.Body] during setup. [PopupHandle.ShowAt] takes a parent-local
// rectangle and a [Placement]. [DismissLight] hides on Escape, an outside press
// in the app or parent blur. [DismissManual] leaves dismissal to the app.
// [PopupSurface] chooses a window or overlay for app popups and managed menus.
// An overlay shares the parent's document and loop. [PopupSizingContent] fits
// the height to the body at the requested width before showing and on updates.
//
// # Window chrome
//
// Menu and titlebar widgets and renderer interfaces live in
// [github.com/masterkeysrd/kite/gfx/chrome]. Kitex roots, tags, hooks and
// chrome adapters live in [github.com/masterkeysrd/kite/gfx/ui]. Config
// says who handles a slot ([Presentation]: the OS or Kite) and a renderer
// says what a Kite-handled slot looks like.
//
// # Rendering without a window
//
// The [github.com/masterkeysrd/kite/gfx/offscreen] package creates engines that
// draw nowhere or into your own [Driver], such as a recorder, with embedded
// fonts and no clipboard so output is deterministic. To step frames yourself,
// skip Run and call Flush or StepFrame on the engine. For tests, the
// [github.com/masterkeysrd/kite/gfx/gfxtest] package builds on it with an
// in-memory driver and a fake platform: a test can type into a field, check its
// value, or inspect the glyphs drawn in the last frame without opening a native
// window.
package gfx
