// Package cursor translates between text offsets and terminal cells. Standard
// widgets publish a collapsed DOM selection for the engine to position the
// hardware cursor. Custom editors and canvases can override that selection for
// one frame through terminal.FromDocument(doc).Cursor(). Without either, the cursor is hidden.
package cursor
