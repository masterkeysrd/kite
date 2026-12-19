// Package dom defines Kite's logical tree and its [Host] event boundary.
// [EventTarget] registers [Listener] callbacks and dispatches an [Event]
// synchronously through capture, target and bubble on the owning loop.
// A [Document] owns [Element] and [TextNode] nodes and tracks selection and
// overlays. Tree traversal visits application children, not the private nodes
// that implement built-in controls. [Lifecycle] provides callbacks for nodes
// entering or leaving a connected tree. A host binds its document once and
// owns scheduling, dispatch and layout. [LayoutOf] looks up host geometry.
// [RoleOf] and [AccessibleName] describe public elements for accessibility
// and testing.
package dom
