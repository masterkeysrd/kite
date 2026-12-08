package engine

import (
	"math"
	"runtime"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

type menuShortcutBinding struct {
	spec    menu.ShortcutSpec
	onClick func()
}

func compileMenuShortcuts(m menu.Menu) []menuShortcutBinding {
	var out []menuShortcutBinding
	var walk func(menu.Menu)
	walk = func(cur menu.Menu) {
		for _, it := range cur.Items {
			if it.Disabled {
				continue
			}
			if it.Kind == menu.KindAction && it.Shortcut != "" {
				if spec, ok := menu.ParseShortcut(it.Shortcut, runtime.GOOS); ok {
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

// EventMenuStyleChange is dispatched on the document when the engine's
// resolved menu style switches between native OS menus and Kite custom menus.
const EventMenuStyleChange event.EventType = "menustylechange"

// NativeMenus reports whether e is currently presenting its menu bar natively
// through the host OS (such as macOS NSMenu, Win32 HMENU, or KDE Global Menu).
func NativeMenus(e *Engine) bool {
	return e.nativeMenus.Load()
}

// SetNativeMenus records whether e is currently backed by a native OS menu bar
// and dispatches [EventMenuStyleChange] on the document when the state changes.
func SetNativeMenus(e *Engine, native bool) {
	if e.nativeMenus.Swap(native) != native && !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventMenuStyleChange, e.doc, false))
		e.RequestFrame()
	}
}

// MenuHost holds the internal host-side callbacks that wire an [Engine] to
// native OS menu targets and Kite's built-in context-menu fallback.
type MenuHost struct {
	OnMenuBar             func(menu.Menu)
	OnContextMenu         func(menu.Menu, float32, float32) bool
	OnContextMenuFallback func(menu.Menu, float32, float32)
	OnContextMenuClose    func()
	OnWindowMenu          func(float32, float32) bool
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

// MenuBar returns a deep clone of the engine's current menu bar.
func (e *Engine) MenuBar() menu.Menu {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.menuBar.Clone()
}

// SetMenuBar replaces the engine's menu bar and notifies the native menu bar
// handler if registered.
func (e *Engine) SetMenuBar(m menu.Menu) {
	cloned := m.Clone()
	shortcuts := compileMenuShortcuts(cloned)
	e.menuMu.Lock()
	e.menuBar = cloned
	e.menuShortcuts = shortcuts
	handler := e.menuHost.OnMenuBar
	e.menuMu.Unlock()
	if handler != nil {
		handler(cloned.Clone())
	}
}

// ShowContextMenu displays m at logical coordinates (x, y), delegating to the
// native context menu handler if registered and returning true, or storing the
// active context menu and invoking the fallback handler otherwise.
func (e *Engine) ShowContextMenu(m menu.Menu, x, y float32) {
	cloned := m.Clone()

	e.menuMu.RLock()
	handler := e.menuHost.OnContextMenu
	e.menuMu.RUnlock()

	if handler != nil && handler(cloned.Clone(), x, y) {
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
		fallback(cloned.Clone(), x, y)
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
// then the menu bar, for an enabled action item with id. If found, it schedules
// OnClick on the foreground scheduler and returns true.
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
	if item, ok := findEnabledActionByID(e.MenuBar(), id); ok {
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
