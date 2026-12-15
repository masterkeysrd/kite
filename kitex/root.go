package kitex

import (
	"sync"
	"sync/atomic"
)

// Root manages a Kitex tree in a single DOM container. It must not be copied.
type Root struct {
	// Host binding and lifetime.
	host              Host
	container         HostNode
	closeWithTerminal bool

	// Effects queued by commits on the host loop.
	effectsMu              sync.Mutex
	effectsScheduled       bool
	effects, layoutEffects []*effectHookState

	// Committed tree, protected by renderMutex.
	tree     *instance
	cleanups []func()

	// flushMu is separate from renderMutex so callbacks on worker goroutines
	// can queue dirty components while the current batch is rendering.
	flushMu       sync.Mutex
	flushTask     func()
	flushingDepth int
	scheduled     bool
	pending       bool
	next          Node
	dirty         []dirtyWork
	buffer        []dirtyWork
	unmounted     atomic.Bool
}

// Render schedules reconciliation from any goroutine. The host builds the tree
// on its loop using the latest node supplied before the flush. A nil node clears
// the tree without closing the root. Nil and unmounted roots ignore renders.
func (r *Root) Render(node Node) {
	if r == nil || r.host == nil || r.container == nil {
		return
	}
	r.flushMu.Lock()
	if r.unmounted.Load() {
		r.flushMu.Unlock()
		return
	}
	r.next, r.pending = node, true
	r.scheduleAndUnlock()
}

// Unmount permanently closes the root and synchronously cleans up its tree
// without removing the container. Repeated calls are no-ops.
func (r *Root) Unmount() {
	if r == nil || r.unmounted.Swap(true) {
		return
	}
	r.flushMu.Lock()
	r.next, r.pending = nil, false
	r.flushMu.Unlock()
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
	r := &Root{host: host, container: container}
	if container != nil {
		r.flushTask = r.flush
	}
	return r
}

func CreateRoot(host Host, container HostNode) *Root { return CreateHostRoot(host, container) }
