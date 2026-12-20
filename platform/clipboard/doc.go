// Package clipboard provides the native system clipboard for local Kite
// applications that need MIME formats beyond plain text. [SystemProvider] is a
// raw core clipboard Provider: it lists formats, reads and writes payloads,
// clears, and reports a change count. It has no promises, events or W3C
// rules; the host wraps it with the core clipboard package. Install it on
// the terminal port through term.WithClipboard(clipboard.New()).
//
// [SystemProvider.Write] replaces the item in one operation. Windows, macOS
// and browsers can store several representations together. Linux clipboard
// tools store one, preferring text/plain.
//
// Both hosts snapshot paste formats and load only missing plain text before
// dispatch. Raw input keeps its own text. Listeners inspect Formats and call
// Read for other data on demand. Copy and cut replace the
// clipboard once after dispatch, using the event item when prevented or the
// document selection as plain text otherwise.
package clipboard
