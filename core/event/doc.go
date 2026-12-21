// Package event defines Kite's UI events. Use [New] for a plain event,
// [NewCustom] to carry detail or embed [BaseEvent] in a typed event. Register
// listeners and dispatch these events through [EventTarget].
// The package re-exports listener contracts and options from core/dom,
// buttons from core/mouse and common modifiers from core/key.
// Every event reports Cancelable, Composed, ComposedPath, IsTrusted and
// TimeStamp. StopPropagation finishes the current target; only
// StopImmediatePropagation skips its remaining listeners.
// Focus moves dispatch blur, focusout, focus and focusin in that order.
// [EventBeforeInput] is cancelable unless it reports IsComposing; canceling it
// leaves the value unchanged and suppresses [EventInput]. Both carry an
// [InputEvent] with an [InputType], Data and IsComposing.
// [CompositionEvent] carries preedit clauses from core/composition. Its
// compositionstart is cancelable and holds the selected text in Data; the
// commit reports a non-cancelable insertCompositionText edit before
// compositionend, which already sees the final value.
// [ClipboardEvent] carries a [datatransfer.DataTransfer] through
// ClipboardData. Author-made events are untrusted and never reach the system
// clipboard or a control. The host's copy, cut and paste carry a read-write
// store for copy and cut and a read-only one for paste, then disable it once
// dispatch ends. Preventing the event suppresses the host's default action;
// a prevented copy or cut writes the store instead of the selection.
// [ClipboardChangeEvent] is the W3C clipboardchange event. A host fires it on
// its clipboard, not on the document, and it does not bubble. Types lists the
// mandatory formats of the new content, ChangeID returns the 128-bit change
// identifier as a number and ChangeIDBytes as big-endian bytes; compare the
// bytes to ignore a repeated delivery of one change. A strict host fires it
// only after the user has interacted with the window.
// [PointerEvent] embeds [MouseEvent]. Hosts fire each pointer event before
// its compatibility mouse event: pointerover, pointerenter, pointerdown,
// pointermove, pointerup, pointerout and pointerleave precede the matching
// mouse event. Preventing pointerdown holds back mousedown, mousemove, mouseup
// and the hover mouse events until the press ends; pointer events and click
// still fire. An element that calls SetPointerCapture receives every event of
// that pointer, so its pointer events and compatibility mouse events keep
// arriving outside its bounds. The capture starts at the pointer's next event
// with gotpointercapture and ends on release, or when the element leaves the
// document, with lostpointercapture; an abandoned gesture reports
// pointercancel.
// [DragEvent] embeds [MouseEvent] and carries a [datatransfer.DataTransfer]
// through DataTransfer. A host starts a drag when the pointer travels past a
// threshold from a press on an element whose Draggable is true, and fires
// dragstart, drag, dragenter, dragover, dragleave, drop and dragend. Only a
// prevented dragover marks a drop target. The store is read-write in
// dragstart, protected in the other events, read-only in drop and disabled
// afterwards. A prevented dragstart cancels the drag, and Escape or window
// blur ends it with a drop effect of none. Files dragged in from the
// operating system fire the same events without dragstart or dragend: the
// protected store lists their types, including "Files", and drop delivers
// each *blob.File through Files. Author-made drag events are untrusted and
// never start or finish a drag.
// The DOM builds the event path and invokes each listener on its owning loop.
package event
