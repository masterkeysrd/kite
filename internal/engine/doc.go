// Package engine runs the host loop and rendering pipeline for both ports.
// The loop owns dispatch buffers, listener scope and task context. It coalesces
// document selection changes into a queued task. Its outermost callback
// returns to a guarded microtask checkpoint. A due frame delivers continuous
// input from reusable sample buffers, runs resize and scroll notifications,
// advances animations and runs a snapshot of frame callbacks before rendering.
//
// [RunClipboardAction] runs the W3C copy, cut and paste actions after a
// shortcut keydown goes unprevented: it fires the trusted clipboard event on
// the host loop, then writes the clipboard or edits the target control unless
// a listener prevented it. [SelectionDrag] uses the host layout after mouse
// dispatch to update the document's selection; it skips presses on draggable
// elements. [DragSession] runs the in-app drag-and-drop state machine for a
// host: it arms on a press, starts after the pointer travels its threshold,
// fires the drag events with a protected data store and swallows the mouse
// events of the gesture. Its External methods accept drags from outside the
// app. When the pointer leaves the viewport, a host that set Outbound hands
// the drag to the OS and the session waits for FinishOutbound.
//
// Sync projects the DOM
// into a render tree, Style resolves computed styles, and Layout builds fragments.
// Paint records the fragments into a port surface and Commit submits it. If the
// target has no surface available, the frame stays pending for the next iteration.
// The pipeline's DocumentLayout provides geometry, text positions and hit testing
// against the document and its overlays, forcing layout when necessary.
package engine
