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
      - "internal/term/vdom/**"
      - "internal/gfx/vdom/**"
    useWhen: Changing the reconciler, hooks, component constructors or VDOM adapters
---
Background: `docs/architecture/kitex-and-tooling.md`.

**Component model**
- Only two constructors: `FC[P]` → `Component[P]` and `FCC[P]` → `Container[P]`
  (`NoProps = struct{}` for zero props). Call `comp()` / `cont(children...)` for zero-value
  props and `comp.Props(p)` / `cont.Props(p, children...)` otherwise.
- Hot paths are reflection-free: `keyFn` and `isSafelyComparable` are precomputed at
  registration; `PassedChildren` are passed directly (and bypass memoization when non-empty);
  `refCarrier` replaces reflection-based ref setters.

**Threading**
- `MarkDirty` can come from any goroutine (promises, streams, timers). All global reconciler
  state is mutex- or atomic-guarded.
- `renderMutex` serializes whole-tree work. Each root's `flushMu` guards its dirty queue,
  scheduling flag and flush depth. Keep them separate so workers can queue while the main
  thread renders.
- Clear the flush guard **inside** the critical section that proves the queue is empty
  (`finishFlush`); clearing after unlock drops concurrent updates.
- `ClearDirty` runs **before** `ReRender`; clearing afterwards loses flags raised during render.
- Per-component state reachable from callbacks (`ComponentNode.dirty`, `hookState.value`,
  `componentRef.node`) is individually guarded. Don't cache it in unsynchronized locals shared
  across goroutines.
