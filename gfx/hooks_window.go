package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
)

// UseWindow returns the handle of the window the component is rendered into,
// or nil when it is rendered inside a panel (see [UsePanel]) or a terminal
// app. It is [WindowOf] applied to the component's document.
func UseWindow() *WindowHandle {
	return WindowOf(UseDocument()())
}

// UsePanel returns the handle of the panel the component is rendered into, or
// nil when it is rendered inside a window. It is [PanelOf] applied to the
// component's document.
func UsePanel() *PanelHandle {
	return PanelOf(UseDocument()())
}

// UseWindowState returns what sel selects from the [WindowState] of the
// window or panel the component is rendered into, and re-renders the
// component only when that value changes. The selected type must be
// comparable, for example:
//
//	maximized := gfx.UseWindowState(func(s gfx.WindowState) bool {
//		return s.Maximized
//	})
//
// It is [WindowHandle.State] plus [WindowHandle.OnStateChange] behind a
// selector. Outside a window or panel it selects from the zero state.
func UseWindowState[T comparable](sel func(WindowState) T) T {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(selectState(getDoc(), sel))
	kitex.UseEffectCleanup(func() func() {
		s := surfaceOf(getDoc())
		if s == nil {
			return nil
		}
		cancel := s.OnStateChange(func(next WindowState, _ Changed) {
			if v := sel(next); v != cur() {
				setCur(v)
			}
		})
		if next := sel(s.State()); next != cur() {
			setCur(next)
		}
		return cancel
	})
	return cur()
}

func wholeState(s WindowState) WindowState {
	return s
}

func backdropActiveOf(s WindowState) bool {
	return s.Backdrop != BackdropNone
}

func appMenuHostedOf(s WindowState) bool {
	return s.AppMenuHosted
}

func selectState[T comparable](doc dom.Document, sel func(WindowState) T) T {
	if s := surfaceOf(doc); s != nil {
		return sel(s.State())
	}
	return sel(WindowState{})
}
