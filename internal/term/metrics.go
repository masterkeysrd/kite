package term

import (
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/term/text"
)

func LayoutMetrics() layout.LayoutMetrics {
	return layout.LayoutMetrics{
		ScrollbarWidth: 1, ScrollbarHeight: 1,
		DefaultLineHeight: 1, ListMarkerGap: 1, CaretWidth: 1,
		CollapseCellBorders: true, BorderOverlap: 1,
	}
}

var cellShaper = text.NewShaper(0)

func NewLayoutContext() *layout.Context {
	metrics := LayoutMetrics()
	return &layout.Context{Metrics: &metrics, Shaper: cellShaper}
}
