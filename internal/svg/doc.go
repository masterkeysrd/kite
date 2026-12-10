// Package svg writes SVG documents for Kite's diagnostics and docs: the GFX and
// terminal test dumps, the benchmark report charts and the README images.
//
// A [Writer] appends elements to one buffer. All text and attribute values are
// XML-escaped in a single place, numbers use a fixed precision and never print
// as "-0", and attributes are always written in the same order, so output is
// byte-for-byte reproducible and safe to commit.
//
// Today the package only writes SVG; parsing is planned to join it later. It is
// internal and not public API.
package svg
