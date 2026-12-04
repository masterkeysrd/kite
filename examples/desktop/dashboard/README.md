# Station overview: Chrome reference

Open `index.html` directly in Chrome; keep `dashboard.css` and `badge.png` beside it. No server, JavaScript, or external assets are needed.

1. In Chrome DevTools, set the viewport to **640 × 420 CSS pixels**, browser zoom to **100%**, and the device pixel ratio to match the desktop window (use **2** when comparing to the headless export). Reload and leave the station list at the top.
2. From the repository root, run `go run ./examples/desktop/dashboard` for the native window. Compare the content area, excluding the window frame. For a headless snapshot, run `go run ./examples/desktop/dashboard -out dashboard.svg`.
3. Compare the header, metric cards, list bounds, and scrollbar first, then the border edges and shadow falloff. The four cards all use a 1px `#c9d9df` border, 14px radius, and `0 5px 14px 0 #17344024` shadow. The badge uses a 10px radius and no shadow.

The HTML mirrors the Go widget tree, including the inline metric values. Its CSS uses the same logical dimensions and colors with no responsive breakpoint or shadow compensation. `badge.png` contains the original 168 × 168 pixels produced by `makeBadge` in `main.go`.

This is a reference for **inputs**, not a claim that the two renderers already produce identical pixels. Chrome computes its own text metrics, antialiasing, and blur. The CSS requests system UI and monospace fonts for comparison with the native app; the headless Go export uses embedded Go fonts by default. Use the same OS, actual fonts, viewport, and scale when isolating rendering differences.
