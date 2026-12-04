// Package dom defines the interfaces for Kite's logical document tree.
// A [Document] owns [Element] and [TextNode] nodes and tracks selection and
// overlays. Tree traversal visits application children, not the private nodes
// that implement built-in controls. [Lifecycle] provides callbacks for nodes
// entering or leaving a connected tree.
package dom
