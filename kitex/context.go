package kitex

import "reflect"

// Context is a typed context identity created via CreateContext.
type Context[T any] struct {
	safelyComparable bool
	defaultValue     T
}

// contextEntry belongs to a provider occurrence. Separate hook keys keep two
// reads by one component independent when either switches to another context.
type contextEntry[T any] struct {
	ctx         *Context[T]
	value       T
	subscribers map[*contextHookState[T]]*componentRef
}

type contextHookState[T any] struct {
	entry     *contextEntry[T]
	lastValue T
}

var _ hookCleaner = (*contextHookState[int])(nil)

func (c *contextHookState[T]) getValue() any { return c.lastValue }

func (c *contextHookState[T]) cleanHook() {
	if c.entry != nil {
		delete(c.entry.subscribers, c)
		c.entry = nil
	}
}

// CreateContext creates a Context[T] identity with a default value.
func CreateContext[T any](defaultValue T) *Context[T] {
	return &Context[T]{
		safelyComparable: isSafelyComparable(reflect.TypeFor[T]()),
		defaultValue:     defaultValue,
	}
}

func contextValuesEqual[T any](a, b T, safelyComparable bool) bool {
	if safelyComparable {
		return any(a) == any(b)
	}
	return equalReflectValues(reflect.ValueOf(a), reflect.ValueOf(b), 10, true)
}

// nearest checks identity as well as type because contexts can share a value type.
func (c *Context[T]) nearest(reader *instance) *contextEntry[T] {
	for p := reader.parent; p != nil; p = p.parent {
		if entry, ok := p.entry.(*contextEntry[T]); ok && entry.ctx == c {
			return entry
		}
	}
	return nil
}

// UseContext reads the nearest matching provider or the context default.
func UseContext[T any](ctx *Context[T]) T {
	comp := currentComponent
	if comp == nil {
		panic("UseContext must be called inside a functional component render phase")
	}
	idx := comp.incrementHookIndex()
	value, exists := comp.getHookState(idx)
	if !exists {
		value = new(contextHookState[T])
		comp.setHookState(idx, value)
	}
	hook := value.(*contextHookState[T])
	entry := ctx.nearest(comp.mount)
	if hook.entry != entry {
		hook.cleanHook()
		hook.entry = entry
		if entry != nil {
			entry.subscribers[hook] = comp.getRef()
		}
	}
	if entry == nil {
		hook.lastValue = ctx.defaultValue
	} else {
		hook.lastValue = entry.value
	}
	return hook.lastValue
}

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
	// provide installs or updates the instance's scoped value on the host loop.
	provide(*instance, Node)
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
func (p *ProviderNode[T]) Key() string { return "" }

func (p *ProviderNode[T]) isProvider() bool { return true }

func (p *ProviderNode[T]) containsProvider() bool { return true }

func (p *ProviderNode[T]) complexity() int {
	s, _, _ := buildElementInfo(p.children)
	return s
}

func (p *ProviderNode[T]) sameType(old Node) bool {
	prev, ok := old.(*ProviderNode[T])
	return ok && p.ctx == prev.ctx
}

func (p *ProviderNode[T]) newEntry() *contextEntry[T] {
	return &contextEntry[T]{
		ctx:         p.ctx,
		value:       p.value,
		subscribers: make(map[*contextHookState[T]]*componentRef),
	}
}

func (p *ProviderNode[T]) provide(i *instance, old Node) {
	if old == nil {
		i.entry = p.newEntry()
		return
	}
	i.entry.(*contextEntry[T]).update(old.(*ProviderNode[T]), p)
}

func (e *contextEntry[T]) update(old, p *ProviderNode[T]) {
	if contextValuesEqual(old.value, p.value, p.ctx.safelyComparable) {
		return
	}
	e.value = p.value
	for sub, ref := range e.subscribers {
		if !contextValuesEqual(sub.lastValue, p.value, p.ctx.safelyComparable) {
			ref.notifyChange()
		}
	}
}
