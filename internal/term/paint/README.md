# Terminal paint

The terminal target acquires a blank `backend.Surface` from `BeginFrame()` or
`BeginInlineFrame(size)`. A `Canvas` adapts it for painting. It stores border styles and
color caches, not a second grid of cells. Its reads and writes go straight to the backend.
CSS clips intersect absolute bounds on a reusable stack of canvases. Each depth shares the
root surface; returning to the parent makes the child slot available for its next sibling.

## Painting a frame

1. `PaintEngine.PaintFragment` walks the document and then each overlay in stacking order.
   Child offsets become absolute cell coordinates. Backgrounds and borders use the parent
   clip. Overflow clips descendants to the content box on each non-visible axis. Scroll
   offsets translate children only in scroll containers and are clamped to the content extent.
2. `ResolveBorders` runs once on the root canvas after all overlays. It compares neighboring
   border records without reading the backend. Covering a border invalidates its record.
3. Selection and highlights use the same row reads and writes as blending and filters.
4. The target sets the hardware cursor and calls `EndFrame`. No cell transfer is needed.

Scrollback inserts and diagnostic dumps paint into their own `backend.Buffer` through the
same adapter. `NewFrameBuffer` provides standalone storage for paint tests and benchmarks.
