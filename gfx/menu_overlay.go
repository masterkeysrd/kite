package gfx

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/kitex"
)

const contextMenuBaseZIndex = 3000

func menuOverlayTheme(tr platform.Traits, scheme event.ColorScheme) menuOverlayPalette {
	return menuOverlayThemeFor(tr, Theme{SystemScheme: scheme, Scheme: scheme}.Normalized(), false)
}

// AttachContextMenuFallback registers Kite's built-in overlay menu as the
// context menu fallback handler on eng. The menu is drawn by the renderer the
// opener passed, or by [chrome.DefaultMenuRenderer].
//
// [Window], [TrayPanel], and [App] attach this fallback automatically; call
// AttachContextMenuFallback directly only when building a [Headless] or [Custom]
// host that should render context menus with Kite's overlay UI.
func AttachContextMenuFallback(eng *Engine) {
	if eng == nil {
		return
	}
	var active *shell.Stack
	overlay := shell.NewOverlay(
		func() shell.Env { return overlayEnv(eng) },
		contextMenuBaseZIndex,
		eng.PostMacro,
	)
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenuFallback = func(m menu.Menu, x, y float32, opts shell.Options) {
			if active != nil {
				active.CloseSilently()
				active = nil
			}
			if m.IsEmpty() {
				eng.CloseContextMenu()
				return
			}
			var renderer chrome.MenuRenderer = &chrome.DefaultMenuRenderer{}
			if opts.Renderer != nil {
				renderer = opts.Renderer
			}
			anchor := opts.Anchor
			if anchor.Size == (geom.Size{}) {
				anchor = geom.Rect{
					Origin: geom.Point{X: max(0, x), Y: max(0, y)},
					Size:   geom.Size{Width: 1, Height: 1},
				}
			}
			stack := shell.NewStack(overlay, renderer, eng.CloseContextMenu)
			stack.SetSibling(opts.OnSibling)
			active = stack
			if !stack.Open(m, anchor, opts.Placement) {
				active = nil
				eng.CloseContextMenu()
			}
		}
		h.OnContextMenuClose = func() {
			if active != nil {
				active.CloseSilently()
				active = nil
			}
		}
	})
}

func overlayEnv(eng *Engine) shell.Env {
	w, h, _ := engine.ViewportSize(eng)
	return shell.Env{
		Document:       eng.Document(),
		Traits:         eng.Traits(),
		Theme:          eng.Theme(),
		BackdropActive: eng.BackdropActive(),
		Viewport:       geom.Size{Width: w, Height: h},
	}
}

type refCallback func(kitex.HostNode)

func (fn refCallback) SetHostRef(n kitex.HostNode) { fn(n) }
