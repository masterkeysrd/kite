package gfx

import (
	"math"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

// PanelHandle controls a persistent floating panel registered with
// [App.CreatePanel].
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
	pendingShow    bool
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
	if win := s.nativeWindow(); win != nil {
		win.SetContentSize(size.Width, size.Height)
	}
	s.host.Resize(size.Width, size.Height, s.host.ScaleFactor())
}

// visible reports whether the panel is currently shown, as its document knows.
func (p *PanelHandle) visible() bool {
	return p.host.Visible()
}

// Open starts the panel's native session from any goroutine. The result
// settles on the app loop. Close retains the document for another Open.
func (p *PanelHandle) Open() *promise.Void { return p.open() }

func (p *PanelHandle) closeRequested() bool {
	ev := event.NewCloseRequestEvent(event.CloseReasonUser)
	host.DeliverToDocument(p.host, ev)
	return !ev.DefaultPrevented()
}

func (p *PanelHandle) startSession(win backend.Window) {
	p.pendingShow = false
	p.lastAutoHeight = 0
	p.lastBlurHide = time.Time{}
	win.SetPinned(p.pinned.Load())
	if !p.cfg.spec.hidden {
		host.OnReady(p.host, p.mapWindow)
	}
	p.app.mu.Lock()
	var item *TrayHandle
	if len(p.app.trays) == 1 {
		item = p.app.trays[0]
	}
	p.app.mu.Unlock()
	if item != nil {
		p.host.SetTray(item.service())
	}
}

// Show shows the panel at its last anchor or the platform default.
func (p *PanelHandle) Show() { p.Post(p.showNow) }

func (p *PanelHandle) showNow() {
	p.pendingShow = true
	if host.Ready(p.host) {
		p.mapWindow()
	}
}

func (p *PanelHandle) mapWindow() {
	p.pendingShow = false
	p.syncAutoHeight()
	if win := p.nativeWindow(); win != nil {
		win.ShowAnchored(p.lastAnchor, p.hasLastAnchor)
		p.host.SetVisible(true)
	}
}

// Hide hides the panel without closing its document.
func (p *PanelHandle) Hide() { p.Post(p.hideNow) }

func (p *PanelHandle) hideNow() {
	p.pendingShow = false
	host.OnReady(p.host, nil)
	if win := p.nativeWindow(); win != nil {
		win.Hide()
	}
	p.host.SetVisible(false)
}

func (p *PanelHandle) blur() {
	if p.cfg.spec.hideOnBlur && !p.pinned.Load() && (p.visible() || p.pendingShow) {
		p.lastBlurHide = time.Now()
		p.hideNow()
	}
}

// Toggle switches between visible and hidden at the last anchor.
func (p *PanelHandle) Toggle() { p.Post(func() { p.toggle(tray.ClickEvent{}) }) }

func (p *PanelHandle) toggle(ev tray.ClickEvent) {
	if p.visible() || p.pendingShow {
		p.hideNow()
		return
	}
	// A tray press can blur the panel before its click reaches the app loop.
	if ev.Button == tray.ButtonLeft && time.Since(p.lastBlurHide) < 250*time.Millisecond {
		return
	}
	if ev.HasAnchor {
		p.lastAnchor, p.hasLastAnchor = ev.Anchor, true
	}
	p.showNow()
}

// ShowAnchored shows the panel at a screen-space rectangle from any goroutine.
func (p *PanelHandle) ShowAnchored(anchor geom.Rect) {
	p.Post(func() {
		p.lastAnchor, p.hasLastAnchor = anchor, true
		p.showNow()
	})
}

// SetPinned controls whether the panel stays open across blur and Escape.
func (p *PanelHandle) SetPinned(v bool) {
	p.recordThenPost(func() bool {
		p.pinned.Store(v)
		return true
	}, func() {
		if win := p.nativeWindow(); win != nil {
			win.SetPinned(v)
		}
		p.notify()
	})
}
