// Package ui binds Kitex to the terminal runtime. Use [CreateRoot] with a
// terminal engine for a full-viewport tree, or [CreateRootIn] to render into
// an existing element. The engine unmounts its root on stop. Call Unmount
// yourself for an embedded root before removing its container.
//
// Tags take typed props and, for containers, child nodes. Use [Box].Style
// when style is the only prop. [UseTerminal] resolves terminal services for
// effects and event handlers. Draw on [Canvas] through a ref to the canvas
// element in a layout effect on the document loop.
package ui
