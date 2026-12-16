package kitex

import (
	"sync"
	"sync/atomic"

	kitelog "github.com/masterkeysrd/kite/core/log"
)

// componentRef is the stable, unpooled target held by asynchronous callbacks.
type componentRef struct {
	mu         sync.Mutex
	node       *componentState
	descriptor Node
	host       HostNode
}

func (r *componentRef) notifyChange() {
	r.mu.Lock()

	c, n := r.node, r.descriptor
	if c != nil {
		c.dirty.Store(true)
	}
	r.mu.Unlock()

	if c != nil {
		if OnComponentDirty != nil {
			OnComponentDirty(n)
		}
		c.owner.enqueue(c)
	}
}

// OnComponentDirty observes the descriptor of an occurrence marked dirty.
var OnComponentDirty func(Node)

// componentState owns the hook slots and memo decision of one occurrence.
type componentState struct {
	owner           *Root
	mount           *instance
	ref             componentRef
	hooks           []any
	hookIndex       int
	dirty           atomic.Bool
	complexityScore int
}

func (c *componentState) getRoot() *Root {
	return c.owner
}

func (c *componentState) getRef() *componentRef {
	return &c.ref
}

func (c *componentState) incrementHookIndex() int {
	idx := c.hookIndex
	c.hookIndex++
	return idx
}

func (c *componentState) getHookState(idx int) (any, bool) {
	if idx >= len(c.hooks) {
		return nil, false
	}
	return c.hooks[idx], true
}

func (c *componentState) setHookState(idx int, val any) {
	for idx >= len(c.hooks) {
		c.hooks = append(c.hooks, nil)
	}
	c.hooks[idx] = val
}

func (c *componentState) destroy() {
	c.ref.mu.Lock()
	c.ref.node, c.ref.descriptor, c.ref.host = nil, nil, nil
	c.ref.mu.Unlock()
	c.mount = nil

	for _, h := range c.hooks {
		if eff, ok := h.(*effectHookState); ok {
			eff.mu.Lock()
			eff.destroyed = true
			eff.pending = false
			cleanup := eff.cleanup
			eff.cleanup = nil
			eff.mu.Unlock()

			if cleanup != nil {
				c.owner.cleanups = append(c.owner.cleanups, cleanup)
			}
		}

		if cleaner, ok := h.(hookCleaner); ok {
			cleaner.cleanHook()
		}
	}

	c.hooks = nil
}

func (c *componentState) flush() {
	i := c.mount
	if i == nil || !c.dirty.Load() || i.host.closed() || !i.markPath() {
		return
	}

	err, stack := catchRender(func() { i.apply(i.node) })
	if err != nil {
		handleDirtyPanic(i, err, stack)
	}
}

func (c *componentState) render(n componentDefinition) Node {
	currentComponent = c
	defer func() { currentComponent = nil }()

	c.hookIndex = 0
	child := n.invokeRender()
	if EnableDevMode {
		file, line, _, _ := SourceOf(n)
		checkKeylessList(n.TagName(), child, file, line)
	}
	c.complexityScore = computeComplexity(child)
	return child
}

func (c *componentState) update(n componentDefinition, old Node) {
	c.ref.mu.Lock()
	c.ref.descriptor = n
	c.ref.mu.Unlock()

	// Clear before calling user code: an update raised during render must survive.
	dirty := c.dirty.Swap(false)
	if !dirty && old != nil && c.complexityScore > memoComplexityThreshold && n.equalProps(old) {
		return
	}

	child := c.render(n)
	c.mount.reconcileChildren([]Node{child})
}

// currentComponent needs no separate lock: renderMutex covers the entire
// invocation and children render only after their parent returns.
var currentComponent *componentState

func checkKeylessList(name string, node Node, file string, line int) {
	if node == nil || node.TagName() != "#fragment" || len(node.Children()) < 2 {
		return
	}

	for _, child := range node.Children() {
		if child == nil || child.Key() != "" {
			continue
		}
		if child.TagName() != "#empty" && child.TagName() != "#text" {
			kitelog.Warn("Component returned a fragment containing child nodes without explicit keys",
				"component", name, "file", file, "line", line)
			return
		}
	}
}
