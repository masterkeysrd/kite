package paint

import (
	"github.com/masterkeysrd/kite/internal/trace"
)

// Context carries state and utilities through the paint tree.
type Context struct {
	Tracer    *trace.Tracer
	Selection []SelectionRect
}

// Begin is a helper to start a trace span.
func (c *Context) Begin(name string) func() {
	if c == nil {
		return trace.Noop()
	}
	return c.Tracer.Begin(name)
}
