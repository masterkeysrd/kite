package gfx

import (
	"sync"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// TrayHandle manages a system tray item registered with [App.AddTray].
type TrayHandle struct {
	app         *App
	mu          sync.Mutex
	tray        tray.Tray
	exposedTray tray.Tray
	boundPanel  *PanelHandle
	onClick     func(tray.ClickEvent)
	icon        tray.Icon
	hasIcon     bool
	title       string
	hasTitle    bool
	tooltip     string
	hasTooltip  bool
	menu        menu.Menu
	hasMenu     bool
}

type customMenuTray struct {
	tray.Tray
	th *TrayHandle
}

func (c *customMenuTray) SetMenu(m menu.Menu) {
	c.th.SetMenu(m)
}

func (th *TrayHandle) useCustomTrayMenu() bool {
	return th.app != nil && th.app.traits().RendersTrayMenusInApp && th.app.backend == nil
}

func (th *TrayHandle) open(pApp backend.Backend) error {
	th.mu.Lock()
	t := th.tray
	th.mu.Unlock()

	if t == nil {
		if svc, ok := pApp.(backend.TrayService); ok {
			var err error
			if t, err = svc.AddTray(backend.TrayOptions{}); err != nil {
				return err
			}
		} else {
			t = tray.NewMemoryTray()
		}
		th.mu.Lock()
		th.tray = t
		th.mu.Unlock()
	}

	exposed := t
	if th.useCustomTrayMenu() {
		exposed = &customMenuTray{Tray: t, th: th}
	}
	th.mu.Lock()
	th.exposedTray = exposed
	hasIcon, icon := th.hasIcon, th.icon
	hasTitle, title := th.hasTitle, th.title
	hasTooltip, tooltip := th.hasTooltip, th.tooltip
	hasMenu, m := th.hasMenu, th.menu.Clone()
	panel := th.boundPanel
	th.mu.Unlock()

	if hasIcon {
		t.SetIcon(icon)
	}
	if hasTitle {
		t.SetTitle(title)
	}
	if hasTooltip {
		t.SetTooltip(tooltip)
	}
	if hasMenu && !th.useCustomTrayMenu() {
		t.SetMenu(th.wrapTrayMenu(m))
	}
	t.OnClick(th.dispatchClick)

	if panel != nil && panel.eng.Tray() == nil {
		panel.eng.SetTray(exposed)
	}
	return nil
}

func (th *TrayHandle) wrapTrayMenu(m menu.Menu) menu.Menu {
	th.mu.Lock()
	panel := th.boundPanel
	th.mu.Unlock()
	if panel != nil {
		return wrapMenuCallbacks(panel.eng, m)
	}
	return m.Clone()
}

func (th *TrayHandle) trayMenuHostEngine() *Engine {
	th.mu.Lock()
	panel := th.boundPanel
	th.mu.Unlock()
	if panel != nil {
		return panel.eng
	}
	if th.app != nil {
		th.app.mu.Lock()
		defer th.app.mu.Unlock()
		if len(th.app.windows) > 0 {
			return th.app.windows[0].eng
		}
	}
	return nil
}

func (th *TrayHandle) dispatchClick(ev tray.ClickEvent) {
	th.mu.Lock()
	panel := th.boundPanel
	onClick := th.onClick
	hasMenu := th.hasMenu
	m := th.menu.Clone()
	th.mu.Unlock()

	if th.useCustomTrayMenu() && hasMenu && (ev.Button == tray.ButtonRight || (panel == nil && ev.Button == tray.ButtonLeft)) {
		if panel != nil && panel.visible() && !panel.pinned.Load() {
			panel.hideNow()
		}
		th.app.pAppMu.Lock()
		popup := th.app.popup
		th.app.pAppMu.Unlock()
		if popup != nil {
			popup.ShowTrayMenu(th.trayMenuHostEngine(), th.wrapTrayMenu(m), ev.Anchor, ev.HasAnchor)
			return
		}
	}

	if panel != nil {
		switch ev.Button {
		case tray.ButtonLeft:
			if panel.visible() {
				panel.hideNow()
			} else if !panel.recentlyHiddenByBlur() {
				panel.showAnchoredNow(ev.Anchor, ev.HasAnchor)
			}
			return
		case tray.ButtonRight:
			if hasMenu {
				if panel.visible() && !panel.pinned.Load() {
					panel.hideNow()
				}
				return
			}
		}
	}
	if onClick != nil {
		onClick(ev)
	}
}

// Tray returns the underlying [tray.Tray], or nil before [App.Run] opens it.
func (th *TrayHandle) Tray() tray.Tray {
	th.mu.Lock()
	defer th.mu.Unlock()
	if th.exposedTray != nil {
		return th.exposedTray
	}
	return th.tray
}

// SetIcon updates the tray icon.
func (th *TrayHandle) SetIcon(ic tray.Icon) {
	th.mu.Lock()
	th.icon = ic
	th.hasIcon = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetIcon(ic)
	}
}

// SetTitle updates the tray title.
func (th *TrayHandle) SetTitle(title string) {
	th.mu.Lock()
	th.title = title
	th.hasTitle = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetTitle(title)
	}
}

// SetTooltip updates the tray tooltip.
func (th *TrayHandle) SetTooltip(tip string) {
	th.mu.Lock()
	th.tooltip = tip
	th.hasTooltip = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetTooltip(tip)
	}
}

// SetMenu updates the tray's context menu.
func (th *TrayHandle) SetMenu(m menu.Menu) {
	cloned := m.Clone()
	th.mu.Lock()
	th.menu = cloned
	th.hasMenu = !cloned.IsEmpty()
	t := th.tray
	th.mu.Unlock()
	if t != nil && !th.useCustomTrayMenu() {
		t.SetMenu(th.wrapTrayMenu(cloned))
	}
}

// OnClick sets the click callback for the tray item.
func (th *TrayHandle) OnClick(fn func(tray.ClickEvent)) {
	th.mu.Lock()
	th.onClick = fn
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.OnClick(th.dispatchClick)
	}
}

// BindPanel binds p so left-clicking the tray toggles p anchored to the click
// anchor, and right-clicking shows the tray's menu if set or forwards to the
// user click handler.
func (th *TrayHandle) BindPanel(p *PanelHandle) {
	th.mu.Lock()
	th.boundPanel = p
	t := th.tray
	exposed := th.exposedTray
	th.mu.Unlock()
	if exposed == nil {
		exposed = t
	}
	if t != nil {
		t.OnClick(th.dispatchClick)
		if p != nil && p.eng.Tray() == nil {
			p.eng.SetTray(exposed)
		}
	}
}
