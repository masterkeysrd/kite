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

// Use integrates the external kites.Store with the kitex VDOM tree.
// It retrieves the current slice of the store using the provided selector,
// and subscribes to store changes using a thread-safe external-store bridge
// (modeled after React's useSyncExternalStore).
//
// Selector outputs may be comparable primitives, structs, slices, or maps.
// If the selected slice has not changed between updates, Use bails out without
// marking the component dirty or scheduling a VDOM re-render.
func Use[T any, U any, S StoreAccessor[T]](s S, selector func(T) U) U {
	return UseWith(s, selector, nil)
}

// UseStore subscribes the component to the entire state of s and returns the
// current state snapshot.
func UseStore[T any](s *Store[T]) T {
	return UseWith(s, identity[T], nil)
}

// UseWith integrates the external kites.Store with the kitex VDOM tree using a
// custom equality function isEqual to determine whether the selected slice changed.
func UseWith[T any, U any, S StoreAccessor[T]](s S, selector func(T) U, isEqual func(a, b U) bool) U {
	baseStore := resolveBaseStore[T](s)

	instRef := kitex.UseRef[*storeHookInst[T, U]](nil)
	if instRef.Current == nil {
		instRef.Current = &storeHookInst[T, U]{
			isEqual: makeDefaultEqual[U](),
		}
	}
	inst := instRef.Current

	_, setTick := kitex.UseState[uint64](0)

	inst.mu.Lock()
	currentSlice := selector(baseStore.Get())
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
			next := inst.selector(baseStore.Get())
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

		unsubscribe := baseStore.Subscribe(func(_, _ T) {
			checkForUpdates()
		})

		// Re-check immediately after subscribing to close the tearing window
		// between baseStore.Get() during Render and baseStore.Subscribe() during layout effect.
		checkForUpdates()

		return unsubscribe
	}, baseStore)

	return currentSlice
}

func resolveBaseStore[T any, S StoreAccessor[T]](s S) *Store[T] {
	rv := reflect.ValueOf(s)
	if !rv.IsValid() || (rv.Kind() == reflect.Pointer && rv.IsNil()) {
		panic("kites: store is nil (if using kites.Context with a nil default, wrap your component tree in ctx.Provider)")
	}
	base := s.BaseStore()
	if base == nil {
		panic("kites: store.BaseStore() is nil (ensure the embedded *kites.Store is initialized via kites.Create)")
	}
	return base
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
