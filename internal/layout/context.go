package layout

import "github.com/masterkeysrd/kite/internal/trace"

// Context carries state and utilities through the layout tree.
type Context struct {
	Shaper       TextShaper
	Metrics      *LayoutMetrics
	Tracer       *trace.Tracer
	InlineBuffer []Node
	probing      bool
}

// Begin is a helper to start a trace span.
func (c *Context) Begin(name string) func() {
	if c == nil {
		return trace.Noop()
	}
	return c.Tracer.Begin(name)
}

type LayoutMetrics struct {
	shaper                           TextShaper
	ScrollbarWidth, ScrollbarHeight  Unit
	DefaultLineHeight, ListMarkerGap Unit
	CollapseCellBorders              bool
	BorderOverlap                    Unit
	CaretWidth                       Unit
}

func (c *Context) metrics() LayoutMetrics {
	var m LayoutMetrics
	if c == nil {
		return m
	}
	if c.Metrics != nil {
		m = *c.Metrics
	}
	m.shaper = c.Shaper
	return m
}
func (m LayoutMetrics) overlap() Unit {
	if !m.CollapseCellBorders {
		return 0
	}
	return m.BorderOverlap
}
