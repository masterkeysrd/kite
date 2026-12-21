package dom

// CloseWatcherOptions configures [Host.NewCloseWatcher].
type CloseWatcherOptions struct {
	// Signal destroys the watcher when it aborts. A watcher created with an
	// already aborted signal starts destroyed. Nil leaves it independent.
	Signal AbortSignal
}

// CloseWatcher receives the host's close requests, such as the Escape key.
// It fires a cancelable "cancel" event when a user close request may be
// vetoed, then a non-cancelable "close" event once it closes. Register
// listeners and call methods on the host loop.
type CloseWatcher interface {
	EventTarget

	// RequestClose behaves like a user close request: it fires "cancel" when
	// the host allows a veto and closes unless a listener prevents it. It
	// does nothing once the watcher is closed or destroyed.
	RequestClose()
	// Close closes the watcher without a "cancel" event and fires "close".
	// It does nothing once the watcher is closed or destroyed.
	Close()
	// Destroy detaches the watcher without firing any event.
	Destroy()
}
