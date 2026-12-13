// Package paint rasterises terminal layout fragments into the blank backend
// surface returned by BeginFrame or BeginInlineFrame. The document and overlays
// share one [Canvas]. The terminal host requests another frame when the
// painter reports active animation.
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
//
// A border glyph occupies a whole cell. With background-clip: border-box
// (the default), the box fills that cell, including both sides of the line.
// Padding-box preserves the underlying background in border cells; content-box
// also preserves it in padding cells. In collapsed tables each cell selects its
// own clip, and only the owner of a shared edge may fill its border cells.
package paint
