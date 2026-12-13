// Package dom implements Kite's public DOM interfaces. It manages the logical
// tree, document adoption, connection callbacks, and element identity. Public
// traversal excludes the private subtrees used to implement built-in controls.
// The document owns its dispatcher, invokes listeners through the current
// callback scope and queues scroll notifications on the document loop.
package dom
