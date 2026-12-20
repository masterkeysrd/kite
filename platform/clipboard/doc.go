// Package clipboard provides the native system clipboard for local Kite
// applications that need MIME formats beyond plain text. [SystemProvider] is a
// raw core clipboard Provider: it lists formats, reads and writes payloads,
// clears, and reports a change count. It has no promises, events or W3C
// rules; the host wraps it with the core clipboard package. Install it on
// the terminal port through term.WithClipboard(clipboard.New()).
//
// [SystemProvider.Write] replaces the item in one operation. Windows, macOS
// and browsers store several representations together, and so does Linux
// when an X server is reachable: an in-process X11 selection owner serves
// every target. Without one, Linux clipboard tools store a single format,
// preferring text/plain. "web " custom formats travel through the Appendix A
// format map of each OS (up to 100 per item); well-known MIME types are
// text/plain, text/html, image/png, text/uri-list and image/svg+xml, and
// other MIME types are unsupported.
//
// The terminal and GFX hosts wrap the provider in a W3C clipboard whose
// Read returns lazy items that fetch a payload only on GetType, and whose
// Write replaces the clipboard with any number of items at once. Both hosts
// snapshot the formats before a paste event, so ClipboardData lists
// text/plain, text/html and text/uri-list as strings and image/png as a file.
// Raw terminal input keeps its own text. Copy and cut replace the clipboard
// once after dispatch: with the data the listener set when it prevented the
// event, otherwise with the document selection as text/plain plus a
// text/html form when the selection carries bold, italic, underline,
// strikethrough or block formatting.
package clipboard
