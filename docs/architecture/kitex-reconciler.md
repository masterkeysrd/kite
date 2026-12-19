---
title: Kitex Reconciler
description: How Kitex matches instances, commits host changes, and runs effects.
---

## Vocabulary

| Kitex | React analogue | Responsibility |
| --- | --- | --- |
| `Node` | Element | Immutable description: type, key, props, declared children and source |
| `instance` | Fiber | Private state of one mounted occurrence |
| Instance kind | Fiber tag | Text, element, fragment, empty, component, provider or boundary |
| `Root` | FiberRoot | One instance tree in one host container |
| `Host` | Host config | Port operations on host nodes |
| Work loop | Scheduler and work loop | Dirty queue, flush budget and host scheduling |

Kitex renders synchronously to completion. It mutates a single instance tree in place, without
interruptible rendering, priority lanes or an alternate tree.

## Ownership and host contract

Keep the handle returned by `kitex.CreateRoot(host, container)`. Call `root.Render(node)` for
both mount and updates. `Render(nil)` clears the output; `Unmount()` closes the root permanently
without removing its container. DevTools enumerates mounted roots for inspection, not for mounting.

In `term/ui` and `gfx/ui`, `ui.CreateRoot(el)` renders into an existing element.
For a document body, `internal/vdom` registers `root.Unmount` with the host loop's `OnStop`.
The callback runs in task scope on the document loop so cleanup can remove nodes and
release subscriptions. Terminal `Stop` and GFX `Destroy` end the loop; closing a GFX
window retains the root for reopening. Without a loop there is no registration. Callers
unmount those roots and roots on application-owned elements.
See [Root ownership](../kitex/components.md#root-ownership).

`Host` declares scheduling, node creation, traversal, placement, text updates and removal.
`SameNode` compares identities, `ReleaseNode` releases a detached subtree, `IsClosed` guards
against late work and `NodeID` supplies inspection IDs. A host with no special resources can
implement release as a no-op. Element descriptors supply typed factories and prop updates.

## Kite DOM host

`internal/vdom` implements `Host` for both ports. Each engine binds its host loop before
publishing its document. The loop supplies `Scheduler()` and `IsClosed()` on any goroutine,
including during idle waits. Standalone documents have no loop and run scheduled work inline.

Create roots during setup or on the document loop. The host caches the scheduler and loop
for the container. Adoption replaces both together, so a setter can queue work without
reading `OwnerDocument()` on another goroutine.

The ports supply element factories and typed prop updates. GFX uses bare text nodes and the
terminal supplies `*element.TextElement` wrappers. Both update text through `dom.TextNode`.
Focus scopes keep the public wrapper as root and autofocus target. `SameNode` compares the
underlying nodes. `ReleaseNode` cancels Kitex listeners on the node and its public descendants.

## Instances and matching

![Immutable nodes matched into a private instance tree that owns the host nodes](../assets/architecture/kitex-instances.svg)

Each instance stores its parent, slot, children (one inline slot), host parent, host reference,
pending and committed descriptors, and flags for placement, update, deletion and refs. Its kind
is fixed at creation. Component state, provider entries and boundary state belong to individual
occurrences, so two uses of a descriptor have independent lifetimes.

Within a parent, the renderer matches position, key and type. It reuses matching edges when
lengths differ and looks up keyed siblings for moves. A type change mounts a fresh instance.
Descriptor equality can skip work on an already matched, clean instance; it never identifies
an occurrence. A transparent branch uses the next attached sibling as its insertion anchor,
searching up to the host parent. An occurrence cannot remove a node moved to another host parent.

## Phases

![Schedule, render, commit and effects phases with their locks and panic handling](../assets/architecture/kitex-phases.svg)

1. **Schedule.** `Root.Render` and dirty notifications can arrive from any goroutine. `flushMu`
   protects the latest request, dirty queue, scheduling flag and flush guard. `Host.Schedule`
   queues the flush. The loop budgets ten passes plus an initial pending render and yields
   remaining work to the scheduler. It drops the flush guard under the lock proving the queue
   empty, so a racing update either joins the flush or schedules another one.
2. **Render.** Under `renderMutex`, walk the root or dirty branches, clear each component's
   atomic dirty flag before calling it, run hooks and match children. Create detached nodes,
   record flags and stage deletions on parents. No host attachment, movement, removal, prop
   application or `SetText` occurs in this phase.
3. **Commit.** Still under `renderMutex`, detach deleted output, dispose instances and queue
   cleanups. Follow placement flags to place and move nodes. Apply props and text in post-order,
   then clear and set host refs before refreshing component host refs. Each instance publishes
   its descriptor after its last commit operation, before the tree lock is released.
4. **Effects.** Outside `renderMutex`, run removed instances' layout and passive cleanups
   synchronously, parent before child, before any setup. Run all updated layout cleanups and
   then layout setups in the same task. One macrotask runs updated passive cleanups followed
   by passive setups. The root drains pending passive work before starting another render,
   including a follow-up pass. Setups run in post-order: children before parents, siblings in
   tree order. See [Effects and async work](../kitex/hooks.md#effects-and-async-work).

## Render failures

A render panic leaves attached output unchanged. The nearest eligible boundary discards its
failed branch. Commit removes the old output and places the fallback. A panic in the fallback
continues to an enclosing boundary. Without a boundary, Kitex discards the instance tree and
re-raises the panic. It retains only handles to the previous top-level output for removal at
unmount or the next successful commit. The next render mounts fresh instances.

## Hooks and context

`currentComponent` is a typed `*componentState` scoped to the component invocation under
`renderMutex`. Hooks address slots in call order. Setters and subscriptions use a stable,
unpooled `componentRef`; its lock protects the target, descriptor and host reference. Disposal
disconnects the target before pooling instance storage. Hook values have their own guards.

`UseContext` walks parent instances to the nearest provider for the exact context identity,
or reads its default. Each consuming hook subscribes to that entry. Provider changes mark
consumers dirty even through memoized ancestors. Direct dirty renders and boundary retries
use the same ancestry without global stacks or captured snapshots.

## File layout

| File in `kitex` | Responsibility |
| --- | --- |
| `node.go` | Node, text, empty, element and fragment descriptors |
| `flow.go` | Mapping, grouping and conditional node selection |
| `component.go` | FC/FCC, component descriptors and registry |
| `component_key.go` | Registration-time key offsets and comparability |
| `component_state.go` | Mounted state, stable ref, current component, dirty updates and memo |
| `instance.go` | Kinds, flags, pooling, first output and anchors |
| `reconcile.go` | Render and child matching |
| `commit.go` | Host mutations, refs and effect flushing |
| `work.go` | Scheduling, locking, dirty queue and flush budget |
| `root.go` | Root lifetime and public render entry point |
| `hooks.go` | Hook state and hook APIs |
| `context.go` | Context identity, providers, scoped entries and subscriptions |
| `error_boundary.go` | Failure ownership, retry and render abort |
| `memo.go` | Subtree complexity, prop equality and function identity |
| `host.go` | Host contract and element constructors |
| `devtools.go` | Component inspection and snapshots |
