package gfx

import (
	"math"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

// PanelHandle controls a persistent floating panel registered with
// [App.AddPanel].
//
// Panels share their state, configuration, theme and change notifications
// with [WindowHandle]. Toggle, ShowAnchored and SetPinned are panel-specific.
// Every setter may be called from any goroutine and takes effect on the
// platform thread.
type PanelHandle struct {
	managedSurface

	cfg panelConfig

	lastAutoHeight float32
	lastAnchor     geom.Rect
	hasLastAnchor  bool
	explicitHide   bool
	lastBlurHide   time.Time
}

func (p *PanelHandle) wireEscapeHide() {
	p.host.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !ke.MatchString("escape") {
			return
		}
		if !p.pinned.Load() {
			p.hideNow()
			ke.PreventDefault()
		}
	})
}

func (p *PanelHandle) syncAutoHeight() {
	if !p.cfg.autoHeight {
		return
	}
	p.measureHeight(p.cfg.spec.width, p.cfg.minHeight, p.cfg.maxHeight, func(height float32) {
		if height != p.lastAutoHeight {
			p.lastAutoHeight = height
			p.resizeContent(Size{Width: p.cfg.spec.width, Height: height})
		}
	})
}

func (s *surface) measureHeight(width, low, high float32, apply func(float32)) {
	if !s.syncingAutoHeight.CompareAndSwap(false, true) {
		return
	}
	defer s.syncingAutoHeight.Store(false)
	height := max(low, host.MeasureContentHeight(s.host, width))
	if high > 0 {
		height = min(height, high)
	}
	if rounded := float32(math.Round(float64(height))); rounded > 0 {
		apply(rounded)
	}
}

func (s *surface) resizeContent(size Size) {
	s.native(func(win backend.Window) {
		if rs, ok := win.(backend.Resizer); ok && rs != nil {
			rs.SetContentSize(size.Width, size.Height)
		}
	})
	s.host.Resize(size.Width, size.Height, s.host.ScaleFactor())
}

// visible reports whether the panel is currently shown, as its document knows.
func (p *PanelHandle) visible() bool {
	return p.host.Visible()
}

type trayAnchorProvider interface {
	AnchorRect() (geom.Rect, bool)
}

// Show shows the panel, querying the bound tray icon's live screen anchor when
// supported, falling back to the last known tray anchor or the platform's
// default tray-panel corner.
func (p *PanelHandle) Show() {
	p.post(p.showNow)
}

func (p *PanelHandle) showNow() {
	p.host.SetVisible(true)
	p.syncAutoHeight()
	var liveAnchor geom.Rect
	var hasLive bool
	if tr := p.host.Tray(); tr != nil {
		if ap, ok := tr.(trayAnchorProvider); ok {
			liveAnchor, hasLive = ap.AnchorRect()
		}
	}
	p.mu.Lock()
	if hasLive {
		p.lastAnchor = liveAnchor
		p.hasLastAnchor = true
	}
	anchor := p.lastAnchor
	hasAnchor := p.hasLastAnchor
	p.mu.Unlock()
	p.mapWindow(anchor, hasAnchor)
}

// mapWindow shows the native window on the app thread, anchored when it
// supports anchoring.
func (p *PanelHandle) mapWindow(anchor geom.Rect, hasAnchor bool) {
	p.native(func(win backend.Window) {
		if pt, ok := win.(backend.Anchorer); ok && pt != nil {
			pt.ShowAnchored(anchor, hasAnchor)
			return
		}
		win.Show()
	})
}

// Hide hides the panel and pauses rendering.
func (p *PanelHandle) Hide() {
	p.post(p.hideNow)
}

func (p *PanelHandle) hideNow() {
	p.mu.Lock()
	p.explicitHide = true
	p.mu.Unlock()
	p.native(backend.Window.Hide)
	p.host.SetVisible(false)
}

func (p *PanelHandle) recentlyHiddenByBlur() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastBlurHide.IsZero() {
		return false
	}
	return time.Since(p.lastBlurHide) < 250*time.Millisecond
}

// Toggle toggles panel visibility.
func (p *PanelHandle) Toggle() {
	p.post(func() {
		if p.visible() {
			p.hideNow()
		} else {
			p.showNow()
		}
	})
}

// ShowAnchored shows the panel positioned relative to anchor when hasAnchor is true.
func (p *PanelHandle) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	p.post(func() {
		p.showAnchoredNow(anchor, hasAnchor)
	})
}

func (p *PanelHandle) showAnchoredNow(anchor geom.Rect, hasAnchor bool) {
	p.host.SetVisible(true)
	p.syncAutoHeight()
	p.mu.Lock()
	if hasAnchor {
		p.lastAnchor = anchor
		p.hasLastAnchor = true
	}
	p.mu.Unlock()
	p.mapWindow(anchor, hasAnchor)
}

// SetPinned controls whether the panel stays open across blur and Escape.
func (p *PanelHandle) SetPinned(v bool) {
	p.recordThenPost(func() bool {
		p.pinned.Store(v)
		return true
	}, func() {
		p.native(func(win backend.Window) {
			if pt, ok := win.(backend.Anchorer); ok && pt != nil {
				pt.SetPinned(v)
			}
		})
		p.notify()
	})
}
