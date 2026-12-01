// Package event defines Kite's UI events and listener interfaces. Events
// travel from the document to the target during capture; events that bubble
// then visit the target's ancestors. Listeners can handle keyboard, pointer,
// focus, scroll, and form events and cancel registration via a [Subscription].
package event
