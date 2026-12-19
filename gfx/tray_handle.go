package gfx

import (
	"sync"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// TrayHandle manages an app service registered with [App.CreateTray]. Its
// setters may run on any goroutine, including before the backend starts.
type TrayHandle struct {
	app            *App
	mu             sync.Mutex
	tray           tray.Tray
	onClick        func(tray.ClickEvent)
	icon           tray.Icon
	title, tooltip string
	menu           menu.Menu
}

// NewHeadlessTray wraps an already open tray for a stepped headless environment.
// Its callbacks run on the test goroutine. In an app, use [App.CreateTray].
func NewHeadlessTray(t tray.Tray) *TrayHandle {
	return &TrayHandle{tray: t}
}

func (th *TrayHandle) open(b backend.Backend) error {
	t, err := b.CreateTray(backend.TrayOptions{})
	if err != nil {
		return err
	}
	th.mu.Lock()
	defer th.mu.Unlock()
	th.tray = t
	if !th.icon.IsZero() {
		t.SetIcon(th.icon)
	}
	if th.title != "" {
		t.SetTitle(th.title)
	}
	if th.tooltip != "" {
		t.SetTooltip(th.tooltip)
	}
	if !th.menu.IsEmpty() && !th.app.traits().RendersTrayMenusInApp {
		t.SetMenu(th.menu)
	}
	t.OnClick(func(ev tray.ClickEvent) { th.app.callbacks.post(func() { th.dispatchClick(ev) }) })
	return nil
}

func (th *TrayHandle) dispatchClick(ev tray.ClickEvent) {
	th.mu.Lock()
	click, m := th.onClick, th.menu
	th.mu.Unlock()
	if click != nil {
		click(ev)
	}
	show := ev.Button == event.ButtonRight || (click == nil && ev.Button == event.ButtonLeft)
	if !show || m.IsEmpty() || !th.app.traits().RendersTrayMenusInApp {
		return
	}
	if s := th.app.trayMenuSurface(); s != nil {
		s.Post(func() {
			if menus := s.menus(); menus != nil {
				menus.ShowTrayMenu(m, ev.Anchor, ev.HasAnchor)
			}
		})
	}
}

func (a *App) trayMenuSurface() *surface {
	if w := a.FocusedWindow(); w != nil {
		return w.surface
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.panels {
		if p.isOpen() {
			return p.surface
		}
	}
	for _, w := range a.windows {
		if w.isOpen() {
			return w.surface
		}
	}
	return nil
}

// Tray returns the underlying item, or nil before [App.Run] opens it.
func (th *TrayHandle) Tray() tray.Tray {
	th.mu.Lock()
	defer th.mu.Unlock()
	return th.tray
}

// SetIcon updates the tray icon.
func (th *TrayHandle) SetIcon(ic tray.Icon) {
	th.mu.Lock()
	defer th.mu.Unlock()
	th.icon = ic
	if th.tray != nil {
		th.tray.SetIcon(ic)
	}
}

// SetTitle updates the tray title.
func (th *TrayHandle) SetTitle(title string) {
	th.mu.Lock()
	defer th.mu.Unlock()
	th.title = title
	if th.tray != nil {
		th.tray.SetTitle(title)
	}
}

// SetTooltip updates the hover text.
func (th *TrayHandle) SetTooltip(tip string) {
	th.mu.Lock()
	defer th.mu.Unlock()
	th.tooltip = tip
	if th.tray != nil {
		th.tray.SetTooltip(tip)
	}
}

// SetMenu replaces the context menu. Actions run on the app loop.
func (th *TrayHandle) SetMenu(m menu.Menu) {
	value := m.Clone()
	if th.app != nil {
		wrapMenuItems(th.app.callbacks.post, value.Items)
	}
	th.mu.Lock()
	defer th.mu.Unlock()
	th.menu = value
	if th.tray != nil && !th.app.traits().RendersTrayMenusInApp {
		th.tray.SetMenu(value)
	}
}

// OnClick replaces the click handler. It runs on the app loop, not the OS
// thread or a document loop. Pass nil to remove the handler.
func (th *TrayHandle) OnClick(fn func(tray.ClickEvent)) {
	if th.app == nil {
		if t := th.Tray(); t != nil {
			t.OnClick(fn)
		}

		return
	}

	th.mu.Lock()
	th.onClick = fn
	th.mu.Unlock()
}

// TogglePanel returns an OnClick handler that toggles an open panel at the
// left click's screen anchor. A menu press hides an unpinned panel.
func (th *TrayHandle) TogglePanel(p *PanelHandle) func(tray.ClickEvent) {
	return func(ev tray.ClickEvent) {
		if p == nil || p.app != th.app {
			return
		}
		switch ev.Button {
		case event.ButtonLeft:
			p.Post(func() { p.toggle(ev) })
		case event.ButtonRight:
			th.mu.Lock()
			hasMenu := !th.menu.IsEmpty()
			th.mu.Unlock()
			if hasMenu {
				p.Post(func() {
					if !p.pinned.Load() {
						p.hideNow()
					}
				})
			}
		}
	}
}
