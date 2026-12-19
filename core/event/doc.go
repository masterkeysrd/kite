// Package event defines Kite's UI events. Use [New] for a plain event,
// [NewCustom] to carry detail or embed [BaseEvent] in a typed event. Register
// listeners and dispatch these events through [EventTarget].
// The package re-exports listener contracts and options from core/dom,
// buttons from core/mouse and common modifiers from core/key.
// [CompositionEvent] carries preedit clauses from core/composition.
// Copy, cut and paste bubble as [ClipboardEvent] with one core/clipboard.Item
// keyed by MIME type. Preventing copy or cut selects that item for the host's
// write. On paste, [ClipboardEvent.Formats] lists available formats and
// [ClipboardEvent.Read] loads one on demand. Preventing paste suppresses
// text insertion.
// The DOM builds the event path and invokes each listener on its owning loop.
package event
