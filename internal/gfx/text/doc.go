// Package text shapes, measures and rasterizes GFX text.
//
// System fonts are read from their files on demand. Variable faces that have
// an HVAR table are parsed without their per-glyph variation deltas (gvar),
// which shaping never needs; the pure-Go rasterizer loads the complete face
// the first time it draws one.
package text
