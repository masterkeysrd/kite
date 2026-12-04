package kitex

import (
	"sync"
	"sync/atomic"
)

// Root manages a Kitex tree in a single DOM container. It must not be copied.
type Root struct {
	closeWithTerminal      bool
	effectsMu              sync.Mutex
	effectsScheduled       bool
	effects, layoutEffects []*effectHookState
	host                   Host
	container              HostNode
	tree                   Node

	// flushMu is separate from renderMutex so callbacks on worker goroutines
	// can queue dirty components while the current batch is rendering.
	flushMu       sync.Mutex
	flushingDepth int
	scheduled     bool
	dirty         []dirtyWork
	buffer        []dirtyWork
	unmounted     atomic.Bool
}

// Render reconciles node into the container. A nil node clears the tree without
// closing the root. Render does nothing on a nil or unmounted root.
func (r *Root) Render(node Node) {
	if r == nil || r.unmounted.Load() {
		return
	}

	r.renderTree(node)
}

// Unmount permanently closes the root and synchronously cleans up its tree
// without removing the container. Repeated calls are no-ops.
func (r *Root) Unmount() {
	if r == nil || r.unmounted.Swap(true) {
		return
	}

	r.clearTree()
}

// Container returns the underlying DOM container, or nil for a nil root.
func (r *Root) Container() HostNode {
	if r == nil {
		return nil
	}

	return r.container
}

func CreateHostRoot(host Host, container HostNode) *Root {
	return &Root{host: host, container: container}
}

func CreateRoot(host Host, container HostNode) *Root { return CreateHostRoot(host, container) }
