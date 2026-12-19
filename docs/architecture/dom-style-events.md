---
title: DOM, Style & Events
description: Three-tree separation, closed UA shadow subtrees, sparse four-layer style resolution, event propagation, and focus management.
---

To keep author APIs ergonomic without coupling application state to layout geometry or paint buffers, Kite separates UI state into three independent trees joined only by the engine (ADR-028). Styling and event dispatch then operate across those boundaries using web-standard semantics.

![Separation between logical DOM, render tree, and immutable layout fragments](../assets/architecture/trees.svg)

## Logical DOM, Identity, and UA Shadow Subtrees

`core/dom` defines the contracts for documents, elements, text, listeners and selection.
`internal/dom` implements the logical tree. The ports construct documents with their own
body elements, without registering an implementation. Neither DOM package imports style,
layout or render packages. `Host.Layout()` returns the engine's `dom.Layout`. `dom.LayoutOf(node)`
accepts a node or document and returns nil without a host or provider. Like browser layout
queries, `GetBoundingClientRect` can refresh pending layout. Read geometry on the host loop.

The host binds its document once before publication and owns the dispatcher, listener scope,
scheduler and geometry provider. `Document.Host()` reads that permanent `dom.Host` link.
A standalone document without a host returns nil.
The host binds its runtime services alongside the document. Internal code can read the
scheduling link while the document is idle. Reading a node's `OwnerDocument()` requires
DOM access.

Schedule document work with `Post` or `Update` on GFX handles, or `Scheduler()` or
`PostMacro` on the terminal app. Register `stop` or `close` listeners before shutdown;
these events are not replayed for late listeners.

Every `dom.Element` retains a stable `outer` back-pointer (ADR-0036). When a high-level widget wraps a lower-level element, adoption ensures `event.Target()`, `GetElementByID()`, and `RenderObject.Node()` always return the outermost user-visible wrapper. That pointer is never reset to `nil` on detach, keeping element identity stable even after removal from the document.

Compound and replaced controls — `<input>`, `<textarea>`, `<select>`, `<checkbox>`, `<radio>`, and GFX `<progress>` — construct their internal presentation inside a closed **UA Shadow Subtree** attached via `internaldom.AttachUARoot(control, root)`. Author-facing traversal methods (`ChildNodes()`, `FirstChild()`, `LastChild()`, `Children()`, and `GetElementByID()`) never expose UA nodes, and `internaldom.IsUANode(n)` answers membership in $O(1)$ via a flag on `baseNode`. Every node inside the UA subtree has its `outer` pointer retargeted to the host control so user events collapse cleanly to the control itself, and UA nodes never implement `dom.Focusable`. Engine phases (Sync, Style, Layout, and Paint) walk `internaldom.LayoutChildren(n)` to visit public children and UA internals uniformly, while text inputs across both ports share Unicode editing, selection, and caret scrolling through `internal/text` (ADR-013).

## Document task scope

With `-tags kitestrict`, the terminal and GFX loops enforce access per document:

- **Idle**: reads and writes panic while the loop waits or is stopped, including after cleanup.
- **Setup** before the first opening and **InTask**: reads and mutations are allowed.
  Tasks include event handlers, timers, posts, microtasks, animation frame callbacks and
  host lifecycle work. Kitex commits and synchronous layout effects run in task scope.
- **Sync**, **Style**, **Layout** and **Paint**: hooks can read the DOM. Changing structure,
  attributes, styles, text, selection, focus or scroll offsets panics with the phase name.
  Geometry queries that force rendering use the same phases and restore the caller's scope.
  Render objects, dirty flags, caches and layout-derived scroll corrections are engine state.

The checks do not identify goroutines. Use `-race` to detect overlapping access during a
turn. Release builds omit the checks.

A GFX window retains its document across `Close` without returning to setup. `win.Post`
and `win.Update` queue work while closed. The next successful `Open` drains those tasks
in order before dispatching `load`.

## Scrolling, Overflow Clipping, and Overlays

Scroll state lives on the logical DOM through a lazy `*scrollState` pointer allocated on first use (ADR-012). Every `dom.Element` exposes `Scroll()`, `ScrollTo(x, y)`, and `ScrollBy(dx, dy)` and marks its render object `DirtyScroll` on mutation. Calling these methods is valid on any element, because the stored offset represents raw author intent; during Paint, the engine only applies scroll translation when computed `OverflowX` or `OverflowY` is `Scroll` or `Auto`, clamping the offset on read against actual content bounds without overwriting the stored value.

Overflow clipping happens during paint after a fragment draws its own background and border
onto the unclipped parent surface. A node's overflow setting never clips its own border-box.
On each non-`Visible` axis, descendant painting and hit testing clip to the padding box
excluding reserved scrollbar gutters. The scroll extent includes the end padding, so it is
visible after the last item at maximum scroll. On a `Visible` axis the clip spans the full
surface extent. GFX clips a rounded scroll container's descendants and scrollbars to
its inner border curve. A second, square clip excludes the gutters from descendant
painting. Scrollbar tracks stop before the corner curves and the opposite lane.
On Terminal, `PaintEngine.resolveBorders` runs once on
the root `Surface` after the entire tree paints, never on a clipped sub-surface. It joins
compatible neighbors only if both border cells were painted under computed `BorderCollapse`.

Out-of-flow popups, tooltips, and modals register with `Document.ShowOverlay` and `HideOverlay`, which maintain a list sorted by `zIndex` (ADR-008). Anchored overlays (`dom.AnchoredOverlay`) default to `Display: InlineBlock` so they shrink-wrap to content instead of triggering false horizontal overflows. At layout time, `OverlayAlgorithm` positions them relative to their anchor's `GetBoundingClientRect()`, flipping to the opposite side when they overflow the viewport and falling back to best-fit placement (the side with the most room) when both sides overflow. Modal dialogs pair this overlay layer with a `dom.FocusScope` so keyboard focus stays trapped inside the dialog until dismissed.

## The Detached Render Tree

The render tree in `internal/render` sits between the logical DOM and LayoutNG without polluting `core/dom`. Each engine owns a `map[dom.Node]render.Object` lookup table, while each `render.Object` holds a back-pointer to its source DOM node. During Sync, the engine creates unified `render.Box` and `render.Text` objects — plus `render.Overlay` for `dom.AnchoredOverlay` nodes — rather than maintaining separate render types per display mode. Each object holds its resolved `style.Computed` snapshot alongside fine-grained dirty flags (`NeedsSync`, `ChildNeedsSync`, `DirtyStyle`, `DirtyLayout`, `DirtyScroll`) so style-only or scroll-only mutations skip unnecessary phases.

## Sparse Styles and the Four-Layer Cascade

Both `term/style` and `gfx/style` express author declarations using a sparse `Optional[T]` wrapper (`style.Some(val)`), cleanly distinguishing an unset property from an explicit zero value such as `0` padding or transparent color. During Stage 4, `internal/styler` flattens each dirty node into a raw `style.Computed` struct by evaluating four cascade layers from weakest to strongest (ADR-010):

![Style cascade precedence and DOM event propagation](../assets/architecture/cascade-events.svg)

1. **Inherited values** carried down from the parent's `style.Computed` (such as text color and typography traits).
2. **`DefaultStyle()`**, supplying author-overridable element defaults.
3. **`RawStyle()`**, applying author declarations along with matching `PseudoState` rules (`:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:checked`, `:indeterminate`, `:disabled`, and `::selection`). Pseudo-rules resolve on both `DefaultStyle()` and `RawStyle()`.
4. **`IntrinsicStyle()`**, enforcing UA-mandated constraints (such as `Display: InlineBlock` or `OverflowX: Clip` on replaced controls) tagged `OriginUserAgent` so author styles cannot break widget invariants. UA-mandated styles always live on the element via `IntrinsicStyle()`, never hard-coded inside render objects.

Elements of the same type share one read-only default and intrinsic style; an element whose defaults depend on its own state (a checkbox's checked mark, an image's size) replaces the pointer with its own copy rather than writing through it.

`style.Computed` is comparable in both ports. The resolver interns it: nodes with equal
values share one `*Computed`, text nodes reuse their parent's, and a node whose values
stay the same keeps its pointer. Engine code copies shared values before changing them.
Grid track lists and backdrop filters use interned handles (`GridTracks`, `BackdropFilterRef`)
so that equal content compares equal.

On the document loop, call `host.GetComputedStyle(n)` for a copy of the port's resolved
style. It may refresh pending style and layout and returns `false` when no style exists.
With only a node, use `gfx.HostOf(n)` or `term.TerminalFrom(n.OwnerDocument())` to
find its host. Neither the logical document nor `dom.Layout` exposes computed style.

Both ports serialize declared pseudo-rules under `"Pseudo"` in `Style.MarshalJSON()` and
implement `inspector.PseudoTarget` for `:hov` forcing. Forced states clear when the last
KDP Inspector subscriber disables inspection or disconnects.

## Event Propagation, Focus, and Clipboard

Raw host events arriving between frames are buffered and coalesced in Stage 1 (ADR-015) so bursty pointer moves and scroll wheels do not trigger redundant work. Each port's `Synthesizer` converts coalesced input — terminal sequences via `ultraviolet` on Terminal, or OS/canvas events from a `gfx/backend` implementation on GFX — into typed `core/event` structs paired with their destinations. Dispatch sets the target and context, not synthesis.

`core/dom` defines the event and listener contracts that applications use as `event.Event`, `event.EventTarget` and `event.Listener`. `core/event` builds UI and custom events on the base in `internal/dom`, which stores listeners and walks paths without importing UI events. The host routes wheel scrolling between propagation steps, queues scroll notifications and dispatches selection changes immediately. A detached document reports neither change. The runtime dispatches `load` locally on the document.

Capture starts at the `dom.Host` handle and passes through its document to the target.
Bubbling goes back through the document to the handle, never to the application or an
opener. Document `load` stops at the document. Host events, including `resize`, `activate`,
`deactivate` and `closerequest`, target the handle alone. Application events target the
application alone. A parentless overlay continues through its anchor without changing
`Target()`. Only a closed control subtree retargets events to its host. `StopPropagation()`
stops propagation. `PreventDefault()` cancels the default action except in a passive
listener. Passive mode lasts through the listener's microtask checkpoint
(see [Events and focus](../core/events-and-focus.md)).

Keyboard focus in `internal/focus` operates strictly on the logical DOM using `dom.Focusable` and `dom.Disableable`. Because `focus.Manager` traverses public `Children()`, closed UA shadow subtrees are invisible to tab order automatically without special cases. When directional spatial navigation runs, `focus.Manager` reads candidate geometry from `RenderObject().Fragment()` rather than treating the render tree as a source of truth.

Both runtimes use `internal/engine` for clipboard and drag defaults. The document stores
selection ranges. The host passes the hit node to the drag handler to check for disabled
controls, then uses layout to find the text offset after dispatch. Canceling the press
prevents a drag; release ends it even outside the document.

The host lists clipboard formats before dispatching paste. It reads only offered plain
text, and only if the input contains no data. `Formats()` includes the input formats;
`Read(mime).Then` delivers other data on the dispatching loop when requested.
After copy or cut dispatch, the host writes the listener's item if
prevented, otherwise the document selection as plain text. The focused editable owns cut
deletion and inserts unprevented paste text. See [Clipboard](../platforms/clipboard.md).

Continue to [Layout Engine (LayoutNG)](./layout.md) to see how `render.Box` objects turn `style.Computed` into immutable geometry, or jump back to [Overview & Pipeline](./index.md).
