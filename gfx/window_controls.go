package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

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

// WindowControls exposes low-level window-management operations for building
// custom titlebars, returned by [UseWindowControls]. Action closures are always
// non-nil; they are safe no-ops when no engine is bound. The window's maximized
// state, safe insets, caption-button side and titlebar chrome are in
// [WindowState]: read them with [UseWindowState].
type WindowControls struct {
	// StartDrag begins an OS-driven window move (drag-to-move).
	StartDrag func()
	// StartResize begins an OS-driven resize along edge.
	StartResize func(edge ResizeEdge)
	// Minimize iconifies the window.
	Minimize func()
	// ToggleMaximize maximizes the window when restored and restores it when
	// maximized.
	ToggleMaximize func()
	// Close closes the window.
	Close func()
	// ShowWindowMenu invokes the native window system menu at (x, y),
	// reporting whether the platform handled it.
	ShowWindowMenu func(x, y float32) bool
}

func boundEngine(doc dom.Document) *Engine {
	if doc == nil {
		return nil
	}
	eng, _ := dom.HostAs[*Engine](doc)
	return eng
}

// UseWindowControls returns the host window's window-control operations so
// components can build fully custom titlebars without any OS-specific APIs.
// The returned actions are always non-nil (safe no-ops when no engine is
// bound). It never re-renders the component: read the window's state with
// [UseWindowState].
func UseWindowControls() WindowControls {
	getDoc := UseDocument()
	return WindowControls{
		StartDrag: func() {
			engine.StartWindowDrag(boundEngine(getDoc()))
		},
		StartResize: func(edge ResizeEdge) {
			engine.StartWindowResize(boundEngine(getDoc()), uint8(edge))
		},
		Minimize: func() {
			engine.MinimizeWindow(boundEngine(getDoc()))
		},
		ToggleMaximize: func() {
			engine.ToggleMaximizeWindow(boundEngine(getDoc()))
		},
		Close: func() {
			engine.CloseWindow(boundEngine(getDoc()))
		},
		ShowWindowMenu: func(x, y float32) bool {
			return engine.ShowWindowMenuAt(boundEngine(getDoc()), x, y)
		},
	}
}
