# Contributing to Kite

Kite currently requires Go **1.26.1** or newer; [go.mod](go.mod) is authoritative. Once v0.1+ stabilizes, we aim to support Go’s two most recent minor releases. Run the commands below from the repository root unless noted.

## Where a change belongs

- `dom` describes the logical tree and its interfaces. Do not put geometry or drawing there. `style` defines style values without dependencies on other Kite packages.
- `internal/render` bridges logical nodes to render objects. `internal/layout` calculates fragment geometry; `internal/paint` draws those fragments to a surface.
- `engine` coordinates frame phases, input, and scheduling. Keep optional higher-level APIs such as reactive components and state stores in `extras/*`, not in the engine.

Read the [architecture guide](./docs/architecture) for the pipeline, each package's `doc.go` for its responsibility, and [AGENTS.md](AGENTS.md) for repo-wide rules. Area-specific invariants live in [.agents/rules/](.agents/rules/); AI coding tools also use [.agents/](.agents/) and [WORKSPACE.md](WORKSPACE.md).

## Before opening a pull request

Format changed Go files with `gofmt -w path/to/file.go`, then run the same checks as [CI](.github/workflows/ci.yml):

```sh
scripts/check.sh                 # everything; needs Node for the devtools and website steps
scripts/check.sh vet test lint   # just the Go checks
scripts/check.sh -l              # list the steps
```

Use golangci-lint v2 with the [repository configuration](.golangci.yml). The `mod`, `generate` and `devtools` steps fail if `go mod tidy`, `go generate` or the DevTools build change any files.

Give every package a `doc.go`. Guard public interface implementations at compile time with `var _ Interface = (*Concrete)(nil)`. Cite the relevant [ADR](docs/adrs/) in docstrings when changing core mechanics. Use Conventional Commits, for example `fix(layout): preserve wrapping at narrow widths`. Explain the user-visible effect in the PR and update the README and architecture map when their guidance changes.

## Tests and snapshots

Use [termtest](term/termtest/) to mount an element tree at a fixed terminal size, send input, flush pending work, and assert what the user sees. Use [kitextest.Render](kitex/kitextest/) for Kitex components. When fixing a regression, add a test that fails without the fix. Files in [tests/regressions/](tests/regressions/) start with `// Regression tests for <ComponentName> — covers <TSK-XXX / brief description>.` before the package declaration.

For an intentional visual change, update only the affected `MatchGolden` test. For example:

```sh
go test -timeout 30s ./tests/regressions -run '^TestExampleFlexGolden$' -update
go test -timeout 30s ./tests/regressions -run '^TestExampleFlexGolden$'
```

Inspect the snapshot diff before including it. For interactive debugging without writing logs over the TUI, run `KITE_LOG_FILE=/tmp/kite.log KITE_LOG_LEVEL=debug go run ./examples/term/stage`.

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

### Document platforms

Kite documents one shared model and one section per port (see [Choose a platform](docs/platforms/index.md)).

- Mark a page that applies to a single port with `platforms: [Terminal]` or `platforms: [GFX]` in its frontmatter. The site shows a badge under the title. Leave `platforms` out for pages that apply to every port, such as Kitex, Kites, and Wind.
- Show port-specific code side by side with `<kite-platforms>`. Put a `<kite-platform label="Terminal"></kite-platform>` marker on its own line before each tab's content, and close with `</kite-platforms>`. Separate each tag from Markdown with a blank line. The site remembers the reader's choice across pages. Without JavaScript the tabs appear as consecutive blocks.
- Add a platform name to `website/src/lib/platforms.ts` when a new port ships, and update the table in `docs/platforms/index.md`. The same file lists the page each platform provides for the quickstart, elements, styling, host, and testing roles. Fill in every role for the new platform.

From `website/`, run `npm run check:docs` to verify this structure and `npm run test:docs` for the checker's own tests. CI runs both, and `npm run build` finishes by checking every internal link and anchor in `dist/`. The structure check fails when:

- a page's `platforms` names an unknown platform, or a page in `docs/<platform>/` omits its badge
- a `<kite-platforms>` block is unclosed, has fewer than two tabs, repeats a tab, or uses an unknown label
- a platform's role page is missing or doesn't declare that platform
- a page isn't in the sidebar, a sidebar entry has no page, or a `docs/` directory isn't published by `website/src/content.config.ts`
- a page without `platforms` shows `term` or `gfx` code outside tabs

Every shared guide now shows both ports, so `website/scripts/docs-check-baseline.json` is empty. Don't add entries: give a new shared page Terminal and GFX tabs, or declare its `platforms`. The check still fails if a listed page no longer needs its entry.

## Generated files

- **Kitex props:** Change the [generator](kitex/internal/genprops/main.go), run `go generate ./kitex`, and include the resulting `kitex/props_gen.go` diff. Do not hand-edit generated props.
- **DevTools inspector:** From `devtools/ui`, run `npm install` and `npm run build`. Include the regenerated `devtools/static/index.html` that Go embeds. From the repository root, run `node devtools/ui/tests/browser-regressions.mjs` with Chrome installed (`CHROME_BIN` can override its location). See the [UI guide](devtools/ui/README.md) for local development and visual checks.
