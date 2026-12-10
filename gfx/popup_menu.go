package gfx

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
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type floatingDropdownEntry struct {
	open  func(m menu.Menu, x, y float32, onDismiss func()) bool
	close func()
}

var floatingDropdowns sync.Map // map[dom.Document]floatingDropdownEntry

func registerFloatingDropdown(
	doc dom.Document,
	open func(m menu.Menu, x, y float32, onDismiss func()) bool,
	closeFn func(),
) {
	if doc == nil {
		return
	}
	floatingDropdowns.Store(doc, floatingDropdownEntry{open: open, close: closeFn})
}

func unregisterFloatingDropdown(doc dom.Document) {
	if doc == nil {
		return
	}
	floatingDropdowns.Delete(doc)
}

func lookupFloatingDropdown(doc dom.Document) (floatingDropdownEntry, bool) {
	if doc == nil {
		return floatingDropdownEntry{}, false
	}
	v, ok := floatingDropdowns.Load(doc)
	if !ok {
		return floatingDropdownEntry{}, false
	}
	entry, ok := v.(floatingDropdownEntry)
	return entry, ok
}

const (
	popupDefaultWidth    float32 = 220
	popupDefaultHeight   float32 = 120
	popupMinHeight       float32 = 32
	popupMeasureMaxWidth float32 = 480
	blurCheckDelay               = 25 * time.Millisecond
)

// popupLevel is one reusable OS popup window with its own engine.
type popupLevel struct {
	depth   int
	win     platform.Window
	surf    Surface
	eng     *Engine
	focused atomic.Bool
	open    atomic.Bool
}

type popupKind uint8

const (
	popupScreen popupKind = iota
	popupChild
	popupTray
)

// parentBridge holds the capture-phase listeners attached to the parent
// engine's document while a screen-coordinate popup stack is open. They keep
// keyboard navigation working and dismiss the popup stack on click-outside or
// parent blur even though the popup windows never take OS activation.
type parentBridge struct {
	eng      *Engine
	keySub   event.Subscription
	mouseSub event.Subscription
}

var popupNavKeys = map[rune]bool{
	key.KeyUp:     true,
	key.KeyDown:   true,
	key.KeyLeft:   true,
	key.KeyRight:  true,
	key.KeyEnter:  true,
	key.KeySpace:  true,
	key.KeyEscape: true,
	key.KeyHome:   true,
	key.KeyEnd:    true,
	key.KeyTab:    true,
}

// popupMenuHost manages a lazy pool of reusable floating OS popup windows
// (WindowRolePanel or Wayland xdg_popup) that present menu levels outside the
// parent window bounds. The menu behaviour itself lives in [shell.Stack]; the
// host only provides the surfaces.
type popupMenuHost struct {
	app  *App
	pApp platform.App

	mu          sync.Mutex
	levels      []*popupLevel
	trayLevels  []*popupLevel
	childLevels map[platform.Window][]*popupLevel
	stack       *shell.Stack
	parentEng   *Engine
	onDismiss   func()
	blurSeq     uint64
	closed      bool
	bridge      *parentBridge
}

func newPopupMenuHost(app *App, pApp platform.App) *popupMenuHost {
	return &popupMenuHost{
		app:         app,
		pApp:        pApp,
		childLevels: make(map[platform.Window][]*popupLevel),
	}
}

func (h *popupMenuHost) show(
	parentWin platform.Window,
	parentEng *Engine,
	m menu.Menu,
	x, y float32,
	opts shell.Options,
	onDismiss func(),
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
	return h.open(pres, m, anchor, opts, onDismiss)
}

func (h *popupMenuHost) showTrayMenu(
	parentEng *Engine,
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
	return h.open(pres, m, anchor, shell.Options{}, nil)
}

func (h *popupMenuHost) open(
	pres *popupPresenter,
	m menu.Menu,
	anchor geom.Rect,
	opts shell.Options,
	onDismiss func(),
) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.blurSeq++
	h.mu.Unlock()
	h.closeAll()

	var renderer chrome.MenuRenderer = &chrome.DefaultMenuRenderer{}
	if opts.Renderer != nil {
		renderer = opts.Renderer
	}
	var st *shell.Stack
	st = shell.NewStack(pres, renderer, func() { h.stackClosed(st) })
	h.mu.Lock()
	h.stack = st
	h.parentEng = pres.parentEng
	h.onDismiss = onDismiss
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
func (h *popupMenuHost) stackClosed(st *shell.Stack) {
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

func (h *popupMenuHost) currentStack() *shell.Stack {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stack
}

func (h *popupMenuHost) closeAll() {
	if st := h.currentStack(); st != nil {
		st.Close()
	}
}

func (h *popupMenuHost) closeIfParent(eng *Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	matches := !h.closed && h.parentEng == eng
	h.mu.Unlock()
	if matches {
		h.closeAll()
	}
}

// closeNonActivatingIfParent dismisses an open screen-coordinate non-activating
// popup stack when its parent window loses OS focus. Wayland child xdg_popup
// stacks are excluded because opening a grabbed xdg_popup legitimately sends
// wl_keyboard::leave to the parent surface while the popup is active.
func (h *popupMenuHost) closeNonActivatingIfParent(eng *Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	matches := !h.closed && h.parentEng == eng && h.bridge != nil
	h.mu.Unlock()
	if matches {
		h.closeAll()
	}
}

// popupPresenter provides the OS popup windows of one open menu stack.
type popupPresenter struct {
	h             *popupMenuHost
	kind          popupKind
	parentWin     platform.Window
	parentEng     *Engine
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

var _ shell.Surface = (*popupSurface)(nil)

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

	pal := menuOverlayThemeFor(eng.Traits(), eng.Theme(), eng.BackdropActive())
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
	pal menuOverlayPalette,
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

func (h *popupMenuHost) cachedLevel(p *popupPresenter, depth int) *popupLevel {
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

func (h *popupMenuHost) storeLevel(p *popupPresenter, depth int, lvl *popupLevel) {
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

func (h *popupMenuHost) ensureLevel(p *popupPresenter, depth int) (*popupLevel, error) {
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

func (h *popupMenuHost) newLevel(p *popupPresenter, depth int) (*popupLevel, error) {
	var scheme event.ColorScheme
	var pref Preference
	if p.parentEng != nil {
		scheme = p.parentEng.ColorScheme()
		pref = p.parentEng.Theme().Preference
	}
	eng := engine.New(nil, nil, engine.Options{
		Width:                 popupDefaultWidth,
		Height:                popupDefaultHeight,
		ScaleFactor:           1,
		Traits:                h.app.traits(),
		Fonts:                 h.app.sharedFonts(),
		Atlas:                 h.app.sharedAtlas(),
		ColorScheme:           scheme,
		Backdrop:              BackdropPanel,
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
		Backdrop:              BackdropPanel,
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
	drv, surf, err := h.app.openSurface(win)
	if err != nil {
		win.Close()
		eng.Close()
		return nil, err
	}
	eng.Bind(drv, surf)
	w, ht, scale := win.Size()
	eng.SetWaker(win.Wake)
	syncWindowTheme(win, eng, surf, false)
	eng.Resize(w, ht, scale)
	lvl.win = win
	lvl.eng.SetCaps(platform.CapsOf(win))
	lvl.surf = surf
	return lvl, nil
}

// dismissLevel closes the levels at depth and above after the OS dismissed
// that popup.
func (h *popupMenuHost) dismissLevel(depth int) {
	if st := h.currentStack(); st != nil {
		st.CloseFrom(depth)
	}
}

func (h *popupMenuHost) scheduleBlurCheck() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.blurSeq++
	seq := h.blurSeq
	var targetEng *Engine
	if len(h.trayLevels) > 0 && h.trayLevels[0] != nil && h.trayLevels[0].open.Load() {
		targetEng = h.trayLevels[0].eng
	} else if len(h.levels) > 0 && h.levels[0] != nil {
		targetEng = h.levels[0].eng
	}
	h.mu.Unlock()

	if targetEng == nil {
		return
	}
	time.AfterFunc(blurCheckDelay, func() {
		targetEng.PostMacro(func() {
			h.mu.Lock()
			if h.closed || h.blurSeq != seq {
				h.mu.Unlock()
				return
			}
			anyOpen, anyFocused := false, false
			for _, pool := range [][]*popupLevel{h.levels, h.trayLevels} {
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
				h.closeAll()
			}
		})
	})
}

// attachParentBridge installs capture-phase key/mouse listeners on the parent
// engine's document while a screen-coordinate popup stack is open. The popup
// windows never take OS activation, so the parent keeps keyboard focus and
// menu keys are routed to the stack. Mouse presses inside the parent dismiss
// the stack (click-outside). Calling this again for the same engine rebinds
// cleanly.
func (h *popupMenuHost) attachParentBridge(eng *Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	if h.closed || (h.bridge != nil && h.bridge.eng == eng) {
		h.mu.Unlock()
		return
	}
	old := h.bridge
	bridge := &parentBridge{eng: eng}
	h.bridge = bridge
	h.mu.Unlock()
	if old != nil {
		old.keySub.Cancel()
		old.mouseSub.Cancel()
	}

	doc := eng.Document()
	bridge.keySub = doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !menuKeyForwarded(ke) {
			return
		}
		if !h.forwardParentKey(ke, bridge) {
			return
		}
		ke.PreventDefault()
		ke.StopPropagation()
	}, event.Capture())

	bridge.mouseSub = doc.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		if !h.parentMouseDownDismisses(ev, bridge) {
			return
		}
		h.closeAll()
	}, event.Capture())
}

// menuKeyForwarded reports whether a parent key belongs to an open menu:
// navigation keys and printable characters for type-ahead.
func menuKeyForwarded(ke *event.KeyEvent) bool {
	if popupNavKeys[ke.Code] {
		return true
	}
	return ke.Text != "" && ke.Mod&(key.ModCtrl|key.ModAlt|key.ModSuper) == 0
}

// forwardParentKey routes a key from the parent document to the open menu
// stack. It reports whether the stack consumed the event.
func (h *popupMenuHost) forwardParentKey(ke *event.KeyEvent, bridge *parentBridge) bool {
	h.mu.Lock()
	current := !h.closed && h.bridge == bridge
	st := h.stack
	h.mu.Unlock()
	return current && st != nil && st.HandleKey(ke)
}

// parentMouseDownDismisses reports whether a captured mousedown inside the
// parent engine should dismiss the popup stack. MenuBar top-level buttons are
// exempt: pressing a menu button while its floating dropdown is open must not
// immediately close the popup (the button's own toggle logic decides).
func (h *popupMenuHost) parentMouseDownDismisses(ev event.Event, bridge *parentBridge) bool {
	h.mu.Lock()
	current := !h.closed && h.bridge == bridge
	h.mu.Unlock()
	if !current {
		return false
	}
	target, ok := ev.Target().(dom.Node)
	if !ok || target == nil {
		return true
	}
	for n := target; n != nil; n = n.Parent() {
		if role := nodeRole(n); role == "menubar" || role == "menuitem" {
			return false
		}
	}
	return true
}

func nodeRole(n dom.Node) string {
	if el, ok := n.(dom.Element); ok {
		role, _ := el.Attribute("role")
		return role
	}
	return ""
}

func (h *popupMenuHost) detachParentBridge() {
	h.mu.Lock()
	bridge := h.bridge
	h.bridge = nil
	h.mu.Unlock()
	if bridge == nil {
		return
	}
	bridge.keySub.Cancel()
	bridge.mouseSub.Cancel()
}

func (h *popupMenuHost) cleanup() {
	h.closeAll()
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

func usesClientShadowFrame(lvl *popupLevel) bool {
	return lvl != nil &&
		lvl.eng.Traits().DrawsPopupShadowsInClient &&
		windowTransparentSurface(lvl.win) &&
		!lvl.eng.BackdropActive()
}

func syncPopupLevelTheme(lvl *popupLevel, parentEng *Engine) {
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
	if canTransparent && (lvl.eng.BackdropActive() || windowTransparentSurface(lvl.win)) {
		lvl.eng.SetClearColor(style.Transparent)
		return
	}
	pal := menuOverlayThemeFor(lvl.eng.Traits(), lvl.eng.Theme(), false)
	lvl.eng.SetClearColor(pal.PopupBg)
}
