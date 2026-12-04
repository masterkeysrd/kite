package kitex

import (
	"reflect"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
)

// ProviderNode is a virtual/passthrough context provider node.
type ProviderNode[T any] struct {
	ctx        *Context[T]
	value      T
	children   []Node
	entry      *contextEntry[T]
	pool       *sync.Pool
	refs       []HostNode
	domParent  hostParent
	vdomParent Node
}

func (p *ProviderNode[T]) setDOMParent(parent hostParent) {
	p.domParent = parent
}

func (p *ProviderNode[T]) setVDOMParent(parent Node) {
	p.vdomParent = parent
}

func (p *ProviderNode[T]) getVDOMParent() Node {
	return p.vdomParent
}

// Ensure compile-time interface compliance.
var _ Node = (*ProviderNode[int])(nil)
var _ nodeInternal = (*ProviderNode[int])(nil)
var _ providerInstance = (*ProviderNode[int])(nil)
var _ passthroughNode = (*ProviderNode[int])(nil)

// Provider constructs a ProviderNode for the given context and value.
func (c *Context[T]) Provider(value T, children ...Node) *ProviderNode[T] {
	p := c.pool.Get().(*ProviderNode[T])
	p.ctx = c
	p.value = value
	p.children = children
	p.entry = nil
	p.pool = c.pool
	p.refs = nil
	p.domParent = hostParent{}
	p.vdomParent = nil
	return p
}

// TagName returns a type-specific tag for the provider.
func (p *ProviderNode[T]) TagName() string {
	t := reflect.TypeFor[T]()
	return "provider-" + t.String()
}

// Props returns the provider's current value.
func (p *ProviderNode[T]) Props() any {
	return p.value
}

// Children returns the provider's virtual children.
func (p *ProviderNode[T]) Children() []Node {
	return p.children
}

// Key returns the provider's key (always empty).
func (p *ProviderNode[T]) Key() string {
	return ""
}

// realNodes returns the slice of DOM nodes representing the provider's children.
func (p *ProviderNode[T]) realNodes() []HostNode {
	return p.refs
}

func (p *ProviderNode[T]) setRefs(els []HostNode) {
	p.refs = els
}

func (p *ProviderNode[T]) containsProvider() bool {
	return true
}

func (p *ProviderNode[T]) isProvider() bool {
	return true
}

func (p *ProviderNode[T]) hasDirectProvider() bool {
	return false // A provider itself is not its own direct provider in this context
}

// complexity returns the pre-computed node-count of the subtree.
func (p *ProviderNode[T]) complexity() int {
	score := 1
	for _, child := range p.children {
		if child != nil {
			if n, ok := child.(nodeInternal); ok {
				score += n.complexity()
			}
		}
	}
	return score
}

// Release is a no-op as pooling is disabled.
func (p *ProviderNode[T]) Release() {}

// initEntry initializes the context entry for this provider.
func (p *ProviderNode[T]) initEntry() {
	if p.entry == nil {
		p.entry = &contextEntry[T]{
			value:       p.value,
			subscribers: make(map[*componentRef]*contextSubscription[T]),
		}
	}
}

// pushEntry pushes the entry onto the context stack.
func (p *ProviderNode[T]) pushEntry() {
	p.initEntry()
	p.ctx.push(p.entry)
}

// popEntry pops the entry from the context stack.
func (p *ProviderNode[T]) popEntry() {
	p.ctx.pop()
}

// updateFrom transfers context entry and notifies subscribers of value changes.
func (p *ProviderNode[T]) updateFrom(old providerInstance) {
	if oldProv, ok := old.(*ProviderNode[T]); ok {
		p.entry = oldProv.entry
		if !contextValuesEqual(oldProv.value, p.value, p.ctx.safelyComparable) {
			p.entry.value = p.value
			p.entry.notifySubscribers(p.value, p.ctx.safelyComparable)
		}
	}
}

// notifySubscribers notifies all subscribed consumers when the context value changes.
func (e *contextEntry[T]) notifySubscribers(newValue T, safelyComparable bool) {
	for ref, sub := range e.subscribers {
		if !contextValuesEqual(sub.lastValue, newValue, safelyComparable) {
			ref.mu.Lock()
			node := ref.node
			ref.mu.Unlock()
			if node != nil {
				node.MarkDirty()
			}
		}
	}
}

// Instantiate instantiates all children of the provider and returns them as a slice of DOM nodes.
func (p *ProviderNode[T]) Instantiate(doc dom.Document) []dom.Node {
	return domNodes(p.mountHost(standaloneParent(doc)))
}

func (p *ProviderNode[T]) mountHost(parent hostParent) []HostNode {
	p.domParent = parent
	p.initEntry()
	p.pushEntry()
	defer p.popEntry()

	var reals []HostNode
	for _, child := range p.children {
		if child != nil {
			bindChild(child, p.domParent, p)
			reals = append(reals, parent.mount(child)...)
		}
	}
	p.refs = reals
	return reals
}

// Update is called when updating a provider node.
func (p *ProviderNode[T]) Update(els []dom.Node, old Node) { p.updateHost(hostNodes(els), old) }

func (p *ProviderNode[T]) updateHost(els []HostNode, old Node) {
	p.refs = els

	var oldProv *ProviderNode[T]
	if old != nil {
		if op, ok := old.(*ProviderNode[T]); ok {
			oldProv = op
			p.domParent = oldProv.domParent
			if p.vdomParent == nil {
				p.vdomParent = oldProv.vdomParent
			}
			p.updateFrom(oldProv)
		}
	}

	p.initEntry()
	p.pushEntry()
	defer p.popEntry()

	for _, child := range p.children {
		bindChild(child, p.domParent, p)
	}
	if len(p.children) == 1 && oldProv != nil && len(oldProv.children) == 1 {
		p.children[0].(nodeInternal).updateHost(els, oldProv.children[0])
	}
}
