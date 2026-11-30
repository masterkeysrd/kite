package kites

import "github.com/masterkeysrd/kite/extras/kitex"

// Context holds a scoped *Store[T] for dependency injection and parallel test
// isolation via Provider.
type Context[T any] struct {
	ctx          *kitex.Context[*Store[T]]
	defaultStore *Store[T]
}

// NewContext creates a store Context initialized with a default store holding initialState.
func NewContext[T any](initialState T) *Context[T] {
	defaultStore := Create(initialState)
	return &Context[T]{
		ctx:          kitex.CreateContext(defaultStore),
		defaultStore: defaultStore,
	}
}

// Provider mounts an isolated *Store[T] instance for the given VDOM subtree.
func (c *Context[T]) Provider(store *Store[T], children ...kitex.Node) kitex.Node {
	return c.ctx.Provider(store, children...)
}

// Store retrieves the active *Store[T] from the nearest enclosing Provider, or the default store
// if none is mounted. Calling Store() inside a component does not subscribe to state updates,
// making it ideal for action-only components.
func (c *Context[T]) Store() *Store[T] {
	return kitex.UseContext(c.ctx)
}

// Default returns the default store created by NewContext.
func (c *Context[T]) Default() *Store[T] {
	return c.defaultStore
}

// Use subscribes the current functional component to the entire state of the active store in ctx.
func (c *Context[T]) Use() T {
	return c.Store().Use()
}

// Update applies mutators to the active store in ctx.
func (c *Context[T]) Update(mutators ...func(*T)) {
	c.Store().Update(mutators...)
}

// Action returns a zero-argument callback that invokes Update(mutators...) on the active store in ctx.
func (c *Context[T]) Action(mutators ...func(*T)) func() {
	return c.Store().Action(mutators...)
}

// UseContext selects a slice U from the store in ctx and subscribes the component to changes in that slice.
func UseContext[T any, U any](ctx *Context[T], selector func(T) U) U {
	return Use(ctx.Store(), selector)
}

// UseContextWith selects a slice U from the store in ctx using a custom equality comparator isEqual.
func UseContextWith[T any, U any](ctx *Context[T], selector func(T) U, isEqual func(a, b U) bool) U {
	return UseWith(ctx.Store(), selector, isEqual)
}
