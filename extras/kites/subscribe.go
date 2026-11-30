package kites

import (
	"context"
	"sync"
)

// SubscribeSelector subscribes to a specific slice of the store selected by selector.
// The listener is invoked only when the selected slice changes according to default equality
// (== for comparable types, reflect.DeepEqual otherwise). Returns an unsubscribe function.
func SubscribeSelector[T any, U any, S StoreAccessor[T]](s S, selector func(T) U, listener func(newVal, oldVal U)) func() {
	return SubscribeSelectorWith(s, selector, nil, listener)
}

// SubscribeSelectorWith subscribes to a specific slice of the store using a custom equality function isEqual.
func SubscribeSelectorWith[T any, U any, S StoreAccessor[T]](s S, selector func(T) U, isEqual func(a, b U) bool, listener func(newVal, oldVal U)) func() {
	baseStore := resolveBaseStore[T](s)
	if isEqual == nil {
		isEqual = makeDefaultEqual[U]()
	}

	var mu sync.Mutex
	var prev U

	check := func() (next, old U, changed bool) {
		mu.Lock()
		defer mu.Unlock()

		next = selector(baseStore.Get())
		if isEqual(prev, next) {
			return next, prev, false
		}
		old = prev
		prev = next
		return next, old, true
	}

	mu.Lock()
	unsub := baseStore.Subscribe(func(_, _ T) {
		if next, old, ok := check(); ok {
			listener(next, old)
		}
	})
	prev = selector(baseStore.Get())
	mu.Unlock()

	return unsub
}

// WaitFor blocks until predicate(state) returns true for the store's current or future state,
// or until ctx is canceled. It returns the matching state snapshot or ctx.Err().
func WaitFor[T any, S StoreAccessor[T]](ctx context.Context, s S, predicate func(T) bool) (T, error) {
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}

	baseStore := resolveBaseStore[T](s)
	ch := make(chan T, 1)
	var once sync.Once
	resolve := func(state T) {
		if predicate(state) {
			once.Do(func() {
				ch <- state
			})
		}
	}

	unsub := baseStore.Subscribe(func(newVal, _ T) {
		resolve(newVal)
	})
	defer unsub()

	resolve(baseStore.Get())

	select {
	case val := <-ch:
		return val, nil
	default:
	}

	select {
	case val := <-ch:
		return val, nil
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
