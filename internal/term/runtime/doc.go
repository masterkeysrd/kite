// Package runtime connects a terminal backend to the document loop. Terminal
// translates input, accumulates wheel deltas without changing the original
// samples, manages terminal ownership and supplies the cell pipeline.
// [ClipboardProxy] submits only text/plain to the terminal backend. Its write
// result acknowledges submission because the backend cannot report delivery.
package runtime
