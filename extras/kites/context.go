package kites

import "github.com/masterkeysrd/kite/extras/kitex"

// Context holds a scoped store of type S (such as *Store[T] or a custom struct embedding *Store[T])
// for dependency injection and parallel test isolation via Provider.
type Context[S comparable] struct {
	ctx          *kitex.Context[S]
	defaultStore S
}

// NewContext creates a store Context with defaultStore as the fallback when no Provider is mounted above the consumer.
func NewContext[S comparable](defaultStore S) *Context[S] {
	return &Context[S]{
		ctx:          kitex.CreateContext(defaultStore),
		defaultStore: defaultStore,
	}
}

// Provider mounts an isolated store instance S for the given VDOM subtree.
func (c *Context[S]) Provider(store S, children ...kitex.Node) kitex.Node {
	return c.ctx.Provider(store, children...)
}

// Store retrieves the active store S from the nearest enclosing Provider, or defaultStore if none is mounted.
// Calling Store() inside a component does not subscribe to state updates, making it ideal for action-only components.
func (c *Context[S]) Store() S {
	return kitex.UseContext(c.ctx)
}

// Default returns the default store configured at NewContext creation time.
func (c *Context[S]) Default() S {
	return c.defaultStore
}

// UseContext selects a slice U from the store in ctx and subscribes the component to changes in that slice.
func UseContext[T any, U any, S interface {
	comparable
	StoreAccessor[T]
}](ctx *Context[S], selector func(T) U) U {
	return Use(ctx.Store(), selector)
}

// UseContextWith selects a slice U from the store in ctx using a custom equality comparator isEqual.
func UseContextWith[T any, U any, S interface {
	comparable
	StoreAccessor[T]
}](ctx *Context[S], selector func(T) U, isEqual func(a, b U) bool) U {
	return UseWith(ctx.Store(), selector, isEqual)
}
