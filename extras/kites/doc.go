// Package kites implements a lightweight, thread-safe external state store
// (similar to Zustand or Redux) for global state management outside of the VDOM tree.
//
// Stores support copy-on-write isolation for mutable slices/maps, custom store structs
// embedding *Store[T] with action methods (via StoreAccessor[T]), scoped dependency
// injection and parallel test isolation through Context and Provider, selector-filtered
// non-UI subscriptions via SubscribeSelector, and deterministic async waiting via WaitFor.
// It integrates with the kitex framework through Use, UseWith, UseContext, and Store.Use.
package kites
