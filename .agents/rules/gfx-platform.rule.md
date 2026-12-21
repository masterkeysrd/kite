---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: gfx-platform
  description: GFX app configuration, backends (skyglow, web), Traits/Caps and native backend conventions
spec:
  triggers:
    globs:
      - "gfx/*.go"
      - "gfx/gfxtest/**"
      - "gfx/backend/**"
      - "internal/gfx/platform/**"
      - "internal/gfx/present/**"
      - "internal/gfx/resolve/**"
      - "internal/gpu/**"
      - "internal/darwin/**"
      - "internal/linux/**"
      - "internal/win32/**"
      - "internal/xdg/**"
      - "platform/**"
    useWhen: Changing GFX app/window configuration, native backends, GPU drivers or OS services
---
Background: `docs/platforms/index.md` (feature matrix and `KITE_*` env vars), package `doc.go`
files under `gfx/backend` (the backend contract), `gfx/backend/skyglow` and `gfx/backend/web`
(the backends), `internal/gfx/platform` (windowing), `internal/gfx/present` (frame glue) and
`internal/gfx/resolve` (settings rules).

**Configuration**
- Apps run only through `gfx.App`: the program builds a backend (`skyglow.New`, `web.New`) and
  calls `New(b backend.Backend, cfg) (*App, error)`, then `CreateWindow` / `CreatePanel` /
  `CreateTray`, `Run`. `gfx` never chooses a backend; there is no `gfx.Run` / `gfx.RunTray`.
  Examples pick one per build with `backend_native.go` (`//go:build !js`, skyglow) and
  `backend_js.go` (web). Headless apps use `gfx/backend/headless`. `gfxtest.New` steps one
  document on the test goroutine; `gfxtest.NewApp` uses independent loops. Only the
  former permits direct DOM access from the test. `Capture` records on demand on
  the document loop. Only `GPUOffscreen` enables `CapCapture` for pixel readback.
- Config is plain structs (`AppConfig`, `WindowConfig`, `PanelConfig`, `TrayConfig`) with zero
  value = default, no pointer fields (`TestConfigStructsHaveNoPointerFields`). Shared window and
  panel fields keep identical names and types (`TestSharedSurfaceFieldsMatch`). Live state
  (opacity, title, …) is set through handle methods, not config.
- Both roles convert to one internal `surfaceSpec`; checks and fallbacks are written once, in
  `internal/gfx/resolve` (`Resolver.Resolve`). Live setters go through `Resolver.ResolveLive`:
  invalid values are ignored with a warning.
- Every config field is creation-only or live; a live field has a handle setter and a
  `WindowState` field (`TestConfigFieldLifetimes` in `config_test.go`).
- Precedence is explicit config > `KITE_*` env var > auto-detection. An invalid explicit value is
  an error; an invalid env value is a warning and falls back to auto. Each entry point reads
  only its own variables: `skyglow.New` reads `KITE_GFX_DRIVER`, `KITE_VULKAN_VALIDATION`,
  `KITE_GFX_BACKEND` and `KITE_WAYLAND_DECOR` (`skyglow.Config`); `gfx.New` reads
  `KITE_GFX_RASTERIZER` and `KITE_GFX_DEBUG` (`AppConfig`).

**Handles and state**
- The handle is the host event target. Change listeners during setup, on its loop while
  open, or through `App.Update` while closed. Keep registrations across reopen.
- `CreateWindow` builds a closed document without native resources, tasks or effects.
  Use `ui.CreateRoot(win.Body())` from `gfx/ui` or an app-owned element, not an engine accessor.
  `Root.Render` queues work through `Host.Schedule`. Drain setup tasks, including the
  initial commit and its synchronous layout effects, before `load` and the first frame.
  The body fills the viewport except for auto-height panels, and paints the canvas.
  The app loop starts `OnStart` on its own goroutine. Use `Update` for loop state
  after a wait. `Open` returns a promise without waiting for native
  creation. Dispatch `load` on the document loop. Only `FrameKept` fires the
  cancellable `readytoshow` once per opening; `Hidden` suppresses automatic show.
  `FrameDiscarded` preserves texture definitions and revocation issues another token.
  `FrameSubmitted` queues drawing. Only kept and submitted frames count.
- `Post` schedules document work. `Pause` suspends tasks and frames until `Resume`.
  `FocusedWindow` tracks focus or nil. User close and quit dispatch cancellable
  `closerequest`. `Close` retains the document after `close`; `Destroy` skips the vote,
  unmounts the body root and invalidates the handle. Apps unmount their own element roots.
- `Monitor`, `MonitorKnown` and `ChangedMonitor` describe the monitor. `Display` and
  `ChangedDisplay` reflect `RawWindowStateEvent`. `Maximize`, `Minimize`, `Restore` and
  `SetFullscreen` are mandatory async commands gated by `CapWindowState` and `CapFullscreen`.
  Web reports browser fullscreen but answers false to all four commands.
- Use `gfx.HostOf` for windows, panels and popups, `gfx.WindowOf` or `gfx.PanelOf`
  for role-specific features. Hooks wrap these lookups and `statechange`.
  `gfx.Host` identifies the owner. Hosts own their geometry provider; their loop owns
  dispatch scratch and callback scope.
  Read geometry through element methods and `Host.ViewportSize()` on the host loop. Handles must not expose the
  loop. Event shortcuts belong only on concrete types.
- Setters return nothing and are safe from any goroutine. Native effects run on the main
  thread through the platform command queue; document changes go through `eng.PostMacro` on the
  host goroutine. The outcome shows in `State()` (actual) and `statechange`; `Config()` holds
  requested values.
- One change event (`EventStateChange` with a `Changed` mask), never one per property.
  Values a backend can't read are zero with a `…Known` flag, never a magic number.

**Window chrome (menus, titlebar, controls)**
- Context menus and title bar controls resolve `Presentation` from `Caps` in
  `internal/gfx/resolve`. The app menu form is independent of native hosting.
  Windows inherit `AppConfig.Menu` unless `WindowConfig.Menu` overrides it. The focused
  window publishes its effective menu for `CapAppMenu`. Auto leaves the app-placed slot
  empty with native hosting, draws a button on GNOME and a bar otherwise. TitleBar draws
  only inside a managed title bar. `AppMenuConfig.PopupSurface` selects dropdown placement.
- `Host.Platform()` shares the clipboard, traits and native tray availability across the app.
  Only the polling thread reads backend tray support. Trays belong to the app; pass
  `*gfx.TrayHandle` through props or context, never by registration order.
  `AppBridge.OnTrayChange` forwards app events to the document loop without waiting.
- `CreatePanel` creates a closed document. For tray panels set `Hidden`, call `Open` and
  install `tray.OnClick(tray.TogglePanel(panel))`. Click handlers run on the app loop.
  Blur hides the panel unless `KeepOpenOnBlur` or runtime pinning prevents it.
- Behaviour lives in `internal/gfx/shell`; public widgets and renderer interfaces in
  `gfx/chrome` (no Kitex import); Kitex wrappers and adapters in `gfx/ui` only.
- Renderers: always embed the default; defaults dispatch through the controller, never call
  each other; every imperative renderer has a Kitex twin and adapter; props stay comparable.
- Titlebar drag and control areas are explicit regions (`TitleBarRegions`), never tag guesses.
  Backends with `CapHitTestRegions` map published control rects to native hit-test codes
  (Win32 Snap Layouts); `CapOverlayControls` means native controls stay in an Overlay area.
  Double-click and right-click actions come from `Traits`, not OS checks.

**Environment, Traits, Caps**
- Only `gfx/backend/skyglow/environment.go` and `gfx/config.go` read the process environment;
  `TestOnlyAllowlistedFilesReadProcessEnvironment` (in `gfx/backend/doc_test.go`) scans the
  GFX stack against that allowlist. skyglow captures `backend.Environment` once (including
  `HOME` and the `XDG_*` directories). Platforms read settings from options, never
  `os.Getenv`. `internal/xdg`, `internal/linux/*` and the rest of the GFX stack take that
  snapshot as parameters (the Linux platforms convert it with their `xdgEnv` helper).
  Standalone services outside the GFX stack, such as `platform/tray`, capture their own at
  their entry point.
- Shared code never branches on `runtime.GOOS`; it reads `backend.Traits` (behaviour
  conventions) or `backend.Caps` (feature support, via `Window.Capabilities`) instead of
  type-asserting optional interfaces.
- `internal/gfx/runtime` imports the `gfx/backend` contract but never a backend implementation.
- Test harnesses never fall through to the OS clipboard: `gfxtest` and `termtest` install a
  `clipboard.Memory` when none is supplied (`TestEnvironmentClipboard`, `TestNewAppClipboard`).
- Test backends passed to `gfx.New` implement the same contract as native backends.
  `CreateWindow` returns a hidden `backend.Window`. Reads (`ID`, `Size`, `ColorScheme`,
  `Capabilities`) return cached values without a native call; `ID` and `Capabilities` are
  safe from any goroutine, `Size` and `ColorScheme` are app-thread only. Every command (any
  other method except `BeginFrame` and `EndFrame`) may be called from any goroutine,
  returns nothing and never waits. Its callback runs on the thread that calls
  `Backend.PollEvents`, in call order per window. Unsupported operations answer false.
  Fakes enqueue calls and answers in a FIFO (`internal/testutil.FIFO`), `Wake` on enqueue
  and drain in `PollEvents`. Only documented frame targets or isolated stubs unreachable
  through `backend.Backend` may answer inline (`platformtest.Window`). Implement each method
  explicitly and guard `backend.Window` at compile time. `Window.Capabilities` supplies the
  initial snapshot. Publish each new snapshot before posting `RawCapsChangeEvent{Caps: caps}`.
  Handle changes from the payload, never by re-reading the window.
  `backend.Backend` implements `Traits`, `Capture`, `Start`, `CreateWindow`, `PollEvents`, `Wake`,
  `WindowsClosed`, `Close` and `backend.TrayService` (`SupportsTray`, `CreateTray`).
- `Caps` belong to one surface: the resolver holds none. Fallbacks and warnings for a surface
  use that surface's `eng.Caps()` (`Resolver.ResolveFor` / `ResolveLive`);
  `Resolver.ResolveUnopened` checks only validity before the window exists. A backend whose
  caps change while open sends `backend.RawCapsChangeEvent`; shared code then refreshes the
  caps and re-resolves affected presentation, including the app menu and backdrop.
- A window's events go to its `backend.Inbox`, passed to `Backend.CreateWindow`: native
  callbacks (modal loops included) and the backend window call `Inbox.Post`,
  which never blocks and never wakes `PollEvents`. `Backend.PollEvents` returns only app events
  (`RawQuitRequestEvent`, `RawDisplayLostEvent`, `RawTraySupportEvent`, `*BackendError`).
  A close request is
  `RawCloseRequestEvent` and the window stays open until the app calls `Window.Close`. Popups
  are windows created with `WindowOptions.Parent`. Use `Window.PlaceChild` with
  `CapChildPopupWindow` or `MapPoint` and `ShowAtScreen` with `CapScreenCoords`.
  Backends and fakes issue `RawBeginFrameEvent` on open and when
  ready for another frame. Repaint hints merge by logical OR in the inbox. The host needs
  both a token and work; an idle host holds its token with refresh ticks paused.

**Threads**
- `kitestrict` rejects idle DOM access, including after `Close`. Only initial setup before
  the first `Open` permits direct access outside tasks. While closed, `Post` and `Update`
  queue work for the next successful `Open`, before `load`. Use `-race` for overlap;
  never inspect goroutine identity or call stacks.
- Report surface and host errors as `backend.WindowError` on the affected window's inbox.
  Close only that window and run `OnError` on the app loop. `backend.BackendError` and
  display loss force shutdown and reach `Run`. Preserve causes for `errors.Is`/`errors.As`.
  Capability fallbacks and invalid live values remain resolver warnings.
- `platform.WindowSystem` starts, polls and creates windows on the app thread. Native commands
  dispatch themselves through a private FIFO. No exported arbitrary main-thread dispatch.
  Answers arrive by callback or event. Present bypasses commands: Cocoa uses a separate
  common-mode selector and never waits for a queue lock; other systems present on the renderer.
- The window host owns its engine and display list. Use `eng.PostMacro` for engine changes.
  Each backend has one renderer goroutine. Alpha belongs to the backend window: the
  composed window (`present.Renderer.Compose`) switches its swapchain alpha on the renderer
  when the backdrop or role needs it and sets the native backdrop back to opaque when the GPU
  cannot composite alpha. `Window.SetBackdrop` answers true only when the backdrop is active
  and see-through; `gfx` forwards that answer to the engine with `PostMacro`. A later loss
  of alpha sends `RawCapsChangeEvent` and reports the backdrop inactive. Composition
  failures with a usable device fall back to opaque as a warning; device loss is an error.
  Only `Backend.Close` joins the renderer, after the last native close.
- `App.CreatePopup` fixes the parent at creation. `PopupHandle` embeds `*surface`. Resolve
  `PopupSurface` independently of `Presentation`: popup or menu slot, window, app, backend.
  Native popups use window sessions. Overlays adopt the same body on the parent's loop and
  share the menu overlay holder. Content sizing measures height at the requested width before
  showing and on updates. `DismissLight` keeps in-app dismissal even without a grab. A manual
  ancestor or refused compositor grab records a resolver warning. Manual popups never grab.
- Each window owns its popups, like a browser page owns its dropdowns: one `popup.Manager` per
  surface, set in `surface.popups` before its host loop starts. The menu stack runs on that
  window's host loop; every popup level is an ordinary child window (`WindowOptions.Parent`
  where the backend needs one) with a host loop of its own, created through `App.startPopup`
  like any window. Loops never wait on each other: the stack reaches a level (popup window or
  overlay, one path) only with `Surface.Async` / `Hide` messages (build and show, update row,
  report row rect, hide) and never reads or writes its document; the level builds, measures,
  positions and shows on its own loop and answers through `Presenter.Post` (the window's loop).
  The stack ignores answers from levels it already closed. A popup window is created hidden and
  shown once the first frame with its content has been submitted (`EndFrame`). The backend
  retains that list and presents it first once the window can take a buffer;
  whether it draws its own shadow (`Traits.DrawsPopupShadowsInClient`) is decided when the level
  is requested, before its window exists, and whether it can be see-through comes from the
  window's caps (`CapBackdrop`), never from its surface. Popups never take focus, so keys
  arrive in the owning window. A window that loses focus closes its own menus; closing a
  window closes its stack and popup windows first, deepest level first.
- `Wake` is safe from any goroutine and coalesces with an atomic pending flag. OS modal loops
  keep `PollEvents` from returning, but the platform keeps posting to the inboxes, so hosts,
  popup windows and the GPU goroutine keep running. There is no modal hook and no timer.
- `Run(ctx)` owns the main thread once. Poll, handle app events,
  execute one snapshot of actions, then advance the lifecycle. Never dispatch document
  events on the pump. `TestEveryWindowDrawsWhileMainBlocked` guards window independence.
- `Quit` never waits. OS quit, `Quit` and last-window policy send `closerequest` to
  every open host before `quitrequest`. Never inspect listeners across loops.
  `QuitAuto` follows `Traits.StayAfterLastWindow`;
  a tray suppresses automatic quit. A silent window allows at `Traits.QuitDeadline`
  unless `AppConfig.QuitDeadline` overrides it. Cancellation and display loss skip votes.
- One app goroutine runs tray clicks, `quitrequest` and `stop`. Cancel the startup
  context and run `stop` before closing windows. Poll through `WindowsClosed` before
  `Backend.Close` joins the renderer (`TestRunClosesWindowsBeforeBackend`). Only the
  program installs signal handlers, with `signal.NotifyContext`.

**Backends and OS code**
- The frame format (`Surface`, its draw value types, `TextureID`, `TextureData`, `Cursor`) is public in
  `gfx/backend`, which imports no `core/dom`, `gfx/style`, `kitex` or `internal/` package
  (`TestImportsNothingInternal`); `backend.BlendMode` matches `internal/blend.Mode` value for
  value. `backend.DisplayList` is the standard `Surface` (private typed slices plus an order
  stream, `Reset` keeps capacity, `Items()` reads it back; invalid draws are dropped, never
  panic). `internal/gpu` holds the atlas packer and the `Driver` and `Surface` the drivers
  (`metal`, `vulkan`, `d3d11`, `webgl`) implement; they, `batch` and `gputest` read
  `*backend.DisplayList`, and `gfxtest` exposes recorded ones.
- Platforms (`cocoa`, `win32`, `x11`, `wayland`, `web`) do windowing only and never import GPU
  packages (`internal/gpu/...`). A window exposes its native drawing target through
  `NativeSurface() handle.Surface` (`internal/gfx/handle`: `MetalLayer`, `HWND`, `Wayland`,
  `Xlib`, `Canvas`). `handle` also defines the retry wake and imports nothing from Kite.
  Drivers create surfaces from handles and know no platform implementations.
- Skyglow and web use `present.Renderer.Compose` for every `platform.Window`, including
  popups. The swapchain owns two display lists. `Window.BeginFrame` consumes a live token
  and records the generation, or returns nil.
  The first list stays undrawn until show. A surface change revokes outstanding tokens and
  recordings. `EndFrame` preserves texture definitions even for discarded recordings. During
  drawing, changes wait as state until `Presented`, never by blocking a goroutine. A Wayland
  role must acknowledge its configure before presentation. See `docs/architecture/index.md`.
  Shared code has no per-OS branch. `Close` defers teardown until the last draw completes.
  `Backend.Close` closes the shared native driver after the app closes its windows.
  Each window defines textures on first use from an app-wide raster cache. The GPU
  goroutine places them once per device and uploads outstanding pixels before drawing.
  Skyglow shares one atlas across windows. Web opens a device and atlas per canvas.
  Engines never hold a driver or swapchain. Drivers are chosen per OS in
  skyglow's `driver_<os>.go` and in web's `driver_js.go`; `gfx/backend/web` has real code only
  on js/wasm and a stub elsewhere. Web creates in-memory trays and reports no native tray.
- Everything is `CGO_ENABLED=0`: native APIs go through `purego` or `syscall` wrappers produced
  by `internal/tools/gen{objc,cabi,com,wayland,vulkan}`. Edit the spec, then `go generate`.
- OS-specific files use the `_<os>.go` suffix (or a `//go:build` line when the name can't carry
  it) and every OS-specific package has a stub for other platforms so all targets vet.
- Ports never import `platform/tray`; ports reach trays through `core/tray`.
- When a backend gains or loses a feature, update `docs/platforms/index.md`.
