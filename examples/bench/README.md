# Native Kite benchmarks

This harness measures Kite with its own English-language telemetry scenes. `kite/` draws the workloads, `frames/` records frame submissions, `harness/` samples the app from a separate process on macOS and renders HTML reports, and `hello/` is the minimal executable for size measurements. All four packages are written in Go.

## Run

From the repository root on a Mac with a logged-in graphical session:

```sh
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-bench ./examples/bench/kite
CGO_ENABLED=0 go build -o /tmp/kite-harness ./examples/bench/harness
caffeinate -d -i /tmp/kite-harness -bin /tmp/kite-bench -scenario all -runs 3 -out results.json
```

For a quick smoke test, use `-runs 1 -warmup 250ms -duration 1s`. Use `-scenario scroll` to isolate list scrolling or `-scenario startup -runs 15` for a startup median. The target is built before timing. Keep its window visible, keep the pointer away, hold the display refresh rate and scale constant, and record hardware, OS, Go version and power settings alongside the JSON.

| Scenario | What the app does |
| --- | --- |
| `startup` | Show a compact Kite telemetry panel in the upper-left of an 800×700-point window. Exit after the first successful frame submission. |
| `idle` | Mount the sensor list and wait for input without requesting animation frames. |
| `scroll` | Move through 10,000 sensor entries at 3,000 points/s with `-autoscroll`. Each 48-point row pairs a sensor label with a reading. |
| `animate` | Update 100 staggered level meters. Measure style updates and rendering as the bars change height at different times. |
| `resize` | Resize the sensor list manually: run `/tmp/kite-bench -scenario resize -duration 15s -out resize-frames.json` and drag the window edge. |

Use the same harness revision for before-and-after comparisons. The scene layout, strings, and drawing work are specific to Kite; results are not directly comparable to the previous scenes or another library's harness. The list is fully mounted rather than virtualized, and frame submission is not artificially capped at 60 Hz.

## What is measured

- **Startup (`ready_ms`)**: elapsed time in the parent from spawning the binary to receiving `READY` on stdout. The app signals only after a successful engine frame. This is a submission marker, not proof the display has scanned out that frame.
- **CPU (`cpu_pct`)**: change in the child’s user + system CPU time divided by wall time during the measurement interval. **100% is one CPU core.** This excludes the runner and WindowServer.
- **Memory**: `sampled_peak_rss_bytes` and `sampled_peak_footprint_bytes` are maxima sampled in the measurement window at approximately 100 ms intervals. Brief peaks can be missed. `lifetime_peak_rss_bytes` is the OS high-water RSS for the entire child lifetime, including startup. None of these is the Go heap size.
- **Frames**: `frames` and `fps` count submission timestamps inside the measurement window. `p99_ms` is the nearest-rank 99th percentile of adjacent intervals within that window; it is `null` with fewer than two frames. The harness does not measure GPU utilization, display refreshes, or power.
- **Results**: JSON contains individual runs, medians, raw frame timestamps, and the measured time window. Sustained scenarios discard two seconds after readiness by default, then sample ten seconds (`idle`: sixty seconds). For a meaningful run, verify continuous scenarios actually drew frames and idle did not continually redraw.

## Visualize

```sh
caffeinate -d -i /tmp/kite-harness -bin /tmp/kite-bench -scenario all -runs 3 -out results.json -html report.html
/tmp/kite-bench -scenario animate -duration 10s -out animate.json
/tmp/kite-harness -view animate.json -html animate.html
```

Pass `-html report.html` to write a self-contained HTML report alongside the JSON: a summary table, a cross-scenario comparison of fps, p99, CPU and footprint, and per-run charts. Each run shows a frame-interval timeline with p50/p99 guides (gaps above the axis maximum are drawn in red and counted rather than squashing the rest) and a log-bucketed histogram of the same intervals. The file has no scripts or external assets and opens directly in a browser. `-view FILE -html OUT` renders an existing harness results JSON or a standalone frame timestamp array (written by the app's `-out`) without measuring anything, so reports can be produced from saved artifacts on any machine.

## Standalone app and size

```sh
/tmp/kite-bench -scenario scroll -autoscroll -duration 10s -out frames.json
/tmp/kite-bench -scenario animate -duration 10s -out animate.json
CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/kite-hello ./examples/bench/hello
wc -c /tmp/kite-hello
```

The app prints `READY` once and writes a JSON array of Unix-nanosecond frame timestamps on completion (`startup` exits immediately and does not write the array). Without `-autoscroll`, `scroll` accepts manual wheel input. `-duration` starts at first readiness so scene setup does not shorten the measurement window. Optional `BENCH_PROFILE=prefix` writes `prefix.cpu` and `prefix.heap` (an allocation profile); leave profiling disabled for comparisons. Use `hello`, not the instrumented benchmark executable, for binary-size reporting.
