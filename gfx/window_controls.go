package gfx

import "github.com/masterkeysrd/kite/internal/gfx/platform"

// ResizeEdge identifies a window border or corner used for programmatic resize
// interactions on frameless or custom-titlebar windows.
type ResizeEdge = platform.ResizeEdge

// Supported [ResizeEdge] values.
const (
	// ResizeEdgeNone means no edge; the pointer is not over a resize area.
	ResizeEdgeNone = platform.ResizeEdgeNone
	// ResizeEdgeTop resizes from the top border.
	ResizeEdgeTop = platform.ResizeEdgeTop
	// ResizeEdgeBottom resizes from the bottom border.
	ResizeEdgeBottom = platform.ResizeEdgeBottom
	// ResizeEdgeLeft resizes from the left border.
	ResizeEdgeLeft = platform.ResizeEdgeLeft
	// ResizeEdgeRight resizes from the right border.
	ResizeEdgeRight = platform.ResizeEdgeRight
	// ResizeEdgeTopLeft resizes from the top-left corner.
	ResizeEdgeTopLeft = platform.ResizeEdgeTopLeft
	// ResizeEdgeTopRight resizes from the top-right corner.
	ResizeEdgeTopRight = platform.ResizeEdgeTopRight
	// ResizeEdgeBottomLeft resizes from the bottom-left corner.
	ResizeEdgeBottomLeft = platform.ResizeEdgeBottomLeft
	// ResizeEdgeBottomRight resizes from the bottom-right corner.
	ResizeEdgeBottomRight = platform.ResizeEdgeBottomRight
)
