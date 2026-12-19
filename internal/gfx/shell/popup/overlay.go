package popup

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

const contextMenuBaseZIndex = 3000

// AttachContextMenuFallback registers Kite's built-in overlay menu as the
// context menu fallback handler on eng. The menu is drawn by the renderer the
// opener passed, or by [chrome.DefaultMenuRenderer].
func AttachContextMenuFallback(eng *runtime.Window) {
	if eng == nil {
		return
	}
	var active *shell.Stack
	overlay := shell.NewOverlay(
		func() shell.Env {
			return overlayEnv(eng)
		},
		func(s string, size float32) float32 {
			return runtime.MeasureText(eng, s, size)
		},
		contextMenuBaseZIndex,
		eng.PostMacro,
	)
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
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

func overlayEnv(eng *runtime.Window) shell.Env {
	w, h, _ := runtime.ViewportSize(eng)
	return shell.Env{
		Document:       eng.Document(),
		Traits:         eng.Platform().Traits(),
		Theme:          eng.Theme(),
		MaterialActive: eng.MaterialActive(),
		Viewport:       geom.Size{Width: w, Height: h},
	}
}
