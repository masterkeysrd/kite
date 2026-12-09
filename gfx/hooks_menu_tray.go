package gfx

import (
	"strconv"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/kitex"
)

type menuHookState struct {
	mu        sync.RWMutex
	callbacks map[string]func()
	bound     bool
	lastHost  any
	lastMenu  menu.Menu
}

func (s *menuHookState) updateCallbacks(m menu.Menu) {
	next := make(map[string]func())
	collectMenuCallbacks("", m.Items, next)
	s.mu.Lock()
	s.callbacks = next
	s.mu.Unlock()
}

func (s *menuHookState) clearCallbacks() {
	s.mu.Lock()
	s.callbacks = nil
	s.mu.Unlock()
}

func (s *menuHookState) invoke(path string) {
	s.mu.RLock()
	fn := s.callbacks[path]
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func collectMenuCallbacks(prefix string, items []menu.Item, dst map[string]func()) {
	for i := range items {
		path := prefix + strconv.Itoa(i)
		if items[i].OnClick != nil {
			dst[path] = items[i].OnClick
		}
		if len(items[i].Submenu.Items) > 0 {
			collectMenuCallbacks(path+".", items[i].Submenu.Items, dst)
		}
	}
}

func wrapLiveMenu(m menu.Menu, state *menuHookState) menu.Menu {
	out := m.Clone()
	wrapLiveMenuItems("", out.Items, state)
	return out
}

func wrapLiveMenuItems(prefix string, items []menu.Item, state *menuHookState) {
	for i := range items {
		path := prefix + strconv.Itoa(i)
		if items[i].OnClick != nil {
			p := path
			items[i].OnClick = func() {
				state.invoke(p)
			}
		}
		if len(items[i].Submenu.Items) > 0 {
			wrapLiveMenuItems(path+".", items[i].Submenu.Items, state)
		}
	}
}

func equalMenuCallbacksPresence(a, b menu.Menu) bool {
	if len(a.Items) != len(b.Items) {
		return false
	}
	for i := range a.Items {
		if (a.Items[i].OnClick != nil) != (b.Items[i].OnClick != nil) {
			return false
		}
		if !equalMenuCallbacksPresence(a.Items[i].Submenu, b.Items[i].Submenu) {
			return false
		}
	}
	return true
}

type visibleHost interface {
	Visible() bool
}

type appMenuHost interface {
	SetAppMenu(menu.Menu)
}

type trayHost interface {
	Tray() tray.Tray
}

func currentVisible(doc dom.Document) bool {
	if doc == nil {
		return true
	}
	if h, ok := dom.HostAs[visibleHost](doc); ok {
		return h.Visible()
	}
	return true
}

func resolveTray(doc dom.Document) tray.Tray {
	if doc == nil {
		return nil
	}
	if h, ok := dom.HostAs[trayHost](doc); ok {
		return h.Tray()
	}
	return nil
}

func resolveAppMenuHosted(doc dom.Document) bool {
	if doc == nil {
		return false
	}
	if eng, ok := dom.HostAs[*Engine](doc); ok {
		return engine.AppMenuHosted(eng)
	}
	return false
}

// UseAppMenuHosted reports whether an external OS shell (such as macOS global
// NSMenu or KDE Global Menu) is currently hosting the window's application
// menu, and re-renders whenever host availability changes. When false, the
// application should render an in-window [MenuBar].
func UseAppMenuHosted() bool {
	getDoc := UseDocument()
	hosted, setHosted := kitex.UseState(resolveAppMenuHosted(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(engine.EventAppMenuHostChange, func(event.Event) {
			setHosted(resolveAppMenuHosted(doc))
		})
		if cur := resolveAppMenuHosted(doc); cur != hosted() {
			setHosted(cur)
		}
		return sub.Cancel
	})
	return hosted()
}

// UseVisible returns the host window or panel's current visibility and
// re-renders the component whenever visibility changes.
func UseVisible() bool {
	getDoc := UseDocument()
	visible, setVisible := kitex.UseState(currentVisible(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventVisibilityChange, func(ev event.Event) {
			if change, ok := ev.(*event.VisibilityEvent); ok {
				setVisible(change.Visible)
			}
		})
		if v := currentVisible(doc); v != visible() {
			setVisible(v)
		}
		return sub.Cancel
	})
	return visible()
}

// UseAppMenu declaratively binds m as the engine's application menu while the
// component is mounted, rebuilding the OS menu only when its structure or
// visual metadata changes while always invoking the latest OnClick closures.
func UseAppMenu(m menu.Menu) {
	getDoc := UseDocument()
	snapshot := m.Clone()
	stateRef := kitex.UseRef(&menuHookState{})
	kitex.UseEffectEveryRender(func() {
		doc := getDoc()
		if doc == nil {
			return
		}
		h, ok := dom.HostAs[appMenuHost](doc)
		if !ok {
			return
		}
		st := stateRef.Current
		st.updateCallbacks(snapshot)
		if !st.bound || st.lastHost != any(h) || !st.lastMenu.EqualStructure(snapshot) || !equalMenuCallbacksPresence(st.lastMenu, snapshot) {
			st.bound = true
			st.lastHost = any(h)
			st.lastMenu = snapshot
			h.SetAppMenu(wrapLiveMenu(snapshot, st))
		}
	})
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		h, ok := dom.HostAs[appMenuHost](doc)
		if !ok {
			return nil
		}
		st := stateRef.Current
		return func() {
			st.clearCallbacks()
			st.bound = false
			st.lastHost = nil
			st.lastMenu = menu.Menu{}
			h.SetAppMenu(menu.Menu{})
		}
	})
}

// UseTray returns the [Tray] bound to the host engine, or nil if none is bound.
// If a tray is attached after initial render, the component re-renders.
func UseTray() tray.Tray {
	getDoc := UseDocument()
	bound, setBound := kitex.UseState(resolveTray(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(engine.EventTrayChange, func(event.Event) {
			setBound(resolveTray(doc))
		})
		if cur := resolveTray(doc); cur != bound() {
			setBound(cur)
		}
		return sub.Cancel
	})
	return bound()
}

// UseTrayIcon declaratively updates the bound tray's icon. No-op when no tray
// is bound.
func UseTrayIcon(icon tray.Icon) {
	tr := UseTray()
	kitex.UseEffect(func() {
		if tr != nil {
			tr.SetIcon(icon)
		}
	}, tr, icon)
}

// UseTrayTitle declaratively updates the bound tray's title. No-op when no tray
// is bound.
func UseTrayTitle(title string) {
	tr := UseTray()
	kitex.UseEffect(func() {
		if tr != nil {
			tr.SetTitle(title)
		}
	}, tr, title)
}

// UseTrayTooltip declaratively updates the bound tray's tooltip. No-op when no
// tray is bound.
func UseTrayTooltip(tip string) {
	tr := UseTray()
	kitex.UseEffect(func() {
		if tr != nil {
			tr.SetTooltip(tip)
		}
	}, tr, tip)
}

// UseTrayMenu declaratively updates the bound tray's menu, rebuilding the OS
// tray menu only when its structure or visual metadata changes while always
// invoking the latest OnClick closures. No-op when no tray is bound.
func UseTrayMenu(m menu.Menu) {
	tr := UseTray()
	snapshot := m.Clone()
	stateRef := kitex.UseRef(&menuHookState{})
	kitex.UseEffectEveryRender(func() {
		st := stateRef.Current
		if tr == nil {
			st.clearCallbacks()
			st.bound = false
			st.lastHost = nil
			st.lastMenu = menu.Menu{}
			return
		}
		st.updateCallbacks(snapshot)
		if !st.bound || st.lastHost != any(tr) || !st.lastMenu.EqualStructure(snapshot) || !equalMenuCallbacksPresence(st.lastMenu, snapshot) {
			st.bound = true
			st.lastHost = any(tr)
			st.lastMenu = snapshot
			tr.SetMenu(wrapLiveMenu(snapshot, st))
		}
	})
}
