package gfx

import (
	"slices"

	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

func (p *PopupHandle) bindOverlay() {
	if p.destroyed.Load() {
		return
	}
	owner := p.owner.Load()
	doc := p.host.Document()
	body := doc.Body()
	doc.RemoveChild(body)
	const popupLayer = 3000
	p.overlay = shell.NewPopupOverlay(owner.Document(), body, popupLayer)
	if owner.overlays == nil {
		loop := host.Loop(owner.host)
		before := loop.BeforeFrame
		loop.BeforeFrame = func() {
			before()
			owner.layoutOverlays()
		}
		owner.host.OnStop(owner.disposeOverlays)
	}
	owner.overlays = append(owner.overlays, p)
	host.BindOverlay(p.host, owner.host)
}

func (s *surface) layoutOverlays() {
	for _, p := range s.overlays {
		if p.showing {
			p.syncPopupSize()
		}
	}
}

func (s *surface) disposeOverlays() {
	for _, p := range slices.Backward(s.overlays) {
		p.destroyed.Store(true)
		p.disposeOverlay()
	}
}

func (p *PopupHandle) disposeOverlay() {
	p.hideOverlay()
	owner := p.owner.Load()
	owner.overlays = slices.DeleteFunc(owner.overlays, func(q *PopupHandle) bool { return q == p })
	p.app.schedule(p.forget)
	p.host.SetWaker(nil)
	p.host.Close()
}

func (p *PopupHandle) showOverlay() {
	owner := p.owner.Load()
	if p.showing {
		p.overlay.Hide()
		p.bounds = Rect{}
	}
	owner.overlays = slices.DeleteFunc(owner.overlays, func(q *PopupHandle) bool { return q == p })
	owner.overlays = append(owner.overlays, p)
	p.showing = true
	p.syncPopupSize()
	p.app.schedule(func() { p.registerPopup(0) })
	p.host.SetVisible(true)
}

func (p *PopupHandle) hideOverlay() {
	if !p.showing {
		return
	}
	p.showing = false
	p.overlay.Hide()
	p.host.SetVisible(false)
}

func (p *PopupHandle) syncPopupSize() {
	if p.destroyed.Load() || p.overlay != nil && !p.showing {
		return
	}
	size := p.Config().Size
	w, h, _ := host.ViewportSize(p.parent.host)
	if owner := p.owner.Load(); owner != nil {
		w, h, _ = host.ViewportSize(owner.host)
	} else if area := p.parent.State().Monitor.WorkArea; area.Size.Width > 0 {
		w, h = area.Size.Width, area.Size.Height
	}
	limit := Size{Width: max(1, w), Height: max(1, h)}
	if p.overlay != nil || p.sizing == PopupSizingContent {
		size.Width = min(size.Width, limit.Width)
		size.Height = min(size.Height, limit.Height)
	}
	if p.sizing == PopupSizingContent {
		if p.overlay != nil && (p.bounds.Size.Width != size.Width || !p.host.Visible()) {
			p.overlay.Show(Rect{Size: size})
		}
		p.measureHeight(size.Width, 1, limit.Height, func(height float32) {
			size.Height = height
		})
	}
	if p.overlay != nil {
		c := p.lastAt
		c.Size = size
		if parent := p.parent.popup; parent != nil && parent.overlay != nil {
			c.Anchor.Origin.X += parent.bounds.Origin.X
			c.Anchor.Origin.Y += parent.bounds.Origin.Y
		}
		p.bounds = Rect{Origin: shell.PlacePopup(c, Rect{Size: limit}), Size: size}
		p.overlay.Show(p.bounds)
	}
	width, height, _ := host.ViewportSize(p.host)
	if width != size.Width || height != size.Height {
		p.resizeContent(size)
		if p.overlay == nil && p.host.Visible() {
			p.pendingShow = true
		}
	}
}
