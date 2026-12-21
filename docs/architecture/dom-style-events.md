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
layout or render packages. Geometry follows CSSOM View: `Element.GetBoundingClientRect`,
`GetClientRects`, `ClientTop/Left/Width/Height`, `ScrollWidth/Height` and `ScrollIntoView`,
`Range.GetBoundingClientRect` and `GetClientRects`, `Document.ElementFromPoint`,
`ElementsFromPoint` and `CaretPositionFromPoint`, and `Host.ViewportSize()`. Like browser
layout queries they can refresh pending layout, so read geometry on the host loop.

`Host.NewMutationObserver`, `NewResizeObserver` and `NewIntersectionObserver` create observers
that run on the host loop. `MutationObserver` records `childList`, `attributes` (with
`AttributeFilter` and old values) and `characterData` changes, optionally over a subtree,
and delivers them in a microtask; `TakeRecords` drains early and `Disconnect` stops. `ResizeObserver`
reports content, border and device-pixel boxes after layout and before paint, re-running
layout in the same frame and skipping targets that are not deeper than the previous delivery
so it always terminates. `IntersectionObserver` clips each target through its overflow
ancestors and the root plus `RootMargin`, and fires on `Thresholds` crossings.

`CreateDocumentFragment` groups detached nodes. Inserting the fragment moves its
children in order, leaving the fragment empty. `Children` skips text; `ChildNodes`
includes it. `QuerySelector` and `QuerySelectorAll` search public descendants only.
Use `Matches` to test the element itself and `Closest` to include its ancestors.
Selectors support type, universal, ID, class and attribute tests, compounds,
descendant, child and sibling combinators, and comma-separated lists.

`GetRootNode` and `CompareDocumentPosition` follow logical parent links, not overlay
or render order. `AdoptNode` detaches the original; `ImportNode` copies into the
receiving document. Both return nil for document input. `CloneNode(true)` copies
public descendants. Built-ins create fresh controls; custom elements fall back to
plain elements. Listeners, focus and overlay registrations stay with the original.
`DocumentElement` is the first element child, not necessarily `Body`. `HasFocus`
reports the focus state recorded by the host on the document loop. Unhosted
documents report false.

The host binds one immutable `internal/dom.Runtime` to the document before publication.
`Document.Host()` returns the public event target, or nil on an unhosted document. The
runtime owns the geometry provider. Its loop lends dispatch the path and listener buffers,
callback scope and task context. Nested dispatch reserves separate buffer suffixes. Unhosted
trees borrow buffers from a bounded pool, never from a shared document.

`LoopFor` can read the scheduling link while the document is idle. Reading a node's
`OwnerDocument()` requires DOM access, so adoption refreshes the loop cached by a Kitex root.

Schedule document work with `Post` or `Update` on GFX handles, or `Scheduler()` or
`PostMacro` on the terminal app. Register `stop` or `close` listeners before shutdown;
these events are not replayed for late listeners.

Kite binds a node's identity once, at creation. A plain node represents itself.
For a built-in element or a type embedding `element.Custom`, tree links, queries,
render objects and events use the created element. Adoption changes its owner,
not its identity. Ports embed `internaldom.ElementStorage` or `internaldom.TextStorage`
under a private name so only the public contract's methods are promoted.

Built-in controls attach a closed **UA shadow subtree** with
`internaldom.AttachUARoot(control, root)`. Public traversal and ID lookup skip
its nodes. Inside, each node retains its own identity and real parent.
`internaldom.Outer` resolves the visible control for hit testing and dispatch
outside the subtree. `internaldom.IsUANode` checks membership in constant time.
Sync, Style, Layout and Paint use `internaldom.LayoutChildren` to include private
children. Text inputs share editing, selection and caret scrolling via `internal/text`.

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

Out-of-flow popups, tooltips, and modals join the internal top layer (`internaldom.AddTopLayer` / `RemoveTopLayer`) through popovers and dialogs. It is sorted by `zIndex`, and `RenderView.Layers()` puts the main tree first and the top-layer roots after it. Open popovers become anchored overlays: the engine gives them a `render.Overlay` that reads the CSS anchor positioning of the style (`PositionArea`, `PositionTryFallbacks`) and the anchor named by `PositionAnchor` or the popover's `Source`. At layout time, `OverlayAlgorithm` positions them relative to their anchor's `GetBoundingClientRect()`, flipping to the opposite side when they overflow the viewport and falling back to best-fit placement (the side with the most room) when both sides overflow. A modal `<dialog>` pairs the top layer with the document's modal stack, which makes everything outside it inert, and a `dom.FocusScope`, so keyboard focus stays trapped inside the dialog until it closes.

## The Detached Render Tree

The render tree in `internal/render` sits between the logical DOM and LayoutNG without polluting `core/dom`. Each engine owns a `map[dom.Node]render.Object` lookup table, while each `render.Object` holds a back-pointer to its source DOM node. During Sync, the engine creates unified `render.Box` and `render.Text` objects — plus `render.Overlay` for showing popovers — rather than maintaining separate render types per display mode. Each object holds its resolved `style.Computed` snapshot alongside fine-grained dirty flags (`NeedsSync`, `ChildNeedsSync`, `DirtyStyle`, `DirtyLayout`, `DirtyScroll`) so style-only or scroll-only mutations skip unnecessary phases.

## Sparse Styles and the Four-Layer Cascade

Both `term/style` and `gfx/style` express author declarations using a sparse `Optional[T]` wrapper (`style.Some(val)`), cleanly distinguishing an unset property from an explicit zero value such as `0` padding or transparent color. During Stage 4, `internal/styler` flattens each dirty node into a raw `style.Computed` struct by evaluating four cascade layers from weakest to strongest (ADR-010):

![Style cascade precedence and DOM event propagation](../assets/architecture/cascade-events.svg)

1. **Inherited values** carried down from the parent's `style.Computed` (such as text color and typography traits).
2. **`DefaultStyle()`**, supplying author-overridable element defaults.
3. **`RawStyle()`**, applying author declarations along with matching `PseudoState` rules (`:hover`, `:focus`, `:focus-visible`, `:focus-within`, `:active`, `:checked`, `:indeterminate`, `:disabled`, `:valid`, `:invalid`, `:user-invalid`, and `::selection`). Pseudo-rules resolve on both `DefaultStyle()` and `RawStyle()`.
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
find its host. Neither the logical document nor the geometry queries expose computed style.

Both ports serialize declared pseudo-rules under `"Pseudo"` in `Style.MarshalJSON()` and
implement `inspector.PseudoTarget` for `:hov` forcing. Forced states clear when the last
KDP Inspector subscriber disables inspection or disconnects.

## Event Propagation, Focus, and Clipboard

Raw host events arriving between frames are buffered and coalesced in Stage 1 (ADR-015) so bursty pointer moves and scroll wheels do not trigger redundant work. Each port's `Synthesizer` converts coalesced input — terminal sequences via `ultraviolet` on Terminal, or OS/canvas events from a `gfx/backend` implementation on GFX — into typed `core/event` structs paired with their destinations. Dispatch sets the target and context, not synthesis.

`core/dom` defines the event and listener contracts that applications use as `event.Event`, `event.EventTarget` and `event.Listener`. `core/event` builds UI and custom events on the base in `internal/dom`, which stores listeners and walks paths without importing UI events. The host routes wheel scrolling between propagation steps and delivers scroll notifications after resize steps. Selection changes immediately, but the loop queues one `selectionchange` task per document until delivery starts. The pending flag clears before dispatch so a listener can queue the next task. An unhosted document reports neither change. The runtime dispatches `load` locally on the document.

Capture starts at the `dom.Host` handle and passes through its document to the target.
Bubbling goes back through the document to the handle, never to the application or an
opener. Document `load` stops at the document. Host events, including `resize`, `activate`,
`deactivate` and `closerequest`, target the handle alone. Application events target the
application alone. A parentless overlay continues through its anchor without changing
`Target()`. Only a closed control subtree retargets events to its host. `StopPropagation()`
finishes the current target and stops delivery to others; `StopImmediatePropagation()`
also skips that target's remaining listeners. `Cancelable()`, `Composed()`,
`ComposedPath()`, `IsTrusted()` and `TimeStamp()` describe every event.
`Host.NewEventTarget()` creates a standalone target, and `Host.NewAbortController()`,
`AbortedSignal`, `TimeoutSignal` and `AnySignal` create signals that detach listeners
registered with `dom.WithSignal`. Failures wrap `dom.Error` constants (the
`DOMException` names) for `errors.Is`. `PreventDefault()` cancels the default action except in a passive
listener. Passive mode lasts through the listener's microtask checkpoint
(see [Events and focus](../core/events-and-focus.md)).

The document records the visible focused element or nil. `ActiveElement()` falls back to the
body. `IsElementActive` includes this fallback; `IsElementFocused` checks actual focus.
At binding the document gives the host's `focus.Manager` private callbacks to read and write
stored focus. The manager checks `dom.Focusable`, `dom.Disableable`,
scope membership and a live rendered predicate supplied by the runtime. Tab visits public
children only. Spatial navigation reads bounds through `GetBoundingClientRect`.
Before unlinking a focused subtree the document notifies the manager, which focuses the
nearest eligible ancestor or clears focus. Each transition records the new element before
`blur`, `focusout`, `focus` and `focusin`; focus moved during `blur` redirects the
transition. The terminal handles caret movement itself.

Text editing dispatches a cancelable `beforeinput` before the value changes and a
non-cancelable `input` after it; both carry an `InputEvent` with `InputType`, `Data`
and `IsComposing`. IME sessions dispatch `compositionstart`, `compositionupdate` and
`compositionend` around composing edits, with the commit visible at `compositionend`.

`Visibility`, `PointerEvents` and `UserSelect` in both style packages feed these
paths: hidden boxes keep layout but skip paint, focus and hits; `pointer-events: none`
lets hits fall through; and `user-select` filters `Selection.String()` only.
Caret geometry and selectability queries stay internal to `internaldom.Runtime`, whose
`Geometry` backs the public CSSOM View methods.

Both runtimes use `internal/engine` for clipboard and drag defaults. The document stores
selection ranges. The host passes the hit node to the drag handler to check for disabled
controls, then uses layout to find the text offset after dispatch. Canceling the press
prevents a drag; release ends it even outside the document.

The `Synthesizer` also owns Pointer Events Level 3 for the mouse: each raw mouse input
becomes a `PointerEvent` followed by its compatibility mouse event, and a prevented
`pointerdown` suppresses the compatibility events until release. Element pointer capture
lives in the same type. `SetPointerCapture` records a pending target that becomes active
when the pointer's next event is processed, after which every pointer and mouse event of
that pointer is retargeted to the captured element. Release, removal from the document
(`CaptureLeaving`) or `pointercancel` ends it with `lostpointercapture`. Capture is
resolved before the hover walk, so captured moves do not fire hover transitions on the
elements the pointer crosses.

`internal/engine.DragSession` runs HTML drag and drop for both hosts. A press on a
`Draggable` element arms it, travel past the threshold fires `dragstart`, and each later
mouse move fires `drag`, the `dragenter`/`dragleave` boundary and `dragover`; the session
consumes these mouse events and the pointer events of the gesture. Its
`core/datatransfer` store switches between read-write (`dragstart`), protected,
read-only (`drop`) and disabled as the events fire. Escape or window blur cancels the
drag with a drop effect of none. External file drags enter through the same session:
`backend.RawDropEvent` phases (`DropEnter`, `DropOver`, `DropLeave`, `DropPerform`)
become `ExternalEnter`, `ExternalOver`, `ExternalLeave` and `ExternalDrop`, which fire
the drag events with a store holding `*blob.File` values whose payload loads lazily.

Clipboard events carry a `core/datatransfer.DataTransfer` through
`ClipboardEvent.ClipboardData()`. Its store has four modes: read-write while `copy` and
`cut` dispatch, read-only while `paste` dispatches, protected (types only) when the system
clipboard changed during a paste, and disabled once dispatch ends. Strings and
`core/blob` files live in the same ordered list, and listeners can never raise the mode.

The host snapshots the clipboard formats before dispatching paste and fills the store
with `text/plain`, `text/html` and `text/uri-list` strings and `image/png` as a file.
After copy or cut dispatch, the host writes the store if a listener prevented the event.
Otherwise it writes the document selection as `text/plain`, plus a `text/html` form when the
selection carries bold, italic, underline, strikethrough or block formatting. That
serializer reads resolved styles through each port and emits no colors or fonts. The
focused editable owns cut deletion and inserts unprevented paste text.

The asynchronous Clipboard API is separate from these events. Each host owns a
`core/clipboard.Clipboard`, an event target whose `Read`, `ReadWith`, `ReadText`, `Write`
and `WriteText` run provider calls on workers and settle their promises on the host loop.
`Read` returns lazy items that load a payload only in `GetType`, which rejects when the
clipboard changed after the read. `text/html` passes through
`internal/htmlsanitize` on every read and write unless `ReadOptions.Unsanitized` names it.
When the system clipboard changes while the host has focus, the host fires a
`ClipboardChangeEvent` on that clipboard with the mandatory types and a change ID. A host
policy decides which of these calls it grants: the default trusts the app, and a strict
host (`AppConfig.StrictClipboard`, `term.WithStrictClipboard`) requires system focus,
five seconds of transient user activation for reads and writes, and sticky activation for
`clipboardchange`. See [Clipboard](../platforms/clipboard.md).

Continue to [Layout Engine (LayoutNG)](./layout.md) to see how `render.Box` objects turn `style.Computed` into immutable geometry, or jump back to [Overview & Pipeline](./index.md).
