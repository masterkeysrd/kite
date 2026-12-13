// Package event defines Kite's UI events and listener interfaces. Events
// travel from the document to the target during capture; events that bubble
// then visit the target's ancestors. Listeners can handle keyboard, pointer,
// focus, scroll, and form events and cancel registration via a [Subscription].
// [Dispatcher] uses the supplied root-to-target path for all three phases.
package event
