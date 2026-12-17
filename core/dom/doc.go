// Package dom defines the interfaces for Kite's logical document tree.
// A [Document] owns [Element] and [TextNode] nodes and tracks selection and
// overlays. Tree traversal visits application children, not the private nodes
// that implement built-in controls. [Lifecycle] provides callbacks for nodes
// entering or leaving a connected tree. [Document.Layout] exposes the engine's
// geometry queries without storing layout data on nodes. [RoleOf] and
// [AccessibleName] describe public elements for accessibility and testing.
package dom
