# 📦 Kites

Kites is a lightweight, thread-safe external state store for global state management outside of the Virtual DOM (VDOM) tree, inspired by libraries like Zustand and Redux. It uses the **State-Method + Higher-Order Action** pattern directly on `*kites.Store[T]`, integrates with Kitex via selector-based hooks (`kites.Use`, `kites.UseContext`), and ships with a Redux/Zustand-style DevTools inspector (`kites/kitesdt`) featuring automatic action names, field-level diffs, and time-travel debugging. Kites is port-neutral: the store and its hooks run unchanged on the Terminal and GFX ports, and only the element tags in the view code differ.

```go
type AppState struct{ Counter int }

// Value receiver: a read-only selector. Pointer receiver: a mutating action.
func (s AppState) SelectCounter() int { return s.Counter }
func (s *AppState) Increment()        { s.Counter++ }

var AppCtx = kites.NewContext(AppState{})

// In a component: count := kites.UseContext(AppCtx, AppState.SelectCounter)
// In a handler:   OnPress: AppCtx.Action((*AppState).Increment)
```

## ✨ Features

- 🔒 **Fully thread-safe**: `sync.RWMutex` with copy-on-write draft isolation for slices, maps, and pointers.
- 🛑 **Deadlock protection**: listeners run outside the write lock, so subscribers may update state.
- 🎯 **Selector-based re-rendering**: components re-render only when their selected slice changes.
- ⚡ **State-method + higher-order actions**: pass method expressions such as `(*AppState).Increment` to `store.Update`, `store.Action`, `kites.Bind` and `kites.Action`; `Update` batches several mutators atomically.
- 🧪 **Scoped DI and parallel testing**: `kites.NewContext` and `Provider` mount isolated stores per subtree.
- 🔍 **DevTools (`kitesdt`)**: action names, field-level diffs, `State` / `Raw` tabs and a time-travel scrubber. Register with `kitesdt.Track` and `kitesdt.Register`.

## 💡 Good Practices

1. **Keep state `T` pure data** with pointer-receiver action methods. Avoid `func()` fields in `T`, which break the `comparable` constraint used for equality checks.
2. **Use `kites.NewContext` and `Provider`** instead of package-level singletons, so parallel tests get isolated stores and action-only components never re-render on mutation.
3. **Select the narrowest slice** with `kites.Use(store, selector)` or `kites.UseContext(ctx, selector)` so unrelated updates bail out.
4. **Never mutate snapshots** returned by `Get()` or `Use()`; mutate inside `Update` or `Set`.
5. **Wait on state, not time**: use `kites.WaitFor(ctx, store, predicate)` and `store.Reset()` in tests.

## 🛠 API Reference

### Store & Higher-Order Actions

- **`Create[T](initial T) *Store[T]`**: Instantiates a new store and saves an isolated copy of `initial`.
- **`Store.Use() T`**: Subscribes the current functional component to the entire state `T` and returns the current snapshot.
- **`Store.Initial() T`**: Returns a safe snapshot of the initial state configured at `Create` time.
- **`Store.Get() T`**: Returns the current state snapshot.
- **`Store.Set(updater func(T) T)`**: Updates the state thread-safely using an isolated copy-on-write draft and notifies subscribers after unlocking.
- **`Store.Update(mutators ...func(*T))`**: Applies one or more mutators sequentially to an isolated copy-on-write draft under a single lock and notifies subscribers once.
- **`Store.Action(mutators ...func(*T)) func()`**: Returns `func() { s.Update(mutators...) }`.
- **`Bind[T, A](method func(*T, A), arg A) func(*T)`**: Curries `method` with `arg` into a `func(*T)` mutator while preserving `method`'s name for DevTools.
- **`Action[T, A](s *Store[T], method func(*T, A)) func(A)`**: Returns `func(arg A) { s.Update(Bind(method, arg)) }`.
- **`Store.SetState(next T)`**: Replaces the store's state directly with an isolated copy of `next` and notifies subscribers.
- **`Store.Reset()`**: Restores the store to a fresh clone of its initial state and notifies subscribers.
- **`Store.Subscribe(listener func(newVal T, oldVal T)) func()`**: Subscribes to store changes. Returns an unsubscribe function.
- **`Store.SubscribeAction(listener func(action string, newVal, oldVal T)) func()`**: Subscribes with automatic action name metadata.

### Hooks

> **Go 1.27+ Roadmap Note:** Once Kite upgrades to Go 1.27 (following the Go 1.28 release), where generic methods on structs are supported, selector-based `Use` and `UseWith` will also be exposed directly as generic methods on `*Store[T]` and `*Context[T]`.

- **`Use[T, U](s *Store[T], selector func(T) U) U`**: Connects `*Store[T]` to a functional component using a thread-safe `useSyncExternalStore` bridge, automatically bailing out when the selected value has not changed.
- **`UseWith[T, U](s *Store[T], selector func(T) U, isEqual func(a, b U) bool) U`**: Connects `*Store[T]` to a functional component with a custom equality function `isEqual`.
- **`Select[T, A, U](selector func(T, A) U, arg A) func(T) U`**: Curries a 1-argument value-receiver selector method `func(T, A) U` with `arg` into a `func(T) U` selector.

### Scoped Context

- **`NewContext[T](initialState T) *Context[T]`**: Creates a context initialized with a default `*Store[T]` holding `initialState`.
- **`Context.Provider(store *Store[T], children ...kitex.Node) kitex.Node`**: Mounts an isolated `*Store[T]` instance for a VDOM subtree.
- **`Context.Store() *Store[T]`**: Retrieves the active `*Store[T]` from the nearest `Provider` (or the default store) without subscribing to state changes.
- **`Context.Default() *Store[T]`**: Returns the default store created by `NewContext`.
- **`Context.Use() T`**: Subscribes to the entire state of `ctx.Store()`.
- **`Context.Action(mutators ...func(*T)) func()`**: Calls `ctx.Store().Action(mutators...)`.
- **`UseContext[T, U](ctx *Context[T], selector func(T) U) U`**: Selects a slice `U` from `ctx.Store()` and subscribes the component to changes in that slice.
- **`UseContextWith[T, U](ctx *Context[T], selector func(T) U, isEqual func(a, b U) bool) U`**: Same as `UseContext` with a custom `isEqual` comparator.

### Subscriptions & Testing Helpers

- **`SubscribeSelector[T, U](s *Store[T], selector func(T) U, listener func(newVal, oldVal U)) func()`**: Subscribes outside components and invokes `listener` only when the selected slice changes.
- **`SubscribeSelectorWith[T, U](s *Store[T], selector func(T) U, isEqual func(a, b U) bool, listener func(newVal, oldVal U)) func()`**: Same as `SubscribeSelector` with a custom `isEqual` comparator.
- **`WaitFor[T](ctx context.Context, s *Store[T], predicate func(T) bool) (T, error)`**: Blocks until `predicate(state)` is true or `ctx` is canceled, returning the matching snapshot or `ctx.Err()`.

### DevTools (`kites/kitesdt`)

- **`kitesdt.Track[T](name string, store *kites.Store[T])`**: Registers a store for inspection and action-timeline recording.
- **`kitesdt.Untrack[T](store *kites.Store[T])`**: Detaches a store from the DevTools registry.
- **`kitesdt.Register(insp *inspector.Inspector)`**: Mounts the `kites` extension tab onto Kite's DevTools inspector.

## Examples

- [`examples/term/kites`](../examples/term/kites/): selectors, actions and the DevTools tab (`go run ./examples/term/kites`).
- [`examples/gfx/counter`](../examples/gfx/counter/): a store shared by GFX components (`go run ./examples/gfx/counter`).

## Learn more

- [Kites guide](../docs/ecosystem/kites.md)
- [Ecosystem overview](../docs/ecosystem/index.md)
- [DevTools](../docs/tooling/devtools.md)
