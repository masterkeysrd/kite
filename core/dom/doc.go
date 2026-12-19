// Package dom defines Kite's logical tree and its [Host] event boundary.
// [EventTarget] registers [Listener] callbacks and dispatches an [Event]
// synchronously through capture, target and bubble on the owning loop.
// Obtain a document from a host or create a standalone tree with
// term.NewDocument or gfx.NewDocument. Use document operations during setup
// or on the owning loop. Keep an unhosted tree on one goroutine. Read the
// tree during rendering, but make changes only outside rendering.
// Parents, queries and event targets use the element you created, even
// after detachment or adoption. Use the port's element.Custom to define one.
// A [Document] owns [Element] and [TextNode] nodes and tracks selection and
// overlays. Tree traversal visits application children, not the private nodes
// that implement built-in controls. [Lifecycle] provides callbacks for nodes
// entering or leaving a connected tree. A host binds its document once and
// owns scheduling, dispatch and layout. [LayoutOf] looks up host geometry.
// [RoleOf] and [AccessibleName] describe public elements for accessibility
// and testing.
package dom
