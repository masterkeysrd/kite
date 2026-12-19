package gfx

import (
	"errors"
	"math"
	"slices"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
)

// PopupSurface selects where Kite draws app popups and managed menus.
type PopupSurface = resolve.PopupSurface

const (
	// PopupSurfaceAuto inherits the default, then follows backend support.
	PopupSurfaceAuto = resolve.PopupSurfaceAuto
	// PopupSurfaceWindow requests a popup window where available.
	PopupSurfaceWindow = resolve.PopupSurfaceWindow
	// PopupSurfaceOverlay keeps popups in the owning document.
	PopupSurfaceOverlay = resolve.PopupSurfaceOverlay
)

// Placement selects a preferred side and alignment. Zero means bottom-start.
// The popup flips toward more space when the preferred side does not fit.
type Placement = backend.Placement

// Side selects the edge of the anchor.
type Side = backend.Side

// Alignment selects the position along an anchor edge.
type Alignment = backend.Alignment

const (
	// SideBottom places the popup below the anchor.
	SideBottom = backend.SideBottom
	// SideTop places the popup above the anchor.
	SideTop = backend.SideTop
	// SideRight places the popup to the right.
	SideRight = backend.SideRight
	// SideLeft places the popup to the left.
	SideLeft = backend.SideLeft
	// AlignStart aligns left or top edges.
	AlignStart = backend.AlignStart
	// AlignCenter centers the popup along the edge.
	AlignCenter = backend.AlignCenter
	// AlignEnd aligns right or bottom edges.
	AlignEnd = backend.AlignEnd
)

// Dismiss selects how a popup is hidden.
type Dismiss uint8

const (
	// DismissLight hides on Escape, outside presses in the app or parent blur.
	// It requests a platform grab where possible.
	DismissLight Dismiss = iota
	// DismissManual leaves dismissal to the app and never grabs input.
	DismissManual
)

// PopupSizing selects how the popup's height is determined.
type PopupSizing uint8

const (
	// PopupSizingFixed uses the requested width and height.
	PopupSizingFixed PopupSizing = iota
	// PopupSizingContent measures the body's height at the requested width.
	PopupSizingContent
)

// PopupConfig configures a non-activating popup at creation.
type PopupConfig struct {
	// PopupSurface inherits the window and app preferences when Auto.
	PopupSurface PopupSurface
	// Sizing defaults to fixed dimensions.
	Sizing PopupSizing
	// Width is the logical width, defaulting to 220 (live: [PopupHandle.SetSize]).
	Width float32
	// Height is the logical height, defaulting to 120 (live: [PopupHandle.SetSize]).
	Height float32
	// Dismiss defaults to light dismissal (creation).
	Dismiss Dismiss
}

type popupPolicy struct{ window, context, bar PopupSurface }

func (p popupPolicy) resolve(a *App, caps backend.Caps) popupPolicy {
	p.context = a.res.ResolvePopupSurface(caps, p.context, p.window, a.cfg.PopupSurface)
	p.bar = a.res.ResolvePopupSurface(caps, p.bar, p.window, a.cfg.PopupSurface)
	return p
}

func (p popupPolicy) presenter(
	h *popupmenu.Manager,
) func(Menu, float32, float32, shell.Options) bool {
	return func(m Menu, x, y float32, opts shell.Options) bool {
		where := p.context
		if opts.OnSibling != nil {
			where = p.bar
		}
		return where == PopupSurfaceWindow && h.Show(m, x, y, opts)
	}
}

// PopupHandle controls a popup window or an overlay on the parent's loop.
// Use the body during setup or on its loop. Visibility commands are safe
// from any goroutine and never wait for the platform.
type PopupHandle struct {
	*surface
	preference PopupSurface
	sizing     PopupSizing
	owner      atomic.Pointer[surface]
	overlay    *shell.PopupOverlay
	bounds     geom.Rect
	showing    bool
	parent     *surface
	dismiss    Dismiss
	grab       backend.PopupGrab
	menu       *popupmenu.OpenRequest

	// Last requested anchor and pending first frame belong to the document loop.
	lastAt      backend.ChildPlacement
	pendingShow bool

	// The platform loop serializes mapping, callbacks and child teardown.
	generation uint64
	afterClose []func()
}

var _ Window = (*PopupHandle)(nil)

// CreatePopup creates a closed popup document on the caller's goroutine.
// Its parent must be a handle from this app and stays fixed across openings.
// A manual ancestor disables the native grab, not light dismissal.
func (a *App) CreatePopup(parent Window, cfg PopupConfig) *PopupHandle {
	if cfg.Width == 0 {
		cfg.Width = 220
	}
	if cfg.Height == 0 {
		cfg.Height = 120
	}
	s := popupParentSurface(parent)
	spec := surfaceSpec{width: cfg.Width, height: cfg.Height, hidden: true}
	if s != nil {
		spec.colorSchemePreference = s.Config().ColorSchemePreference
	}
	opts := spec.options()
	opts.Role = backend.WindowRolePanel
	opts.Frameless, opts.AlwaysOnTop, opts.SkipTaskbar, opts.NonActivating = true, true, true, true
	p := a.attachPopup(s, a.newWindowEngine(spec), opts, cfg.Dismiss)
	p.preference, p.sizing = cfg.PopupSurface, cfg.Sizing
	if s != nil {
		p.popupPolicy.window = s.popupPolicy.window
	}
	runtime.SetAutoHeight(p.host, p.sizing == PopupSizingContent)
	p.host.OnBeforePresent(p.syncPopupSize)
	p.host.OnFrameRendered(p.surface.frameRendered)
	p.host.OnFrameRendered(p.frameRendered)
	return p
}

func popupParentSurface(parent Window) *surface {
	switch w := parent.(type) {
	case *WindowHandle:
		if w != nil {
			return w.surface
		}
	case *PanelHandle:
		if w != nil {
			return w.surface
		}
	case *PopupHandle:
		if w != nil {
			return w.surface
		}
	}
	return nil
}

func (a *App) attachPopup(
	parent *surface,
	eng *runtime.Window,
	opts backend.WindowOptions,
	mode Dismiss,
) *PopupHandle {
	s := newSurface(a, eng, opts, WindowConfig{})
	p := &PopupHandle{surface: s, parent: parent, dismiss: mode}
	s.popup = p
	runtime.BindHost(s.host, p)
	if mode == DismissManual {
		p.grab = backend.GrabNone
	} else if parent != nil && parent.popup != nil && parent.popup.grab == backend.GrabNone {
		p.grab = backend.GrabNone
		a.res.WarnPopupGrab()
	}
	return p
}

func (p *PopupHandle) prepare(opts *backend.WindowOptions) error {
	if p.parent == nil || p.parent.app != p.app || p.parent.destroyed.Load() {
		return errors.New("gfx: invalid popup parent")
	}
	owner := p.parent
	parent := owner.nativeWindow()
	var caps backend.Caps
	if parent != nil {
		caps = parent.Capabilities()
	} else if owner.popup != nil && owner.popup.owner.Load() != nil {
		owner = owner.popup.owner.Load()
	} else {
		return errors.New("gfx: popup parent is closed")
	}
	if p.menu == nil {
		where := p.app.res.ResolvePopupSurface(
			caps, p.preference, p.parent.popupPolicy.window, p.app.cfg.PopupSurface,
		)
		if where == PopupSurfaceOverlay {
			p.owner.Store(owner)
			owner.Post(p.bindOverlay)
			return nil
		}
	}
	if caps.Has(backend.CapChildPopupWindow) && (p.menu == nil || !p.menu.Tray) {
		opts.Parent = parent
	}
	return nil
}

// Open starts a hidden popup session from any goroutine. Its result settles
// on the app loop. The parent must already be open.
func (p *PopupHandle) Open() *promise.Void { return p.open() }

// ShowAt opens if needed and shows after the first retained frame. Call from
// any goroutine with a rectangle in the parent's logical client coordinates.
func (p *PopupHandle) ShowAt(anchor geom.Rect, placement Placement) {
	p.openForShow(func() {
		p.lastAt = backend.ChildPlacement{Anchor: anchor, Placement: placement}
		p.show()
	})
}

// Show reuses the last anchor from any goroutine, opening if needed.
func (p *PopupHandle) Show() {
	p.openForShow(p.show)
}

func (p *PopupHandle) openForShow(show func()) {
	if p.destroyed.Load() || !p.app.accepting.Load() {
		p.warn("Popup.ShowAt", "popup destroyed or app not running")
		return
	}
	if p.parent == nil || p.parent.app != p.app || p.parent.destroyed.Load() {
		p.warn("Popup.ShowAt", "invalid popup parent")
		return
	}
	if !p.parent.isOpen() && p.parent.opening.Load() == nil {
		p.warn("Popup.ShowAt", "popup parent is closed")
		return
	}
	p.Post(show)
	p.Open().Catch(func(err error) { p.warn("Popup.ShowAt", err.Error()) })
}

func (p *PopupHandle) show() {
	if p.overlay != nil {
		p.showOverlay()
		return
	}
	p.pendingShow = true
	if runtime.Ready(p.host) {
		p.syncPopupSize()
		p.frameRendered()
	}
}

func (p *PopupHandle) frameRendered() {
	if !p.pendingShow || !runtime.Ready(p.host) {
		return
	}
	p.pendingShow = false
	c := p.lastAt
	c.Size.Width, c.Size.Height, _ = runtime.ViewportSize(p.host)
	p.app.schedule(func() {
		if win := p.nativeWindow(); win != nil {
			p.placePopup(popupmenu.MenuPlacement{
				Child: c, Card: c.Size, Screen: win.ShowAtScreen,
				Failed: func() {
					p.warn("Popup.ShowAt", "popup placement failed")
					win.Hide()
				},
			})
		}
	})
}

// Hide hides the popup from any goroutine and retains its content.
func (p *PopupHandle) Hide() {
	p.Post(func() {
		p.pendingShow = false
		if p.overlay != nil {
			p.hideOverlay()
			p.app.schedule(p.forget)
			return
		}
		p.app.schedule(p.hideMapped)
	})
}

// Close requests a cancellable close from any goroutine, retaining the document.
func (p *PopupHandle) Close() {
	if p.owner.Load() != nil {
		p.Post(func() {
			if p.closeRequested() {
				p.hideOverlay()
				p.app.schedule(p.forget)
				runtime.NotifyClose(p.host)
			}
		})
		return
	}
	if d := p.currentSession(); d != nil && !p.destroyed.Load() {
		p.Post(func() {
			if p.currentSession() == d {
				d.request()
			}
		})
	}
}

func (p *PopupHandle) closeRequested() bool {
	ev := event.NewCloseRequestEvent(event.CloseReasonUser)
	runtime.DeliverToHost(p.host, ev)
	return !ev.DefaultPrevented()
}

// Destroy permanently releases the popup without a vote from any goroutine.
func (p *PopupHandle) Destroy() {
	if p.destroyed.Swap(true) {
		return
	}
	p.host.CancelWorkers()
	if owner := p.owner.Load(); owner != nil {
		owner.host.PostMacro(p.disposeOverlay)
	} else if d := p.currentSession(); d != nil {
		d.closeWindow()
	} else {
		p.host.Close()
	}
}

func (p *PopupHandle) releaseMenu(done func()) {
	p.app.schedule(func() {
		if !p.isOpen() {
			p.Destroy()
			done()
			return
		}
		p.afterClose = append(p.afterClose, done)
		p.Destroy()
	})
}

func (a *App) closePopupChildren(d *windowEvents) {
	for _, child := range slices.Backward(a.hosts) {
		if child.s == nil {
			continue
		}
		if p := child.s.popup; p != nil && p.parent == d.s {
			p.afterClose = append(p.afterClose, d.scheduleClose)
			child.closeWindow()
			return
		}
	}
	p := d.s.popup
	if p != nil {
		p.forget()
	}
	d.closeNative()
	if p != nil {
		callbacks := p.afterClose
		p.afterClose = nil
		for _, fn := range callbacks {
			fn()
		}
	}
}

func (s *surface) inside(parent *surface) bool {
	for s != nil {
		if s == parent {
			return true
		}
		if s.popup == nil {
			break
		}
		s = s.popup.parent
	}
	return false
}

func (p *PopupHandle) root() *surface {
	s := p.parent
	for s.popup != nil {
		s = s.popup.parent
	}
	return s
}

func (p *PopupHandle) forget() {
	p.generation++
	p.app.visiblePopups = slices.DeleteFunc(p.app.visiblePopups, func(q *PopupHandle) bool {
		return q == p
	})
}

func (p *PopupHandle) hideMapped() {
	if !slices.Contains(p.app.visiblePopups, p) {
		return
	}
	p.forget()
	if p.owner.Load() != nil {
		p.Post(p.hideOverlay)
	} else if win := p.nativeWindow(); win != nil {
		win.Hide()
	}
}

func (p *PopupHandle) dismissMapped() {
	p.hideMapped()
	if p.menu != nil {
		p.menu.Dismiss()
	}
}

func (p *PopupHandle) registerPopup(depth int) {
	if p.dismiss == DismissLight && depth == 0 {
		for _, q := range slices.Backward(p.app.visiblePopups) {
			if q != p && q.dismiss == DismissLight && !p.parent.inside(q.surface) &&
				q.parent.inside(p.root()) {
				q.dismissMapped()
			}
		}
	}
	p.forget()
	p.app.visiblePopups = append(p.app.visiblePopups, p)
}

func (p *PopupHandle) placePopup(m popupmenu.MenuPlacement) {
	win, parent := p.nativeWindow(), p.parent.nativeWindow()
	if win == nil || parent == nil || p.destroyed.Load() {
		return
	}
	c := m.Child
	p.registerPopup(c.Depth)
	generation := p.generation
	failed := func() {
		if generation == p.generation {
			p.forget()
			m.Failed()
		}
	}
	if p.menu != nil && p.menu.Tray && c.Depth == 0 {
		m.Screen(geom.Point{})
		return
	}
	if parent.Capabilities().Has(backend.CapChildPopupWindow) {
		c.Grab, c.GrabRefused = p.grab, p.app.res.WarnPopupGrab
		win.PlaceChild(c, func(ok bool) {
			if !ok {
				failed()
				return
			}
			if p.menu == nil && generation == p.generation {
				if d := p.currentSession(); d != nil {
					d.Post(&backend.RawVisibilityEvent{Visible: true})
				}
			}
		})
		return
	}
	parent.MapPoint(c.Anchor.Origin, func(origin geom.Point, ok bool) {
		if generation != p.generation {
			return
		}
		if !ok {
			failed()
			return
		}
		c.Anchor.Origin, c.Size = origin, m.Card
		m.Screen(shell.PlacePopup(c, p.parent.popupBounds()))
	})
}

func (s *surface) popupBounds() geom.Rect {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.frame.display.WorkArea; r.Size.Width > 0 && r.Size.Height > 0 {
		return r
	}
	const span = math.MaxFloat32 / 4
	return geom.Rect{
		Origin: geom.Point{X: -span, Y: -span},
		Size:   geom.Size{Width: 2 * span, Height: 2 * span},
	}
}

func (d *windowEvents) observePopupInput(raw backend.RawEvent) {
	switch r := raw.(type) {
	case *backend.RawKeyEvent:
		if r.IsComposing || r.Up || r.Code != key.KeyEscape {
			return
		}
	case *backend.RawMouseEvent:
		if r.Action != mouse.ActionDown || r.Button == mouse.ButtonNone {
			return
		}
	case *backend.RawFocusEvent:
		if r.Focused {
			return
		}
	case *backend.RawVisibilityEvent:
		if !r.Visible && d.s.popup != nil && d.s.popup.menu == nil {
			d.main(d.s.popup.forget)
		}
		return
	default:
		return
	}
	source := d.s
	if mouse, ok := raw.(*backend.RawMouseEvent); ok {
		for _, p := range slices.Backward(d.s.overlays) {
			if p.showing && p.bounds.Contains(Point{X: mouse.X, Y: mouse.Y}) {
				source = p.surface
				break
			}
		}
	}
	d.main(func() { d.app.dismissOutside(source, raw) })
}

func (a *App) dismissOutside(source *surface, raw backend.RawEvent) {
	for _, p := range slices.Backward(a.visiblePopups) {
		if p.dismiss == DismissManual {
			continue
		}
		switch raw.(type) {
		case *backend.RawKeyEvent:
			if !source.inside(p.root()) {
				continue
			}
			if p.menu != nil {
				return
			}
			p.dismissMapped()
			return
		case *backend.RawMouseEvent:
			if source.inside(p.surface) || p.menu != nil && source == p.parent {
				continue
			}
		case *backend.RawFocusEvent:
			if p.menu != nil || !p.parent.inside(source) {
				continue
			}
		}
		p.dismissMapped()
	}
}
