// Package ui binds Kitex to the terminal runtime. [CreateRoot] renders into
// an existing element without replacing it. Use eng.Document().Body() for
// the full viewport. The engine unmounts its body root on stop. Call Unmount
// for roots on your own elements before removing their containers.
//
// Tags take typed props and, for containers, child nodes. Use [Box].Style
// when style is the only prop. [UseTerminal] resolves terminal services for
// effects and event handlers. Draw on [Canvas] through a ref to the canvas
// element in a layout effect on the document loop.
package ui
