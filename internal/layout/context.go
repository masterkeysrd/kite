package layout

import "github.com/masterkeysrd/kite/trace"

// Context carries state and utilities through the layout tree.
type Context struct {
	Metrics      *LayoutMetrics
	Tracer       *trace.Tracer
	InlineBuffer []Node
}

// Begin is a helper to start a trace span.
func (c *Context) Begin(name string) func() {
	if c == nil {
		return trace.Noop()
	}
	return c.Tracer.Begin(name)
}

type LayoutMetrics struct {
	ScrollbarWidth, ScrollbarHeight  Unit
	DefaultLineHeight, ListMarkerGap Unit
	CollapseCellBorders              bool
	BorderOverlap                    Unit
	CaretWidth                       Unit
}

func DefaultTUIMetrics() LayoutMetrics {
	return LayoutMetrics{
		ScrollbarWidth: 1, ScrollbarHeight: 1,
		DefaultLineHeight: 1, ListMarkerGap: 1, CaretWidth: 1,
		CollapseCellBorders: true, BorderOverlap: 1,
	}
}
func (c *Context) metrics() LayoutMetrics {
	if c == nil || c.Metrics == nil {
		return DefaultTUIMetrics()
	}
	return *c.Metrics
}
func (m LayoutMetrics) overlap() Unit {
	if !m.CollapseCellBorders {
		return 0
	}
	return m.BorderOverlap
}
