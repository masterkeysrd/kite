// Package clipboard provides a native clipboard for local Kite applications
// that need MIME formats beyond plain text. Install the provider through
// engine.Options{Clipboard: clipboard.New()}. Available formats depend on
// the host operating system and its clipboard utilities.
package clipboard
