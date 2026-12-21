// Package render provides the core engine for maintaining the render tree.
// It bridges the logical DOM tree with the Layout and Style engines via
// render objects that track dirty state and computed styles.
//
// Render objects do not own sparse style state (author styles or element
// defaults); they act as stateless proxies that query their underlying logical
// DOM node dynamically.
//
// # RenderView and layers
//
// The RenderView is the root of the render tree and represents the viewport.
// Layers lists every paint layer from the bottom: the first layer is always
// the view itself (the main document flow) and the rest are the roots of the
// CSS top layer, painted on top of it. LayoutPhase lays out the main tree and
// all top-layer roots in a single pass.
package render
