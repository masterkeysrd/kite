package popup

import (
	"errors"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/gpu"
)

const (
	popupDefaultWidth    float32 = 220
	popupDefaultHeight   float32 = 120
	popupMinHeight       float32 = 32
	popupMeasureMaxWidth float32 = 480
	blurCheckDelay               = 25 * time.Millisecond
)

// Services is what a [Host] needs from the app that owns it: shared
// resources for new popup engines and the way to open a drawing surface and
// sync the theme for a new popup window.
type Services interface {
	Traits() platform.Traits
	Fonts() *text.FontRegistry
	Atlas() *gpu.Atlas
	OpenSurface(win platform.Window) (gpu.Driver, gpu.Surface, error)
	SyncTheme(win platform.Window, eng *engine.Engine, surf gpu.Surface)
}

// popupLevel is one reusable OS popup window with its own engine.
type popupLevel struct {
	depth   int
	win     platform.Window
	surf    gpu.Surface
	eng     *engine.Engine
	focused atomic.Bool
	open    atomic.Bool
}

type popupKind uint8

const (
	popupScreen popupKind = iota
	popupChild
	popupTray
)

// Host manages a lazy pool of reusable floating OS popup windows
// (WindowRolePanel or Wayland xdg_popup) that present menu levels outside the
// parent window bounds. The menu behaviour itself lives in [shell.Stack]; the
// host only provides the surfaces.
type Host struct {
	svc  Services
	pApp platform.App

	mu          sync.Mutex
	levels      []*popupLevel
	trayLevels  []*popupLevel
	childLevels map[platform.Window][]*popupLevel
	stack       *shell.Stack
	parentEng   *engine.Engine
	onDismiss   func()
	blurSeq     uint64
	closed      bool
	bridge      *parentBridge
}

// New returns a Host that opens its popup windows on pApp.
func New(svc Services, pApp platform.App) *Host {
	return &Host{
		svc:         svc,
		pApp:        pApp,
		childLevels: make(map[platform.Window][]*popupLevel),
	}
}

// Show opens m as a context menu of parentWin at (x, y) and reports whether
// it was presented in popup windows.
func (h *Host) Show(
	parentWin platform.Window,
	parentEng *engine.Engine,
	m menu.Menu,
	x, y float32,
	opts shell.Options,
) bool {
	if h == nil || m.IsEmpty() || parentWin == nil || parentEng == nil {
		return false
	}
	var kind popupKind
	if _, ok := parentWin.(platform.ScreenCoordsTarget); ok {
		kind = popupScreen
	} else if parentEng.Caps().Has(platform.CapChildPopups) {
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
	pres := &popupPresenter{h: h, kind: kind, parentWin: parentWin, parentEng: parentEng}
	return h.open(pres, m, anchor, opts)
}

// ShowTrayMenu opens m as the menu of a tray item, anchored at anchor when
// hasAnchor is true.
func (h *Host) ShowTrayMenu(
	parentEng *engine.Engine,
	m menu.Menu,
	anchor geom.Rect,
	hasAnchor bool,
) bool {
	if h == nil || m.IsEmpty() {
		return false
	}
	pres := &popupPresenter{
		h:             h,
		kind:          popupTray,
		parentEng:     parentEng,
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
	h.parentEng = pres.parentEng
	h.onDismiss = opts.OnClose
	h.mu.Unlock()
	if !st.Open(m, anchor, opts.Placement) {
		h.mu.Lock()
		if h.stack == st {
			h.stack, h.parentEng, h.onDismiss = nil, nil, nil
		}
		h.mu.Unlock()
		return false
	}
	if pres.kind == popupScreen {
		h.attachParentBridge(pres.parentEng)
	}
	return true
}

// stackClosed runs when st closed completely, whoever closed it.
func (h *Host) stackClosed(st *shell.Stack) {
	h.mu.Lock()
	if h.stack != st {
		h.mu.Unlock()
		return
	}
	h.blurSeq++
	dismiss := h.onDismiss
	h.stack, h.parentEng, h.onDismiss = nil, nil, nil
	h.mu.Unlock()
	h.detachParentBridge()
	if dismiss != nil {
		dismiss()
	}
}

func (h *Host) currentStack() *shell.Stack {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stack
}

// CloseAll closes the open menu stack, if any.
func (h *Host) CloseAll() {
	if st := h.currentStack(); st != nil {
		st.Close()
	}
}

// CloseIfParent closes the open menu stack when eng is its parent engine.
func (h *Host) CloseIfParent(eng *engine.Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	matches := !h.closed && h.parentEng == eng
	h.mu.Unlock()
	if matches {
		h.CloseAll()
	}
}

// CloseNonActivatingIfParent dismisses an open screen-coordinate
// non-activating popup stack when its parent window loses OS focus. Wayland
// child xdg_popup stacks are excluded because opening a grabbed xdg_popup
// legitimately sends wl_keyboard::leave to the parent surface while the popup
// is active.
func (h *Host) CloseNonActivatingIfParent(eng *engine.Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	matches := !h.closed && h.parentEng == eng && h.bridge != nil
	h.mu.Unlock()
	if matches {
		h.CloseAll()
	}
}

// dismissLevel closes the levels at depth and above after the OS dismissed
// that popup.
func (h *Host) dismissLevel(depth int) {
	if st := h.currentStack(); st != nil {
		st.CloseFrom(depth)
	}
}

// popupPresenter provides the OS popup windows of one open menu stack.
type popupPresenter struct {
	h             *Host
	kind          popupKind
	parentWin     platform.Window
	parentEng     *engine.Engine
	trayAnchor    geom.Rect
	hasTrayAnchor bool
	surfaces      []*popupSurface
}

var _ shell.Presenter = (*popupPresenter)(nil)

func (p *popupPresenter) Surface(depth int) (shell.Surface, bool) {
	for len(p.surfaces) <= depth {
		p.surfaces = append(p.surfaces, &popupSurface{p: p, depth: len(p.surfaces)})
	}
	lvl, err := p.h.ensureLevel(p, depth)
	if err != nil {
		return nil, false
	}
	s := p.surfaces[depth]
	s.lvl = lvl
	syncPopupLevelTheme(lvl, p.parentEng)
	return s, true
}

func (p *popupPresenter) Activate(fn func()) { p.Post(fn) }

func (p *popupPresenter) Post(fn func()) {
	switch {
	case p.parentEng != nil:
		p.parentEng.PostMacro(fn)
	case len(p.surfaces) > 0 && p.surfaces[0].lvl != nil:
		p.surfaces[0].lvl.eng.PostMacro(fn)
	default:
		fn()
	}
}

func (p *popupPresenter) Reveal(depth int) {
	if p.kind == popupChild || depth >= len(p.surfaces) {
		return
	}
	lvl := p.surfaces[depth].lvl
	if lvl == nil || !lvl.open.Load() {
		return
	}
	p.h.mu.Lock()
	p.h.blurSeq++
	p.h.mu.Unlock()
	lvl.focused.Store(true)
	if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.Show()
	}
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
func (s *popupSurface) MeasureText(text string, fontSize float32) float32 {
	return engine.MeasureText(s.lvl.eng, text, fontSize)
}

func (s *popupSurface) Env() shell.Env {
	eng := s.lvl.eng
	w, h, _ := engine.ViewportSize(eng)
	return shell.Env{
		Document:       eng.Document(),
		Traits:         eng.Traits(),
		Theme:          eng.Theme(),
		BackdropActive: eng.BackdropActive(),
		Viewport:       geom.Size{Width: w, Height: h},
	}
}

func (s *popupSurface) ClientShadow() bool { return usesClientShadowFrame(s.lvl) }

func (s *popupSurface) anchorWindow() platform.Window {
	if s.depth == 0 {
		return s.p.parentWin
	}
	return s.p.surfaces[s.depth-1].lvl.win
}

func popupWrapStyle(clientShadow bool) style.Style {
	s := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Background(style.Transparent)
	if clientShadow {
		s = s.Padding(
			winPopupShadowTop, winPopupShadowRight, winPopupShadowBottom, winPopupShadowLeft,
		)
	}
	return s
}

func (s *popupSurface) Show(face dom.Element, anchor geom.Rect, pl shell.Placement) bool {
	lvl := s.lvl
	eng := lvl.eng
	clientShadow := usesClientShadowFrame(lvl)
	wrap := element.NewView(eng.Document())
	wrap.SetStyle(popupWrapStyle(clientShadow))
	wrap.AppendChild(face)
	eng.Mount(wrap)

	pal := shell.PaletteFor(eng.Traits(), eng.Theme(), eng.BackdropActive())
	sz := engine.MeasureContentSize(eng, popupMeasureMaxWidth)
	var insetW, insetH, insetL, insetT float32
	if clientShadow {
		insetW = winPopupShadowLeft + winPopupShadowRight
		insetH = winPopupShadowTop + winPopupShadowBottom
		insetL, insetT = winPopupShadowLeft, winPopupShadowTop
	}
	card := geom.Size{
		Width:  float32(math.Ceil(float64(max(pal.MinWidth, sz.Width-insetW)))),
		Height: float32(math.Ceil(float64(max(popupMinHeight, sz.Height-insetH)))),
	}
	winW, winH := card.Width+insetW, card.Height+insetH
	wrap.SetStyle(popupWrapStyle(clientShadow).Width(style.Px(winW)).Height(style.Px(winH)))

	_, _, scale := lvl.win.Size()
	if scale <= 0 {
		scale = 1
	}
	if s.p.kind == popupChild {
		return s.showChild(anchor, winW, winH, scale)
	}
	at, ok := s.screenPoint(anchor, card, pl, pal)
	if !ok {
		return false
	}
	if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.SetSize(winW, winH)
	}
	eng.Resize(winW, winH, scale)
	eng.SetVisible(true)
	eng.Flush()
	lvl.open.Store(true)
	lvl.focused.Store(true)
	s.present(geom.Point{X: at.X - insetL, Y: at.Y - insetT})
	return true
}

// showChild maps the xdg_popup BEFORE presenting the first buffer so the
// compositor's configure ack precedes the first attach and commit.
func (s *popupSurface) showChild(anchor geom.Rect, w, h, scale float32) bool {
	lvl := s.lvl
	cpw, ok := lvl.win.(platform.ChildPopupWindow)
	if !ok {
		return false
	}
	lvl.eng.Resize(w, h, scale)
	if !cpw.ShowRelativeToParent(s.anchorWindow(), anchor, w, h, s.depth == 0) {
		return false
	}
	lvl.open.Store(true)
	lvl.focused.Store(true)
	lvl.eng.SetVisible(true)
	lvl.eng.Flush()
	return true
}

var unboundedScreen = geom.Rect{
	Origin: geom.Point{X: -math.MaxFloat32 / 4, Y: -math.MaxFloat32 / 4},
	Size:   geom.Size{Width: math.MaxFloat32 / 2, Height: math.MaxFloat32 / 2},
}

func (s *popupSurface) screenPoint(
	anchor geom.Rect,
	size geom.Size,
	pl shell.Placement,
	pal shell.Palette,
) (geom.Point, bool) {
	if s.p.kind == popupTray && s.depth == 0 {
		return geom.Point{}, true
	}
	sc, ok := s.anchorWindow().(platform.ScreenCoordsTarget)
	if !ok {
		return geom.Point{}, false
	}
	origin, ok := sc.ClientToScreen(anchor.Origin.X, anchor.Origin.Y)
	if !ok {
		return geom.Point{}, false
	}
	rect := geom.Rect{Origin: origin, Size: anchor.Size}
	return shell.Place(rect, size, unboundedScreen, pl, shell.OffsetsFor(pal)), true
}

func (s *popupSurface) present(at geom.Point) {
	win := s.lvl.win
	if s.p.kind == popupTray && s.depth == 0 {
		if pt, ok := win.(platform.PanelTarget); ok {
			pt.ShowAnchored(s.p.trayAnchor, s.p.hasTrayAnchor)
		}
		return
	}
	if sc, ok := win.(platform.ScreenCoordsTarget); ok {
		sc.ShowAtScreen(at)
	} else if pt, ok := win.(platform.PanelTarget); ok {
		pt.ShowAnchored(geom.Rect{Origin: at}, true)
	}
}

func (s *popupSurface) Hide() {
	lvl := s.lvl
	if lvl == nil || !lvl.open.CompareAndSwap(true, false) {
		return
	}
	lvl.focused.Store(false)
	if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.Hide()
	}
	lvl.eng.SetVisible(false)
}

var errPopupHostClosed = errors.New("gfx: popup host closed")

func (h *Host) cachedLevel(p *popupPresenter, depth int) *popupLevel {
	var pool []*popupLevel
	switch p.kind {
	case popupScreen:
		pool = h.levels
	case popupTray:
		pool = h.trayLevels
	case popupChild:
		pool = h.childLevels[p.parentWin]
	}
	if depth < len(pool) {
		return pool[depth]
	}
	return nil
}

func (h *Host) storeLevel(p *popupPresenter, depth int, lvl *popupLevel) {
	grow := func(pool []*popupLevel) []*popupLevel {
		for len(pool) <= depth {
			pool = append(pool, nil)
		}
		pool[depth] = lvl
		return pool
	}
	switch p.kind {
	case popupScreen:
		h.levels = grow(h.levels)
	case popupTray:
		h.trayLevels = grow(h.trayLevels)
	case popupChild:
		h.childLevels[p.parentWin] = grow(h.childLevels[p.parentWin])
	}
}

func (h *Host) ensureLevel(p *popupPresenter, depth int) (*popupLevel, error) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errPopupHostClosed
	}
	if lvl := h.cachedLevel(p, depth); lvl != nil {
		h.mu.Unlock()
		return lvl, nil
	}
	h.mu.Unlock()

	lvl, err := h.newLevel(p, depth)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		lvl.eng.SetWaker(nil)
		lvl.eng.Close()
		_ = lvl.surf.Close()
		lvl.win.Close()
		return nil, errPopupHostClosed
	}
	h.storeLevel(p, depth, lvl)
	h.mu.Unlock()
	return lvl, nil
}

func (h *Host) newLevel(p *popupPresenter, depth int) (*popupLevel, error) {
	var scheme event.ColorScheme
	var pref theme.Preference
	if p.parentEng != nil {
		scheme = p.parentEng.ColorScheme()
		pref = p.parentEng.Theme().Preference
	}
	eng := engine.New(nil, nil, engine.Options{
		Width:                 popupDefaultWidth,
		Height:                popupDefaultHeight,
		ScaleFactor:           1,
		Traits:                h.svc.Traits(),
		Fonts:                 h.svc.Fonts(),
		Atlas:                 h.svc.Atlas(),
		ColorScheme:           scheme,
		Backdrop:              theme.BackdropPanel,
		ColorSchemePreference: pref,
		Hidden:                true,
		AutoHeight:            true,
	})
	winOpts := platform.WindowOptions{
		Title:                 "Kite Menu",
		Width:                 popupDefaultWidth,
		Height:                popupDefaultHeight,
		Frameless:             true,
		Role:                  platform.WindowRolePanel,
		Hidden:                true,
		AlwaysOnTop:           true,
		SkipTaskbar:           true,
		Backdrop:              theme.BackdropPanel,
		ColorSchemePreference: pref,
	}
	switch p.kind {
	case popupScreen:
		// Floating menu popups must never steal OS activation from the parent
		// window; tray panels do not go through this path.
		winOpts.NonActivating = true
	case popupTray:
		winOpts.Title = "Kite Tray Menu"
	}

	lvl := &popupLevel{depth: depth, eng: eng}
	var win platform.Window
	handler := platform.Handler{
		OnInput:  eng.HandleInput,
		OnResize: eng.Resize,
		OnFocusChange: func(focused bool) {
			lvl.focused.Store(focused)
			if !focused && lvl.open.Load() && p.kind != popupChild {
				h.scheduleBlurCheck()
			}
		},
		OnVisibilityChange: func(visible bool) {
			eng.SetVisible(visible)
			if visible {
				return
			}
			if p.kind != popupChild {
				lvl.open.Store(false)
				return
			}
			if lvl.open.CompareAndSwap(true, false) {
				lvl.focused.Store(false)
				h.dismissLevel(depth)
			}
		},
		OnFrame: func() {
			if eng.IsClosed() {
				if fs, ok := win.(platform.FrameSyncTarget); ok {
					fs.EndFrame(false)
				}
				return
			}
			before := engine.PresentCount(eng)
			eng.StepFrame()
			if fs, ok := win.(platform.FrameSyncTarget); ok {
				fs.EndFrame(engine.PresentCount(eng) != before)
			}
			if win != nil {
				win.SetCursor(eng.HoveredCursor())
			}
		},
	}

	var err error
	if p.kind == popupChild {
		cpt, ok := p.parentWin.(platform.ChildPopupTarget)
		if !ok {
			eng.Close()
			return nil, errors.New("gfx: parent window does not support child popups")
		}
		win, err = cpt.OpenChildPopup(winOpts, handler)
	} else {
		win, err = h.pApp.OpenWindow(winOpts, handler)
	}
	if err != nil {
		eng.Close()
		return nil, err
	}
	drv, surf, err := h.svc.OpenSurface(win)
	if err != nil {
		win.Close()
		eng.Close()
		return nil, err
	}
	eng.Bind(drv, surf)
	w, ht, scale := win.Size()
	eng.SetWaker(win.Wake)
	h.svc.SyncTheme(win, eng, surf)
	eng.Resize(w, ht, scale)
	lvl.win = win
	lvl.eng.SetCaps(platform.CapsOf(win))
	lvl.surf = surf
	return lvl, nil
}

// Cleanup closes the open menu stack and every pooled popup window. The
// host cannot be used afterwards.
func (h *Host) Cleanup() {
	h.CloseAll()
	h.detachParentBridge()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	levels := h.levels
	h.levels = nil
	trayLevels := h.trayLevels
	h.trayLevels = nil
	childMap := h.childLevels
	h.childLevels = nil
	h.stack, h.onDismiss, h.parentEng = nil, nil, nil
	h.mu.Unlock()

	// Collect child popups in strict LIFO order (deepest first per parent).
	var all []*popupLevel
	for _, stack := range childMap {
		for _, lvl := range slices.Backward(stack) {
			if lvl != nil {
				all = append(all, lvl)
			}
		}
	}
	for _, pool := range [][]*popupLevel{trayLevels, levels} {
		for _, lvl := range slices.Backward(pool) {
			if lvl != nil {
				all = append(all, lvl)
			}
		}
	}

	for _, lvl := range all {
		lvl.eng.SetWaker(nil)
		engine.ConfigureThemeHost(lvl.eng, nil)
		engine.ConfigureBackdropHost(lvl.eng, nil)
		lvl.eng.Close()
	}
	for _, lvl := range all {
		if lvl.surf != nil {
			_ = lvl.surf.Close()
		}
	}
	for _, lvl := range all {
		if lvl.win != nil {
			lvl.win.Close()
		}
	}
}

const (
	winPopupShadowTop    float32 = 8
	winPopupShadowRight  float32 = 14
	winPopupShadowBottom float32 = 18
	winPopupShadowLeft   float32 = 14
)

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

func usesClientShadowFrame(lvl *popupLevel) bool {
	return lvl != nil &&
		lvl.eng.Traits().DrawsPopupShadowsInClient &&
		host.WindowTransparentSurface(lvl.win) &&
		!lvl.eng.BackdropActive()
}

func syncPopupLevelTheme(lvl *popupLevel, parentEng *engine.Engine) {
	if parentEng != nil {
		parentTheme := parentEng.Theme()
		if lvl.eng.Theme().Preference != parentTheme.Preference {
			lvl.eng.SetColorSchemePreference(parentTheme.Preference)
		}
		if !lvl.eng.Theme().Equal(parentTheme) {
			if !lvl.eng.Caps().Has(platform.CapTheme) {
				lvl.eng.SetTheme(parentTheme)
			} else {
				cur := lvl.eng.Theme()
				schemeChanged := cur.SystemScheme != parentTheme.SystemScheme
				if schemeChanged || cur.Accent != parentTheme.Accent {
					lvl.eng.SetTheme(parentTheme)
				}
			}
		}
	}
	canTransparent := true
	if ts, ok := lvl.surf.(transparentSurface); ok {
		canTransparent = ts.SupportsTransparent()
	}
	transparentWin := host.WindowTransparentSurface(lvl.win)
	if canTransparent && (lvl.eng.BackdropActive() || transparentWin) {
		lvl.eng.SetClearColor(style.Transparent)
		return
	}
	pal := shell.PaletteFor(lvl.eng.Traits(), lvl.eng.Theme(), false)
	lvl.eng.SetClearColor(pal.PopupBg)
}
