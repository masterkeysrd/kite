package kites

import (
	"reflect"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/extras/kitex"
)

var hookTickSeq atomic.Uint64

type storeHookInst[T any, U any] struct {
	mu          sync.Mutex
	selector    func(T) U
	isEqual     func(U, U) bool
	snapshot    U
	hasSnapshot bool
}

// Use integrates the external *kites.Store with the kitex VDOM tree.
// It retrieves the current slice of the store using the provided selector,
// and subscribes to store changes using a thread-safe external-store bridge
// (modeled after React's useSyncExternalStore).
//
// Selectors can be inline closures or value-receiver method expressions on T
// (e.g. AppState.SelectCounter, or parameterized via kites.Select(AppState.ItemByID, id)).
// Selector outputs may be comparable primitives, structs, slices, or maps.
// If the selected slice has not changed between updates, Use bails out without
// marking the component dirty or scheduling a VDOM re-render.
//
// Note (Go 1.27+ roadmap): Once Kite upgrades to Go 1.27 (when Go 1.28 is released)
// where generic methods are supported, selector-based Use and UseWith will also be
// exposed directly as generic methods on *Store[T] and *Context[T].
func Use[T any, U any](s *Store[T], selector func(T) U) U {
	return UseWith(s, selector, nil)
}

// Select curries a 1-argument value-receiver selector method func(T, A) U with arg
// into a standard func(T) U selector for Use, UseContext, and SubscribeSelector.
func Select[T any, A any, U any](selector func(T, A) U, arg A) func(T) U {
	return func(s T) U {
		return selector(s, arg)
	}
}

// UseWith integrates the external *kites.Store with the kitex VDOM tree using a
// custom equality function isEqual to determine whether the selected slice changed.
func UseWith[T any, U any](s *Store[T], selector func(T) U, isEqual func(a, b U) bool) U {
	if s == nil {
		panic("kites: store is nil (ensure the store is initialized via kites.Create)")
	}

	instRef := kitex.UseRef[*storeHookInst[T, U]](nil)
	if instRef.Current == nil {
		instRef.Current = &storeHookInst[T, U]{
			isEqual: makeDefaultEqual[U](),
		}
	}
	inst := instRef.Current

	_, setTick := kitex.UseState[uint64](0)

	inst.mu.Lock()
	currentSlice := selector(s.Get())
	inst.selector = selector
	if isEqual != nil {
		inst.isEqual = isEqual
	}
	inst.snapshot = currentSlice
	inst.hasSnapshot = true
	inst.mu.Unlock()

	kitex.UseLayoutEffectCleanup(func() func() {
		checkChanged := func() bool {
			inst.mu.Lock()
			defer inst.mu.Unlock()

			if inst.selector == nil || inst.isEqual == nil {
				return false
			}
			next := inst.selector(s.Get())
			if inst.hasSnapshot && inst.isEqual(inst.snapshot, next) {
				return false
			}
			inst.snapshot = next
			inst.hasSnapshot = true
			return true
		}

		checkForUpdates := func() {
			if checkChanged() {
				setTick(hookTickSeq.Add(1))
			}
		}

		unsubscribe := s.Subscribe(func(_, _ T) {
			checkForUpdates()
		})

		// Re-check immediately after subscribing to close the tearing window
		// between s.Get() during Render and s.Subscribe() during layout effect.
		checkForUpdates()

		return unsubscribe
	}, s)

	return currentSlice
}

func identity[T any](v T) T {
	return v
}

func makeDefaultEqual[U any]() func(a, b U) bool {
	if isSafelyComparable(reflect.TypeFor[U]()) {
		return func(a, b U) bool {
			return any(a) == any(b)
		}
	}
	return func(a, b U) bool {
		return reflect.DeepEqual(a, b)
	}
}

func isSafelyComparable(t reflect.Type) bool {
	if t == nil || !t.Comparable() {
		return false
	}
	switch t.Kind() {
	case reflect.Interface:
		return false
	case reflect.Array:
		return isSafelyComparable(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if !isSafelyComparable(t.Field(i).Type) {
				return false
			}
		}
		return true
	default:
		return true
	}
}
