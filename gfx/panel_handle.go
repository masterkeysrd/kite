package gfx

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// PanelHandle controls a persistent floating panel registered with
// [App.AddPanel].
//
// Panels share their state, configuration, theme and change notifications
// with [WindowHandle]; Show, Hide, Toggle, ShowAnchored and SetPinned exist
// only here. Every setter may be called from any goroutine and takes effect
// on the platform thread.
type PanelHandle struct {
	*surface

	cfg               panelConfig
	syncingAutoHeight atomic.Bool

	lastAutoHeight float32
	lastAnchor     geom.Rect
	hasLastAnchor  bool
	explicitHide   bool
	lastBlurHide   time.Time
}

func (p *PanelHandle) wireEscapeHide() {
	p.eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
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
	if !p.syncingAutoHeight.CompareAndSwap(false, true) {
		return
	}
	defer p.syncingAutoHeight.Store(false)

	measured := engine.MeasureContentHeight(p.eng, p.cfg.spec.width)
	clamped := max(p.cfg.minHeight, measured)
	if p.cfg.maxHeight > 0 {
		clamped = min(clamped, p.cfg.maxHeight)
	}
	rounded := float32(math.Round(float64(clamped)))
	if rounded <= 0 {
		return
	}
	p.mu.Lock()
	changed := rounded != p.lastAutoHeight
	if changed {
		p.lastAutoHeight = rounded
	}
	win := p.win
	p.mu.Unlock()
	if changed {
		if rs, ok := win.(backend.Resizer); ok && rs != nil {
			rs.SetContentSize(p.cfg.spec.width, rounded)
		}
		p.eng.Resize(p.cfg.spec.width, rounded, p.eng.ScaleFactor())
	}
}

// visible reports whether the panel is currently shown, preferring the native
// window's answer.
func (p *PanelHandle) visible() bool {
	if win := p.nativeWindow(); win != nil {
		return win.Visible()
	}
	return p.eng.Visible()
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
	p.eng.SetVisible(true)
	p.syncAutoHeight()
	var liveAnchor geom.Rect
	var hasLive bool
	if tr := p.eng.Tray(); tr != nil {
		if ap, ok := tr.(trayAnchorProvider); ok {
			liveAnchor, hasLive = ap.AnchorRect()
		}
	}
	p.mu.Lock()
	if hasLive {
		p.lastAnchor = liveAnchor
		p.hasLastAnchor = true
	}
	win := p.win
	anchor := p.lastAnchor
	hasAnchor := p.hasLastAnchor
	p.mu.Unlock()
	p.mapWindow(win, anchor, hasAnchor)
}

// mapWindow shows win, anchored when it supports anchoring.
func (p *PanelHandle) mapWindow(win backend.Window, anchor geom.Rect, hasAnchor bool) {
	if win == nil {
		return
	}
	if pt, ok := win.(backend.Anchorer); ok && pt != nil {
		pt.ShowAnchored(anchor, hasAnchor)
		return
	}
	win.Show()
}

// Hide hides the panel and pauses rendering.
func (p *PanelHandle) Hide() {
	p.post(p.hideNow)
}

func (p *PanelHandle) hideNow() {
	p.mu.Lock()
	p.explicitHide = true
	win := p.win
	p.mu.Unlock()
	if win != nil {
		win.Hide()
	}
	p.eng.SetVisible(false)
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
	p.eng.SetVisible(true)
	p.syncAutoHeight()
	p.mu.Lock()
	if hasAnchor {
		p.lastAnchor = anchor
		p.hasLastAnchor = true
	}
	win := p.win
	p.mu.Unlock()
	p.mapWindow(win, anchor, hasAnchor)
}

// SetPinned controls whether the panel stays open across blur and Escape.
func (p *PanelHandle) SetPinned(v bool) {
	p.recordThenPost(func() bool {
		p.pinned.Store(v)
		return true
	}, func() {
		if pt, ok := p.nativeWindow().(backend.Anchorer); ok && pt != nil {
			pt.SetPinned(v)
		}
		p.notify()
	})
}
