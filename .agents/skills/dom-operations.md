---
apiVersion: warp/v1alpha1
kind: Skill
metadata:
  name: dom-operations
  description: Instructions for managing the logical DOM tree, implementing lifecycle hooks, and respecting the adoption registry (ADR-0036).
  displayName: DOM Operations
---

# DOM Operations Skill

When working within the `dom` package or manipulating the Kite document structure, you must adhere to the following strict rules:

## 1. The Logical Tree Only
The `dom` package models the logical node tree. It does **not** handle layout geometry, computed styles, or drawing. 
* DOM nodes (`dom.Node`, `dom.Element`) may carry a reference to a `render.Object` (`SetRenderObject`), but they do not execute rendering logic.
* **Semantic State:** The DOM owns interactive semantics. Properties like `Focusable()` and `Disabled()` belong to `dom.Element` or specific `dom.Focusable` interfaces, not to `render.Object`.

## 2. Synchronization Flags
The DOM manages structural lifecycle signals. Do not manually create or swap `render.Object`s inside elements.
* If you call `AppendChild()` or `RemoveChild()`, the DOM element must flag itself as `NeedsSync = true` and bubble `ChildNeedsSync = true` up to the root.
* The engine will pull this flag during the `Sync Phase` to create, prune, and rewire the render objects automatically.

## 2. Element Identity
An element is one object. Its identity is bound once, when it is created.
* `Parent()`, `GetElementByID()`, selectors, `e.Target()` and `e.CurrentTarget()` return the element the program created. There is no `Unwrap()` and no `EventTarget()` conversion.
* Appending adopts an element into the document without changing its identity; detaching keeps it too.
* Define a new element by embedding `element.Custom` from the port and calling one initializer once: `Init(self, tag)` for a detached element that is adopted on append, or `InitIn(doc, self, tag)` when the element needs its document before it is attached. A struct that only embeds `dom.Element` is not a tree node and is rejected by `AppendChild`, `InsertBefore` and `ReplaceChild`.
* Inside a control's closed subtree, nodes keep their own identity and real parent; listeners outside the control see the control as the target.

## 3. Node Lifecycle Hooks
Types implementing the `Lifecycle` interface receive `OnConnected` and `OnDisconnected` callbacks.
* **OnConnected**: Fired in pre-order (parent before children) during the attach walk. `IsConnected()` will be true.
* **OnDisconnected**: Fired in post-order (children before parent) during the detach walk.
* **Constraint**: You may perform self- and descendant-mutations inside these callbacks. Ancestor-mutations will panic.

## Code Snippet Example
When creating a custom element (`element` is `term/element` or `gfx/element`):
```go
type MyWidget struct {
    element.Custom[MyWidget]
}

func NewMyWidget() *MyWidget {
    w := &MyWidget{}
    w.Init(w, "my-widget") // binds the identity; call once
    return w
}

// Optional: default styles and lifecycle.
func (w *MyWidget) DefaultStyle() style.Style { return style.S().Display(style.DisplayBlock) }
func (w *MyWidget) OnConnected()              {}
func (w *MyWidget) OnDisconnected()           {}
```
