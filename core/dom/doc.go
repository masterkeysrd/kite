// Package dom defines Kite's logical tree and its [Host] event boundary.
// [EventTarget] registers [Listener] callbacks and dispatches an [Event]
// synchronously through capture, target and bubble on the owning loop.
// [Host.NewEventTarget] creates a target without ancestors on the same loop.
// [Event.StopPropagation] finishes the current target; only
// [Event.StopImmediatePropagation] skips its remaining listeners.
// [Host.NewAbortController] creates a controller whose signal cancels listeners
// through [WithSignal]. [Host.AbortedSignal], [Host.TimeoutSignal] and
// [Host.AnySignal] create immediate, timed and combined signals. Timeout
// listeners run in a host task and can access the document directly.
// Use errors.Is with [Error] constants such as [AbortError]. Wrap them with
// fmt.Errorf and %w to add context without losing the exception name.
// Obtain a document from a host or create a standalone tree with
// term.NewDocument or gfx.NewDocument. Use document operations during setup
// or on the owning loop. Keep an unhosted tree on one goroutine. Read the
// tree during rendering, but make changes only outside rendering.
// Parents, queries and event targets use the element you created, even
// after detachment or adoption. Use the port's element.Custom to define one.
// A [DocumentFragment] groups detached children. Inserting it transfers its
// children in tree order and empties it. [ParentNode] queries search public
// descendants only; [Element.Matches] tests the element itself. Cloning copies
// public content without listeners, focus or overlay registration.
// [AbstractRange] reads boundary points from either kind of range. [Range]
// is live and edits the tree; [StaticRange] keeps its original nodes and
// offsets. [Selection] holds one live range with a fixed anchor and a
// moving focus, so [Selection.Extend] can select backward or forward and
// [Selection.Direction] reports which. [Selection.String] omits text that
// the style's user-select excludes, while [Range.String] and
// [Range.CloneContents] read the pure tree.
// A [Document] owns [Element] and [TextNode] nodes and records selection,
// overlays and the visible focused element. With no focus, ActiveElement
// returns the body. IsElementActive includes this fallback; IsElementFocused
// checks actual focus. The document asks the host to move focus and manage
// scopes. Tree traversal visits application children, not the private nodes
// that implement built-in controls. [Lifecycle] provides callbacks for nodes
// entering or leaving a connected tree. A host binds its document once and
// provides geometry and one-shot animation frames. [Host.Layout] and
// [LayoutOf] return the [Layout] geometry queries. [Document.HasFocus]
// reports host focus. Selection changes immediately; the host queues one
// selectionchange task for changes made before delivery.
// [Element.SetPointerCapture] routes the events of an active pointer to the
// element, such as a mouse with a button held. The capture is pending until
// the pointer's next event, which fires gotpointercapture first;
// [Element.ReleasePointerCapture] drops it, [Element.HasPointerCapture]
// reports a pending or active capture, and releasing the pointer ends it
// with lostpointercapture. [Element.Draggable] and [Element.SetDraggable]
// make an element a drag source for HTML drag and drop.
// [RoleOf] and [AccessibleName] describe public elements for accessibility
// and testing.
package dom
