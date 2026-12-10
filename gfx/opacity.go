package gfx

import (
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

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
