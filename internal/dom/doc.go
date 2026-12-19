// Package dom implements Kite's public DOM interfaces. It manages the logical
// tree, document adoption, connection callbacks, and element identity. Public
// traversal excludes the private subtrees used to implement built-in controls.
// Hosts supply dispatch, listener checkpoints, scrolling and geometry through
// their loops. [BindHost] fixes the host link once before publication.
// Documents store only that link, not the loop services.
package dom
