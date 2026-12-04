# Station overview

## Profile Go memory in the native dashboard

From the repository root, run `go run ./examples/desktop/dashboard -pprof-port 6060` and leave the window open. The example serves only heap and allocation profiles on loopback; no listener is started by default.

In another terminal:

```sh
go tool pprof -top -inuse_space 'http://127.0.0.1:6060/debug/pprof/heap?gc=1'
go tool pprof -proto -output=scroll-allocs.pb.gz 'http://127.0.0.1:6060/debug/pprof/allocs?seconds=10'
go tool pprof -top -alloc_objects scroll-allocs.pb.gz
go tool pprof -top -alloc_space scroll-allocs.pb.gz
```

The first command shows sampled **retained Go heap bytes after GC**. Scroll during the second command's ten-second window; the last two commands rank **allocated objects** and **allocated bytes** during that interval, including allocations that were freed. For a retention comparison, save a heap snapshot before and after scrolling with `go tool pprof -proto -output=before.pb.gz 'http://127.0.0.1:6060/debug/pprof/heap?gc=1'` (change the second filename to `after.pb.gz`), then run `go tool pprof -top -inuse_space -base before.pb.gz after.pb.gz`. Use `vmmap` or Instruments for Metal, Cocoa, and total physical footprint; those figures cannot be derived from a Go heap profile.

## Chrome reference

Open `index.html` directly in Chrome; keep `dashboard.css` and `badge.png` beside it. No server, JavaScript, or external assets are needed.

1. In Chrome DevTools, set the viewport to **640 × 420 CSS pixels**, browser zoom to **100%**, and the device pixel ratio to match the desktop window (use **2** when comparing to the headless export). Reload and leave the station list at the top.
2. From the repository root, run `go run ./examples/desktop/dashboard` for the native window. Compare the content area, excluding the window frame. For a headless snapshot, run `go run ./examples/desktop/dashboard -out dashboard.svg`.
3. Compare the header, metric cards, list bounds, and scrollbar first, then the border edges and shadow falloff. The four cards all use a 1px `#c9d9df` border, 14px radius, and `0 5px 14px 0 #17344024` shadow. The badge uses a 10px radius and no shadow.

The HTML mirrors the Go widget tree, including the inline metric values. Its CSS uses the same logical dimensions and colors with no responsive breakpoint or shadow compensation. `badge.png` contains the original 168 × 168 pixels produced by `makeBadge` in `main.go`.

This is a reference for **inputs**, not a claim that the two renderers already produce identical pixels. Chrome computes its own text metrics, antialiasing, and blur. The CSS requests system UI and monospace fonts for comparison with the native app; the headless Go export uses embedded Go fonts by default. Use the same OS, actual fonts, viewport, and scale when isolating rendering differences.
