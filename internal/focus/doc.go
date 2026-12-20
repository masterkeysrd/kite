// Package focus manages focus on the owning document's event loop.
//
// The host's Manager receives private callbacks to read and write the
// document's focused element. It owns the acquisition reason, scope stack
// and removal fallback. IsFocusVisible
// reports keyboard focus. The runtime supplies the rendered check.
// Focus events use the document's current dispatch state.
// Tab navigation is DOM-order within the active scope. The spatial sub-package
// provides directional (arrow-key) navigation.
package focus
