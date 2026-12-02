# Contributing to Kite

Kite currently requires Go **1.26.1** or newer; [go.mod](go.mod) is authoritative. Once v0.1+ stabilizes, we aim to support Go’s two most recent minor releases. Run the commands below from the repository root unless noted.

## Where a change belongs

- `dom` describes the logical tree and its interfaces. Do not put geometry or drawing there. `style` defines style values without dependencies on other Kite packages.
- `internal/render` bridges logical nodes to render objects. `internal/layout` calculates fragment geometry; `internal/paint` draws those fragments to a surface.
- `engine` coordinates frame phases, input, and scheduling. Keep optional higher-level APIs such as reactive components and state stores in `extras/*`, not in the engine.

Read the [architecture guide](docs/architecture.md) for the pipeline and [AGENTS.md](AGENTS.md) for package conventions and the concern-to-file map. AI coding tools can also use [.agents/](.agents/) and [WORKSPACE.md](WORKSPACE.md).

## Before opening a pull request

Format changed Go files with `gofmt -w path/to/file.go`. Run:

```sh
go vet ./...
golangci-lint run
go test -timeout 30s ./...
go test -race -timeout 60s ./...
```

Use golangci-lint v2 with the [repository configuration](.golangci.yml). [CI](.github/workflows/ci.yml) also checks that `go mod tidy` leaves the module files unchanged.

Give every package a `doc.go`. Guard public interface implementations at compile time with `var _ Interface = (*Concrete)(nil)`. Cite the relevant [ADR](docs/adrs/) in docstrings when changing core mechanics. Use Conventional Commits, for example `fix(layout): preserve wrapping at narrow widths`. Explain the user-visible effect in the PR and update the README and architecture map when their guidance changes.

## Tests and snapshots

Use [testenv](testenv/) to mount an element tree at a fixed terminal size, send input, flush pending work, and assert what the user sees. Use [kitextest.Render](extras/kitex/kitextest/) for Kitex components. When fixing a regression, add a test that fails without the fix. Files in [tests/regressions/](tests/regressions/) start with `// Regression tests for <ComponentName> — covers <TSK-XXX / brief description>.` before the package declaration.

For an intentional visual change, update only the affected `MatchGolden` test. For example:

```sh
go test -timeout 30s ./tests/regressions -run '^TestExampleFlexGolden$' -update
go test -timeout 30s ./tests/regressions -run '^TestExampleFlexGolden$'
```

Inspect the snapshot diff before including it. For interactive debugging without writing logs over the TUI, run `KITE_LOG_FILE=/tmp/kite.log KITE_LOG_LEVEL=debug go run ./examples/stage`.

## Performance changes

For layout, style resolution, paint, or engine changes, benchmark the affected packages on the base revision and on your change using the same machine and settings. For example, run the following on the base, then repeat on your revision with the output redirected to `/tmp/kite-new.txt`:

```sh
go test -timeout 10m -run='^$' -bench=. -benchmem -benchtime=250ms -count=6 ./engine/... ./internal/layout/... ./internal/paint/... ./internal/styler/... > /tmp/kite-old.txt
```

Install `benchstat` with `go install golang.org/x/perf/cmd/benchstat@latest`, then run `benchstat /tmp/kite-old.txt /tmp/kite-new.txt`. Include the comparison in the PR. The [benchmark workflow](.github/workflows/bench.yml) lists all CI benchmark packages.

## Preview the documentation

Edit Markdown guides directly in `docs/`; the site loads them alongside interactive MDX in `website/src/content/docs/`.

With Node.js 22.23.4 or newer and Go installed, start the Astro Starlight site with Preact demos from the repository root:

```sh
cd website && npm install && npm run dev
```

Both `npm run dev` and `npm run build` automatically run `build:wasm`. This compiles the Go showcases and copies the matching Go runtime into `website/public/`. After editing `website/wasm/` during development, run `npm run build:wasm` and reload the page. Neither generated file belongs in Git. Run `npm run test:wasm` from `website/` to exercise the compiled demos’ controls and listener cleanup.

From `website/`, run `npm run build` to compile all published pages, then `npm run preview` to inspect the production build. Set `DOCS_BASE=/` to build for a domain root instead of `/kite/`.

## Generated files

- **Kitex props:** Change the [generator](extras/kitex/internal/genprops/main.go), run `go generate ./extras/kitex`, and include the resulting `extras/kitex/props_gen.go` diff. Do not hand-edit generated props.
- **DevTools inspector:** From `devtools/ui`, run `npm install` and `npm run build`. Include the regenerated `devtools/static/index.html` that Go embeds. From the repository root, run `node devtools/ui/tests/browser-regressions.mjs` with Chrome installed (`CHROME_BIN` can override its location). See the [UI guide](devtools/ui/README.md) for local development and visual checks.
