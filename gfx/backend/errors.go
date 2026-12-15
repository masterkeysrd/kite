package backend

// WindowError reports a failure confined to one window through its inbox.
type WindowError struct {
	// Err is the host or surface failure.
	Err error
}

// Error describes the failure.
func (e *WindowError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying cause.
func (e *WindowError) Unwrap() error { return e.Err }

func (*WindowError) rawEvent() {}

// BackendError reports a device or backend failure that stops the app.
type BackendError struct {
	// Err is the underlying device or backend failure.
	Err error
}

// Error describes the failure.
func (e *BackendError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying cause.
func (e *BackendError) Unwrap() error { return e.Err }

func (*BackendError) rawEvent() {}

var (
	_ error    = (*WindowError)(nil)
	_ error    = (*BackendError)(nil)
	_ RawEvent = (*WindowError)(nil)
	_ RawEvent = (*BackendError)(nil)
)
