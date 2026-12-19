// Package dom implements Kite's public DOM interfaces. It manages the logical
// tree, document adoption, connection callbacks, and element identity. Public
// traversal excludes the private subtrees used to implement built-in controls.
// Hosts supply dispatch, listener checkpoints, scrolling and geometry through
// their loops. [BindHost] links a document to its host and the host's
// [HostLoop] once before publication. [LoopFor] reads that link without
// entering the DOM.
package dom
