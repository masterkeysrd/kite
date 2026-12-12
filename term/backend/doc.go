// Package backend defines Kite's interface to a terminal or other output
// device. A [Backend] delivers raw input events and supplies a [Surface]
// for drawing each frame. Creation selects full-screen or inline mode.
// BeginFrame and BeginInlineFrame never panic and always lend a blank surface
// until EndFrame. Full-screen backends ignore inline sizes. In inline mode,
// BeginFrame uses the last inline size or, initially, the terminal size.
// [Buffer] implements [Surface] with shared, absolute-coordinate clips.
// Painters can fill rectangles or read and replace clipped row spans.
package backend
