// Package event defines Kite's UI events and listener interfaces. Events
// travel from the document to the target during capture; events that bubble
// then visit the target's ancestors. Listeners can handle keyboard, pointer,
// focus, scroll, and form events and cancel registration via a [Subscription].
// The DOM builds the event path and invokes each listener on its owning loop.
package event
