// Package text shapes, measures and rasterizes GFX text.
//
// System fonts are read from their files on demand and parsed only as far as
// shaping needs. Faces that have GPOS lookups (and, if variable, HVAR) are
// parsed without their outline tables (glyf, loca, CFF, CFF2), and variable
// faces with an HVAR table also without their per-glyph variation deltas
// (gvar); the pure-Go rasterizer loads the complete face the first time it
// draws one, and native rasterizers open the file themselves.
//
// Fallback font files are scanned lazily as well: when a rune is missing from
// the primary font, only the cmap of each face of the next fallback file is
// parsed, and only the first face that has the rune is loaded completely. The
// other faces of a collection stay pending for later runes.
package text
