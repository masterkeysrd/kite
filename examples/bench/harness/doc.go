// Command harness measures a prebuilt desktop benchmark process on macOS.
// It samples CPU (100% per core), resident size and physical footprint in a
// sustained window after READY and warmup; only the wait4 RSS peak is lifetime.
// Frame rate uses the full window, and nearest-rank p99 uses only frame gaps
// wholly inside it. Startup measures launch to receipt of READY, not refresh.
// With -html it also writes a self-contained HTML report, and -view renders
// existing results or frame JSON to HTML without measuring.
package main
