// Package engine runs Kite applications. An [Engine] connects a document to
// a terminal backend, processes input and scheduled work, and lays out and
// paints the document and its overlays.
//
// Create an engine with [New], attach the UI with [Engine.Mount], and start
// the event loop with [Engine.Run].
package engine
