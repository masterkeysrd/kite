// Package dom implements Kite's public DOM interfaces. It manages the logical
// tree, document adoption, connection callbacks, and element identity. Public
// traversal excludes the private subtrees used to implement built-in controls.
// [Identity] is fixed at creation. Tree links retain that value. [Outer]
// resolves a closed subtree's visible host without changing those links.
// [Dispatch] walks the event path, reading private registrations from
// [Target] and updating [BaseEvent]. [BindHost] installs one immutable
// [Runtime] before publication. [LoopFor] reads its scheduling link without
// entering the DOM. Dispatch borrows [DispatchState] from the loop or uses
// detached buffers. The document stores selection ranges; the host handles
// pointer selection and clipboard I/O. [BindHost] gives the focus manager
// private callbacks to write and read stored focus. Focus and scope requests go to
// the host through [Runtime].
package dom
