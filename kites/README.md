# 📦 Kites

Kites is a lightweight, thread-safe external state store for global state management outside of the Virtual DOM (VDOM) tree, inspired by libraries like Zustand and Redux. It uses the **State-Method + Higher-Order Action** pattern directly on `*kites.Store[T]`, integrates with Kitex via selector-based hooks (`kites.Use`, `kites.UseContext`), and ships with a Redux/Zustand-style DevTools inspector (`kites/kitesdt`) featuring automatic action names, field-level diffs, and time-travel debugging. Kites is port-neutral: the store and its hooks run unchanged on the Terminal and GFX ports, and only the element tags in the view code differ.

## ✨ Features

- 🔒 **Fully Thread-Safe**: Safe for concurrent updates and reads using `sync.RWMutex` with copy-on-write draft isolation for slices, maps, and pointers.
- 🛑 **Deadlock Protection**: Listener notifications are dispatched outside of the write lock to prevent deadlocks when updating state inside subscriber callbacks.
- 🎯 **Selector-Based Re-rendering**: Components only subscribe to and re-render on changes to specific slices of the state. If the selected state hasn't changed, the component bails out of re-rendering.
- ⚡ **State-Method + Higher-Order Actions**: Define pointer-receiver mutation methods directly on your state struct `T`, pass Go method expressions (`(*AppState).Increment`) to `store.Update`, `store.Action`, `kites.Bind`, and `kites.Action`, and compose multiple mutators in a single atomic `Update`.
- 🧪 **Scoped DI & Parallel Testing**: Create typed store contexts with `kites.NewContext(initialState)` and mount isolated `*kites.Store[T]` instances per VDOM subtree via `Provider`, enabling `t.Parallel()` tests and action-only consumers (`ctx.Action(...)`, `ctx.Store()`).
- 🔍 **Redux/Zustand DevTools (`kitesdt`)**: Automatically captures action names (e.g. `"Increment"`, `"AddCount"`, `"Reset"`), renders an action timeline with `Diff` / `State` / `Raw` tabs, and provides a time-travel scrubber.

## 🚀 Getting Started

### 1. Define State with Selector & Action Methods

Keep your state `T` as pure serializable data. Define **read-only selectors as value-receiver methods** (`func (s AppState) ...`) and **mutating actions as pointer-receiver methods** (`func (s *AppState) ...`):

```go
package store

import "github.com/masterkeysrd/kite/kites"

type AppState struct {
	Counter int
	Theme   string
}

// Value-receiver methods = Read-only Selectors (func(AppState) U)
func (s AppState) SelectCounter() int         { return s.Counter }
func (s AppState) IsAbove(threshold int) bool { return s.Counter > threshold }

// Pointer-receiver methods = Mutating Actions (func(*AppState))
func (s *AppState) Increment()     { s.Counter++ }
func (s *AppState) ResetCounter()  { s.Counter = 0 }
func (s *AppState) AddCount(n int) { s.Counter += n }

var AppCtx = kites.NewContext(AppState{
	Counter: 0,
	Theme:   "dark",
})
```

### 2. Connect Store to Components with Selectors & Actions

Pass value-receiver method expressions (or `kites.Select` for parameterized selectors) to `kites.UseContext` / `kites.Use`, and pass pointer-receiver method expressions (or `kites.Bind`) to `ctx.Action` / `store.Action`:

The display below uses only `kitex`, so it is the same on every port:

```go
package store

import (
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

// CounterDisplay uses only kitex, so it runs on any port.
var CounterDisplay = kitex.FC("CounterDisplay", func(_ kitex.NoProps) kitex.Node {
	// Component ONLY re-renders when Counter changes; Theme updates are ignored.
	count := kites.UseContext(AppCtx, AppState.SelectCounter)
	aboveTen := kites.UseContext(AppCtx, kites.Select(AppState.IsAbove, 10))

	return kitex.Textf("Counter: %d (above 10: %t)", count, aboveTen)
})
```

The controls use each port's tags. **Terminal:**

```go
package store

import (
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
)

// Controls changes the counter from three terminal buttons.
var Controls = kitex.FC("Controls", func(_ kitex.NoProps) kitex.Node {
	// Action-only: ctx.Action / ctx.Store() do NOT subscribe to state mutations.
	addCount := kites.Action(AppCtx.Store(), (*AppState).AddCount)

	addFive := func() {
		addCount(5)
	}

	return term.Box(term.BoxProps{},
		term.Button(term.ButtonProps{
			OnPress: AppCtx.Action((*AppState).Increment),
		},
			kitex.Text("Increment"),
		),
		term.Button(term.ButtonProps{
			OnPress: AppCtx.Action(kites.Bind((*AppState).AddCount, 10)),
		},
			kitex.Text("+10"),
		),
		term.Button(term.ButtonProps{OnPress: addFive},
			kitex.Text("+5"),
		),
	)
})
```

**GFX:**

```go
package store

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kitex"
)

// Controls changes the counter from three GFX buttons.
var Controls = kitex.FC("Controls", func(_ kitex.NoProps) kitex.Node {
	// Action-only: ctx.Action / ctx.Store() do NOT subscribe to state mutations.
	addCount := kites.Action(AppCtx.Store(), (*AppState).AddCount)

	addFive := func() {
		addCount(5)
	}

	return gfx.View(gfx.ViewProps{},
		gfx.Button(gfx.ButtonProps{
			OnPress: AppCtx.Action((*AppState).Increment),
		},
			kitex.Text("Increment"),
		),
		gfx.Button(gfx.ButtonProps{
			OnPress: AppCtx.Action(kites.Bind((*AppState).AddCount, 10)),
		},
			kitex.Text("+10"),
		),
		gfx.Button(gfx.ButtonProps{OnPress: addFive},
			kitex.Text("+5"),
		),
	)
})
```

### 3. Batching Multiple Mutators Atomically

`Update` accepts variadic `func(*T)` mutators, applying them sequentially under a single lock and a single copy-on-write clone, then notifying subscribers once:

```go
appStore.Update(
	(*AppState).ResetCounter,
	(*AppState).Increment,
)
// DevTools records action: "ResetCounter + Increment"
```

### 4. DevTools Integration (`kites/kitesdt`)

Register your store with `kitesdt.Track` and attach the extension to Kite's inspector:

```go
kitesdt.Track("AppStore", AppCtx.Default())

if insp, err := devtools.Install(eng, devtools.Options{}); err == nil {
	kitexdt.Register(insp)
	kitesdt.Register(insp)
}
```

`kitesdt` automatically records action names (`Increment`, `AddCount`, `Reset`, `SetState`), previous/next snapshots for field-level `Diff` inspection, `State` / `Raw` tabs, and a time-travel scrubber with `Jump` / `Reset` / `Commit & Clear`.

### 5. Direct & Selector Subscriptions (Outside UI)

```go
unsubscribe := appStore.Subscribe(func(newVal, oldVal AppState) {
	fmt.Printf("State updated from %+v to %+v\n", oldVal, newVal)
})
defer unsubscribe()

unsubCounter := kites.SubscribeSelector(appStore, func(s AppState) int {
	return s.Counter
}, func(newCount, oldCount int) {
	fmt.Printf("Counter changed: %d -> %d\n", oldCount, newCount)
})
defer unsubCounter()
```

## 💡 Good Practices

1. **Keep State `T` Pure Data with Pointer-Receiver Methods**
   Keep your state `T` as pure serializable data and define actions as pointer-receiver methods (`func (s *AppState) Increment()`).
   > **Warning:** Avoid placing `func()` fields inside state struct `T` when relying on automatic equality checks, as functions break Go's `comparable` constraint.

2. **Use `kites.NewContext` & `Provider` Instead of Hardcoded Singletons**
   Prefer `kites.NewContext(initialState)` over referencing package-level store singletons directly inside components. Wrapping parallel tests with `AppCtx.Provider(kites.Create(testState), ...)` gives each test an isolated `*kites.Store[T]` so `t.Parallel()` works safely, and action-only components calling `AppCtx.Action(...)` or `AppCtx.Store()` never re-render when state mutates.

3. **Select the Narrowest Slice**
   Prefer `kites.Use(store, selector)` or `kites.UseContext(ctx, selector)` over `store.Use()` / `ctx.Use()` in leaf components so unrelated field updates bail out before re-rendering.

4. **Choose the Right Mutation API**
   - `store.Update(mutators ...func(*T))`: In-place mutations on a single isolated copy-on-write draft; supports method expressions and `kites.Bind`.
   - `store.Action(mutators ...func(*T)) func()`: Zero-argument handler wrapper for UI callbacks (`OnPress`).
   - `kites.Bind(method, arg) func(*T)`: Curries a 1-argument `func(*T, A)` method with `arg` while preserving the method name for DevTools.
   - `kites.Action(store, method) func(A)`: Returns a typed callable `func(A)` bound to `store`.
   - `store.Set(func(T) T)`: Functional value transform returning the next state.
   - `store.SetState(T)`: Direct full-state replacement (automatically cloned for isolation).
   - `store.Reset()`: Restores the initial state snapshot captured at `Create` time and notifies subscribers.
   - **Never mutate snapshots** returned by `Get()` or `Use()`—always mutate inside `Update` or `Set`.

5. **Parallel & Async Testing**
   - Mount an isolated store per parallel test with `ctx.Provider(kites.Create(initial), ...)`.
   - Use `store.Reset()` for cleanup in sequential tests.
   - Use `kites.WaitFor(ctx, store, predicate)` instead of `time.Sleep` when waiting for background goroutines to reach an expected state.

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
