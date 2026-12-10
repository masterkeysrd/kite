package engine

import (
	"math"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

type menuShortcutBinding struct {
	spec    menu.ShortcutSpec
	onClick func()
}

func compileMenuShortcuts(m menu.Menu, shortcutOS string) []menuShortcutBinding {
	var out []menuShortcutBinding
	var walk func(menu.Menu)
	walk = func(cur menu.Menu) {
		for _, it := range cur.Items {
			if it.Disabled {
				continue
			}
			if it.Kind == menu.KindAction && it.Shortcut != "" {
				if spec, ok := menu.ParseShortcut(it.Shortcut, shortcutOS); ok {
					out = append(out, menuShortcutBinding{spec: spec, onClick: it.OnClick})
				}
			}
			if it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0 {
				walk(it.Submenu)
			}
		}
	}
	walk(m)
	return out
}

func (e *Engine) matchMenuShortcut(k key.Key) (func(), bool) {
	e.menuMu.RLock()
	for _, b := range e.menuShortcuts {
		if b.spec.Matches(k) {
			fn := b.onClick
			e.menuMu.RUnlock()
			return fn, fn != nil
		}
	}
	e.menuMu.RUnlock()
	return nil, false
}

// EventTrayChange is dispatched on the document when the engine's bound tray
// changes.
const EventTrayChange event.EventType = "traychange"

// EventAppMenuChange is dispatched on the document when the engine's bound
// application menu changes, so in-window menu components re-render.
const EventAppMenuChange event.EventType = "appmenuchange"

// AppMenuHosted reports whether an external OS shell (such as macOS global
// NSMenu or KDE Global Menu) is currently hosting e's AppMenu.
func AppMenuHosted(e *Engine) bool {
	return e.appMenuHosted.Load()
}

// AppMenuOSAvailable reports whether the native OS shell can host an AppMenu
// (e.g. macOS or KDE Global Menu).
func AppMenuOSAvailable(e *Engine) bool {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.osAppMenuAvailable
}

// AppMenuCustom reports whether the app explicitly suppressed OS global menu
// bar hosting via [SetAppMenuCustom].
func AppMenuCustom(e *Engine) bool {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenuCustom
}

// SetAppMenuCustom marks whether the app renders its AppMenu in-window,
// suppressing (or restoring) OS global menu bar hosting while keeping the
// registered menu and its compiled shortcuts active.
func SetAppMenuCustom(e *Engine, custom bool) {
	e.menuMu.Lock()
	e.appMenuCustom = custom
	e.menuMu.Unlock()
	e.syncAppMenuHosting()
}

// AcquireInWindowAppMenu registers a mounted in-window AppMenu host (such as
// [gfx.MenuButton]) that suppresses OS global menu bar hosting while keeping
// the registered menu and its compiled shortcuts active. Each acquire must be
// balanced by a matching [ReleaseInWindowAppMenu].
func AcquireInWindowAppMenu(e *Engine) {
	e.menuMu.Lock()
	e.appMenuSuppressCount++
	e.menuMu.Unlock()
	e.syncAppMenuHosting()
}

// ReleaseInWindowAppMenu unregisters one mounted in-window AppMenu host,
// restoring OS global menu bar hosting when no in-window hosts remain.
func ReleaseInWindowAppMenu(e *Engine) {
	e.menuMu.Lock()
	if e.appMenuSuppressCount > 0 {
		e.appMenuSuppressCount--
	}
	e.menuMu.Unlock()
	e.syncAppMenuHosting()
}

// InWindowAppMenuSuppressed reports whether at least one in-window AppMenu
// host is mounted, suppressing OS global menu bar hosting.
func InWindowAppMenuSuppressed(e *Engine) bool {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenuSuppressCount > 0
}

// syncAppMenuHosting recomputes the effective OS AppMenu hosting state from
// OS availability, the custom preference, and mounted in-window hosts, and
// notifies the host handler and document when it changes. Callers must not
// hold e.menuMu.
func (e *Engine) syncAppMenuHosting() {
	e.menuMu.Lock()
	hosted := e.osAppMenuAvailable && !e.appMenuCustom && e.appMenuSuppressCount == 0
	prev := e.appMenuHosted.Swap(hosted)
	prevCustom := e.appMenuCustom
	prevSuppressed := e.appMenuSuppressCount > 0
	handler := e.menuHost.OnAppMenu
	var cloned menu.Menu
	if hosted {
		cloned = e.appMenu.Clone()
	}
	e.menuMu.Unlock()

	if prev != hosted {
		if handler != nil {
			if hosted {
				handler(cloned.Clone())
			} else {
				handler(menu.Menu{})
			}
		}
	}
	// Dispatch on any hosting-relevant transition, not only on the effective
	// OS-hosted flip: on platforms without an OS menu shell (Windows, Linux,
	// Web, headless) the custom preference and in-window host acquire/release
	// still change the effective presentation and must re-render in-window
	// menu components.
	if prev != hosted || prevCustom != e.appMenuCustom || prevSuppressed != (e.appMenuSuppressCount > 0) {
		if !e.IsClosed() {
			e.notifyState()
			e.RequestFrame()
		}
	}
}

// SetAppMenuHosted records whether an external OS shell is currently able to
// host e's AppMenu and re-syncs the effective hosting state.
func SetAppMenuHosted(e *Engine, available bool) {
	e.menuMu.Lock()
	e.osAppMenuAvailable = available
	e.menuMu.Unlock()
	e.syncAppMenuHosting()
}

// MenuHost holds the internal host-side callbacks that wire an [Engine] to
// native OS menu targets and Kite's built-in context-menu fallback.
type MenuHost struct {
	OnAppMenu func(menu.Menu)
	// OnContextMenu opens the OS context menu and reports success.
	OnContextMenu func(menu.Menu, float32, float32) bool
	// OnContextMenuManaged opens Kite's menu in OS popup windows and reports
	// success; false falls through to the in-window overlay.
	OnContextMenuManaged func(menu.Menu, float32, float32, shell.Options) bool
	// OnContextMenuFallback opens Kite's menu as in-window overlays.
	OnContextMenuFallback func(menu.Menu, float32, float32, shell.Options)
	OnContextMenuClose    func()
	OnWindowMenu          func(float32, float32) bool
	// ResolveContextMenu reports the presentation in effect for a menu opened
	// with or without a renderer. Nil means native whenever OnContextMenu is
	// set.
	ResolveContextMenu func(hasRenderer bool) platform.Presentation
}

// ConfigureMenuHost atomically updates e's internal [MenuHost] callbacks.
func ConfigureMenuHost(e *Engine, fn func(*MenuHost)) {
	if e == nil || fn == nil {
		return
	}
	e.menuMu.Lock()
	fn(&e.menuHost)
	e.menuMu.Unlock()
}

// AppMenu returns a deep clone of the engine's current application menu.
func (e *Engine) AppMenu() menu.Menu {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenu.Clone()
}

// SetAppMenu replaces the engine's application menu. The host handler is
// notified only while the OS shell is actively hosting the AppMenu; the menu
// and its compiled shortcuts remain registered in every hosting mode.
func (e *Engine) SetAppMenu(m menu.Menu) {
	cloned := m.Clone()
	shortcuts := compileMenuShortcuts(cloned, e.options.Traits.ShortcutOS)
	e.menuMu.Lock()
	e.appMenu = cloned
	e.menuShortcuts = shortcuts
	handler := e.menuHost.OnAppMenu
	hosted := e.appMenuHosted.Load()
	e.menuMu.Unlock()
	if handler != nil && hosted {
		handler(cloned.Clone())
	}
	if !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventAppMenuChange, e.doc, false))
		e.RequestFrame()
	}
}

// ShowContextMenu displays m at logical coordinates (x, y), delegating to the
// native context menu handler if registered and returning true, or storing the
// active context menu and invoking the fallback handler otherwise.
func (e *Engine) ShowContextMenu(m menu.Menu, x, y float32) {
	e.ShowContextMenuWith(m, x, y, shell.Options{})
}

// ShowContextMenuWith is like [Engine.ShowContextMenu] with a renderer and
// placement. A renderer resolves an automatic presentation to managed, and
// the OS menu is used only when the resolved presentation is native.
func (e *Engine) ShowContextMenuWith(m menu.Menu, x, y float32, opts shell.Options) {
	cloned := m.Clone()

	e.menuMu.RLock()
	host := e.menuHost
	e.menuMu.RUnlock()

	native := host.OnContextMenu != nil
	if native && host.ResolveContextMenu != nil {
		native = host.ResolveContextMenu(opts.Renderer != nil) == platform.PresentNative
	}
	if native && host.OnContextMenu(cloned.Clone(), x, y) {
		e.CloseContextMenu()
		return
	}
	if host.OnContextMenuManaged != nil &&
		host.OnContextMenuManaged(cloned.Clone(), x, y, opts) {
		e.CloseContextMenu()
		return
	}

	e.menuMu.Lock()
	e.ctxMenu = cloned
	e.ctxMenuPos = geom.Point{X: x, Y: y}
	e.ctxMenuOpen = true
	fallback := e.menuHost.OnContextMenuFallback
	e.menuMu.Unlock()

	if fallback != nil {
		fallback(cloned.Clone(), x, y, opts)
	}
}

// ContextMenu returns a deep clone of e's active fallback context menu, its
// requested origin, and whether one is currently open.
func ContextMenu(e *Engine) (menu.Menu, geom.Point, bool) {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	if !e.ctxMenuOpen {
		return menu.Menu{}, geom.Point{}, false
	}
	return e.ctxMenu.Clone(), e.ctxMenuPos, true
}

// CloseContextMenu clears any active fallback context menu state and notifies
// the fallback close handler if one was open.
func (e *Engine) CloseContextMenu() {
	e.menuMu.Lock()
	wasOpen := e.ctxMenuOpen
	e.ctxMenu = menu.Menu{}
	e.ctxMenuPos = geom.Point{}
	e.ctxMenuOpen = false
	closeHandler := e.menuHost.OnContextMenuClose
	e.menuMu.Unlock()

	if wasOpen && closeHandler != nil {
		closeHandler()
	}
}

// ShowWindowMenu invokes the native window system menu at (x, y) if supported.
func (e *Engine) ShowWindowMenu(x, y float32) bool {
	e.menuMu.RLock()
	handler := e.menuHost.OnWindowMenu
	e.menuMu.RUnlock()
	if handler == nil {
		return false
	}
	return handler(x, y)
}

// Tray returns the system tray bound to the engine, or nil.
func (e *Engine) Tray() tray.Tray {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.tray
}

// SetTray binds a system tray to the engine and notifies listeners when changed.
func (e *Engine) SetTray(t tray.Tray) {
	e.menuMu.Lock()
	changed := e.tray != t
	e.tray = t
	e.menuMu.Unlock()
	if changed && !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventTrayChange, e.doc, false))
		e.RequestFrame()
	}
}

// TriggerMenu searches the active context menu first (closing it if matched),
// then the application menu, for an enabled action item with id. If found, it
// schedules OnClick on the foreground scheduler and returns true.
func (e *Engine) TriggerMenu(id string) bool {
	if id == "" {
		return false
	}
	if ctxMenu, _, open := ContextMenu(e); open {
		if item, ok := findEnabledActionByID(ctxMenu, id); ok {
			e.CloseContextMenu()
			if item.OnClick != nil {
				e.PostMacro(item.OnClick)
			}
			return true
		}
	}
	if item, ok := findEnabledActionByID(e.AppMenu(), id); ok {
		if item.OnClick != nil {
			e.PostMacro(item.OnClick)
		}
		return true
	}
	return false
}

func findEnabledActionByID(m menu.Menu, id string) (menu.Item, bool) {
	if id == "" {
		return menu.Item{}, false
	}
	for _, it := range m.Items {
		if it.Disabled {
			continue
		}
		if it.ID == id {
			if it.Kind != menu.KindAction {
				return menu.Item{}, false
			}
			return it, true
		}
		if it.Kind == menu.KindSubmenu || len(it.Submenu.Items) > 0 {
			if found, ok := findEnabledActionByID(it.Submenu, id); ok {
				return found, true
			}
		}
	}
	return menu.Item{}, false
}

// Visible reports whether the engine is currently visible.
func (e *Engine) Visible() bool {
	return e.visible.Load()
}

// SetVisible updates the engine's visibility state. When visibility changes, it
// dispatches a [event.VisibilityEvent] on the document and requests a frame when
// becoming visible.
func (e *Engine) SetVisible(v bool) {
	if e.IsClosed() {
		return
	}
	if e.visible.Swap(v) == v {
		return
	}
	e.deliver(e.doc, event.NewVisibilityEvent(v))
	e.notifyState()
	if v {
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
	}
}

// AutoHeight reports whether e is configured for content-driven height.
func AutoHeight(e *Engine) bool {
	return e.autoHeight.Load()
}

// SetAutoHeight marks whether e is hosted by an auto-height panel.
func SetAutoHeight(e *Engine, v bool) {
	e.autoHeight.Store(v)
}

// MeasureContentHeight ensures fresh sync, style, and layout at width and
// returns the laid-out content height of e's mounted root element(s) in
// logical pixels (clamped >= 0).
func MeasureContentHeight(e *Engine, width float32) float32 {
	if e.IsClosed() {
		return 0
	}
	e.view.EnsureFreshLayout()
	measureWidth := width
	if measureWidth <= 0 {
		measureWidth = e.options.Width
	}
	if measureWidth <= 0 {
		measureWidth = 1
	}

	if math.Abs(float64(measureWidth-e.options.Width)) > 0.01 {
		viewport := layout.Sz(port.PxToUnit(measureWidth), port.PxToUnit(e.options.Height))
		space := layout.NewConstraintSpaceBuilder(viewport).
			SetContainingSpace(viewport).
			SetContainerSpace(viewport).
			SetIsFixedInlineSize(true).
			SetIsFixedBlockSize(false).
			ToConstraintSpace()
		e.tree.MarkDirty(render.DirtyLayout)
		frag := render.LayoutSubtree(e.pipeline.Context, e.tree, space)
		e.tree.MarkDirty(render.DirtyLayout)
		if frag == nil {
			return 0
		}
		return max(0, port.UnitToPx(frag.Size.Height))
	}

	var total layout.Unit
	for child := e.tree.FirstChild(); child != nil; child = child.NextSibling() {
		ls := child.LayoutStyle()
		if ls.Display == layout.DisplayNone {
			continue
		}
		frag := child.Fragment()
		if frag == nil {
			continue
		}
		total += ls.Margin.Top + frag.Size.Height + ls.Margin.Bottom
	}
	return max(0, port.UnitToPx(total))
}

// MeasureContentSize ensures fresh sync and style, then measures the natural
// shrink-wrapped size of e's mounted root element(s) up to maxWidth in logical
// pixels. Useful for sizing floating popup menus before showing them.
func MeasureContentSize(e *Engine, maxWidth float32) geom.Size {
	if e.IsClosed() {
		return geom.Size{}
	}
	e.view.EnsureFreshLayout()
	if maxWidth <= 0 {
		maxWidth = 640
	}
	viewport := layout.Sz(port.PxToUnit(maxWidth), layout.InfiniteBlockSize)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		SetIsFixedInlineSize(false).
		SetIsFixedBlockSize(false).
		ToConstraintSpace()

	var maxW, totalH layout.Unit
	for child := e.tree.FirstChild(); child != nil; child = child.NextSibling() {
		ls := child.LayoutStyle()
		if ls.Display == layout.DisplayNone {
			continue
		}
		mm := layout.IntrinsicMinMaxSizes(e.pipeline.Context, child)
		cw := min(mm.Max, viewport.Width)
		if cw <= 0 {
			cw = viewport.Width
		}
		cSpace := space
		cSpace.AvailableSize.Width = cw
		cSpace.ContainingSpace.Width = cw
		cSpace.ContainerSpace.Width = cw
		cSpace.IsFixedInlineSize = true
		frag := layout.GetAlgorithm(child).Layout(e.pipeline.Context, child, cSpace)
		if frag == nil {
			continue
		}
		w := ls.Margin.Left + frag.Size.Width + ls.Margin.Right
		if w > maxW {
			maxW = w
		}
		totalH += ls.Margin.Top + frag.Size.Height + ls.Margin.Bottom
	}
	e.tree.MarkDirty(render.DirtyLayout)
	return geom.Size{
		Width:  max(0, port.UnitToPx(maxW)),
		Height: max(0, port.UnitToPx(totalH)),
	}
}
