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
// Copy, cut and paste bubble as [ClipboardEvent] with one core/clipboard.Item
// keyed by MIME type. Preventing copy or cut selects that item for the host's
// write. On paste, [ClipboardEvent.Formats] lists available formats and
// [ClipboardEvent.Read] loads one on demand. Preventing paste suppresses
// text insertion.
// The DOM builds the event path and invokes each listener on its owning loop.
package event
