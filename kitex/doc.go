// Package kitex builds declarative Kite UIs from typed components and element
// constructors. Components use hooks for state and effects; the reconciler
// applies changes to the underlying DOM tree.
//
// Use [CreateRoot] to mount a container whose tree is cleaned up on engine
// shutdown, or [CreateRootIn] to manage a subtree in an existing container.
// Call [Root.Render] to render or update the tree and [Root.Unmount] to close
// the root. [Render] and [Unmount] are also available for direct container use.
package kitex
