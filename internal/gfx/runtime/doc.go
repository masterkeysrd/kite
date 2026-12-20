// Package runtime connects a GFX window, panel or popup to its document loop.
// Window translates backend input and window facts for the shared synthesizer,
// supplies the pixel pipeline and publishes frame state. A private binding
// connects the document to its public handle and the window loop's dispatch
// state. The window manages keyboard and pointer focus, scopes and fallback,
// and supplies live media preferences to style resolution.
package runtime
