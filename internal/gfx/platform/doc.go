// Package platform defines presentation and display pacing contracts.
// Tick sources receive demand under the surface lock and dispatch native
// work asynchronously. Only Windows and X11 use a refresh timer fallback.
package platform

// Frame holds a submitted buffer until the window presents it once.
type Frame interface {
	Present() error
}

// Presenter selects the presentation thread and reports completion once.
type Presenter interface {
	Present(Frame, func(error))
}
