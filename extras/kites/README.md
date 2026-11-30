# 📦 Kites

Kites is a lightweight, thread-safe external state store for global state management outside of the Virtual DOM (VDOM) tree, inspired by libraries like Zustand or Redux. It integrates with the Kitex framework via selector-based hooks (`kites.Use`, `kites.UseContext`) and scoped `Context` providers for optimized, reactive re-rendering and parallel-safe testing.

## ✨ Features

- 🔒 **Fully Thread-Safe**: Safe for concurrent updates and reads using a reader-writer lock (`sync.RWMutex`) with copy-on-write draft isolation for slices, maps, and pointers.
- 🛑 **Deadlock Protection**: Listener notifications are dispatched outside of the write lock to prevent deadlocks when updating state inside subscriber callbacks.
- 🎯 **Selector-Based Re-rendering**: Components only subscribe to and re-render on changes to specific slices of the state. If the selected state doesn't change, the component bails out of re-rendering.
- 🧩 **Custom Store Structs**: Embed `*kites.Store[T]` in a domain struct with action methods (`store.Increase()`, `store.Reset()`) and pass it directly to `kites.Use`, `kites.UseContext`, `SubscribeSelector`, or `WaitFor` via `StoreAccessor[T]`.
- 🧪 **Scoped DI & Parallel Testing**: Mount isolated stores per VDOM subtree with `kites.NewContext` and `Provider`, enabling `t.Parallel()` tests and action-only `ctx.Store()` consumers that never re-render on state changes.
- 🧹 **Automated Lifecycle Cleanup**: Subscriptions are set up on component mount and automatically cleaned up on unmount.

## 🚀 Getting Started

### 1. Define a Custom Store Struct with Actions

Embed `*kites.Store[T]` in a struct and attach your domain actions as methods:

```go
package store

import "github.com/masterkeysrd/kite/extras/kites"

type AppState struct {
	Counter int
	Theme   string
}

type AppStore struct {
	*kites.Store[AppState]
}

func NewAppStore() *AppStore {
	return &AppStore{
		Store: kites.Create(AppState{
			Counter: 0,
			Theme:   "dark",
		}),
	}
}

func (s *AppStore) Increment() {
	s.Update(func(st *AppState) {
		st.Counter++
	})
}

var AppCtx = kites.NewContext(NewAppStore())
```

### 2. Connect Store to Components with Selectors

Use `kites.UseContext` (or `kites.Use`) inside functional components. The selector determines exactly which piece of the store the component listens to:

```go
package views

import (
	"fmt"

	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kites"
	"github.com/masterkeysrd/kite/store"
	"github.com/masterkeysrd/kite/style"
)

var CounterDisplay = kitex.FC("CounterDisplay", func(_ kitex.NoProps) kitex.Node {
	// Component will ONLY re-render when Counter changes.
	// Changes to Theme will be ignored.
	count := kites.UseContext(store.AppCtx, func(s store.AppState) int {
		return s.Counter
	})

	return kitex.Box.Style(
		style.S().Padding(1),
		kitex.Span.Style(style.S().Bold(true), kitex.Text(fmt.Sprintf("Current count: %d", count))),
	)
})

var Controls = kitex.FC("Controls", func(_ kitex.NoProps) kitex.Node {
	// Action-only: Store() does NOT subscribe to state mutations.
	app := store.AppCtx.Store()

	return kitex.Button(kitex.ButtonProps{
		OnClick: func(_ *event.MouseEvent) { app.Increment() },
	}, kitex.Text("Increment"))
})
```

### 3. Direct & Selector Subscriptions (Outside UI)

You can subscribe to the whole store or only to a selected slice outside of components:

```go
unsubscribe := appStore.Subscribe(func(newVal, oldVal store.AppState) {
	fmt.Printf("State updated from %+v to %+v\n", oldVal, newVal)
})
defer unsubscribe()

unsubCounter := kites.SubscribeSelector(appStore, func(s store.AppState) int {
	return s.Counter
}, func(newCount, oldCount int) {
	fmt.Printf("Counter changed: %d -> %d\n", oldCount, newCount)
})
defer unsubCounter()
```

## 💡 Good Practices

1. **Define Store Objects as Structs Embedding `*kites.Store[T]` with Action Methods**
   Keep your state `T` as pure serializable data and expose mutations as methods on a wrapper struct (`type BearStore struct { *kites.Store[BearState] }`).
   > **Warning:** Never place `func()` fields inside the state struct `T`. Functions break Go's `comparable` constraint, cause `reflect.DeepEqual` to treat unequal non-nil closures as unequal (or always fail equality checks), and risk `nil` function panics when replacing state with `SetState`.

2. **Use `kites.NewContext` & `Provider` Instead of Hardcoded Singletons**
   Prefer `kites.NewContext(NewAppStore())` over referencing package-level singletons directly inside components. Wrapping tests with `AppCtx.Provider(testStore, ...)` gives each test an isolated store so `t.Parallel()` works safely, and action-only components calling `AppCtx.Store()` never re-render when state mutates.

3. **Select the Narrowest Slice**
   Prefer `kites.Use(store, selector)` or `kites.UseContext(ctx, selector)` over `store.Use()` / `kites.UseStore(store)` in leaf components so unrelated field updates bail out before re-rendering.

4. **Choose the Right Mutation API**
   - `Update(func(*T))`: In-place mutations on an isolated copy-on-write draft (slices, maps, nested structs).
   - `Set(func(T) T)`: Functional value transforms returning the next state.
   - `SetState(T)`: Direct full-state replacement (automatically cloned for isolation).
   - `Reset()`: Restores the initial state snapshot captured at `Create` time and notifies subscribers.
   - **Never mutate snapshots** returned by `Get()` or `Use()`—always mutate inside `Update` or `Set`.

5. **Parallel & Async Testing**
   - Mount an isolated store per parallel test with `ctx.Provider(NewTestStore(), ...)`.
   - Use `store.Reset()` for cleanup in sequential tests.
   - Use `kites.WaitFor(ctx, store, predicate)` instead of `time.Sleep` when waiting for background goroutines to reach an expected state.

## 🛠 API Reference

### Store & `StoreAccessor`

- **`StoreAccessor[T any]`**: Interface (`BaseStore() *Store[T]`, `Use() T`) implemented by `*Store[T]` and any custom store struct embedding `*Store[T]`.
- **`Create[T](initial T) *Store[T]`**: Instantiates a new store and saves an isolated copy of `initial`.
- **`Store.BaseStore() *Store[T]`**: Returns the underlying `*Store[T]`.
- **`Store.Use() T`**: Subscribes the current functional component to the entire state `T` and returns the current snapshot.
- **`Store.Initial() T`**: Returns a safe snapshot of the initial state configured at `Create` time.
- **`Store.Get() T`**: Returns the current state snapshot.
- **`Store.Set(updater func(T) T)`**: Updates the state thread-safely using an isolated copy-on-write draft and notifies subscribers after unlocking.
- **`Store.Update(mutator func(*T))`**: Mutates an isolated copy-on-write draft of the state in-place via pointer and commits the result.
- **`Store.SetState(next T)`**: Replaces the store's state directly with an isolated copy of `next` and notifies subscribers.
- **`Store.Reset()`**: Restores the store to a fresh clone of its initial state and notifies subscribers.
- **`Store.Subscribe(listener func(newVal T, oldVal T)) func()`**: Subscribes to store changes. Returns an unsubscribe function.

### Hooks

- **`Use[T any, U any, S StoreAccessor[T]](s S, selector func(T) U) U`**:
  - Connects any `StoreAccessor[T]` to a functional component using a thread-safe `useSyncExternalStore` bridge.
  - Supports comparable primitives, structs, slices, and maps, automatically bailing out when the selected value has not changed.
- **`UseStore[T any](s *Store[T]) T`**:
  - Subscribes a functional component to the entire state `T` of the store.
- **`UseWith[T any, U any, S StoreAccessor[T]](s S, selector func(T) U, isEqual func(a, b U) bool) U`**:
  - Connects any `StoreAccessor[T]` to a functional component with a custom equality function `isEqual`.

### Scoped Context

- **`NewContext[S comparable](defaultStore S) *Context[S]`**: Creates a context holding a store (or custom store struct) with `defaultStore` as fallback.
- **`Context.Provider(store S, children ...kitex.Node) kitex.Node`**: Mounts an isolated store instance for a VDOM subtree.
- **`Context.Store() S`**: Retrieves the active store from the nearest `Provider` (or `defaultStore`) without subscribing to state changes.
- **`Context.Default() S`**: Returns the default store passed to `NewContext`.
- **`UseContext[T, U, S](ctx *Context[S], selector func(T) U) U`**: Selects a slice `U` from `ctx.Store()` and subscribes the component to changes in that slice.
- **`UseContextWith[T, U, S](ctx *Context[S], selector func(T) U, isEqual func(a, b U) bool) U`**: Same as `UseContext` with a custom `isEqual` comparator.

### Subscriptions & Testing Helpers

- **`SubscribeSelector[T, U, S](s S, selector func(T) U, listener func(newVal, oldVal U)) func()`**: Subscribes outside components and invokes `listener` only when the selected slice changes.
- **`SubscribeSelectorWith[T, U, S](s S, selector func(T) U, isEqual func(a, b U) bool, listener func(newVal, oldVal U)) func()`**: Same as `SubscribeSelector` with a custom `isEqual` comparator.
- **`WaitFor[T, S](ctx context.Context, s S, predicate func(T) bool) (T, error)`**: Blocks until `predicate(state)` is true or `ctx` is canceled, returning the matching snapshot or `ctx.Err()`.
