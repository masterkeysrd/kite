# Kite — Agent Guide

Kite is a browser-inspired UI framework for Go: a logical DOM, a CSS-like style cascade,
LayoutNG-style layout (block, inline, flex, grid, table, list), and capture/target/bubble events.
It ships two ports — `term` (terminal) and `gfx` (GPU windows on macOS, Linux, Windows and the
browser) — with web view and native ports planned. Go 1.26, pure Go (`CGO_ENABLED=0` everywhere).

This file holds only repo-wide rules. Area-specific invariants live in `.agents/rules/*.rule.md`
and load automatically when you touch matching paths. Explanations live in `docs/`.

## Repository map

| Path | What lives there |
| --- | --- |
| `core/*` | Port-neutral contracts: DOM, events, geometry, animation, menu, tray, theme, … |
| `kitex` | Reactive component model and reconciler (port-neutral) |
| `kites`, `wind`, `flight`, `form`, `x/stage` | Port-neutral ecosystem packages |
| `x/osdrive` | Generic real-OS input automation; imports no Kite package |
| `term`, `gfx` | Ports: facade, typed props/tags, hooks, `element` and `style` packages |
| `internal/` | Shared engine (`dom`, `styler`, `layout`, `render`, `engine`) and port internals |
| `platform/*` | Port-independent OS services (`clipboard`, `open`, `tray`) |
| `devtools`, `trail` | DevTools inspector protocol; inline CLI framework on `term` |
| `tests/` | Cross-package integration suites, `tests/regressions/`, and real-desktop `tests/e2e/` (`e2e` build tag) |
| `docs/` | Canonical guides: `architecture/`, `adrs/`, `platforms/index.md`, per-port docs |
| `website/` | Astro Starlight site and WASM demos (separate Go module) |

Every package has a `doc.go` describing its responsibility — read it before working in a package.

## Commands

`scripts/check.sh` is the CI checklist; every CI job runs one of its steps.

```sh
scripts/check.sh                    # everything CI runs, in order
scripts/check.sh -l                 # list steps: mod fmt vet cross wasm examples test
                                    #   generate devtools lint lint-new website
                                    #   (lint-new: lll, gocognit, nlreturn on lines changed
                                    #   since KITE_LINT_BASE, default origin/main)
scripts/check.sh vet test lint      # selected steps
scripts/check.sh cross linux/arm64  # one cross-build target (default: all six)
go test -race -timeout 60s ./pkg/...  # when iterating: always pass -timeout, narrow the scope
```

`generate`, `mod` and `devtools` fail if they change files, so commit regenerated
output. Add new checks to the script, not to the workflow files.

- Before finishing any Go change, run `golangci-lint run` on the packages you touched
  (`golangci-lint run ./examples/...`) and fix every finding. CI fails on any lint issue.
- Sandboxed sessions with a read-only module cache need `export GOFLAGS=-modcacherw`.
- Generated files (`*_gen*.go`, `props_gen.go`, `vk_abi.go`, `vk_api.go`, committed SPIR-V) are
  never edited by hand. Edit the spec (`*_spec.go`, `protocols.xml`, shaders) and run
  `go generate` in that package. Generators live in `internal/tools/gen*`; most accept `-check`.
- Docs reference blocks (`<!-- genref:start ... -->`) are regenerated with
  `go run ./internal/tools/genref`; never edit inside them.

## Architecture invariants

Each line is a hard rule. Where a test enforces it, the test is named.

- Shared layers (`core/*`, `kitex`, `platform/*`, ecosystem packages) never import a port (`term`,
  `gfx`, future ports), including in tests. Port integration suites live in `tests/` or the port.
  (`platform/tray` is checked by `TestPackageDoesNotImportGFXOrTerm`.)
- Ports never import each other or `platform/tray`; they use `core/menu` and `core/tray`.
- `<port>/element` and `<port>/style` never import `internal/layout`, `internal/render`, or a
  port's paint/GPU/driver layer.
- `core/dom` models the logical tree and interactivity only — never layout, computed style or
  drawing. DOM nodes carry only structural sync flags.
- Events follow Capture → Target → Bubble. Raw input becomes semantic events only through the
  port's `Synthesizer`; never add "intent events".
- UA shadow subtrees are invisible to every public traversal API, and UA-mandated styles live
  in `IntrinsicStyle()`, never in render objects.
- Kitex state is touched from arbitrary goroutines; every piece of shared reconciler state is
  mutex- or atomic-guarded. Never assume `MarkDirty` runs on the main thread.
- GFX platforms (`cocoa`, `win32`, `x11`, `wayland`, `web`) do windowing only and never import
  `internal/gpu/...`; the backend (`gfx/backend/skyglow` or `gfx/backend/web`) wraps each
  platform window with a swapchain and a pool of display lists (`internal/gfx/present`) and
  pairs the platform with a GPU driver. `gfx.NewApp` takes a backend; `gfx` never picks one.
- `gfx/backend` imports no `core/dom`, `gfx/style`, `kitex` or `internal/` package
  (`TestImportsNothingInternal`). Windows draw through `Window.BeginFrame`/`EndFrame` into a
  `backend.Surface`; `backend.DisplayList` is its standard recording implementation.
- GFX: each entry point reads only its own environment variables, and only `gfx/backend/skyglow`
  and `gfx/config.go` read them (`TestOnlyAllowlistedFilesReadProcessEnvironment`); shared GFX
  code never branches on `runtime.GOOS` (`TestSharedGfxCodeAvoidsRuntimeGOOS`);
  `internal/gfx/runtime` imports the `gfx/backend` contract but no backend implementation.
- Hot structs have size budgets (`TestHotStructSizeBudgets` in `term/style`, `gfx/style`,
  `term/backend`, `gfx/backend`).

## Coding conventions

- Readable code: lines at most ~100 columns (tab = 4), doc comments wrapped at ~80. Break long
  signatures, calls and literals one item per line; split long conditions with named locals.
  Layout details (blank lines between steps, nesting depth, keyed literals, file order) are
  in the `go-style` rule, which loads for every Go file.
- Every concrete type implementing a public interface has a package-level
  `var _ Interface = (*Type)(nil)` guard. Internal implementations are unexported structs.
- Small, composable interfaces. Iterators (`iter.Seq[T]`) for traversing collections.
- Zero value is the default. Choices are typed enums whose zero value is `Auto`; no magic
  numbers, no `*bool` or pointers-as-optional. Booleans are named so `false` is the default.
- One way to do each thing: configuration is plain structs, not functional options.
- Go doc comments on every exported identifier; aliases of internal types must be
  self-explanatory because the internal target isn't browsable.
- Docs, rules and comments describe current behaviour. Link `docs/` pages, not ADR numbers;
  ADRs are historical records and may be superseded.
- UI trees use the declarative constructors (`element.Box(...)`, `element.UL(...)`) with
  variadic children; manual `NewX(doc)` + `AppendChild` is only for new element types or
  low-level DOM code.
- UI code reads styles → structure → behavior, with a `<Component>Style` struct per
  component. See `docs/getting-started/code-style.md`.

## Testing

- Table-driven tests with the standard `testing` package. Assertions never panic.
- Headless harnesses: `term/termtest` (over `term/backend/headless`), `gfx/gfxtest` (over
  `gfx/backend/headless`, whose `Driver` controls time, ticks and simulated OS events),
  `core/dom/domtest` (queries, `User()`, checks), the `ui/uitest` packages, `kitex/kitextest`.
- Changes to layout, style resolution or paint come with `testing.B` benchmarks.

## Keeping docs in sync

At the end of a task, update only what your change affected:

- A package's responsibility changed → its `doc.go`.
- User-visible API changed → the relevant `docs/` page.
- `README.md` changes only when its own content changes: the pitch, quick start, install
  steps or the package table (a package added, removed or moved). API details, contracts
  and test helpers go in `docs/` and the package's `doc.go`, never the README.
- A port gained or lost a feature → `docs/platforms/index.md`.
- An area invariant changed → the matching `.agents/rules/*.rule.md`.
- A repo-wide rule changed → this file. Don't add package descriptions or feature lists here.
