// Package dom implements Kite's public DOM interfaces. It manages the logical
// tree, document adoption, connection callbacks, and element identity. Public
// traversal excludes the private subtrees used to implement built-in controls.
// [Identity] is fixed at creation. Tree links retain that value. [Outer]
// resolves a closed subtree's visible host without changing those links.
// [Dispatcher] walks the event path, reading private registrations from
// [Target] and updating [BaseEvent]. Hosts supply listener checkpoints,
// document change notifications, scrolling and geometry through
// their loops. [BindHost] links a document to its host and the host's
// [HostLoop] once before publication. [LoopFor] reads that link without
// entering the DOM. The document stores selection ranges; the host handles
// pointer selection and clipboard I/O.
package dom
