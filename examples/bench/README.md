# Native Kite benchmarks

This harness measures Kite with its own English-language telemetry scenes. `kite-gfx/` draws the workloads, `frames/` records frame submissions, `harness/` samples the app from a separate process on macOS and renders HTML reports, `hello/` is the minimal executable for size measurements, and `kite-term/` is the terminal-port counterpart of `kite-gfx/` (see [Terminal port](#terminal-port)). All packages are written in Go.

## Run

From the repository root on a Mac with a logged-in graphical session:

```sh
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-gfx-bench ./examples/bench/kite-gfx
CGO_ENABLED=0 go build -o /tmp/kite-harness ./examples/bench/harness
caffeinate -d -i /tmp/kite-harness -bin /tmp/kite-gfx-bench -scenario all -runs 3 -out results.json
```

For a quick smoke test, use `-runs 1 -warmup 250ms -duration 1s`. Use `-scenario scroll` to isolate list scrolling or `-scenario startup -runs 15` for a startup median. The target is built before timing. Keep its window visible, keep the pointer away, hold the display refresh rate and scale constant, and record hardware, OS, Go version and power settings alongside the JSON.

| Scenario | What the app does |
| --- | --- |
| `startup` | Show a compact Kite telemetry panel in the upper-left of an 800×700-point window. Exit after the first successful frame submission. |
| `idle` | Mount the sensor list and wait for input without requesting animation frames. |
| `scroll` | Move through 10,000 sensor entries at 3,000 points/s with `-autoscroll`. Each 48-point row pairs a sensor label with a reading. |
| `animate` | Update 100 staggered level meters. Measure style updates and rendering as the bars change height at different times. |
| `resize` | Resize the sensor list manually: run `/tmp/kite-gfx-bench -scenario resize -duration 15s -out resize-frames.json` and drag the window edge. |

Use the same harness revision for before-and-after comparisons. The scene layout, strings, and drawing work are specific to Kite; results are not directly comparable to the previous scenes or another library's harness. The list is fully mounted rather than virtualized, and frame submission is not artificially capped at 60 Hz.

## What is measured

- **Startup (`ready_ms`)**: elapsed time in the parent from spawning the binary to receiving `READY` on stdout. The app signals only after a successful engine frame. This is a submission marker, not proof the display has scanned out that frame.
- **CPU (`cpu_pct`)**: change in the child’s user + system CPU time divided by wall time during the measurement interval. **100% is one CPU core.** This excludes the runner and WindowServer.
- **Memory**: `steady_rss_bytes` and `steady_footprint_bytes` are the median of the samples in the measurement window; compare these across runs, because peaks keep transient allocations (the macOS GPU driver allocates ~170 MiB on the first frame and releases it about a second after drawing stops, yet the footprint peak never drops). `sampled_peak_rss_bytes` and `sampled_peak_footprint_bytes` are maxima sampled in the measurement window at approximately 100 ms intervals. Brief peaks can be missed. `lifetime_peak_rss_bytes` is the OS high-water RSS for the entire child lifetime, including startup. None of these is the Go heap size. `heap_live_bytes` and `heap_after_gc_bytes` are the child's Go heap object bytes read once at the end of the measurement window, before and after a forced GC (`heap_after_gc_bytes` is the retained size). The harness sets `BENCH_HEAP=1`; the app then prints `READY heap` instead of `READY` and answers `SIGUSR1` with a `HEAP live=<bytes> gc=<bytes>` line on the same READY descriptor. Apps that print plain `READY` are never signalled and report no heap metrics. Unix only; startup runs skip them.
- **Frames**: `frames` and `fps` count submission timestamps inside the measurement window. `p99_ms` is the nearest-rank 99th percentile of adjacent intervals within that window; it is `null` with fewer than two frames. The harness does not measure GPU utilization, display refreshes, or power.
- **Results**: JSON contains individual runs, medians, raw frame timestamps, and the measured time window. Sustained scenarios discard two seconds after readiness by default, then sample ten seconds (`idle`: sixty seconds). For a meaningful run, verify continuous scenarios actually drew frames and idle did not continually redraw.

## Visualize

```sh
caffeinate -d -i /tmp/kite-harness -bin /tmp/kite-gfx-bench -scenario all -runs 3 -out results.json -html report.html
/tmp/kite-gfx-bench -scenario animate -duration 10s -out animate.json
/tmp/kite-harness -view animate.json -html animate.html
```

Pass `-html report.html` to write a self-contained HTML report alongside the JSON: a summary table, a cross-scenario comparison of fps, p99, CPU and footprint, and per-run charts. Each run shows a frame-interval timeline with p50/p99 guides (gaps above the axis maximum are drawn in red and counted rather than squashing the rest) and a log-bucketed histogram of the same intervals. The file has no scripts or external assets and opens directly in a browser. `-view FILE -html OUT` renders an existing harness results JSON or a standalone frame timestamp array (written by the app's `-out`) without measuring anything, so reports can be produced from saved artifacts on any machine.

## Standalone app and size

```sh
/tmp/kite-gfx-bench -scenario scroll -autoscroll -duration 10s -out frames.json
/tmp/kite-gfx-bench -scenario animate -duration 10s -out animate.json
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-hello ./examples/bench/hello
wc -c /tmp/kite-hello
```

The app prints `READY` once and writes a JSON array of Unix-nanosecond frame timestamps on completion (`startup` exits immediately and does not write the array). Without `-autoscroll`, `scroll` accepts manual wheel input. `-duration` starts at first readiness so scene setup does not shorten the measurement window. Optional `BENCH_PROFILE=prefix` writes `prefix.cpu` and `prefix.heap` (an allocation profile); leave profiling disabled for comparisons. Use `hello`, not the instrumented benchmark executable, for binary-size reporting.

## Terminal port

`kite-term/` renders the same scenarios with `term/element` and writes to its controlling terminal; `harness/` runs it on a pseudo-terminal (`-port term`). It works on macOS and Linux with `CGO_ENABLED=0`; other systems get a clear "not supported" error. Windows ConPTY is not implemented.

```sh
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-term-bench ./examples/bench/kite-term
CGO_ENABLED=0 go build -o /tmp/kite-harness ./examples/bench/harness
/tmp/kite-harness -port term -bin /tmp/kite-term-bench -scenario all -runs 3 -out term.json -html term.html
/tmp/kite-harness -port term -bin /tmp/kite-term-bench -scenario animate -runs 1 -warmup 250ms -duration 1s
```

`-cols` and `-rows` set the terminal size (default 120×40, applied with `TIOCSWINSZ` before the app starts). The scenarios match the GFX ones, with sizes in cells: `startup` shows a compact panel, `idle` and `resize` mount the 10,000-row list, `scroll` moves through it one row per rendered frame with `-autoscroll` (so every frame changes the screen), and `animate` updates 100 meters (25×4, up to 7 cells tall). Unlike GFX, `resize` is automated for `term`: after READY the harness alternates the pseudo-terminal between the full size and three quarters of it every 500 ms, so the app receives `SIGWINCH`. `-scenario all` includes it.

The app cannot use stdout for READY or frame data because stdout is the screen. It writes `READY` to an inherited descriptor (`-ready-fd N`, default 3, which is where the harness passes the pipe) and the frame timestamp array to `-out FILE`. `-scenario`, `-duration`, `-autoscroll` and `BENCH_PROFILE` behave as in `kite-gfx/`. The GFX app is unchanged and still reports READY on stdout.

Metrics added to each run (and to the medians) when `-port term` is used, all inside the same warmup-excluded window as the frame metrics:

- **`bytes_total`, `writes_total`**: bytes the app wrote to the pseudo-terminal and the number of read chunks that delivered them. For `startup` they cover the whole run, including terminal setup and restore.
- **`bytes_per_frame_median`, `bytes_per_frame_p99`, `writes_per_frame_median`**: output is attributed to frame intervals. A chunk read between frame mark *i* and mark *i+1* belongs to frame *i*; chunks before the first frame in the window count only toward the totals. This assumes the backend writes a frame shortly after the engine reports it rendered, so a frame's bytes may be split across a mark when the renderer lags. `null` with no frames in the window.
- **`esc_cursor`, `esc_sgr`, `esc_erase`, `esc_other`, `esc_printable`**: sequence counts from `github.com/charmbracelet/x/ansi`. Cursor covers CSI `A B C D E F G H I Z a d e f s u`, backtick, `ESC 7/8`, and the C0 characters CR, LF, BS and TAB. SGR is `CSI … m`. Erase is `ED`, `EL` and `ECH`. Other is everything else (private modes, OSC, bell, insert/delete, repeat). Printable counts grapheme clusters, spaces included.
- JSON also carries a `term` object per run with the size, totals, escape counts and the per-frame byte and write timelines. The HTML report shows a bytes-per-frame timeline and an escape-count table for runs that have it; GFX reports are unchanged.

Limits: the harness is an infinitely fast terminal that drains the master as quickly as it can, not a real emulator, so it measures what the app emits, not what a terminal can render. It replies to no queries and does no parsing beyond counting, so it says nothing about time to first paint or wasted cells. `writes_*` count `read` chunks on the master, which only approximates the app's `write` calls: the kernel may merge or split them and the chunk timestamps are taken at read time. CPU and memory come from `proc_pid_rusage` on macOS and `/proc/<pid>/stat` and `/proc/<pid>/status` on Linux (clock ticks assumed to be 100 Hz; Linux footprint is `RssAnon + RssShmem`). The app may exit with a message on stderr when it is not given a terminal.
