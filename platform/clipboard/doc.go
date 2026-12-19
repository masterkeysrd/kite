// Package clipboard provides a native clipboard for local Kite applications
// that need MIME formats beyond plain text. Install the provider through
// term.WithClipboard(clipboard.New()). [SystemClipboard.Write] replaces the
// item in one operation and returns the MIME types kept in lexical order.
// Windows, macOS and browsers can store several representations together.
// Linux clipboard tools store one, preferring text/plain.
package clipboard
