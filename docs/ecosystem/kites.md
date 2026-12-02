---
title: "Kites: share state between components"
---

Use `extras/kites` when two parts of a Kitex tree need the same application data. A button's temporary hover state doesn't need a store; a board used by several screens probably does.

## Create a store and name its actions

The constructor is `kites.Create(initial)`, not `CreateStore`. Keep the store stable across renders. Put behavior in methods on plain state rather than storing callbacks in snapshots.

```go
type Counters struct{ ByTeam map[string]int }

func (s *Counters) Increment(team string) { s.ByTeam[team]++ }
func (s Counters) Count(team string) int  { return s.ByTeam[team] }

store := kites.Create(Counters{ByTeam: map[string]int{}})
store.Update(kites.Bind((*Counters).Increment, "docs"))
```

`Update` gives mutators a writable draft. Pass several mutators in one call for a single notification. Treat values returned by `Get` or a hook as read-only. Use `Set` to transform a value, `SetState` to replace it, and `Reset` to return to the initial snapshot.

## Subscribe to just what the screen shows

In a component, use a selector rather than `store.Use()` if other parts of the store change frequently. `Select` binds an argument to a selector; it does not subscribe by itself. `store.Action` builds a zero-argument handler without performing the update during render.

```go
count := kites.Use(store, kites.Select(Counters.Count, "docs"))
press := store.Action(kites.Bind((*Counters).Increment, "docs"))
return kitex.Button(kitex.ButtonProps{OnPress: press},
    kitex.Textf("Docs: %d", count))
```

Use `UseWith` for a custom equality comparison. Outside components, use `store.Subscribe(func(next, prev Counters) { ... })` and call the returned unsubscribe function when the owner stops. `SubscribeSelector` only notifies when its selected value changes.

## Scope the store and inspect a write

Declare a `kites.NewContext(initial)` once and wrap a subtree with `ctx.Provider(store, child)`. Inside it, `ctx.Store()` resolves the nearest store; `kites.UseContext(ctx, selector)` also subscribes. Without a provider the context has a default store. Give each test its own provider rather than resetting a process-wide store.

After [installing DevTools](../tooling/devtools.md), call `kitesdt.Track("Team counters", store)` and `kitesdt.Register(insp)` from `extras/kites/kitesdt`. Press the button and compare the action's previous and next snapshots. A named method is easier to find in history than an anonymous transform.

[Try it in the task manager →](../../website/src/content/docs/learn/tutorial-task-manager.mdx#step-4-share-state-with-kites)
