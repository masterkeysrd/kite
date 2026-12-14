package popup

import (
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

const (
	popupDefaultWidth    float32 = 220
	popupDefaultHeight   float32 = 120
	popupMinHeight       float32 = 32
	popupMeasureMaxWidth float32 = 480
	blurCheckDelay               = 25 * time.Millisecond
)

// Parent is what a [Host] takes from the window that owns it: the engine whose
// loop runs the menu stack, the native window, and the shared resources new
// popup engines are built from.
type Parent struct {
	// Engine is the engine of the owning window. Its loop runs the host.
	Engine *host.Window
	// Window is the native window of the owning window.
	Window backend.Window
	// Traits are the platform conventions popup engines render with.
	Traits backend.Traits
	// Fonts is the registry shared by every engine of the app.
	Fonts *text.FontRegistry
	// Rasters shares immutable pixels across windows.
	Rasters *paint.RasterCache
	// Main queues fn on the app thread, where native windows live, and
	// returns at once. It is safe from any goroutine.
	Main func(fn func())
	// Open starts the loop of a popup window and creates its native window on
	// the app thread, the way every window opens. It returns without waiting.
	Open func(req OpenRequest)
}

// OpenRequest describes one popup window for [Parent.Open].
type OpenRequest struct {
	// Options are the native window options.
	Options backend.WindowOptions
	// Engine is the popup's engine; its loop is the window's loop.
	Engine *host.Window
	// Handle handles one event of the window on the window's loop.
	Handle func(backend.RawEvent)
	// ParentWindow, when set, returns the native window the popup is a child
	// of. It runs on the app thread right before the window is created.
	ParentWindow func() backend.Window
	// Ready runs on the app thread once the window exists, or failed.
	Ready func(win backend.Window, err error)
}

type popupKind uint8

const (
	popupScreen popupKind = iota
	popupChild
	popupTray
	popupKinds
)

// popupLevel is one reusable OS popup window with its own engine and loop.
//
// Whether the level draws its own shadow is decided with the level, before its
// window exists. win belongs to the app thread. ready, pending, awaiting,
// mapped and lastCursor belong to the popup's loop; the flags are shared.
type popupLevel struct {
	depth  int
	kind   popupKind
	shadow bool
	eng    *host.Window

	win backend.Window

	presented  func() uint64
	ready      bool
	pending    []func()
	awaiting   *placement
	mapped     bool
	lastCursor backend.Cursor

	focused atomic.Bool
	open    atomic.Bool
	hides   atomic.Int32
}

// placement is a mounted level waiting for the first frame drawn after its
// content was mounted, before its window is positioned and shown.
type placement struct {
	surface   *popupSurface
	anchor    geom.Rect
	geometry  popupGeometry
	placement shell.Placement
	presented uint64
}

// post queues fn on the popup's loop, in order with everything else queued
// there, and returns at once. Work waits until the popup's window exists and
// the engine is bound to it, so levels are built with the theme and backdrop
// the window reported.
func (l *popupLevel) post(fn func()) {
	l.eng.PostMacro(func() {
		if !l.ready {
			l.pending = append(l.pending, fn)
			return
		}
		fn()
	})
}

// markReady runs the work queued before the window existed. It runs on the
// popup's loop.
func (l *popupLevel) markReady() {
	l.ready = true
	pending := l.pending
	l.pending = nil
	for _, fn := range pending {
		fn()
	}
}

// Host owns the popup windows and the menu stack of one window, the way a
// browser page owns its dropdowns. The stack runs on the loop of the owning
// window; every popup level is a child window with a loop of its own.
type Host struct {
	p Parent

	mu        sync.Mutex
	pools     [popupKinds][]*popupLevel
	stack     *shell.Stack
	onDismiss func()
	blurSeq   uint64
	closed    bool
	bridge    *parentBridge
}

// New returns a Host for the window described by p.
func New(p Parent) *Host { return &Host{p: p} }

// Show opens m as a context menu of the window at (x, y) and reports whether
// it was handed to popup windows. It must run on the window's loop.
func (h *Host) Show(m menu.Menu, x, y float32, opts shell.Options) bool {
	if h == nil || m.IsEmpty() {
		return false
	}
	var kind popupKind
	if h.p.Window.Capabilities().Has(backend.CapScreenCoords) {
		kind = popupScreen
	} else if h.p.Engine.Caps().Has(backend.CapChildPopupWindow) {
		kind = popupChild
	} else {
		return false
	}
	anchor := opts.Anchor
	if anchor.Size == (geom.Size{}) {
		anchor = geom.Rect{
			Origin: geom.Point{X: x, Y: y},
			Size:   geom.Size{Width: 1, Height: 1},
		}
	}
	return h.open(&popupPresenter{h: h, kind: kind}, m, anchor, opts)
}

// ShowTrayMenu opens m as the menu of a tray item, anchored at anchor when
// hasAnchor is true. It must run on the window's loop.
func (h *Host) ShowTrayMenu(m menu.Menu, anchor geom.Rect, hasAnchor bool) bool {
	if h == nil || m.IsEmpty() {
		return false
	}
	pres := &popupPresenter{
		h:             h,
		kind:          popupTray,
		trayAnchor:    anchor,
		hasTrayAnchor: hasAnchor,
	}
	return h.open(pres, m, anchor, shell.Options{})
}

func (h *Host) open(
	pres *popupPresenter,
	m menu.Menu,
	anchor geom.Rect,
	opts shell.Options,
) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.blurSeq++
	h.mu.Unlock()
	h.CloseAll()

	var renderer chrome.MenuRenderer = &chrome.DefaultMenuRenderer{}
	if opts.Renderer != nil {
		renderer = opts.Renderer
	}
	var st *shell.Stack
	st = shell.NewStack(pres, renderer, func() { h.stackClosed(st) })
	st.SetSibling(opts.OnSibling)
	h.mu.Lock()
	h.stack = st
	h.onDismiss = opts.OnClose
	h.mu.Unlock()
	if !st.Open(m, anchor, opts.Placement) {
		h.mu.Lock()
		if h.stack == st {
			h.stack, h.onDismiss = nil, nil
		}
		h.mu.Unlock()
		return false
	}
	if pres.kind == popupScreen {
		h.attachParentBridge()
	}
	return true
}

func (h *Host) stackClosed(st *shell.Stack) {
	h.mu.Lock()
	if h.stack != st {
		h.mu.Unlock()
		return
	}
	h.blurSeq++
	dismiss := h.onDismiss
	h.stack, h.onDismiss = nil, nil
	h.mu.Unlock()
	h.detachParentBridge()
	if dismiss != nil {
		h.p.Engine.PostMacro(dismiss)
	}
}

func (h *Host) currentStack() *shell.Stack {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stack
}

// CloseAll closes the open menu stack, if any. It must run on the window's
// loop.
func (h *Host) CloseAll() {
	if h == nil {
		return
	}
	if st := h.currentStack(); st != nil {
		st.Close()
	}
}

// WindowFocusChanged closes the window's menus when it gains focus, and when
// it loses focus while its menus are non-activating popups. Wayland child
// popups are left alone: opening a grabbed xdg_popup legitimately sends
// wl_keyboard::leave to the parent surface while the popup is active. It must
// run on the window's loop.
func (h *Host) WindowFocusChanged(focused bool) {
	if h == nil {
		return
	}
	if focused {
		h.CloseAll()
		return
	}
	h.mu.Lock()
	screen := !h.closed && h.bridge != nil
	h.mu.Unlock()
	if screen {
		h.CloseAll()
	}
}

func (h *Host) dismissLevel(depth int) {
	if st := h.currentStack(); st != nil {
		st.CloseFrom(depth)
	}
}

func (h *Host) fail(lvl *popupLevel) {
	lvl.open.Store(false)
	lvl.focused.Store(false)
	lvl.post(func() { lvl.awaiting, lvl.mapped = nil, false })
	h.p.Engine.PostMacro(h.CloseAll)
}

// popupPresenter provides the OS popup windows of one open menu stack.
type popupPresenter struct {
	h             *Host
	kind          popupKind
	trayAnchor    geom.Rect
	hasTrayAnchor bool
	surfaces      []*popupSurface
}

var _ shell.Presenter = (*popupPresenter)(nil)

func (p *popupPresenter) Surface(depth int) (shell.Surface, bool) {
	for len(p.surfaces) <= depth {
		p.surfaces = append(p.surfaces, &popupSurface{p: p, depth: len(p.surfaces)})
	}
	lvl, err := p.h.ensureLevel(p.kind, depth)
	if err != nil {
		return nil, false
	}
	s := p.surfaces[depth]
	s.lvl = lvl
	return s, true
}

func (p *popupPresenter) Activate(fn func()) { p.Post(fn) }

func (p *popupPresenter) Post(fn func()) { p.h.p.Engine.PostMacro(fn) }

func (p *popupPresenter) Reveal(depth int) {
	if p.kind == popupChild || depth >= len(p.surfaces) {
		return
	}
	lvl := p.surfaces[depth].lvl
	if lvl == nil || !lvl.open.Load() {
		return
	}
	lvl.post(func() {
		if !lvl.open.Load() {
			return
		}
		p.h.mu.Lock()
		p.h.blurSeq++
		p.h.mu.Unlock()
		lvl.focused.Store(true)
		p.h.p.Main(func() {
			if lvl.win != nil {
				lvl.win.Show()
			}
		})
	})
}

// popupSurface presents one menu level in one OS popup window.
type popupSurface struct {
	p     *popupPresenter
	depth int
	lvl   *popupLevel
}

var (
	_ shell.Surface      = (*popupSurface)(nil)
	_ shell.TextMeasurer = (*popupSurface)(nil)
)

// MeasureText implements [shell.TextMeasurer] with the popup engine's fonts.
// It must run on the popup's loop, inside [popupSurface.Async].
func (s *popupSurface) MeasureText(text string, fontSize float32) float32 {
	return host.MeasureText(s.lvl.eng, text, fontSize)
}

// Env describes the popup's engine. It must run on the popup's loop.
func (s *popupSurface) Env() shell.Env {
	eng := s.lvl.eng
	w, h, _ := host.ViewportSize(eng)
	return shell.Env{
		Document:       eng.Document(),
		Traits:         eng.Traits(),
		Theme:          eng.Theme(),
		MaterialActive: materialBackdrop(eng),
		Viewport:       geom.Size{Width: w, Height: h},
	}
}

// ClientShadow reports the decision made when the level was created.
func (s *popupSurface) ClientShadow() bool { return s.lvl.shadow }

// Async queues fn on the popup's loop and returns at once.
func (s *popupSurface) Async(fn func()) { s.lvl.post(fn) }

func popupWrapStyle(clientShadow bool, background style.Color) style.Style {
	s := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Background(background)
	if clientShadow {
		s = s.Padding(
			winPopupShadowTop, winPopupShadowRight, winPopupShadowBottom, winPopupShadowLeft,
		)
	}
	return s
}

// popupGeometry is how a shown level sits in its window.
type popupGeometry struct {
	card           geom.Size
	winW, winH     float32
	insetL, insetT float32
	pal            shell.Palette
}

// Show mounts face and sizes the popup's engine to it on the popup's loop. The
// window is positioned and shown by [Host.frameDone], once a frame with the
// mounted content ended.
func (s *popupSurface) Show(face dom.Element, anchor geom.Rect, pl shell.Placement) bool {
	lvl := s.lvl
	h := s.p.h
	_, _, scale := host.ViewportSize(h.p.Engine)
	h.syncLevelTheme(lvl)
	g := lvl.mount(face, scale)
	lvl.open.Store(true)
	lvl.focused.Store(true)
	if lvl.presented() != 0 {
		lvl.mapped = true
		h.p.Main(func() { s.place(anchor, g, pl) })
		return true
	}
	lvl.awaiting = &placement{
		surface:   s,
		anchor:    anchor,
		geometry:  g,
		placement: pl,
		presented: lvl.presented(),
	}
	return true
}

// mount builds the level's window content, sizes the engine to it and makes it
// visible. It runs on the popup's loop.
func (l *popupLevel) mount(face dom.Element, scale float32) popupGeometry {
	eng := l.eng
	wrap := element.NewView(eng.Document())
	background := popupRootBackground(l)
	wrap.SetStyle(popupWrapStyle(l.shadow, background))
	wrap.AppendChild(face)
	eng.Mount(wrap)

	pal := shell.PaletteFor(eng.Traits(), eng.Theme(), materialBackdrop(eng))
	sz := host.MeasureContentSize(eng, popupMeasureMaxWidth)
	var insetW, insetH, insetL, insetT float32
	if l.shadow {
		insetW = winPopupShadowLeft + winPopupShadowRight
		insetH = winPopupShadowTop + winPopupShadowBottom
		insetL, insetT = winPopupShadowLeft, winPopupShadowTop
	}
	card := geom.Size{
		Width:  float32(math.Ceil(float64(max(pal.MinWidth, sz.Width-insetW)))),
		Height: float32(math.Ceil(float64(max(popupMinHeight, sz.Height-insetH)))),
	}
	winW, winH := card.Width+insetW, card.Height+insetH
	wrap.SetStyle(
		popupWrapStyle(l.shadow, background).
			Width(style.Px(winW)).
			Height(style.Px(winH)),
	)
	if scale <= 0 {
		scale = 1
	}
	eng.Resize(winW, winH, scale)
	eng.SetVisible(true)
	return popupGeometry{
		card: card, winW: winW, winH: winH, insetL: insetL, insetT: insetT, pal: pal,
	}
}

// place positions and shows the level's native window. It runs on the app
// thread; a level that cannot be placed closes the stack through the owning
// window's loop.
func (s *popupSurface) place(anchor geom.Rect, g popupGeometry, pl shell.Placement) {
	lvl := s.lvl
	win := lvl.win
	if win == nil {
		s.p.h.fail(lvl)
		return
	}
	if s.p.kind == popupChild {
		if !win.Capabilities().Has(backend.CapChildPopupWindow) {
			s.p.h.fail(lvl)
			return
		}
		size := geom.Size{Width: g.winW, Height: g.winH}
		child := backend.ChildPlacement{Anchor: anchor, Size: size, Depth: s.depth}
		win.PlaceChild(child, func(placed bool) {
			if !placed {
				s.p.h.fail(lvl)
			}
		})
		return
	}
	if s.p.kind == popupTray && s.depth == 0 {
		s.placeAt(win, g, geom.Point{})
		return
	}
	parent := s.anchorWindow()
	if parent == nil || !parent.Capabilities().Has(backend.CapScreenCoords) {
		s.p.h.fail(lvl)
		return
	}
	parent.MapPoint(anchor.Origin, func(origin geom.Point, mapped bool) {
		if lvl.win == nil || lvl.win.ID() != win.ID() {
			return
		}
		if !mapped {
			s.p.h.fail(lvl)
			return
		}
		anchor.Origin = origin
		at := shell.Place(anchor, g.card, unboundedScreen, pl, shell.OffsetsFor(g.pal))
		s.placeAt(win, g, at)
	})
}

func (s *popupSurface) placeAt(win backend.Window, g popupGeometry, at geom.Point) {
	if rs, ok := win.(backend.Resizer); ok {
		rs.SetContentSize(g.winW, g.winH)
	}
	s.present(geom.Point{X: at.X - g.insetL, Y: at.Y - g.insetT})
}

var unboundedScreen = geom.Rect{
	Origin: geom.Point{X: -math.MaxFloat32 / 4, Y: -math.MaxFloat32 / 4},
	Size:   geom.Size{Width: math.MaxFloat32 / 2, Height: math.MaxFloat32 / 2},
}

func (s *popupSurface) anchorWindow() backend.Window {
	if s.depth == 0 {
		return s.p.h.p.Window
	}
	prev := s.p.h.levelAt(s.p.kind, s.depth-1)
	if prev == nil {
		return nil
	}
	return prev.win
}

func (s *popupSurface) present(at geom.Point) {
	win := s.lvl.win
	if win == nil {
		return
	}
	if s.p.kind == popupTray && s.depth == 0 {
		if pt, ok := win.(backend.Anchorer); ok {
			pt.ShowAnchored(s.p.trayAnchor, s.p.hasTrayAnchor)
		}
		return
	}
	if win.Capabilities().Has(backend.CapScreenCoords) {
		win.ShowAtScreen(at)
	} else if pt, ok := win.(backend.Anchorer); ok {
		pt.ShowAnchored(geom.Rect{Origin: at}, true)
	} else {
		s.p.h.fail(s.lvl)
	}
}

// Hide queues the removal of the level behind whatever was queued before it,
// so a level hidden before its first frame never reaches the screen. The
// native window is hidden only when it was shown.
func (s *popupSurface) Hide() {
	lvl := s.lvl
	if lvl == nil {
		return
	}
	main := s.p.h.p.Main
	lvl.post(func() {
		lvl.awaiting = nil
		if !lvl.open.CompareAndSwap(true, false) {
			return
		}
		lvl.focused.Store(false)
		lvl.eng.SetVisible(false)
		if !lvl.mapped {
			return
		}
		lvl.mapped = false
		lvl.hides.Add(1)
		main(func() {
			if lvl.win != nil {
				lvl.win.Hide()
			}
		})
	})
}

var errPopupHostClosed = errors.New("gfx: popup host closed")

func (h *Host) levelAt(kind popupKind, depth int) *popupLevel {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cachedLevel(kind, depth)
}

func (h *Host) cachedLevel(kind popupKind, depth int) *popupLevel {
	if pool := h.pools[kind]; depth < len(pool) {
		return pool[depth]
	}
	return nil
}

func (h *Host) storeLevel(kind popupKind, depth int, lvl *popupLevel) {
	pool := h.pools[kind]
	for len(pool) <= depth {
		pool = append(pool, nil)
	}
	pool[depth] = lvl
	h.pools[kind] = pool
}

func (h *Host) ensureLevel(kind popupKind, depth int) (*popupLevel, error) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errPopupHostClosed
	}
	if lvl := h.cachedLevel(kind, depth); lvl != nil {
		h.mu.Unlock()
		return lvl, nil
	}
	h.mu.Unlock()

	lvl := h.newLevel(kind, depth)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		h.release(lvl)
		return nil, errPopupHostClosed
	}
	h.storeLevel(kind, depth, lvl)
	h.mu.Unlock()
	return lvl, nil
}

// newLevel starts a popup level: its engine and loop run at once and its
// native window is created on the app thread without waiting for it.
func (h *Host) newLevel(kind popupKind, depth int) *popupLevel {
	parentEng := h.p.Engine
	pref := parentEng.Theme().Preference
	shadow := drawsClientShadow(kind, h.p.Traits)
	backdrop := popupBackdrop(shadow)
	eng := host.New(host.Options{
		Width:                 popupDefaultWidth,
		Height:                popupDefaultHeight,
		ScaleFactor:           1,
		Traits:                h.p.Traits,
		Fonts:                 h.p.Fonts,
		Rasters:               h.p.Rasters,
		ColorScheme:           parentEng.ColorScheme(),
		Backdrop:              backdrop,
		ColorSchemePreference: pref,
		Hidden:                true,
		AutoHeight:            true,
	})
	winOpts := backend.WindowOptions{
		Title:                 "Kite Menu",
		Width:                 popupDefaultWidth,
		Height:                popupDefaultHeight,
		Frameless:             true,
		Role:                  backend.WindowRolePanel,
		AlwaysOnTop:           true,
		SkipTaskbar:           true,
		Backdrop:              backdrop,
		ColorSchemePreference: pref,
	}
	switch kind {
	case popupScreen:
		winOpts.NonActivating = true
	case popupTray:
		winOpts.Title = "Kite Tray Menu"
	}
	lvl := &popupLevel{
		depth:     depth,
		kind:      kind,
		shadow:    shadow,
		eng:       eng,
		presented: func() uint64 { return host.PresentCount(eng) },
	}
	req := OpenRequest{
		Options: winOpts,
		Engine:  eng,
		Handle:  func(raw backend.RawEvent) { h.handle(lvl, raw) },
		Ready:   func(win backend.Window, err error) { h.ready(lvl, win, err) },
	}
	if kind == popupChild {
		req.ParentWindow = func() backend.Window {
			if depth == 0 {
				return h.p.Window
			}
			if prev := h.levelAt(kind, depth-1); prev != nil {
				return prev.win
			}
			return nil
		}
	}
	eng.OnFrameRendered(func() { h.frame(lvl) })
	eng.OnStop(func() {
		host.ConfigureThemeHost(eng, nil)
		host.ConfigureBackdropHost(eng, nil)
		h.p.Main(func() {
			if lvl.win != nil {
				lvl.win.Close()
			}
		})
	})
	h.p.Open(req)
	return lvl
}

// ready runs on the app thread when the level's native window exists. It
// hands the window to the popup's loop, which then runs what was queued for the
// level. Whether the level draws its own shadow was decided before the window
// existed; the window is only asked to be see-through when it must be, and
// whether it can be comes from its capabilities, never from its surface.
func (h *Host) ready(lvl *popupLevel, win backend.Window, err error) {
	if err == nil && lvl.kind == popupChild {
		if !win.Capabilities().Has(backend.CapChildPopupWindow) {
			err = errors.New("gfx: parent window does not support child popups")
		}
	}
	if err != nil {
		if win != nil {
			win.Close()
		}
		h.fail(lvl)
		return
	}
	lvl.win = win
	canTransparent := win.Capabilities().Has(backend.CapBackdrop)
	eng := lvl.eng
	eng.PostMacro(func() {
		if lvl.shadow && canTransparent && !eng.BackdropActive() {
			eng.SetBackdrop(theme.BackdropTransparent)
		}
		lvl.markReady()
	})
}

func (h *Host) handle(lvl *popupLevel, raw backend.RawEvent) {
	eng := lvl.eng
	switch r := raw.(type) {
	case *backend.RawBeginFrameEvent:
		eng.HandleBackendInput(r)
	case *backend.RawResizeEvent:
		eng.Resize(r.Width, r.Height, r.Scale)
	case *backend.RawVisibilityEvent:
		h.visibilityChanged(lvl, r.Visible)
	case *backend.RawFocusInEvent:
		eng.HandleBackendInput(raw)
		lvl.focused.Store(true)
	case *backend.RawFocusOutEvent:
		eng.HandleBackendInput(raw)
		lvl.focused.Store(false)
		if lvl.open.Load() && lvl.kind != popupChild {
			h.scheduleBlurCheck()
		}
	case *backend.RawCloseRequestEvent:
		h.p.Main(func() {
			if lvl.win != nil {
				lvl.win.Close()
			}
		})
	default:
		eng.HandleBackendInput(raw)
	}
}

// frameSubmitted runs on the popup's loop after each step of its frame. The
// first frame submitted after the level's content was mounted is the moment its
// window is positioned and shown, so the window never appears empty or with
// the previous menu's content. Submitted, not drawn: a backend holds the frame
// until the window can take a buffer (a Wayland popup only after showing gave
// it a role), and draws it as the window maps.
func (h *Host) frameSubmitted(lvl *popupLevel) {
	p := lvl.awaiting
	if p == nil || lvl.presented() <= p.presented {
		return
	}
	lvl.awaiting = nil
	lvl.mapped = true
	h.p.Main(func() { p.surface.place(p.anchor, p.geometry, p.placement) })
}

func (h *Host) visibilityChanged(lvl *popupLevel, visible bool) {
	if !visible && lvl.hides.Load() > 0 {
		lvl.hides.Add(-1)
		return
	}
	lvl.eng.SetVisible(visible)
	if visible || lvl.kind != popupChild {
		return
	}
	lvl.mapped = false
	if lvl.open.CompareAndSwap(true, false) {
		lvl.focused.Store(false)
		h.p.Engine.PostMacro(func() { h.dismissLevel(lvl.depth) })
	}
}

func (h *Host) frame(lvl *popupLevel) {
	eng := lvl.eng
	h.frameSubmitted(lvl)
	if cursor := eng.HoveredCursor(); cursor != lvl.lastCursor {
		lvl.lastCursor = cursor
		h.p.Main(func() {
			if lvl.win != nil {
				lvl.win.SetCursor(cursor)
			}
		})
	}
}

func (h *Host) scheduleBlurCheck() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.blurSeq++
	seq := h.blurSeq
	h.mu.Unlock()
	time.AfterFunc(blurCheckDelay, func() {
		h.p.Engine.PostMacro(func() {
			h.mu.Lock()
			if h.closed || h.blurSeq != seq {
				h.mu.Unlock()
				return
			}
			anyOpen, anyFocused := false, false
			for _, pool := range h.pools {
				for _, lvl := range pool {
					if lvl == nil || !lvl.open.Load() {
						continue
					}
					anyOpen = true
					anyFocused = anyFocused || lvl.focused.Load()
				}
			}
			h.mu.Unlock()
			if anyOpen && !anyFocused {
				h.CloseAll()
			}
		})
	})
}

// release stops a level's loop and closes its engine and window.
func (h *Host) release(lvl *popupLevel) {
	lvl.eng.Close()
}

// Cleanup closes the open menu stack and every popup window, deepest level
// first, before the owning window closes. The host cannot be used afterwards.
// It runs on the window's loop, or on the app thread once that loop stopped.
func (h *Host) Cleanup() {
	h.CleanupThen(func() {})
}

// CleanupThen schedules done after all native close calls have been scheduled.
func (h *Host) CleanupThen(done func()) {
	if h == nil {
		done()
		return
	}
	h.CloseAll()
	h.detachParentBridge()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		done()
		return
	}
	h.closed = true
	pools := h.pools
	h.pools = [popupKinds][]*popupLevel{}
	h.stack, h.onDismiss = nil, nil
	h.mu.Unlock()

	var all []*popupLevel
	for _, kind := range []popupKind{popupChild, popupTray, popupScreen} {
		for _, lvl := range slices.Backward(pools[kind]) {
			if lvl != nil {
				all = append(all, lvl)
			}
		}
	}
	for _, lvl := range slices.Backward(all) {
		next := done
		done = func() {
			lvl.eng.OnStop(next)
			h.release(lvl)
		}
	}
	done()
}

const (
	winPopupShadowTop    float32 = 8
	winPopupShadowRight  float32 = 14
	winPopupShadowBottom float32 = 18
	winPopupShadowLeft   float32 = 14
)

func materialBackdrop(eng *host.Window) bool { return eng.MaterialActive() }

// drawsClientShadow reports whether popups of kind draw their own drop shadow.
// The platform decides through its traits: where it draws popup shadows in the
// client, its non-activating screen popups always draw to a see-through
// surface, so the shadow fits in the transparent margin around the card. Child
// and tray popups keep the OS frame. It is known before the window exists.
func drawsClientShadow(kind popupKind, tr backend.Traits) bool {
	return kind == popupScreen && tr.DrawsPopupShadowsInClient
}

// popupBackdrop is the backdrop a popup asks for: see-through when it draws its
// own shadow, the panel material otherwise.
func popupBackdrop(shadow bool) theme.Backdrop {
	if shadow {
		return theme.BackdropTransparent
	}
	return theme.BackdropPanel
}

func popupRootBackground(lvl *popupLevel) style.Color {
	if lvl.shadow || lvl.eng.EffectiveBackdrop() != theme.BackdropOpaque {
		return style.Transparent
	}
	return shell.PaletteFor(lvl.eng.Traits(), lvl.eng.Theme(), false).PopupBg
}

// syncLevelTheme brings a popup engine's theme in line with the owning
// window's. It runs on the popup's loop.
func (h *Host) syncLevelTheme(lvl *popupLevel) {
	parentTheme := h.p.Engine.Theme()
	if lvl.eng.Theme().Preference != parentTheme.Preference {
		lvl.eng.SetColorSchemePreference(parentTheme.Preference)
	}
	if lvl.eng.Theme().Equal(parentTheme) {
		return
	}
	if !lvl.eng.Caps().Has(backend.CapTheme) {
		lvl.eng.SetTheme(parentTheme)
		return
	}
	cur := lvl.eng.Theme()
	schemeChanged := cur.SystemScheme != parentTheme.SystemScheme
	if schemeChanged || cur.Accent != parentTheme.Accent {
		lvl.eng.SetTheme(parentTheme)
	}
}
