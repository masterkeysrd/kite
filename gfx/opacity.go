package gfx

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/kitex"
)

// SetOpacity updates the window's whole-window opacity, clamped to [0, 1].
// The OS applies opacity natively where supported (NSWindow.setAlphaValue:,
// WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY, canvas.style.opacity); otherwise the
// engine fades the rendered scene client-side. Components subscribed via
// [UseWindowOpacity] re-render on change.
//
// NaN is invalid: it is ignored and recorded as a warning (see
// [App.ResolvedConfig]), and the opacity stays unchanged.
func (w *WindowHandle) SetOpacity(opacity float32) {
	spec := w.liveSpec()
	spec.Opacity = host.ClampOpacity(opacity)
	if res, ok := w.app.resolveLive("Opacity", spec); ok {
		engine.SetOpacity(w.eng, res.Opacity)
	}
}

// Opacity returns the window's current whole-window opacity in [0, 1].
func (w *WindowHandle) Opacity() float32 {
	return engine.Opacity(w.eng)
}

// SetOpacity updates the panel's whole-window opacity, clamped to [0, 1].
// The OS applies opacity natively where supported; otherwise the engine fades
// the rendered scene client-side. Components subscribed via [UseWindowOpacity]
// re-render on change.
//
// NaN is invalid: it is ignored and recorded as a warning (see
// [App.ResolvedConfig]), and the opacity stays unchanged.
func (p *PanelHandle) SetOpacity(opacity float32) {
	spec := p.liveSpec()
	spec.Opacity = host.ClampOpacity(opacity)
	if res, ok := p.app.resolveLive("Opacity", spec); ok {
		engine.SetOpacity(p.eng, res.Opacity)
	}
}

// Opacity returns the panel's current whole-window opacity in [0, 1].
func (p *PanelHandle) Opacity() float32 {
	return engine.Opacity(p.eng)
}

// wireWindowOpacityTarget binds eng's internal opacity host to win's native
// [platform.OpacityTarget] (when implemented). Opacity is live state: it starts
// fully opaque and changes through [WindowHandle.SetOpacity].
func wireWindowOpacityTarget(win platform.Window, eng *Engine) {
	target, ok := win.(platform.OpacityTarget)
	if ok {
		engine.ConfigureOpacityHost(eng, &engine.OpacityHost{
			OnSetOpacity: func(opacity float32) bool {
				return target.SetOpacity(opacity)
			},
		})
	} else {
		engine.ConfigureOpacityHost(eng, nil)
	}
}

// clearWindowOpacityTarget detaches eng's native opacity target bindings and
// restores fully opaque state.
func clearWindowOpacityTarget(eng *Engine) {
	engine.ConfigureOpacityHost(eng, nil)
	engine.ResetOpacity(eng)
}

func currentWindowOpacity(doc dom.Document) float32 {
	if doc == nil {
		return 1
	}
	if eng, ok := dom.HostAs[*Engine](doc); ok {
		return engine.Opacity(eng)
	}
	return 1
}

// UseWindowOpacity returns the host window or panel's current whole-window
// opacity in [0, 1] and re-renders the component whenever the opacity changes.
// It returns 1.0 (fully opaque) when no engine is bound.
func UseWindowOpacity() float32 {
	getDoc := UseDocument()
	opacity, setOpacity := kitex.UseState(currentWindowOpacity(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(engine.EventOpacityChange, func(event.Event) {
			setOpacity(currentWindowOpacity(doc))
		})
		if cur := currentWindowOpacity(doc); cur != opacity() {
			setOpacity(cur)
		}
		return sub.Cancel
	})
	return opacity()
}
