// Command harness measures a prebuilt benchmark process on macOS or Linux.
// With -port term it runs the app on a pseudo-terminal of fixed size,
// drains everything the app writes, and reports bytes, writes and escape
// sequence counts per frame; -port gfx (the default) measures a GFX window.
// It samples CPU (100% per core), resident size and physical footprint in a
// sustained window after READY and warmup; only the wait4 RSS peak is lifetime.
// Frame rate uses the full window, and nearest-rank p99 uses only frame gaps
// wholly inside it. Startup measures launch to receipt of READY, not refresh.
// With -html it also writes a self-contained HTML report, and -view renders
// existing results or frame JSON to HTML without measuring.
package main
