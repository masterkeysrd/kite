package gfx

import (
	"context"
	"strconv"
	"sync"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/kitex"
)

// UseDocument returns a function that resolves the document the component is
// rendered into. The function returns nil until the component is mounted, so
// call it from effects and event handlers rather than during render.
func UseDocument() func() dom.Document {
	get := kitex.UseHostResolver()
	return func() dom.Document {
		if h, ok := get().(interface{ Document() dom.Document }); ok {
			return h.Document()
		}
		return nil
	}
}

type schemeHost interface {
	ColorScheme() event.ColorScheme
}

func currentScheme(doc dom.Document) ColorScheme {
	if doc == nil {
		return ColorSchemeUnknown
	}
	if h, ok := dom.HostAs[schemeHost](doc); ok {
		return h.ColorScheme()
	}
	return ColorSchemeUnknown
}

// UseColorScheme returns the host's effective color scheme and re-renders the
// component whenever the active light/dark appearance changes. It returns
// ColorSchemeUnknown when the host reports no preference.
//
// When only styling changes between schemes, prefer declarative
// [style.Style.Media] rules with [style.Q]().Dark() / Light() so elements
// adapt without re-rendering components.
func UseColorScheme() ColorScheme {
	getDoc := UseDocument()
	scheme, setScheme := kitex.UseState(currentScheme(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
			if change, ok := ev.(*event.ColorSchemeEvent); ok {
				setScheme(change.Scheme)
			}
		})
		if s := currentScheme(doc); s != scheme() {
			setScheme(s)
		}
		return sub.Cancel
	})
	return scheme()
}

func currentViewport(doc dom.Document) Size {
	if doc == nil {
		return Size{}
	}
	if view := doc.DefaultView(); view != nil {
		return view.ViewportSize()
	}
	return Size{}
}

// UseViewport returns the current viewport dimensions in logical pixels and
// re-renders the component whenever the window or host surface is resized.
//
// When only styling changes across breakpoints, prefer declarative
// [style.Style.Media] rules so layout and paint adapt without re-rendering
// components.
func UseViewport() Size {
	getDoc := UseDocument()
	size, setSize := kitex.UseState(currentViewport(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventResize, func(ev event.Event) {
			var next Size
			if view := doc.DefaultView(); view != nil {
				next = view.ViewportSize()
			} else if resize, ok := ev.(*event.ResizeEvent); ok {
				next = Size{Width: resize.Width, Height: resize.Height}
			} else {
				return
			}
			if next != size() {
				setSize(next)
			}
		})
		if cur := currentViewport(doc); cur != size() {
			setSize(cur)
		}
		return sub.Cancel
	})
	return size()
}

type themeStateHost interface {
	Theme() theme.Theme
}

func currentTheme(doc dom.Document) Theme {
	if doc == nil {
		return Theme{}
	}
	if h, ok := dom.HostAs[themeStateHost](doc); ok {
		return h.Theme()
	}
	return Theme{SystemScheme: currentScheme(doc)}.Normalized()
}

// UseTheme returns the host's current resolved [Theme] (system scheme, app
// preference, effective scheme, OS accent color, reduced-motion, and
// high-contrast flags) and re-renders whenever any theme property changes.
func UseTheme() Theme {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(currentTheme(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventThemeChange, func(ev event.Event) {
			if change, ok := ev.(*theme.ChangeEvent); ok {
				setCur(change.Theme)
			}
		})
		if t := currentTheme(doc); !t.Equal(cur()) {
			setCur(t)
		}
		return sub.Cancel
	})
	return cur()
}

type clipboardHost interface {
	Clipboard() Clipboard
}

func currentClipboard(doc dom.Document) Clipboard {
	if doc == nil {
		return nil
	}
	if h, ok := dom.HostAs[clipboardHost](doc); ok {
		return h.Clipboard()
	}
	return nil
}

// UseClipboard returns the [Clipboard] provider installed on the host engine,
// or nil when none is configured.
func UseClipboard() Clipboard {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(currentClipboard(getDoc()))
	kitex.UseEffectCleanup(func() func() {
		next := currentClipboard(getDoc())
		if (next == nil) != (cur() == nil) {
			setCur(next)
		}
		return nil
	})
	return cur()
}

type traitsHost interface {
	Traits() backend.Traits
}

func currentTraits(doc dom.Document) backend.Traits {
	if doc != nil {
		if h, ok := dom.HostAs[traitsHost](doc); ok {
			return h.Traits()
		}
	}
	return defaultTraits()
}

// UseTraits returns the host engine's [backend.Traits] conventions (shortcut
// style, titlebar chrome, menu overlay look, and OS shell behaviours). Traits
// are fixed per engine, so the value never changes across re-renders.
func UseTraits() backend.Traits {
	return currentTraits(UseDocument()())
}

// UseApp binds app actions to the current document's loop.
func UseApp() AppBridge {
	if s := surfaceOf(UseDocument()()); s != nil {
		return s.bridge()
	}
	return AppBridge{}
}

// WindowControls operates on the component's own window.
type WindowControls interface {
	// Update queues work on the component's window loop.
	Update(context.Context, func()) *promise.Promise[promise.None]
	// SetTitle requests a new title.
	SetTitle(string)
	// SetTitleBar updates the title bar configuration.
	SetTitleBar(TitleBarConfig)
	// RequestClose starts a cancellable close request.
	RequestClose()
	// Focus requests keyboard focus.
	Focus()
	// Focused reports the last known focus state.
	Focused() bool
	// State returns the latest cached window state.
	State() WindowState
	// StartDrag begins moving the window.
	StartDrag()
	// StartResize begins resizing from an edge.
	StartResize(ResizeEdge)
	// ToggleMaximize switches between normal and maximized states.
	ToggleMaximize()
	// ShowWindowMenu requests the system menu at the given point.
	ShowWindowMenu(x, y float32)
}

var _ WindowControls = (*WindowHandle)(nil)

// UseWindow returns local controls or nil outside a window.
func UseWindow() WindowControls {
	if w := WindowOf(UseDocument()()); w != nil {
		return w
	}
	return nil
}

// UsePanel returns the handle of the panel the component is rendered into, or
// nil when it is rendered inside a window. It is [PanelOf] applied to the
// component's document.
func UsePanel() *PanelHandle {
	return PanelOf(UseDocument()())
}

// UseWindowState returns what sel selects from the [WindowState] of the
// window or panel the component is rendered into, and re-renders the
// component only when that value changes. The selected type must be
// comparable, for example:
//
//	maximized := gfx.UseWindowState(func(s gfx.WindowState) bool {
//		return s.Display == gfx.DisplayStateMaximized
//	})
//
// It is [WindowHandle.State] plus [WindowHandle.OnStateChange] behind a
// selector. Outside a window or panel it selects from the zero state.
func UseWindowState[T comparable](sel func(WindowState) T) T {
	getDoc := UseDocument()
	cur, setCur := kitex.UseState(selectState(getDoc(), sel))
	kitex.UseEffectCleanup(func() func() {
		s := surfaceOf(getDoc())
		if s == nil {
			return nil
		}
		cancel := s.OnStateChange(func(next WindowState, _ Changed) {
			if v := sel(next); v != cur() {
				setCur(v)
			}
		})
		if next := sel(s.State()); next != cur() {
			setCur(next)
		}
		return cancel
	})
	return cur()
}

func selectState[T comparable](doc dom.Document, sel func(WindowState) T) T {
	if s := surfaceOf(doc); s != nil {
		return sel(s.State())
	}
	return sel(WindowState{})
}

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

type appMenuHost interface {
	SetAppMenu(menu.Menu)
}

type trayHost interface {
	Tray() tray.Tray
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
		sub := doc.AddEventListener(host.EventTrayChange, func(event.Event) {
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
