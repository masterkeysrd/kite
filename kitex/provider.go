package kitex

import "reflect"

// ProviderNode declares a context value for its children.
type ProviderNode[T any] struct {
	ctx      *Context[T]
	value    T
	children []Node
}

var _ Node = (*ProviderNode[int])(nil)
var _ providerDescriptor = (*ProviderNode[int])(nil)

type providerDescriptor interface {
	nodeInternal
	enter(*instance, Node)
	leave()
}

// Provider declares a scoped value for c.
func (c *Context[T]) Provider(value T, children ...Node) *ProviderNode[T] {
	return &ProviderNode[T]{ctx: c, value: value, children: children}
}

// TagName identifies the provider value type.
func (p *ProviderNode[T]) TagName() string { return "provider-" + reflect.TypeFor[T]().String() }

// Props returns the declared value.
func (p *ProviderNode[T]) Props() any { return p.value }

// Children returns the declared subtree.
func (p *ProviderNode[T]) Children() []Node { return p.children }

// Key is empty for providers.
func (p *ProviderNode[T]) Key() string            { return "" }
func (p *ProviderNode[T]) isProvider() bool       { return true }
func (p *ProviderNode[T]) containsProvider() bool { return true }
func (p *ProviderNode[T]) complexity() int        { s, _, _ := buildElementInfo(p.children); return s }
func (p *ProviderNode[T]) sameType(old Node) bool {
	prev, ok := old.(*ProviderNode[T])
	return ok && p.ctx == prev.ctx
}
func (p *ProviderNode[T]) newEntry() *contextEntry[T] {
	return &contextEntry[T]{
		value:       p.value,
		subscribers: make(map[*componentRef]*contextSubscription[T]),
	}
}
func (p *ProviderNode[T]) enter(i *instance, old Node) {
	if old == nil {
		i.entry = p.newEntry()
	}
	e := i.entry.(*contextEntry[T])
	if old != nil {
		e.update(old.(*ProviderNode[T]), p)
	}
	p.ctx.push(e)
}
func (p *ProviderNode[T]) leave() { p.ctx.pop() }
func (e *contextEntry[T]) update(old, p *ProviderNode[T]) {
	if contextValuesEqual(old.value, p.value, p.ctx.safelyComparable) {
		return
	}
	e.value = p.value
	for ref, sub := range e.subscribers {
		if !contextValuesEqual(sub.lastValue, p.value, p.ctx.safelyComparable) {
			ref.notifyChange()
		}
	}
}
