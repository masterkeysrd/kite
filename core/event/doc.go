// Package event defines Kite's UI events and listener interfaces. Events
// travel from the host through the document during capture; events that bubble
// then visit the target's ancestors. Listeners can handle keyboard, pointer,
// focus, scroll, and form events and cancel registration via a [Subscription].
// [ClipboardEvent] carries one core/clipboard.Item keyed by MIME type.
// The DOM builds the event path and invokes each listener on its owning loop.
package event
