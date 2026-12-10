---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: gfx-platform
  description: GFX app configuration, platform host, Traits/Caps and native backend conventions
spec:
  triggers:
    globs:
      - "gfx/*.go"
      - "gfx/offscreen/**"
      - "gfx/gfxtest/**"
      - "internal/gfx/platform/**"
      - "internal/gpu/**"
      - "internal/darwin/**"
      - "internal/linux/**"
      - "internal/win32/**"
      - "internal/xdg/**"
      - "platform/**"
    useWhen: Changing GFX app/window configuration, native backends, GPU drivers or OS services
---
Background: `docs/platforms/index.md` (feature matrix and `KITE_*` env vars), package `doc.go`
files under `internal/gfx/platform`.

**Configuration**
- Apps run only through `gfx.App` (`NewApp(cfg) (*App, error)`, `AddWindow` / `AddPanel` /
  `AddTray`, `Run`); `gfx.Run` and `gfx.RunTray` are thin shortcuts. Headless or
  caller-supplied targets use `gfx/offscreen`; tests use `gfx/gfxtest`.
- Config is plain structs (`AppConfig`, `WindowConfig`, `PanelConfig`, `TrayConfig`) with zero
  value = default, no pointer fields (`TestConfigStructsHaveNoPointerFields`). Shared window and
  panel fields keep identical names and types (`TestSharedSurfaceFieldsMatch`). Live state
  (opacity, title, …) is set through handle methods, not config.
- Both roles convert to one internal `surfaceSpec`; checks and fallbacks are written once, in
  `host.Resolve`. Live setters go through `host.ResolveLive`: invalid values are ignored with
  a warning.
- Every config field is creation-only or live; a live field has a handle setter and a
  `WindowState` field (`config_lifetime_test.go`).

**Handles and state**
- `WindowHandle` and `PanelHandle` share methods through the embedded `surface`; panel-only
  behaviour stays on `PanelHandle`. Imperative first: hooks (`UseWindow`, `UseWindowState`) are
  thin wrappers over `WindowOf` + `OnStateChange`.
- Setters return nothing, are safe from any goroutine and apply on the platform thread. The
  outcome shows in `State()` (actual) and `OnStateChange`; `Config()` holds requested values.
- One change event (`EventWindowStateChange` with a `Changed` mask), never one per property.
  Values a backend can't read are zero with a `…Known` flag, never a magic number.
- Precedence is explicit config > `KITE_*` env var > auto-detection. An invalid explicit value is
  an error; an invalid env value is a warning and falls back to auto.

**Host, Traits, Caps**
- `internal/gfx/platform/host` is the only code that reads the process environment; it captures
  `platform.Environment` once. Backends read settings from options, never `os.Getenv`.
- Shared code never branches on `runtime.GOOS`; it reads `platform.Traits` (behaviour
  conventions) or `platform.Caps` (feature support, via `CapsOf` / `CapsReporter`) instead of
  type-asserting optional interfaces.
- `internal/gfx/engine` never imports `host` or a backend package.
- Test backends reach `gfx` only through `host.Backend` and `gfx.NewAppOnBackend`.

**Backends and OS code**
- Everything is `CGO_ENABLED=0`: native APIs go through `purego` or `syscall` wrappers produced
  by `internal/tools/gen{objc,cabi,com,wayland,vulkan}`. Edit the spec, then `go generate`.
- OS-specific files use the `_<os>.go` suffix (or a `//go:build` line when the name can't carry
  it) and every OS-specific package has a stub for other platforms so all targets vet.
- Ports never import `platform/tray`; ports reach trays through `core/tray`.
- When a backend gains or loses a feature, update `docs/platforms/index.md`.
