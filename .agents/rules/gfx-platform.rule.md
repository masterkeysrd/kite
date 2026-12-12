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
      - "gfx/offscreen/**"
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
  calls `NewApp(b backend.Backend, cfg) (*App, error)`, then `AddWindow` / `AddPanel` /
  `AddTray`, `Run`. `gfx` never chooses a backend; there is no `gfx.Run` / `gfx.RunTray`.
  Examples pick one per build with `backend_native.go` (`//go:build !js`, skyglow) and
  `backend_js.go` (web). Headless or caller-supplied targets use `gfx/offscreen`; tests use
  `gfx/gfxtest`.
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
  `KITE_GFX_BACKEND` and `KITE_WAYLAND_DECOR` (`skyglow.Config`); `gfx.NewApp` reads
  `KITE_GFX_RASTERIZER` and `KITE_GFX_DEBUG` (`AppConfig`).

**Handles and state**
- `WindowHandle` and `PanelHandle` share methods through the embedded `surface`; panel-only
  behaviour stays on `PanelHandle`. Imperative first: hooks (`UseWindow`, `UseWindowState`) are
  thin wrappers over `WindowOf` + `OnStateChange`.
- Setters return nothing and are safe from any goroutine. Native effects run on the main
  thread (`app.schedule`); document changes go through `eng.PostMacro` and run on the window's
  host goroutine. The outcome shows in `State()` (actual) and `OnStateChange`; `Config()` holds
  requested values.
- One change event (`EventWindowStateChange` with a `Changed` mask), never one per property.
  Values a backend can't read are zero with a `…Known` flag, never a magic number.

**Window chrome (menus, titlebar, controls)**
- Who handles a slot is a `Presentation` (Auto / Native / Managed), resolved once in
  `internal/gfx/resolve` (`ResolvePresentation` and the per-slot `Resolve*`) from `Caps`; a
  renderer turns Auto into Managed. Config holds data only (`ContextMenuConfig`,
  `AppMenuConfig`, `TitleBarConfig`), never renderers.
- Behaviour lives in `internal/gfx/shell`; public widgets and renderer interfaces in
  `gfx/chrome` (no Kitex import); only Kitex wrappers and adapters in `gfx`.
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
  conventions) or `backend.Caps` (feature support, via `CapsOf` / `CapsReporter`) instead of
  type-asserting optional interfaces.
- `internal/gfx/engine` imports the `gfx/backend` contract but never a backend implementation.
- Test backends are passed straight to `gfx.NewApp`; their windows implement `ID`,
  `Show`/`Hide`/`Visible` (windows start hidden) and `BeginFrame`/`EndFrame`, and their
  `backend.Backend` implements `Traits`, `Start`, `UploadTextures`, `CreateWindow`,
  `PollEvents`, `Wake` and `Close` (plus `backend.TrayService` where a tray exists).
- `Caps` belong to one surface: the resolver holds none. Fallbacks and warnings for a surface
  use that surface's `eng.Caps()` (`Resolver.ResolveFor` / `ResolveLive`);
  `Resolver.ResolveUnopened` checks only validity before the window exists. A backend whose
  caps change while open sends `backend.RawCapsChangeEvent`; shared code then refreshes the
  caps and re-resolves the affected presentation (today the app menu).
- A window's events go to its `backend.Inbox`, passed to `Backend.CreateWindow`: native
  callbacks (modal loops included) and the GPU goroutine (`RawFrameEvent`) call `Inbox.Post`,
  which never blocks and never wakes `PollEvents`. `Backend.PollEvents` returns only app events
  (`RawQuitRequestEvent`, `RawDisplayLostEvent`, `RawTraySupportEvent`). A close request is
  `RawCloseRequestEvent` and the window stays open until the app calls `Window.Close`. Popups
  are windows created with `WindowOptions.Parent`; `PopupPlacer.ShowRelativeToParent` places
  them against that parent. Frames are numbered per window from 1 in `BeginFrame` order, and
  the swapchain (`internal/gfx/present`) sends `RawFrameEvent{Done}` when a frame is finished;
  `Done` means only finished frames. A test window that draws must post it from `EndFrame`, or
  its host loop never begins a second frame.

**Threads**
- Three kinds of goroutine: the main thread (`App.Run` loop: `PollEvents`, app events, native
  window calls other goroutines schedule with `app.schedule`), one host goroutine per window
  (`gfx/host_loop.go`: inbox, input, Kitex/DOM work, style, layout, paint into a `DisplayList`,
  at most one frame in flight) and one GPU goroutine per backend (`internal/gfx/present`: the
  only code that touches the driver, every window's frames in one FIFO queue, no driver lock).
- Everything that touches an engine runs on its host goroutine; reach it from elsewhere with
  `eng.PostMacro`. Everything that touches a native window runs on the main thread, except
  `Window.BeginFrame` and `Window.EndFrame`, which belong to the host goroutine. `Window.Size`
  is main-thread only: the host sets each frame's viewport from its own resize state.
- Nothing waits on the main thread. Other goroutines hand native calls to `app.schedule` and
  return; there is no synchronous main-thread call. What the engine needs back (menu shown,
  fade native or not, backdrop active, titlebar change refused) arrives as an engine call on its
  loop (`PostMacro`) or a state event; "can the backend do this" is decided up front from
  `Caps`. No code checks goroutine identity.
- Each window owns its popups, like a browser page owns its dropdowns: one `popup.Host` per
  surface, set in `surface.popups` before its host loop starts. The menu stack runs on that
  window's host loop; every popup level is an ordinary child window (`WindowOptions.Parent`
  where the backend needs one) with a host loop of its own, created through `App.openPopupWindow`
  like any window. Loops never wait on each other: the stack reaches a level (popup window or
  overlay, one path) only with `Surface.Async` / `Hide` messages (build and show, update row,
  report row rect, hide) and never reads or writes its document; the level builds, measures,
  positions and shows on its own loop and answers through `Presenter.Post` (the window's loop).
  The stack ignores answers from levels it already closed. A popup window is created hidden and
  shown once the first frame with its content has been submitted (`EndFrame`), not drawn (the
  backend drops that frame and the show posts the expose that repaints it);
  whether it draws its own shadow (`Traits.DrawsPopupShadowsInClient`) is decided when the level
  is requested, before its window exists, and whether it can be see-through comes from the
  window's caps (`CapBackdrop`), never from its surface. Popups never take focus, so keys arrive in the owning window. A window that loses focus
  closes its own menus; closing a window closes its stack and popup windows first, deepest
  level first.
- `Wake` is safe from any goroutine and coalesces with an atomic pending flag. OS modal loops
  keep `PollEvents` from returning, but the platform keeps posting to the inboxes, so hosts,
  popup windows and the GPU goroutine keep running. There is no modal hook and no timer.
- Backend-wide events: `RawQuitRequestEvent` (OS asks to quit) and `RawDisplayLostEvent`
  (display connection gone); the app quits on both by default.

**Backends and OS code**
- The frame format (`Surface`, its draw value types, `TextureUpload`, `Cursor`) is public in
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
  `Xlib`, `Canvas`), and `OpenApp` returns the platform's concrete app type. `handle` holds only
  those kinds and imports nothing from Kite. Drivers create their surfaces from those kinds and
  know no platforms.
- The backend pairs them: skyglow (`native_<os>.go`) and web wrap each platform window (popups
  too) in a type that embeds the concrete platform window pointer, so every optional interface
  and `CapsOf` result is kept, and embeds `present.Swapchain`, which adds a pool of two display
  lists. `Window.BeginFrame` hands out a list (nil once closed or while a frame is still open);
  `EndFrame` creates the swapchain on the first frame, sizes it from the viewport and scale, and
  renders. A window takes frames only while it is shown: the swapchain starts hidden and
  `Swapchain.Observe` wraps the platform window's inbox so each `RawVisibilityEvent` calls
  `SetShown`. A Wayland surface also needs a role and an acked first configure and tells its
  swapchain through `SetReady`. While the window is not shown and ready the GPU goroutine drops
  the frames it ends (never opening or touching the surface, still reporting them done), so it
  never blocks presenting to a window the OS does not draw. Each transition to shown-and-ready
  posts one `RawExposeEvent` from the swapchain, which makes the host repaint the whole document
  (`Engine.Repaint`). Shared code has no per-OS branch. `Close` frees the swapchain; `Backend.Close` closes the driver once, after the app's
  teardown (`gfx.App.Run` closes its windows first). `Backend.UploadTextures` is queued by
  `present.Renderer` until the first swapchain exists because Linux and web create their driver
  together with it. Engines never hold a driver or swapchain. Drivers are chosen per OS in
  skyglow's `driver_<os>.go` and in web's `driver_js.go`; `gfx/backend/web` has real code only
  on js/wasm and a stub elsewhere, and does not implement `backend.TrayService`.
- Everything is `CGO_ENABLED=0`: native APIs go through `purego` or `syscall` wrappers produced
  by `internal/tools/gen{objc,cabi,com,wayland,vulkan}`. Edit the spec, then `go generate`.
- OS-specific files use the `_<os>.go` suffix (or a `//go:build` line when the name can't carry
  it) and every OS-specific package has a stub for other platforms so all targets vet.
- Ports never import `platform/tray`; ports reach trays through `core/tray`.
- When a backend gains or loses a feature, update `docs/platforms/index.md`.
