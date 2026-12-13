// Package platform defines the window side of frame presentation.
package platform

// Frame holds a submitted buffer until the window presents it once.
type Frame interface {
	Present() error
}

// Presenter selects the presentation thread and reports completion once.
type Presenter interface {
	Present(Frame, func(error))
}
