package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/kitex"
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

// WindowControls exposes low-level window-management operations and layout
// hints for building custom titlebars, returned by [UseWindowControls]. Action
// closures are always non-nil; they are safe no-ops when no engine is bound.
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
	// SetTitleBarStyle switches the window between native OS chrome
	// ([TitleBarNative]) and custom titlebar chrome ([TitleBarCustom]) at
	// runtime, reporting whether the platform applied the change. Consumers
	// re-render with the updated CustomTitleBar and SafeInset state.
	SetTitleBarStyle func(style TitleBarStyle) bool
	// Maximized reports whether the window is currently maximized.
	Maximized bool
	// ControlsOnLeft reports whether the OS caption buttons (traffic lights on
	// macOS) render on the leading (left) edge of the titlebar.
	ControlsOnLeft bool
	// SafeInset holds the content-area insets covered by native caption
	// buttons or titlebar chrome, in logical points.
	SafeInset geom.Edges
	// CustomTitleBar reports whether the host window was opened with
	// [TitleBarCustom] chrome.
	CustomTitleBar bool
}

func readWindowControls(doc dom.Document) WindowControls {
	if doc == nil {
		return WindowControls{}
	}
	eng, ok := dom.HostAs[*Engine](doc)
	if !ok {
		return WindowControls{}
	}
	state := engine.ReadWindowControls(eng)
	return WindowControls{
		Maximized:      state.Maximized,
		ControlsOnLeft: state.ControlsOnLeft,
		SafeInset:      state.SafeInset,
		CustomTitleBar: state.CustomTitleBar,
	}
}

func boundEngine(doc dom.Document) *Engine {
	if doc == nil {
		return nil
	}
	eng, _ := dom.HostAs[*Engine](doc)
	return eng
}

// UseWindowControls returns the host window's window-control operations and
// layout hints so components can build fully custom titlebars without any
// OS-specific APIs. The returned actions are always non-nil (safe no-ops when
// no engine is bound), and the component re-renders whenever the window's
// maximize state, safe insets, caption-button placement, or custom-titlebar
// mode changes.
func UseWindowControls() WindowControls {
	getDoc := UseDocument()
	ctrl, setCtrl := kitex.UseState(readWindowControls(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(engine.EventWindowControlsChange, func(event.Event) {
			setCtrl(readWindowControls(doc))
		})
		if cur := readWindowControls(doc); cur.Maximized != ctrl().Maximized ||
			cur.ControlsOnLeft != ctrl().ControlsOnLeft ||
			cur.SafeInset != ctrl().SafeInset ||
			cur.CustomTitleBar != ctrl().CustomTitleBar {
			setCtrl(cur)
		}
		return sub.Cancel
	})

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
		SetTitleBarStyle: func(style TitleBarStyle) bool {
			return engine.SetTitleBarStyle(boundEngine(getDoc()), uint8(style))
		},
		Maximized:      ctrl().Maximized,
		ControlsOnLeft: ctrl().ControlsOnLeft,
		SafeInset:      ctrl().SafeInset,
		CustomTitleBar: ctrl().CustomTitleBar,
	}
}
