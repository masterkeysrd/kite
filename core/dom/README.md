# Package dom

Package `dom` implements the logical node tree for Kite. It is responsible for modeling the structure of the document and its semantic state.

## 🏛 Architecture

The `dom` package is strictly separated from layout and rendering logic:
1. **Logical Tree Only:** `dom` nodes model the hierarchy and semantic state (`Focusable()`, `Disabled()`). They do **not** contain layout algorithms or drawing logic.
2. **Synchronization Flags:** Changes to the DOM structure trigger synchronization flags (`NeedsSync`, `ChildNeedsSync`) that the engine uses to update the render tree during the Sync Phase.
3. **Element Identity:** An element is one object. Its identity is bound once, when it is created; tree traversal, queries and events return that element, and adoption or detachment keeps it.

## 🔑 Key Interfaces

### Node
The base interface for every node in the tree. It provides methods for tree traversal (`Parent`, `FirstChild`, `NextSibling`, etc.) and management of the associated `render.Object`.

### Element
Extends `Node` with identity attributes like `TagName` and `ID`.

### Selection & Range (ADR-022)
Represents text selection state within the document.
- **Range:** Defines a segment of text between a start and end point.
- **Selection:** Managed by the `Document`, holds the active ranges. Its host queues one `selectionchange` task while a notification is pending, as in HTML.

### SpatialCaret & Direction (ADR-045)
Governs hybrid caret-level navigation and boundary-crossing focus transitions.
- **Direction:** Enum for the four cardinal directions (`DirectionUp`, `DirectionDown`, `DirectionLeft`, `DirectionRight`).
- **SpatialCaret:** Implemented by elements that support character-level caret navigation (`MoveCaret(dir)` reports when the boundary is reached; `ResetCaret(dir)` re-enters from a direction).

### Disableable
Indicates that an element can be semantically disabled (`IsDisabled`, `SetDisabled`).

### Focusable
Indicates that an element can receive keyboard focus (`IsFocusable`, `Focus`, `Blur`).

`Document.ActiveElement()` returns the visible focused element or, when nothing is focused, the body (nil only when there is no body). `IsElementActive(el)` includes that fallback; `IsElementFocused(el)` reports actual focus. Both return false for nil. Request changes through `el.Focus()` and `el.Blur()`. The document asks its host to move focus and manage scopes.

### FormControl
Indicates that an element acts as a form control exposing a `Name()` and `Value()` for form collection.

## 🔄 Lifecycle Hooks

Nodes can implement the `Lifecycle` interface to receive notifications when they enter or leave the live tree:
* **OnConnected:** Fired in pre-order during the attach walk.
* **OnDisconnected:** Fired in post-order during the detach walk.

## 🔗 Connection and Adoption

* **Connected State:** A node is "connected" when it is reachable from the `Document` root.
* **Adoption:** Appending an element created for another document moves it into the new one without changing its identity. Programs define their own elements by embedding `element.Custom` from a port.

## Examples

- [`examples/term/widgets`](../../examples/term/widgets/) and [`examples/gfx/widgets`](../../examples/gfx/widgets/) build DOM trees through each port's elements.

## Learn more

- [Core concepts](../../docs/getting-started/concepts.md)
- [DOM, style and events architecture](../../docs/architecture/dom-style-events.md)
- [Events and focus](../../docs/core/events-and-focus.md)
