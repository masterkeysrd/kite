// Package paint rasterises terminal layout fragments into the blank backend
// surface returned by BeginFrame or BeginInlineFrame. The document and overlays
// share one [Canvas].
// Uniform backgrounds use Fill. Compositing, selection and highlights process
// row spans with ReadRow and WriteRow, using one reusable row of scratch space.
//
// # Per-fragment clipping
//
// Each fragment paints its background and border within the parent clip.
// Non-visible overflow clips descendants to the content box on that axis.
// Nested clips intersect in absolute cell coordinates. Only scroll containers
// translate descendants, with offsets clamped to the content extent on read.
//
// # Border resolution
//
// [PaintEngine.ResolveBorders] runs once on the root canvas after the document
// and overlays. It joins neighboring borders using the canvas's border records
// without reading the surface. Selection and highlights follow resolution.
package paint
