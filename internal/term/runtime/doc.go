// Package runtime connects a terminal backend to the document loop. Terminal
// translates input, accumulates wheel deltas without changing the original
// samples, manages terminal ownership and supplies the cell pipeline.
// A private binding supplies the terminal host and loop dispatch state to
// the document. Terminal manages focus and scopes. Arrow keys move the caret
// before trying spatial navigation at a boundary. Style resolution reads the
// live terminal color scheme.
// [ClipboardProxy] submits only text/plain to the terminal backend. Its write
// result acknowledges submission because the backend cannot report delivery.
package runtime
