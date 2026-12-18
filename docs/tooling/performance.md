---
title: Performance & Benchmarks
description: Native desktop measurements, headless frame-pipeline scaling, subsystem microbenchmarks, and reproduction commands across macOS, Linux, Windows, and WebAssembly.
platforms: [Terminal, GFX]
---

Kite measures performance at three levels:

1. **Native desktop workloads** (`examples/bench`) — end-to-end startup, idle CPU, animation frame pacing, and 10,000-row scrolling on a real OS window and GPU driver.
2. **Headless frame pipeline** (`term` and `gfx`) — isolated Sync, Style, Layout, and Paint work on shared multi-thousand-row fixtures without terminal I/O or GPU presentation.
3. **Subsystem microbenchmarks** — individual hot paths in `internal/engine`, `internal/gfx/paint`, `gfx/backend` (display list), `internal/gpu/*`, and OS-native glyph rasterizers.

All macOS numbers below were measured on an **Apple M5 Max (`darwin/arm64`, Go 1.27.4, `CGO_ENABLED=0`)**. Linux FreeType numbers ran in Docker (`linux/arm64`, `libfreetype.so.6`), Windows DirectWrite ran on **Windows 11 ARM64**, and WebGL2 ran under `go_js_wasm_exec` (`js/wasm`).

---

## 1. Native Desktop Harness (`examples/bench`)

The native benchmark harness (`examples/bench/harness`) spawns a stripped `CGO_ENABLED=0` Metal binary (`examples/bench/kite-gfx`), samples CPU and memory from a separate process, and records frame-submission intervals.

| Scenario | Workload | FPS | p99 Frame | CPU | Ready Time | Peak RSS |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: |
| **`startup`** | Mount panel and submit first frame (5-run median) | — | — | — | `134.1 ms` | `106 MiB` |
| **`idle`** | 10,000 mounted sensor rows, no active animations | `0` (`0 frames`) | — | `0.01%` | `914 ms` | `312 MiB` |
| **`animate`** | 100 staggered level meters with paint-only animations (3-run median) | `109.0 FPS` | `9.76 ms` | `14.8%` | `148 ms` | `119 MiB` |
| **`scroll`** | 10,000 unvirtualized sensor rows scrolled at 3,000 pt/s (3-run median) | `73.8 FPS` | `15.34 ms` | `101.7%` | `900 ms` | `315 MiB` |

`cpu_pct` is process CPU divided by wall time (`100%` = one core, excluding WindowServer and GPU). `ready_ms` measures parent spawn to first committed frame submission.

---

## Memory

Physical footprint on macOS (what Activity Monitor shows), a few seconds after launch with nothing animating:

| App | Footprint |
| :--- | ---: |
| One empty GFX window (`examples/bench/hello`) | `48 MiB` |
| GFX example apps (`widgets`, `layout`, `styling`, `capabilities`) | `63–70 MiB` |
| Terminal example apps | `13 MiB` |
| 10,000 mounted rows, terminal | `106 MiB` |
| 10,000 mounted rows, GFX | `428 MiB` |

Memory grows with the number of mounted elements (about 9 KB per terminal row of five nodes), so very long lists cost more than what is visible on screen.

Per-row retained heap and the style resolver are guarded by tests that fail when memory grows past a budget:

```sh
go test -run 'HeapBudget' -v ./term/element ./gfx/element ./internal/styler
go test -run '^$' -bench SharedStyles -benchmem ./internal/styler
```

The benchmark harness (`examples/bench`) also reports the app's Go heap: `heap_live_bytes` at the end of the measurement window and `heap_after_gc_bytes` after a forced collection. See `examples/bench/README.md`.

**While something animates, a GFX app shows about 200 MiB.** On Apple silicon the GPU driver reserves roughly 170 MiB for any app that is drawing, and releases it about a second after drawing stops. A blinking text caret, a spinner or a running animation keeps it reserved; once the window is still, the footprint drops back to the numbers above. Every Metal app behaves this way.

To cap the Go heap, set [`GOMEMLIMIT`](https://pkg.go.dev/runtime#hdr-Environment_Variables).

---

## 2. Headless Frame Pipeline (`term` vs. `gfx`)

Both ports share the same dashboard fixture (`tests/data`): a shell header, ten sidebar links, and **2,000 five-node rows (10,000 row nodes)**. Terminal paints into a reusable cell buffer without TTY I/O; GFX builds a GPU scene without GPU submission.

### Single Title Update on a 2,000-Row Dashboard

Medians of three 500-update runs after warmup (`Updates/s` is the reciprocal of median engine time, **not** displayed FPS). Each update sets a unique title on a different row; the titles are formatted before the timed loop, so the numbers are engine cost only:

| Port | Time/update (median) | Updates/s | Heap bytes/update | Allocs/update |
| :--- | ---: | ---: | ---: | ---: |
| Terminal (`term/engine_bench_test.go`) | `0.69 ms` | `1,452` | `73,961 B` | `23` |
| GFX (`gfx/gfx_bench_test.go`) | `1.36 ms` | `738` | `82,596 B` | `53` |

Most of the heap bytes in both ports are two copies of the 2,000-entry child-link array of the scrolling column (about 64 KiB). GFX allocates more than the terminal because it shapes each new title with full Unicode segmentation, bidi analysis and font fallback.

The column is laid out twice per update because of the CSS flexbox algorithm, not a missing cache. The row container around it (`main`) is an item of a column flex container with `min-height: auto` and visible overflow, so its automatic minimum height is its content height: flex lays it out once with an indefinite height to measure that, then again with its final height. A layout from an indefinite height cannot be reused for a definite one here, because `main` and the column are flex containers with percentage heights; Chromium's layout cache makes the same decision and also lays the subtree out twice. In app code, `MinHeight(style.Cells(0))` on such a flex item (CSS `min-height: 0`) removes the measuring layout. The benchmark keeps the default styling so it measures the common case.

### Clean-Tree Frame Check (`Unchanged`)

Average of 500 calls on a clean 2,000-row tree after warmup:

| Port | Behavior | Time/call | Heap bytes/call | Allocs/call |
| :--- | :--- | ---: | ---: | ---: |
| Terminal | Checks dirty flags and skips the frame | `39.3 ns` | `0 B` | `0` |
| GFX | Explicitly flushes a clean scene repaint | `0.71 ms` | `1,829 B` | `0` |

### Allocation Scaling as Mounted Rows Grow (`TitleEditScaling`)

Alternating two titles on one visible row (averages of 20 edits/frames). Separate intrinsic and final layout fragment caches keep allocations flat even when a title wraps and shifts thousands of following rows downward:

| Mounted rows | Terminal: same length | GFX: same length | Terminal: wrap | GFX: wrap |
| ---: | ---: | ---: | ---: | ---: |
| 200 | `20 allocs` (`0.23 ms`) | `21 allocs` (`0.20 ms`) | `57 allocs` (`0.23 ms`) | `70 allocs` (`0.36 ms`) |
| 2,000 | `22 allocs` (`0.81 ms`) | `21 allocs` (`1.56 ms`) | `57 allocs` (`0.70 ms`) | `70 allocs` (`2.77 ms`) |
| 10,000 | `21 allocs` (`7.49 ms`) | `21 allocs` (`12.20 ms`) | `59 allocs` (`9.66 ms`) | `70 allocs` (`19.33 ms`) |

### Clean Repaint & Offscreen Glyph Clipping (`RepaintScaling`)

Medians of three 100-flush runs on a 960×640 GFX viewport with a warm double-buffered clip cache. Offscreen text runs are skipped once proven outside the clip rect, keeping submitted glyphs constant at `341` regardless of mounted row count:

| Mounted rows | Time/flush (median) | Heap bytes/flush | Allocs/flush | Glyphs submitted/frame |
| ---: | ---: | ---: | ---: | ---: |
| 200 | `0.089 ms` | `0 B` | `0` | `341` |
| 2,000 | `0.689 ms` | `0 B` | `0` | `341` |
| 10,000 | `4.257 ms` | `0 B` | `0` | `341` |

---

## 3. Subsystem Microbenchmarks

### Shared Engine & Frame Loop (`internal/engine`)

| Benchmark | Time | Memory | Allocs |
| :--- | ---: | ---: | ---: |
| `frameloop` / `BenchmarkFrameLoop_Idle` | `10.14 ns/op` | `0 B/op` | `0 allocs/op` |
| `frameloop` / `BenchmarkFrameLoop_DirtyCommit` | `7.10 ns/op` | `0 B/op` | `0 allocs/op` |
| `engine` / `BenchmarkPipelineNeedsFrame_Clean` | `6.65 ns/op` | `0 B/op` | `0 allocs/op` |
| `engine` / `BenchmarkPipelineRunFrame_Clean` | `19.32 ns/op` | `0 B/op` | `0 allocs/op` |
| `engine` / `BenchmarkPipelineSync_DiffChild` | `11.69 µs/op` | `856 B/op` | `10 allocs/op` |
| `engine` / `BenchmarkPipelineStyle_SingleDirtyNode` (200 nodes) | `466.8 ns/op` | `16 B/op` | `1 allocs/op` |
| `engine` / `BenchmarkDocumentLayout_NodeAtPoint` (40 lines) | `460.3 ns/op` | `0 B/op` | `0 allocs/op` |
| `engine` / `BenchmarkHitTest_FullScreenTree` (80×24) | `1,432 ns/op` | `0 B/op` | `0 allocs/op` |
| `engine` / `BenchmarkScheduler_Microtasks` (16 tasks) | `136.1 ns/op` | `0 B/op` | `0 allocs/op` |

### GFX Painter & GPU Drivers (`internal/gfx/paint`, `internal/gpu/*`)

| Benchmark | Time | Memory | Allocs |
| :--- | ---: | ---: | ---: |
| `paint` / `BenchmarkPainter_VisibleCards` (16 cards + text) | `506.0 ns/op` | `0 B/op` | `0 allocs/op` |
| `paint` / `BenchmarkPainter_ClippedCards` (16 clipped cards) | `871.7 ns/op` | `0 B/op` | `0 allocs/op` |
| `paint` / `BenchmarkPainter_OffscreenCulled` (64 offscreen cards) | `1,230 ns/op` | `0 B/op` | `0 allocs/op` |
| `gpu/metal` / `BenchmarkBatcher` | `104.6 ns/op` | `0 B/op` | `0 allocs/op` |
| `gpu/metal` / `BenchmarkOffscreenRender` (host Metal GPU) | `178.9 µs/op` | `144 B/op` | `5 allocs/op` |
| `gpu/webgl` / `BenchmarkBatcher` (`js/wasm`) | `294.9 ns/op` | `0 B/op` | `0 allocs/op` |
| `gpu/webgl` / `BenchmarkDriverRender` (`js/wasm`, CSP-safe `syscall/js`) | `20.2 µs/op` | `136 B/op` | `17 allocs/op` |
| `gpu/webgl` / `BenchmarkDriverUploadAtlas` (`js/wasm`) | `1.30 µs/op` | `8 B/op` | `1 allocs/op` |

### Native OS Glyph Rasterizers (`internal/gfx/text`)

All desktop platforms rasterize glyphs with `CGO_ENABLED=0` and are cached per `(font, glyph, ppem, subpixel)` in the GPU atlas:

| Platform / Backend | Native Rasterizer | Pure-Go Fallback |
| :--- | :--- | :--- |
| **macOS `arm64`** (`CoreText` via `purego.SyscallN`) | `1,532 ns/op` · `608 B/op` · `3 allocs` | `1,666 ns/op` · `5,368 B/op` · `9 allocs` |
| **Windows 11 `arm64`** (`DirectWrite` via `syscall` COM) | `1,680 ns/op` · `640 B/op` · `9 allocs` | `2,409 ns/op` · `5,368 B/op` · `9 allocs` |
| **Linux `arm64`** (`libfreetype.so.6` via `purego.SyscallN`) | `1,996 ns/op` · `408 B/op` · `2 allocs` | `2,187 ns/op` · `5,368 B/op` · `9 allocs` |
| **COLRv1 Color Emoji** (pure-Go vector gradients) | `20.1 µs/op` · `10.3 KB/op` · `17 allocs` | *(cached once per emoji in `FormatRGBA8`)* |
| **Cached Text Shaping** (`BenchmarkCachedShaping`) | `132.8 ns/op` · `0 B/op` · `0 allocs` | — |
| **Uncached Short String** (`BenchmarkUniqueShortShaping`) | `4.26 µs/op` · `6,348 B/op` · `32 allocs` | — |
| **Uncached, Primary Font** (`BenchmarkShapePrimaryFastPath`) | `5.60 µs/op` · `8,064 B/op` · `17 allocs` | — |
| **Uncached, Font Fallback** (`BenchmarkShapeWithFallback`) | `6.05 µs/op` · `7,424 B/op` · `56 allocs` | — |

---

## 4. Why Kite Stays Fast

- **Separated layout caches:** Intrinsic measurements are stored separately from final fragments, so measuring or shifting sibling rows never invalidates unchanged subtrees.
- **Double-buffered clip cache & offscreen culling:** `Painter` skips quads, shadows, and text runs outside the active clip rect without allocating per-box cleanup closures (`p.cleanups` stack).
- **Paint-only declarative animations:** `style.Animation` and `style.Transform` interpolate during paint without dirtying style or layout, and automatically stop scheduling frames when scrolled offscreen.
- **Zero-alloc batching, overlay checks, & frame loops:** GPU batchers (Metal, Vulkan, Direct3D 11, WebGL2), `FrameLoop`, `Scheduler` queues, indexed overlay checks (`NumOverlays` / `OverlayAt`, avoiding iterator closure escapes), and `Painter` reuse backing buffers across frames.
- **Shared styles:** Elements that look the same share one resolved style instead of each keeping a copy.
- **Fragments allocated with their links:** Boxes with one or two children, and lines holding a single text run, allocate the fragment and its child links in one block. Fragments stay immutable, and the pooled builders are never shared with them.
- **Reused shaping buffers:** The GFX shaper keeps one line wrapper and its scratch buffers under its lock, sizes its output slices up front, and stores each paragraph's bytes once, with clusters slicing into them.
- **Direct `CGO_ENABLED=0` OS bindings:** Hot-path FFI calls (`CoreText`, `FreeType`, `Vulkan`, `Metal`, `DirectWrite`) invoke symbols via `purego.SyscallN` / `syscall.SyscallN` rather than reflection-boxed wrappers.

---

## 5. Reproduce the Measurements

### Native Desktop Harness (macOS)

```sh
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-gfx-bench ./examples/bench/kite-gfx
CGO_ENABLED=0 go build -o /tmp/kite-harness ./examples/bench/harness
caffeinate -d -i /tmp/kite-harness -bin /tmp/kite-gfx-bench -scenario all -runs 3 -out results.json -html report.html
```

### Headless Engine Benchmarks

```sh
go test -p 1 -timeout 5m ./term ./gfx -run '^$' -bench '^BenchmarkEngine_RealisticApp$' -benchmem -benchtime=500x -count=3
go test -p 1 -timeout 3m ./term ./gfx -run '^$' -bench '^BenchmarkEngine_TitleEditScaling$' -benchmem -benchtime=20x
go test -timeout 2m ./gfx -run '^$' -bench '^BenchmarkEngine_RepaintScaling$' -benchmem -benchtime=100x -count=3
```

### Subsystem & Cross-Platform Benchmarks

```sh
# Core engine, painter, text rasterizer, and Metal
go test -timeout 2m -run '^$' -bench . -benchmem ./internal/engine/... ./internal/gfx/paint ./internal/gfx/text ./internal/gpu/metal

# WebGL2 under Node.js (GOOS=js GOARCH=wasm)
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" -timeout 60s -run '^$' -bench . -benchmem ./internal/gpu/webgl
```

On Windows PowerShell, quote `-run` and `-bench` flags:

```powershell
go test -timeout 60s '-run=^$' '-bench=BenchmarkRasterizeGlyph' -benchmem .\internal\gfx\text
```

## Linting Go code and benchmarks

Both passes read `.golangci.yml`. Its enabled list applies repo-wide;
`lint-new` overrides only that list with `--enable-only`.

Run `scripts/check.sh lint lint-new` to check Darwin, Linux, Windows, JS/WASM
and the website module. Append a target to either step, for example
`scripts/check.sh lint-new linux`, to check one OS and the website.

- `lint` runs `govet`, `staticcheck`, `modernize`, `ineffassign`, `unused`,
  `usestdlibvars` (including HTTP methods and status codes), `whitespace`
  (block edges) and `nestif` (conditional complexity of 6 or more).
- `lint-new` checks changed lines against the merge base with `origin/main`.
  Set `KITE_LINT_BASE` to another local ref when comparing branches. `lll`
  limits lines to 100 columns with four-column tabs, `nlreturn` checks spacing
  before returns and branches, and `gocognit` reports scores above 25 on
  changed function declarations. Generated output is skipped, not templates.

For a single package, replace `./pkg/...` with its path:

```sh
golangci-lint run ./pkg/...
GOOS=linux GOARCH=amd64 golangci-lint run ./pkg/...
GOOS=js GOARCH=wasm golangci-lint run ./pkg/...
golangci-lint run --enable-only lll,gocognit,nlreturn \
  --new-from-merge-base "${KITE_LINT_BASE:-origin/main}" ./pkg/...
```
