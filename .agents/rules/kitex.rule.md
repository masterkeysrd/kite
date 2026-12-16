---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: kitex
  description: Kitex component constructors and reconciler threading invariants
spec:
  triggers:
    globs:
      - "kitex/**"
      - "internal/vdom/**"
      - "internal/term/vdom/**"
      - "internal/gfx/vdom/**"
    useWhen: Changing the reconciler, hooks, component constructors or VDOM adapters
---
Background: `docs/architecture/kitex-reconciler.md`.

**Phases**
- Retain one `CreateRoot` handle per mounted tree. Declare every host operation on `Host`.
- Render under `renderMutex`. Scope `currentComponent` (`*componentState`) to one invocation.
  Read context from provider ancestors. Create detached nodes only; stage flags and deletions.
- Commit under the same lock: delete, place, update props/text, set refs, refresh component refs.
- Outside the lock, clean removed instances parent first, then run layout cleanups and setups.
  Batch passive update cleanups and setups in a macrotask; drain before another render.
  Setups are child first, in sibling order.

**Component model**
- Only two constructors: `FC[P]` → `Component[P]` and `FCC[P]` → `Container[P]`
  (`NoProps = struct{}` for zero props). Call `comp()` / `cont(children...)` for zero-value
  props and `comp.Props(p)` / `cont.Props(p, children...)` otherwise.
- Hot paths are reflection-free: `keyFn` and `isSafelyComparable` are precomputed at
  registration; `PassedChildren` are passed directly (and bypass memoization when non-empty);
  `refCarrier` replaces reflection-based ref setters.

**Threading**
- Both ports use `internal/vdom`. Bind a host during setup or on the document loop.
  `Schedule` uses the cached queue, never a DOM read. Adoption refreshes the cache.
- Dirty notifications can come from any goroutine (promises, streams, timers). All shared
  state is mutex- or atomic-guarded.
- `renderMutex` serializes whole-tree work. Each root's `flushMu` guards its dirty queue,
  scheduling flag and flush guard. Keep them separate so workers can queue while the main
  thread renders.
- Clear the flush guard **inside** the critical section that proves the queue is empty
  (`finishFlush`); clearing after unlock drops concurrent updates.
- Clear each component's atomic dirty flag **before** rendering it. Run effects and cleanups
  outside `renderMutex`.
- Guard `componentState.dirty`, `hookState.value` and `componentRef` fields individually.
  Callbacks target stable, unpooled `componentRef` values or boundary failures. Disconnect those
  targets before pooling tree storage.

**Descriptor review**
- Check text, empty, element, fragment, component, provider and boundary descriptors for
  declaration data only: type, key, props, declared children, static metadata and source.
- Keep host references, parents, children of mounted occurrences, hooks, memo decisions,
  context entries, subscriptions, active branches and failure ownership on instances only.
- Never pool descriptors, use them as occurrence keys or mutate them during reconciliation.
