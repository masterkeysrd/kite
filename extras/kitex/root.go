package kitex

import (
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/style"
)

type rootConfig struct {
	containerStyle style.Style
}

// RootOption configures the container mounted by CreateRoot.
type RootOption func(*rootConfig)

// WithContainerStyle replaces the container's default full-viewport style.
func WithContainerStyle(s style.Style) RootOption {
	return func(cfg *rootConfig) {
		cfg.containerStyle = s
	}
}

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

// CreateRoot mounts a full-viewport container and unmounts its tree when eng stops.
func CreateRoot(eng *engine.Engine, opts ...RootOption) *Root {
	if eng == nil {
		panic("kitex.CreateRoot: nil engine")
	}

	cfg := rootConfig{containerStyle: style.S().Width(style.Percent(100)).Height(style.Percent(100))}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	container := element.Box().Style(cfg.containerStyle)
	eng.Mount(container)

	root := CreateRootIn(container)
	eng.OnStop(root.Unmount)

	return root
}

// CreateRootIn wraps an existing container without mounting or detaching it.
// The caller owns its lifetime. A nil container yields an inert root.
func CreateRootIn(container dom.Element) *Root {
	return CreateHostRoot(domHost{container: container}, container)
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
func (r *Root) Container() dom.Element {
	if r == nil {
		return nil
	}

	el, _ := r.container.(dom.Element)
	return el
}

func CreateHostRoot(host Host, container HostNode) *Root {
	return &Root{host: host, container: container}
}
