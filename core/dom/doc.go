// Package dom defines Kite's logical DOM tree, W3C event and observer
// contracts, CSSOM View geometry queries, and the [Host] boundary.
//
// # Tree and Ownership
//
// Obtain a [Document] from a [Host], or create a standalone tree with
// term.NewDocument or gfx.NewDocument. Mutate a hosted document only during
// initial setup or on its owning loop; keep an unhosted tree on one goroutine.
// Reading the tree is allowed during rendering, while mutations are restricted
// to tasks outside rendering.
//
//   - Identity: parents, queries, and event targets always return the element
//     you created, even after detachment or adoption. Define custom elements by
//     embedding the port's element.Custom.
//   - Fragments and cloning: a [DocumentFragment] groups detached children and
//     empties itself when inserted. [Node.CloneNode] copies public content
//     without listeners, focus, or overlay registrations.
//   - Encapsulation: [ParentNode] queries, tree traversal, and [Element.Matches]
//     operate on public nodes only; private control subtrees are never exposed.
//   - Lifecycle: implement [Lifecycle] to react synchronously as a node enters
//     or leaves a connected tree.
//
// # Events and Abort Signals
//
// [EventTarget] registers [Listener] callbacks and dispatches each [Event]
// synchronously through capture, target, and bubble on the owning loop.
// [Event.StopPropagation] finishes the current target, whereas
// [Event.StopImmediatePropagation] also skips remaining listeners on that
// target.
//
// [Host.NewEventTarget] creates a standalone target on the host loop.
// [Host.NewAbortController], [Host.AbortedSignal], [Host.TimeoutSignal], and
// [Host.AnySignal] manage cancellation; passing a signal via [WithSignal]
// automatically removes a listener on abort. Timeout callbacks run in a host
// task and may access the document directly.
//
//	ctrl := host.NewAbortController()
//	btn.AddEventListener("click", onClick, dom.WithSignal(ctrl.Signal()))
//	ctrl.Abort(nil) // removes onClick
//
// # Observers
//
// Hosts construct realm-bound observers that run on the document loop:
//
//   - [Host.NewMutationObserver] records public childList, attribute, and
//     characterData mutations and delivers batched [MutationRecord] slices on a
//     microtask checkpoint. Private control subtrees are never reported.
//   - [Host.NewResizeObserver] delivers [ResizeObserverEntry] box measurements
//     after layout and before paint on the same frame, with a depth-based loop
//     guard against oscillating callbacks.
//   - [Host.NewIntersectionObserver] tracks visibility of target elements
//     against the viewport or a scrollable ancestor [Element] with configurable
//     margins and ratio thresholds.
//
// Observing an element's box size:
//
//	ro := host.NewResizeObserver(func(entries []dom.ResizeObserverEntry, _ dom.ResizeObserver) {
//		for _, entry := range entries {
//			_ = entry.ContentBoxSize
//		}
//	})
//	ro.Observe(panel, dom.ResizeObserverOptions{})
//
// # Geometry and CSSOM View
//
// Geometry queries follow CSSOM View and refresh pending layout on demand:
//
//   - Element boxes: [Element.GetBoundingClientRect], [Element.GetClientRects],
//     [Element.ClientTop], [Element.ClientLeft], [Element.ClientWidth],
//     [Element.ClientHeight], [Element.ScrollWidth], and [Element.ScrollHeight].
//   - Scrolling and frames: [Element.Scroll], [Element.ScrollTo],
//     [Element.ScrollBy], [Element.ScrollIntoView], [Host.ViewportSize], and
//     one-shot [Host.RequestAnimationFrame] callbacks.
//   - Ranges and hit testing: [Range.GetBoundingClientRect],
//     [Range.GetClientRects], [Document.ElementFromPoint],
//     [Document.ElementsFromPoint], and [Document.CaretPositionFromPoint].
//
// # Ranges, Selection, and Focus
//
// [AbstractRange] exposes boundary points shared by live [Range] values (which
// track and edit the tree) and immutable [StaticRange] snapshots. [Selection]
// holds at most one live range with a fixed anchor and a moving focus, so
// [Selection.Extend] can move forward or backward as reported by
// [Selection.Direction]. [Selection.String] omits text excluded by user-select,
// while [Range.String] and [Range.CloneContents] read the raw public tree.
// Selection updates apply immediately and coalesce into one selectionchange
// task.
//
// # Inert, Popovers, Dialogs, and Close Requests
//
// [Element.SetInert] removes a subtree from hit testing, focus, selection and
// the accessibility tree while programmatic events still reach it. A popover
// ([Element.SetPopover] with [PopoverAuto] or [PopoverManual]) is display:none
// until [Element.ShowPopover] puts it in the top layer, firing a cancelable
// beforetoggle and a coalesced toggle ToggleEvent; auto popovers dismiss on an
// outside click or Escape. A [Dialog] is closed until Show or ShowModal; a
// modal dialog enters the top layer, makes the rest of the document inert,
// traps focus and closes through cancel and close events with a ReturnValue.
// [Host.NewCloseWatcher] creates a [CloseWatcher] that receives Escape as a
// cancelable cancel followed by close.
//
// # Constraint Validation
//
// A [Validatable] control reports a [ValidityState] from its required,
// minlength, maxlength, pattern, type and custom-validity constraints.
// CheckValidity fires a cancelable invalid event on a failing control;
// ReportValidity also focuses the first invalid one and enables :user-invalid.
//
// [Document] tracks host focus ([Document.HasFocus]) and the active
// element. When nothing is focused, [Document.ActiveElement] falls back to
// [Document.Body]; [Document.IsElementActive] includes this fallback, while
// [Document.IsElementFocused] checks actual focus. Focus traversal and
// [FocusScope] stacks delegate to the host.
//
// # Pointer Capture, Drag and Drop, and Errors
//
// [Element.SetPointerCapture] routes an active pointer's events to the element
// starting at its next event (firing gotpointercapture first);
// [Element.ReleasePointerCapture] releases it, [Element.HasPointerCapture]
// queries pending or active capture, and pointer release ends capture with
// lostpointercapture. [Element.Draggable] and [Element.SetDraggable] mark an
// element as an HTML drag source.
//
// [RoleOf], [AriaOf], [AccessibleName] and [AccessibleDescription] expose
// public element semantics for accessibility and testing, [IsAriaHidden]
// reports whether an element or an ancestor is hidden from assistive
// technology, and [Document.AriaNotify] asks the host to announce a message.
// Match DOM exceptions with errors.Is against
// [Error] constants such as [AbortError] or [RangeError], and wrap them with
// fmt.Errorf and %w to add context without losing the exception name.
package dom
