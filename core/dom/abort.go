package dom

// AbortController controls a single signal on its host's event loop.
type AbortController interface {
	// Signal returns the same signal for the lifetime of this controller.
	Signal() AbortSignal
	// Abort removes dependent listeners and fires a trusted abort event on
	// the host loop. Only the first call takes effect. An omitted or nil
	// reason defaults to [AbortError].
	Abort(reason ...error)
}

// AbortSignal notifies listeners when its operation is canceled. Register and
// dispatch events on its host loop. The abort state may be read concurrently.
type AbortSignal interface {
	EventTarget
	// Aborted reports whether the signal has acquired an abort reason.
	Aborted() bool
	// Reason returns the first abort reason, or nil until abort.
	Reason() error
	// ThrowIfAborted returns the reason as a Go error instead of panicking.
	ThrowIfAborted() error
}
