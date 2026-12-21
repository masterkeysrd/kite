---
apiVersion: warp/v1alpha1
kind: Rule
metadata:
  name: dom-engine
  description: Invariants for the logical DOM, sync phase, focus, scroll, overlays and animation
spec:
  triggers:
    globs:
      - "core/dom/**"
      - "core/animation/**"
      - "internal/dom/**"
      - "internal/render/**"
      - "internal/engine/**"
      - "internal/focus/**"
      - "internal/term/runtime/**"
      - "internal/gfx/runtime/**"
      - "*/element/**"
    useWhen: Changing DOM nodes, the frame loop, focus, scrolling, overlays or element widgets
---
Background: `docs/architecture/dom-style-events.md`, `docs/core/animation.md`. For DOM work also
load the `dom-operations` skill.

**Event boundaries**
- `dom.Host` presents a document. Resolve the GFX host with `gfx.HostOf(node)` and the
  terminal with `term.TerminalFrom(doc)`. Keep OS services out of the document.
- Host handles start capture and finish bubbling. Only document `load` omits the host.
- Host and application events target only their owner. Keep node event names distinct.
- The owning loop supplies callback scope and checkpoints, never a listener wrapper.

**Document task scope**
- Hosts own the loop and the geometry provider; the loop owns dispatch scratch and callback
  scope. Each host binds `internaldom.BindHost(doc, runtime)` once before publishing its
  document and never replaces it. `Document.Host()` is read-only. Geometry comes from
  CSSOM View methods (`GetBoundingClientRect`, `ElementFromPoint`, `Host.ViewportSize()`)
  routed through the private `internaldom.Geometry`. The document never schedules or
  dispatches by itself.
- Keep the loop internal. `internaldom.LoopFor(doc)` must not require DOM access or probe
  the host. `OwnerDocument()` and geometry queries still require DOM access.
- With `kitestrict`, DOM entry points call `assertInTask` against the loop's private
  `taskScope`. Permit initial setup, loop turns and host lifecycle tasks only. Leave the
  document idle after the loop stops. Use `-race` for overlap, never goroutine IDs or stacks.
- `Close` retains the GFX document without restoring setup access. `win.Post` and
  `win.Update` queue work for the next successful `Open`, before `load`.

**Document phases (`kitestrict`)**
- Idle rejects reads and writes while waiting, stopped or after cleanup. Setup before the
  first opening and InTask allow both. Event handlers, timers, posts, microtasks, rAF,
  Kitex commits, refs and layout effects run in task scope.
- Sync, Style, Layout and Paint allow DOM reads only, including during forced geometry
  updates. DOM mutations panic with the phase name. Restore the enclosing phase on exit.
- Keep render associations and dirty flags internal to Sync, computed caches to Style,
  fragments and scroll corrections to Layout, and surface recording and paint flags to
  Paint. Dispatch focus changes outside projection. Keep release phase checks constant-false.

**Sync phase (pre-layout)**
- Every frame starts with an explicit Sync phase that projects the logical DOM into the render
  tree. Structural changes set `NeedsSync` / `ChildNeedsSync`, which propagate to the root.
- Sync creates and removes only `render.Box` and `render.Text`. There is no `render.Block` or
  `render.Flex`: `render.Box` picks the layout algorithm from `ComputedStyle.Display`.
- Custom render objects go through `render.CustomObjectProvider`. Built-in `<port>/element`
  code never imports `internal/render` or `internal/layout`; the engine creates
  `render.Overlay` for showing popovers and resolves anchor bounds.

**Identity and adoption**
- Bind an element's identity once, at creation. Never re-point it, including on adoption and
  detach. The tree, queries and events always return that element (`TestParentIdentity`).
- Never export a field or method that reaches the storage behind an element. Embed
  `internaldom.ElementStorage` / `TextStorage` only through an unexported alias; engine code
  reaches storage through `internal/dom`, never through the public tree.
- Never wrap an existing element to add behaviour; embed `element.Custom`. Only nodes Kite
  created enter the tree (`TestRejectEmbeddedElement`).
- Dispatch resolves each path element's storage once; never call tree methods on created
  elements inside the walk (`BenchmarkDispatchEventDepth10`, 0 allocs).

**UA shadow subtree**
- Hosts attach a closed subtree with `internaldom.AttachUARoot(host, root)` in their
  constructor. Programs cannot attach one.
- `ChildNodes()`, `FirstChild()`, `LastChild()`, `Children()` and `GetElementByID()` never
  expose UA nodes.
- Engine phases (Sync, Style, Layout, Paint) walk `internaldom.LayoutChildren(n)`, never
  `n.ChildNodes()`. Never use `LayoutChildren` in author-facing code.
- Never set a UA node's identity or parent to its host. Use `internaldom.Outer(n)` only for
  what is visible outside the subtree (event targets, focus, inspection).
- UA nodes never implement `dom.Focusable`. `internaldom.IsUANode(n)` is O(1) via the
  `inUASubtree` flag.

**Focus**
- Focus state and navigation operate on the logical `dom.Node` tree, using `dom.Focusable` and
  `dom.Disableable`. Spatial navigation reads geometry from `RenderObject().Fragment()`; the
  render tree is never the source of truth for focus.
- Never write the stored focus outside the host's focus manager, which gets private
  callbacks at binding. The document's focus methods only forward to the host and hold no
  policy (`TestHostFocusTransition`).
- Never let focus land on an element that is disabled, detached, unrendered or outside the
  active scope (`TestHostFocusEligibility`). `ActiveElement()` is the visible element or the
  body fallback, never a node inside a control's closed subtree.
- Ask `IsElementFocused(el)` for real focus; `IsElementActive` includes the body fallback.

**Clipboard**
- Hosts run copy, cut and paste through `engine.RunClipboardAction`, only after a shortcut
  `keydown` (`ClipboardActionForKey`) that is unprevented and not composing, before the keyup.
  The Synthesizer never emits clipboard events.
- The action fires one trusted `ClipboardEvent` with a store mode (read-write for copy and cut,
  read-only for paste), disables it after dispatch, then writes the provider or edits the
  control unless a listener prevented it. A prevented copy or cut writes the store, never the
  selection, and never deletes. Provider calls run on a worker in submission order
  (`ClipboardQueue`); `paste` fires even on an empty clipboard or a non-editable target.
- Editable controls register `internaldom.SetEditableClipboard` on their private target. They
  never call `PreventDefault` on clipboard events and never change `ClipboardData()`. Events
  built with `event.NewClipboardEvent` are untrusted and never reach the provider or a control.

**Scroll**
- Every element has `Scroll()`, `ScrollTo(x, y)`, `ScrollBy(dx, dy)`; state is a lazy
  `*scrollState`. Programmatic scroll works on any element, but paint translates only scroll
  containers (`overflow: scroll | auto`).
- The stored offset is raw author intent; paint clamps on read. Mutations mark the render
  object `DirtyScroll`; paint clears it.

**Overlays and dialogs**
- The CSS top layer is internal: `internaldom.AddTopLayer` / `RemoveTopLayer` / `TopLayer`
  (and `TopLayerCount` / `TopLayerAt` for zero-alloc frame paths) keep it sorted by `zIndex`;
  the public document has no overlay API. `render.RenderView.Layers()` has the main tree at
  index 0 and the top-layer roots after it. Paint, hit testing and geometry make one pass over
  `Layers()` using each layer's `Offset()`; the engine writes `Port.RootOffset` into the view's
  offset after layout. Showing popovers position against their anchor via `OverlayAlgorithm` and
  `GetBoundingClientRect`, flipping sides on overflow and using best fit when both overflow.
- Overlays default to `Display: InlineBlock` so they shrink-wrap. Overlays without a custom
  positioner fall back to margin-based absolute positioning relative to the viewport.
- `element.Dialog` is the HTML `<dialog>`: closed (`display: none`) until `Show` / `ShowModal`.
  The shared algorithms live in `internal/dialog`. A modal dialog enters the top layer, the
  modal stack (`internaldom.PushModal`) and a `dom.FocusScope`. Push the scope before the modal
  so the scope saves the focus the modal makes inert, and pop the modal before the scope.

**Animation**
- `RequestAnimationFrame` callbacks are cancellable one-shots; the engine snapshots the queue
  per frame and passes one host timestamp to the whole batch.
- `animation.New` builds a Web Animations `*Animation` on the host's frame scheduler; the engine
  never owns animation state, and stepped clocks drive it with no sleeps.
- `el.Animate(keyframes, opts)` follows Web Animations. Each animation owns a style layer
  (`animLayers`, nil when idle) that `RawStyle()` merges over the author style, so layers
  compose without clobbering each other and `Cancel`, disconnect and an unfilled finish
  restore it. Only `CommitStyles` writes `rawStyle`; `Style` never clears layers.
  `GetAnimations()` and `animation.GetAnimations(doc)` list live animations.

**Accessibility**
- `dom.AriaOf`, `AccessibleName`, `AccessibleDescription` and `IsAriaHidden` read semantics from
  public attributes and implicit control state. `Document.AriaNotify` forwards to the host.
- `core/a11y` holds the port-neutral tree snapshot, action requests and announcements. The engine
  projects the tree and handles actions on the document loop; backends only publish and relay.
