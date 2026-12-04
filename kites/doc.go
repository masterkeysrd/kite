// Package kites implements a lightweight, thread-safe external state store
// (similar to Zustand or Redux) for global state management outside of the VDOM tree.
//
// It follows the State-Method + Higher-Order Action pattern on *Store[T]: state
// structs define pointer-receiver mutation methods (func (s *State) Inc()), which
// are passed as method expressions to Store.Update, Store.Action, Bind, and Action.
// Stores support copy-on-write isolation for mutable slices/maps, scoped dependency
// injection and parallel test isolation through Context[T] and Provider, selector-filtered
// non-UI subscriptions via SubscribeSelector, deterministic async waiting via WaitFor,
// and automatic action-name tracking for DevTools (extras/kites/kitesdt).
// It integrates with the kitex framework through Use, UseWith, UseContext, and Store.Use.
package kites
