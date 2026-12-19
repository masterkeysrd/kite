// Package clipboard provides a native clipboard for local Kite applications
// that need MIME formats beyond plain text. Install the provider through
// term.WithClipboard(clipboard.New()). [SystemClipboard.Write] replaces the
// item in one operation and returns the MIME types kept in lexical order.
// Windows, macOS and browsers can store several representations together.
// Linux clipboard tools store one, preferring text/plain.
//
// Both hosts list paste formats and load only missing plain text before
// dispatch. Raw input keeps its own text. Listeners inspect Formats and call
// Read for other data on demand. Copy and cut replace the
// clipboard once after dispatch, using the event item when prevented or the
// document selection as plain text otherwise.
package clipboard
