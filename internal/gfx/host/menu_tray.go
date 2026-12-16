package host

import (
	"math"
	"sync"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	input "github.com/masterkeysrd/kite/internal/event"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gfx/text"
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

func (e *Window) matchMenuShortcut(k key.Key) (func(), bool) {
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
func AppMenuHosted(e *Window) bool {
	return e.appMenuHosted.Load()
}

// RegisterAppMenuSlot records that an app-menu slot is mounted, and whether it
// carries a renderer, so presentation resolution can see it. It does not change
// whether the OS menu bar shows the menu: only resolution decides that. The
// returned function unregisters the slot.
func RegisterAppMenuSlot(e *Window, hasRenderer bool) (release func()) {
	e.menuMu.Lock()
	e.appMenuSlots++
	if hasRenderer {
		e.appMenuSlotRenderers++
	}
	handler := e.menuHost.OnAppMenuSlots
	e.menuMu.Unlock()
	if handler != nil {
		handler()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			e.menuMu.Lock()
			e.appMenuSlots--
			if hasRenderer {
				e.appMenuSlotRenderers--
			}
			handler := e.menuHost.OnAppMenuSlots
			e.menuMu.Unlock()
			if handler != nil {
				handler()
			}
		})
	}
}

// AppMenuSlots returns how many app-menu slots are mounted and how many of
// them carry a renderer.
func AppMenuSlots(e *Window) (mounted, withRenderer int) {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenuSlots, e.appMenuSlotRenderers
}

// AppMenuForm reads the in-window form from any goroutine.
func AppMenuForm(e *Window) resolve.AppMenuForm {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenuForm
}

// SetAppMenuForm refreshes mounted slots on the document loop.
func SetAppMenuForm(e *Window, form resolve.AppMenuForm) {
	e.menuMu.Lock()
	previous := e.appMenuForm
	e.appMenuForm = form
	e.menuMu.Unlock()
	if previous != form && !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventAppMenuChange, e.doc, false))
		e.notifyState()
		e.RequestFrame()
	}
}

// AppMenuPresentation returns the resolved app-menu presentation recorded by
// [SetAppMenuPresentation]. It is [backend.PresentAuto] until the window
// resolves it, which in-window slots treat like managed.
func AppMenuPresentation(e *Window) backend.Presentation {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenuPres
}

// SetAppMenuPresentation records the resolved app-menu presentation of e. The
// caller resolves it from the window's config and the backend capabilities.
// The registered menu and its shortcuts stay active either way. When the value
// changes, the host handler receives the menu (or an empty menu to clear the
// OS menu bar) and the document is notified so in-window slots re-render.
func SetAppMenuPresentation(e *Window, p backend.Presentation) {
	hosted := p == backend.PresentNative
	e.menuMu.Lock()
	prevPres := e.appMenuPres
	e.appMenuPres = p
	prev := e.appMenuHosted.Swap(hosted)
	handler := e.menuHost.OnAppMenu
	var cloned menu.Menu
	if hosted {
		cloned = e.appMenu.Clone()
	}
	e.menuMu.Unlock()

	if prev != hosted && handler != nil {
		if hosted {
			handler(cloned)
		} else {
			handler(menu.Menu{})
		}
	}
	if prevPres != p && !e.IsClosed() {
		e.deliver(e.doc, event.NewBaseEvent(EventAppMenuChange, e.doc, false))
		e.notifyState()
		e.RequestFrame()
	}
}

// MenuHost holds the internal host-side callbacks that wire an [Window] to
// native OS menu targets and Kite's built-in context-menu fallback.
type MenuHost struct {
	OnAppMenu func(menu.Menu)
	// OnAppMenuSlots runs after an app-menu slot mounts or unmounts, so the
	// window can resolve the app-menu presentation again.
	OnAppMenuSlots func()
	// OnContextMenu asks the OS to show the context menu and returns at once.
	// The host calls done, from any goroutine, with whether the OS showed the
	// menu and it has been dismissed; when it did not, the engine opens its
	// own menu then.
	OnContextMenu func(m menu.Menu, x, y float32, done func(shown bool))
	// OnContextMenuManaged opens Kite's menu in OS popup windows and reports
	// success; false falls through to the in-window overlay.
	OnContextMenuManaged func(menu.Menu, float32, float32, shell.Options) bool
	// OnContextMenuFallback opens Kite's menu as in-window overlays.
	OnContextMenuFallback func(menu.Menu, float32, float32, shell.Options)
	OnContextMenuClose    func()
	// OnContextMenuManagedClose closes a menu showing in OS popup windows.
	OnContextMenuManagedClose func()
	// OnWindowMenu asks the OS to show the window menu and returns at once.
	OnWindowMenu func(x, y float32)
	// ResolveContextMenu reports the presentation in effect for a menu opened
	// with or without a renderer. Nil means native whenever OnContextMenu is
	// set.
	ResolveContextMenu func(hasRenderer bool) backend.Presentation
}

// ConfigureMenuHost atomically updates e's internal [MenuHost] callbacks.
func ConfigureMenuHost(e *Window, fn func(*MenuHost)) {
	if e == nil || fn == nil {
		return
	}
	e.menuMu.Lock()
	fn(&e.menuHost)
	e.menuMu.Unlock()
}

// AppMenu returns a deep clone of the engine's current application menu.
func (e *Window) AppMenu() menu.Menu {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.appMenu.Clone()
}

// SetAppMenu replaces the engine's application menu. The host handler is
// notified only while the OS shell is actively hosting the AppMenu; the menu
// and its compiled shortcuts remain registered in every hosting mode.
func (e *Window) SetAppMenu(m menu.Menu) {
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
func (e *Window) ShowContextMenu(m menu.Menu, x, y float32) {
	e.ShowContextMenuWith(m, x, y, shell.Options{})
}

// ShowContextMenuWith is like [Window.ShowContextMenu] with a renderer and
// placement. A renderer resolves an automatic presentation to managed, and
// the OS menu is used only when the resolved presentation is native.
func (e *Window) ShowContextMenuWith(m menu.Menu, x, y float32, opts shell.Options) {
	cloned := m.Clone()

	e.menuMu.RLock()
	host := e.menuHost
	e.menuMu.RUnlock()

	gen := e.beginMenu(opts.Owner)
	opts.OnClose = e.menuCloser(gen, opts.OnClose)

	native := host.OnContextMenu != nil
	if native && host.ResolveContextMenu != nil {
		native = host.ResolveContextMenu(opts.Renderer != nil) == backend.PresentNative
	}
	if native {
		host.OnContextMenu(cloned.Clone(), x, y, func(shown bool) {
			e.PostMacro(func() {
				if shown {
					opts.OnClose()
					e.CloseContextMenu()
					return
				}
				e.showOwnContextMenu(cloned, x, y, opts, host)
			})
		})
		return
	}
	e.showOwnContextMenu(cloned, x, y, opts, host)
}

func (e *Window) showOwnContextMenu(
	cloned menu.Menu,
	x, y float32,
	opts shell.Options,
	host MenuHost,
) {
	if host.OnContextMenuManaged != nil &&
		host.OnContextMenuManaged(cloned.Clone(), x, y, opts) {
		e.CloseContextMenu()
		return
	}

	e.menuMu.Lock()
	previousClose := e.ctxOnClose
	e.ctxMenu = cloned
	e.ctxMenuPos = geom.Point{X: x, Y: y}
	e.ctxMenuOpen = true
	e.ctxOnClose = opts.OnClose
	fallback := e.menuHost.OnContextMenuFallback
	e.menuMu.Unlock()

	if previousClose != nil {
		previousClose()
	}
	if fallback != nil {
		fallback(cloned.Clone(), x, y, opts)
	}
}

// ContextMenu returns a deep clone of e's active fallback context menu, its
// requested origin, and whether one is currently open.
func ContextMenu(e *Window) (menu.Menu, geom.Point, bool) {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	if !e.ctxMenuOpen {
		return menu.Menu{}, geom.Point{}, false
	}
	return e.ctxMenu.Clone(), e.ctxMenuPos, true
}

// CloseContextMenu clears any active fallback context menu state and notifies
// the fallback close handler if one was open.
func (e *Window) CloseContextMenu() {
	e.menuMu.Lock()
	wasOpen := e.ctxMenuOpen
	e.ctxMenu = menu.Menu{}
	e.ctxMenuPos = geom.Point{}
	e.ctxMenuOpen = false
	closeHandler := e.menuHost.OnContextMenuClose
	onClose := e.ctxOnClose
	e.ctxOnClose = nil
	e.menuMu.Unlock()

	if wasOpen && closeHandler != nil {
		closeHandler()
	}
	if wasOpen && onClose != nil {
		onClose()
	}
}

// CloseManagedMenu closes a menu that Kite shows in OS popup windows. Menus
// shown as in-window overlays close through [Window.CloseContextMenu].
func CloseManagedMenu(e *Window) {
	e.menuMu.RLock()
	closeFn := e.menuHost.OnContextMenuManagedClose
	e.menuMu.RUnlock()
	if closeFn != nil {
		closeFn()
	}
}

// ShowWindowMenu asks the OS to show the native window system menu at (x, y)
// and reports whether the window has one. The OS shows it without the engine
// waiting for it.
func (e *Window) ShowWindowMenu(x, y float32) bool {
	e.menuMu.RLock()
	handler := e.menuHost.OnWindowMenu
	e.menuMu.RUnlock()
	if handler == nil {
		return false
	}
	handler(x, y)
	return true
}

// Tray returns the system tray bound to the engine, or nil.
func (e *Window) Tray() tray.Tray {
	e.menuMu.RLock()
	defer e.menuMu.RUnlock()
	return e.tray
}

// SetTray binds a system tray to the engine and notifies listeners when changed.
func (e *Window) SetTray(t tray.Tray) {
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
func (e *Window) TriggerMenu(id string) bool {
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
func (e *Window) Visible() bool {
	return e.visible.Load()
}

// SetVisible updates the engine's visibility state. When visibility changes, it
// dispatches a [event.VisibilityEvent] on the document and requests a frame when
// becoming visible.
func (e *Window) SetVisible(v bool) {
	if e.IsClosed() {
		return
	}
	e.applyVisibility(&input.RawVisibility{Visible: v})
}

func (e *Window) applyVisibility(raw input.RawInput) {
	events := e.synth.Process(raw)
	if len(events) == 0 {
		return
	}
	e.publishVisibility(events[0].(*event.VisibilityEvent))
	e.notifyState()
}

func (e *Window) publishVisibility(ev *event.VisibilityEvent) {
	e.visible.Store(ev.Visible)
	if ev.Visible && e.loop.Visible == nil {
		e.loop.Visible = e.Visible
	}
	e.deliver(e.doc, ev)
	if ev.Visible {
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
	}
}

// AutoHeight reports whether e is configured for content-driven height.
func AutoHeight(e *Window) bool {
	return e.autoHeight.Load()
}

// SetAutoHeight marks whether e is hosted by an auto-height panel.
func SetAutoHeight(e *Window, v bool) {
	if e.autoHeight.Swap(v) != v {
		internaldom.AsDirtyElement(e.doc.Body()).MarkStyleDirty()
	}
}

// MeasureContentHeight ensures fresh sync, style, and layout at width and
// returns the laid-out content height of e's mounted root element(s) in
// logical pixels (clamped >= 0).
func MeasureContentHeight(e *Window, width float32) float32 {
	if e.IsClosed() {
		return 0
	}
	if body := e.doc.Body(); body.OwnerDocument() != e.doc {
		r, _ := body.GetBoundingClientRect()
		return r.Size.Height
	}
	if !AutoHeight(e) {
		SetAutoHeight(e, true)
		defer SetAutoHeight(e, false)
	}
	e.layout.EnsureFreshLayout()
	if internaldom.CheckPhases {
		defer internaldom.EnterPhase(e.doc, internaldom.Layout)()
	}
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
func MeasureContentSize(e *Window, maxWidth float32) geom.Size {
	if e.IsClosed() {
		return geom.Size{}
	}
	e.layout.EnsureFreshLayout()
	if internaldom.CheckPhases {
		defer internaldom.EnterPhase(e.doc, internaldom.Layout)()
	}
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

// MeasureText returns the advance width of s, in logical px, shaped at
// fontSize in the default font with e's font registry. Menus use it to size
// their shortcut column. It returns 0 when e has no shaper. Call it on the
// engine's thread.
func MeasureText(e *Window, s string, fontSize float32) float32 {
	if e == nil || e.pipeline == nil || s == "" {
		return 0
	}
	shaper, ok := e.pipeline.Context.Shaper.(*text.Shaper)
	if !ok || shaper == nil {
		return 0
	}
	c := style.DefaultStyle()
	c.FontSize = fontSize
	var width float32
	for _, g := range shaper.ShapeGlyphs(s, &c).Glyphs {
		width = max(width, g.X+g.Advance)
	}
	return width
}
