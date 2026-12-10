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
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/kitex"
)

type floatingDropdownEntry struct {
	open  func(m menu.Menu, x, y float32, onDismiss func()) bool
	close func()
}

var floatingDropdowns sync.Map // map[dom.Document]floatingDropdownEntry

func registerFloatingDropdown(doc dom.Document, open func(m menu.Menu, x, y float32, onDismiss func()) bool, closeFn func()) {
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

type popupLevel struct {
	depth        int
	win          platform.Window
	surf         Surface
	eng          *Engine
	root         *kitex.Root
	rootParent   platform.Window
	isChildPopup bool
	isTrayMenu   bool
	focused      atomic.Bool
	open         atomic.Bool
}

// parentBridge holds the capture-phase listeners attached to the parent
// engine's document while a screen-coordinate popup stack is open. They keep
// keyboard navigation working and dismiss the popup stack on click-outside or
// parent blur even though the popup windows never take OS activation.
type parentBridge struct {
	eng      *Engine
	keySub   event.Subscription
	mouseSub event.Subscription
	doc      dom.Document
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

// popupMenuHost manages a lazy stack of reusable floating OS popup windows
// (WindowRolePanel or Wayland xdg_popup) for rendering context menus, MenuBar
// dropdowns, and cascading submenus outside parent window bounds.
type popupMenuHost struct {
	app  *App
	pApp platform.App

	mu              sync.Mutex
	levels          []*popupLevel
	trayLevels      []*popupLevel
	childLevels     map[platform.Window][]*popupLevel
	activeChildRoot platform.Window
	parentEng       *Engine
	onDismiss       func()
	blurSeq         uint64
	openSeq         uint64
	closed          bool
	bridge          *parentBridge
}

func newPopupMenuHost(app *App, pApp platform.App) *popupMenuHost {
	return &popupMenuHost{
		app:         app,
		pApp:        pApp,
		childLevels: make(map[platform.Window][]*popupLevel),
	}
}

func (h *popupMenuHost) show(parentWin platform.Window, parentEng *Engine, m menu.Menu, clientX, clientY float32, onDismiss func()) bool {
	if h == nil || m.IsEmpty() || parentWin == nil || parentEng == nil {
		return false
	}
	if sc, ok := parentWin.(platform.ScreenCoordsTarget); ok {
		screenPt, ok := sc.ClientToScreen(clientX, clientY)
		if !ok {
			return false
		}
		return h.openLevel(0, parentEng, m, screenPt, onDismiss)
	}
	if parentEng.Caps().Has(platform.CapChildPopups) {
		anchor := geom.Rect{
			Origin: geom.Point{X: clientX, Y: clientY},
			Size:   geom.Size{Width: 1, Height: 1},
		}
		return h.openChildLevel(0, parentWin, parentWin, parentEng, m, anchor, onDismiss)
	}
	return false
}

func (h *popupMenuHost) openLevel(depth int, parentEng *Engine, m menu.Menu, screenPt geom.Point, onDismiss func()) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.blurSeq++
	h.openSeq++
	openSeq := h.openSeq
	if depth == 0 {
		prevDismiss := h.onDismiss
		h.parentEng = parentEng
		h.onDismiss = onDismiss
		h.mu.Unlock()
		if prevDismiss != nil {
			prevDismiss()
		}
		h.closeFrom(1)
	} else {
		h.mu.Unlock()
		h.closeFrom(depth + 1)
	}

	lvl, err := h.ensureLevel(depth, parentEng)
	if err != nil {
		return false
	}

	syncPopupLevelTheme(lvl, parentEng)

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:      h,
		Level:     lvl,
		ParentEng: parentEng,
		Menu:      m.Clone(),
		OpenSeq:   openSeq,
	}))

	minW := menuOverlayThemeFor(lvl.eng.Traits(), lvl.eng.Theme(), lvl.eng.BackdropActive()).minWidth
	sz := engine.MeasureContentSize(lvl.eng, 480)
	cardW := float32(math.Ceil(float64(max(minW, sz.Width))))
	cardH := float32(math.Ceil(float64(max(float32(32), sz.Height))))
	clientShadow := usesClientShadowFrame(lvl)
	winW, winH := cardW, cardH
	showPt := screenPt
	if clientShadow {
		winW += winPopupShadowLeft + winPopupShadowRight
		winH += winPopupShadowTop + winPopupShadowBottom
		showPt.X -= winPopupShadowLeft
		showPt.Y -= winPopupShadowTop
	}

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:         h,
		Level:        lvl,
		ParentEng:    parentEng,
		Menu:         m.Clone(),
		OpenSeq:      openSeq,
		FixedWidth:   cardW,
		FixedHeight:  cardH,
		ClientShadow: clientShadow,
	}))

	if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.SetSize(winW, winH)
	}
	_, _, scale := lvl.win.Size()
	if scale <= 0 {
		scale = 1
	}
	lvl.eng.Resize(winW, winH, scale)
	lvl.eng.SetVisible(true)
	lvl.eng.Flush()

	lvl.open.Store(true)
	lvl.focused.Store(true)
	if sc, ok := lvl.win.(platform.ScreenCoordsTarget); ok {
		sc.ShowAtScreen(showPt)
	} else if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.ShowAnchored(geom.Rect{Origin: showPt}, true)
	}
	h.attachParentBridge(parentEng)
	return true
}

func (h *popupMenuHost) openChildLevel(depth int, rootParent, anchorParent platform.Window, parentEng *Engine, m menu.Menu, anchor geom.Rect, onDismiss func()) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.blurSeq++
	h.openSeq++
	openSeq := h.openSeq
	var prevRoot platform.Window
	var prevDismiss func()
	if depth == 0 {
		if h.activeChildRoot != nil && h.activeChildRoot != rootParent {
			prevRoot = h.activeChildRoot
		}
		prevDismiss = h.onDismiss
		h.activeChildRoot = rootParent
		h.parentEng = parentEng
		h.onDismiss = onDismiss
		h.mu.Unlock()
		if prevRoot != nil {
			h.closeChildFrom(prevRoot, 0)
		}
		if prevDismiss != nil {
			prevDismiss()
		}
		h.closeChildFrom(rootParent, 1)
	} else {
		h.mu.Unlock()
		h.closeChildFrom(rootParent, depth+1)
	}

	lvl, err := h.ensureChildLevel(depth, rootParent, parentEng)
	if err != nil {
		return false
	}
	cpw, ok := lvl.win.(platform.ChildPopupWindow)
	if !ok {
		return false
	}

	syncPopupLevelTheme(lvl, parentEng)

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:      h,
		Level:     lvl,
		ParentEng: parentEng,
		Menu:      m.Clone(),
		OpenSeq:   openSeq,
	}))

	minW := menuOverlayThemeFor(lvl.eng.Traits(), lvl.eng.Theme(), lvl.eng.BackdropActive()).minWidth
	sz := engine.MeasureContentSize(lvl.eng, 480)
	w := float32(math.Ceil(float64(max(minW, sz.Width))))
	ht := float32(math.Ceil(float64(max(float32(32), sz.Height))))

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:        h,
		Level:       lvl,
		ParentEng:   parentEng,
		Menu:        m.Clone(),
		OpenSeq:     openSeq,
		FixedWidth:  w,
		FixedHeight: ht,
	}))

	_, _, scale := lvl.win.Size()
	if scale <= 0 {
		scale = 1
	}
	lvl.eng.Resize(w, ht, scale)

	// Map and configure the xdg_popup BEFORE presenting the first Vulkan buffer
	// so Wayland's xdg_surface ack_configure precedes wl_surface.attach/commit.
	if !cpw.ShowRelativeToParent(anchorParent, anchor, w, ht, depth == 0) {
		return false
	}

	lvl.open.Store(true)
	lvl.focused.Store(true)
	lvl.eng.SetVisible(true)
	lvl.eng.Flush()
	return true
}

func (h *popupMenuHost) ensureChildLevel(depth int, rootParent platform.Window, parentEng *Engine) (*popupLevel, error) {
	h.mu.Lock()
	if existing := h.childLevels[rootParent]; depth < len(existing) {
		lvl := existing[depth]
		h.mu.Unlock()
		return lvl, nil
	}
	h.mu.Unlock()

	cpt, ok := rootParent.(platform.ChildPopupTarget)
	if !ok {
		return nil, errors.New("gfx: parent window does not support child popups")
	}

	opts := engine.Options{
		Width:                 220,
		Height:                120,
		ScaleFactor:           1,
		Traits:                h.app.traits(),
		Fonts:                 h.app.sharedFonts(),
		Atlas:                 h.app.sharedAtlas(),
		ColorScheme:           parentEng.ColorScheme(),
		Backdrop:              BackdropPanel,
		ColorSchemePreference: parentEng.Theme().Preference,
		Hidden:                true,
		AutoHeight:            true,
	}
	eng := engine.New(nil, nil, opts)
	winOpts := platform.WindowOptions{
		Title:                 "Kite Menu",
		Width:                 220,
		Height:                120,
		Resizable:             false,
		Frameless:             true,
		Role:                  platform.WindowRolePanel,
		Hidden:                true,
		AlwaysOnTop:           true,
		SkipTaskbar:           true,
		HideOnBlur:            false,
		Backdrop:              BackdropPanel,
		ColorSchemePreference: parentEng.Theme().Preference,
	}

	lvl := &popupLevel{
		depth:        depth,
		eng:          eng,
		rootParent:   rootParent,
		isChildPopup: true,
	}

	var win platform.Window
	handler := platform.Handler{
		OnInput:  eng.HandleInput,
		OnResize: eng.Resize,
		OnFocusChange: func(focused bool) {
			lvl.focused.Store(focused)
		},
		OnVisibilityChange: func(visible bool) {
			eng.SetVisible(visible)
			if !visible && lvl.open.CompareAndSwap(true, false) {
				lvl.focused.Store(false)
				h.onChildPopupDismissed(rootParent, depth)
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
	win, err = cpt.OpenChildPopup(winOpts, handler)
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

	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !ke.MatchString("escape") {
			return
		}
		ke.PreventDefault()
		if depth > 0 {
			h.closeFrom(depth)
		} else {
			h.closeAll()
		}
	})

	lvl.win = win
	lvl.eng.SetCaps(platform.CapsOf(win))
	lvl.surf = surf
	lvl.root = CreateRoot(eng)

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		eng.SetWaker(nil)
		eng.Close()
		_ = surf.Close()
		win.Close()
		return nil, errors.New("gfx: popup host closed")
	}
	stack := h.childLevels[rootParent]
	for len(stack) <= depth {
		stack = append(stack, nil)
	}
	stack[depth] = lvl
	h.childLevels[rootParent] = stack
	h.mu.Unlock()
	return lvl, nil
}

func (h *popupMenuHost) onChildPopupDismissed(rootParent platform.Window, depth int) {
	h.closeChildFrom(rootParent, depth+1)
	if depth == 0 {
		h.mu.Lock()
		var dismiss func()
		if h.activeChildRoot == rootParent {
			dismiss = h.onDismiss
			h.onDismiss = nil
			h.parentEng = nil
			h.activeChildRoot = nil
		}
		h.mu.Unlock()
		if dismiss != nil {
			dismiss()
		}
	}
}

func (h *popupMenuHost) closeChildFrom(rootParent platform.Window, minDepth int) {
	if rootParent == nil {
		return
	}
	h.mu.Lock()
	levels := h.childLevels[rootParent]
	var toHide []*popupLevel
	for i := len(levels) - 1; i >= minDepth; i-- {
		if levels[i] != nil && levels[i].open.Load() {
			toHide = append(toHide, levels[i])
		}
	}
	h.mu.Unlock()

	for _, lvl := range toHide {
		lvl.open.Store(false)
		lvl.focused.Store(false)
		if pt, ok := lvl.win.(platform.PanelTarget); ok {
			pt.Hide()
		}
		lvl.eng.SetVisible(false)
	}
}

func (h *popupMenuHost) ensureLevel(depth int, parentEng *Engine) (*popupLevel, error) {
	h.mu.Lock()
	if depth < len(h.levels) {
		lvl := h.levels[depth]
		h.mu.Unlock()
		return lvl, nil
	}
	h.mu.Unlock()

	opts := engine.Options{
		Width:                 220,
		Height:                120,
		ScaleFactor:           1,
		Traits:                h.app.traits(),
		Fonts:                 h.app.sharedFonts(),
		Atlas:                 h.app.sharedAtlas(),
		ColorScheme:           parentEng.ColorScheme(),
		Backdrop:              BackdropPanel,
		ColorSchemePreference: parentEng.Theme().Preference,
		Hidden:                true,
		AutoHeight:            true,
	}
	eng := engine.New(nil, nil, opts)
	winOpts := platform.WindowOptions{
		Title:       "Kite Menu",
		Width:       220,
		Height:      120,
		Resizable:   false,
		Frameless:   true,
		Role:        platform.WindowRolePanel,
		Hidden:      true,
		AlwaysOnTop: true,
		SkipTaskbar: true,
		HideOnBlur:  false,
		// Floating menu popups must never steal OS activation from the parent
		// window; tray panels do not go through this path.
		NonActivating:         true,
		Backdrop:              BackdropPanel,
		ColorSchemePreference: parentEng.Theme().Preference,
	}

	lvl := &popupLevel{
		depth: depth,
		eng:   eng,
	}

	var win platform.Window
	handler := platform.Handler{
		OnInput:  eng.HandleInput,
		OnResize: eng.Resize,
		OnFocusChange: func(focused bool) {
			lvl.focused.Store(focused)
			if !focused && lvl.open.Load() {
				h.scheduleBlurCheck()
			}
		},
		OnVisibilityChange: func(visible bool) {
			eng.SetVisible(visible)
			if !visible {
				lvl.open.Store(false)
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
	win, err = h.pApp.OpenWindow(winOpts, handler)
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

	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !ke.MatchString("escape") {
			return
		}
		ke.PreventDefault()
		if depth > 0 {
			h.closeFrom(depth)
		} else {
			h.closeAll()
		}
	})

	lvl.win = win
	lvl.eng.SetCaps(platform.CapsOf(win))
	lvl.surf = surf
	lvl.root = CreateRoot(eng)

	h.mu.Lock()
	for len(h.levels) <= depth {
		h.levels = append(h.levels, nil)
	}
	h.levels[depth] = lvl
	h.mu.Unlock()
	return lvl, nil
}

func (h *popupMenuHost) showTrayMenu(parentEng *Engine, m menu.Menu, anchor geom.Rect, hasAnchor bool) bool {
	if h == nil || m.IsEmpty() {
		return false
	}
	return h.openTrayLevel(0, parentEng, m, anchor, hasAnchor, geom.Point{}, true)
}

func (h *popupMenuHost) openTrayLevel(depth int, parentEng *Engine, m menu.Menu, anchor geom.Rect, hasAnchor bool, screenPt geom.Point, useAnchor bool) bool {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return false
	}
	h.blurSeq++
	h.openSeq++
	openSeq := h.openSeq
	if depth == 0 {
		h.mu.Unlock()
		h.closeAll()
	} else {
		h.mu.Unlock()
		h.closeFrom(depth + 1)
	}

	lvl, err := h.ensureTrayLevel(depth, parentEng)
	if err != nil {
		return false
	}

	syncPopupLevelTheme(lvl, parentEng)

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:      h,
		Level:     lvl,
		ParentEng: parentEng,
		Menu:      m.Clone(),
		OpenSeq:   openSeq,
	}))

	minW := menuOverlayThemeFor(lvl.eng.Traits(), lvl.eng.Theme(), lvl.eng.BackdropActive()).minWidth
	sz := engine.MeasureContentSize(lvl.eng, 480)
	w := float32(math.Ceil(float64(max(minW, sz.Width))))
	ht := float32(math.Ceil(float64(max(float32(32), sz.Height))))

	lvl.root.Render(floatingMenuView.Props(floatingMenuViewProps{
		Host:        h,
		Level:       lvl,
		ParentEng:   parentEng,
		Menu:        m.Clone(),
		OpenSeq:     openSeq,
		FixedWidth:  w,
		FixedHeight: ht,
	}))

	if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.SetSize(w, ht)
	}
	_, _, scale := lvl.win.Size()
	if scale <= 0 {
		scale = 1
	}
	lvl.eng.Resize(w, ht, scale)
	lvl.eng.SetVisible(true)
	lvl.eng.Flush()

	lvl.open.Store(true)
	lvl.focused.Store(true)
	if useAnchor {
		if pt, ok := lvl.win.(platform.PanelTarget); ok {
			pt.ShowAnchored(anchor, hasAnchor)
		}
	} else if sc, ok := lvl.win.(platform.ScreenCoordsTarget); ok {
		sc.ShowAtScreen(screenPt)
	} else if pt, ok := lvl.win.(platform.PanelTarget); ok {
		pt.ShowAnchored(geom.Rect{Origin: screenPt}, true)
	}
	return true
}

func (h *popupMenuHost) ensureTrayLevel(depth int, parentEng *Engine) (*popupLevel, error) {
	h.mu.Lock()
	if depth < len(h.trayLevels) {
		lvl := h.trayLevels[depth]
		h.mu.Unlock()
		return lvl, nil
	}
	h.mu.Unlock()

	var colorScheme event.ColorScheme
	var pref Preference
	if parentEng != nil {
		colorScheme = parentEng.ColorScheme()
		pref = parentEng.Theme().Preference
	}
	opts := engine.Options{
		Width:                 220,
		Height:                120,
		ScaleFactor:           1,
		Traits:                h.app.traits(),
		Fonts:                 h.app.sharedFonts(),
		Atlas:                 h.app.sharedAtlas(),
		ColorScheme:           colorScheme,
		Backdrop:              BackdropPanel,
		ColorSchemePreference: pref,
		Hidden:                true,
		AutoHeight:            true,
	}
	eng := engine.New(nil, nil, opts)
	winOpts := platform.WindowOptions{
		Title:                 "Kite Tray Menu",
		Width:                 220,
		Height:                120,
		Resizable:             false,
		Frameless:             true,
		Role:                  platform.WindowRolePanel,
		Hidden:                true,
		AlwaysOnTop:           true,
		SkipTaskbar:           true,
		HideOnBlur:            false,
		NonActivating:         false,
		Backdrop:              BackdropPanel,
		ColorSchemePreference: pref,
	}

	lvl := &popupLevel{
		depth:      depth,
		eng:        eng,
		isTrayMenu: true,
	}

	var win platform.Window
	handler := platform.Handler{
		OnInput:  eng.HandleInput,
		OnResize: eng.Resize,
		OnFocusChange: func(focused bool) {
			lvl.focused.Store(focused)
			if !focused && lvl.open.Load() {
				h.scheduleBlurCheck()
			}
		},
		OnVisibilityChange: func(visible bool) {
			eng.SetVisible(visible)
			if !visible {
				lvl.open.Store(false)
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
	win, err = h.pApp.OpenWindow(winOpts, handler)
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

	eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !ke.MatchString("escape") {
			return
		}
		ke.PreventDefault()
		if depth > 0 {
			h.closeFrom(depth)
		} else {
			h.closeAll()
		}
	})

	lvl.win = win
	lvl.eng.SetCaps(platform.CapsOf(win))
	lvl.surf = surf
	lvl.root = CreateRoot(eng)

	h.mu.Lock()
	for len(h.trayLevels) <= depth {
		h.trayLevels = append(h.trayLevels, nil)
	}
	h.trayLevels[depth] = lvl
	h.mu.Unlock()
	return lvl, nil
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
	time.AfterFunc(25*time.Millisecond, func() {
		targetEng.PostMacro(func() {
			h.mu.Lock()
			if h.closed || h.blurSeq != seq {
				h.mu.Unlock()
				return
			}
			anyFocused := false
			anyOpen := false
			for _, lvl := range h.levels {
				if lvl == nil || !lvl.open.Load() {
					continue
				}
				anyOpen = true
				if lvl.focused.Load() {
					anyFocused = true
					break
				}
			}
			for _, lvl := range h.trayLevels {
				if lvl == nil || !lvl.open.Load() {
					continue
				}
				anyOpen = true
				if lvl.focused.Load() {
					anyFocused = true
					break
				}
			}
			h.mu.Unlock()
			if anyOpen && !anyFocused {
				h.closeAll()
			}
		})
	})
}

func (h *popupMenuHost) closeFrom(minDepth int) {
	h.mu.Lock()
	childRoot := h.activeChildRoot
	var toHide []*popupLevel
	for i := len(h.levels) - 1; i >= minDepth; i-- {
		if h.levels[i] != nil && h.levels[i].open.Load() {
			toHide = append(toHide, h.levels[i])
		}
	}
	for i := len(h.trayLevels) - 1; i >= minDepth; i-- {
		if h.trayLevels[i] != nil && h.trayLevels[i].open.Load() {
			toHide = append(toHide, h.trayLevels[i])
		}
	}
	var parent *popupLevel
	if minDepth > 0 && len(toHide) > 0 {
		if minDepth-1 < len(h.trayLevels) && h.trayLevels[minDepth-1] != nil && h.trayLevels[minDepth-1].open.Load() {
			parent = h.trayLevels[minDepth-1]
		} else if minDepth-1 < len(h.levels) && h.levels[minDepth-1] != nil && h.levels[minDepth-1].open.Load() {
			parent = h.levels[minDepth-1]
		}
	}
	h.mu.Unlock()

	if childRoot != nil {
		h.closeChildFrom(childRoot, minDepth)
	}

	for _, lvl := range toHide {
		lvl.open.Store(false)
		lvl.focused.Store(false)
		if pt, ok := lvl.win.(platform.PanelTarget); ok {
			pt.Hide()
		}
		lvl.eng.SetVisible(false)
	}

	if parent != nil {
		// Return OS key focus to the parent menu level and cancel any blur
		// check triggered while the child submenu was resigning key.
		h.mu.Lock()
		h.blurSeq++
		h.mu.Unlock()
		parent.focused.Store(true)
		if pt, ok := parent.win.(platform.PanelTarget); ok {
			pt.Show()
		}
	} else if minDepth <= 0 {
		h.detachParentBridge()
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
	matches := !h.closed && h.activeChildRoot == nil && h.parentEng == eng && h.bridge != nil
	h.mu.Unlock()
	if matches {
		h.closeAll()
	}
}

// attachParentBridge installs capture-phase key/mouse listeners on the parent
// engine's document while a screen-coordinate popup stack is open. The popup
// windows never take OS activation, so the parent keeps keyboard focus and
// navigation keys are forwarded to the deepest open popup level. Mouse presses
// inside the parent dismiss the stack (click-outside). Calling this again for
// the same engine rebinds cleanly.
func (h *popupMenuHost) attachParentBridge(eng *Engine) {
	if h == nil || eng == nil {
		return
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	if h.bridge != nil && h.bridge.eng == eng {
		h.mu.Unlock()
		return
	}
	if h.bridge != nil {
		old := h.bridge
		h.bridge = nil
		h.mu.Unlock()
		old.keySub.Cancel()
		old.mouseSub.Cancel()
		h.mu.Lock()
	}
	doc := eng.Document()
	bridge := &parentBridge{eng: eng, doc: doc}
	h.bridge = bridge
	h.mu.Unlock()

	bridge.keySub = doc.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !popupNavKeys[ke.Code] {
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

// forwardParentKey routes a navigation key from the parent document into the
// deepest open screen-coordinate popup level. It reports whether the event was
// consumed.
func (h *popupMenuHost) forwardParentKey(ke *event.KeyEvent, bridge *parentBridge) bool {
	h.mu.Lock()
	if h.closed || h.bridge != bridge {
		h.mu.Unlock()
		return false
	}
	var target *popupLevel
	for _, lvl := range slices.Backward(h.levels) {
		if lvl != nil && lvl.open.Load() {
			target = lvl
			break
		}
	}
	h.mu.Unlock()
	if target == nil || target.eng.IsClosed() {
		return false
	}
	target.eng.HandleInput(&internalevent.RawKey{Key: ke.Key})
	return true
}

// parentMouseDownDismisses reports whether a captured mousedown inside the
// parent engine should dismiss the popup stack. MenuBar top-level buttons are
// exempt: pressing a menu button while its floating dropdown is open must not
// immediately close the popup (the button's own toggle logic decides).
func (h *popupMenuHost) parentMouseDownDismisses(ev event.Event, bridge *parentBridge) bool {
	h.mu.Lock()
	if h.closed || h.bridge != bridge {
		h.mu.Unlock()
		return false
	}
	h.mu.Unlock()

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

func (h *popupMenuHost) closeAll() {
	h.detachParentBridge()
	h.mu.Lock()
	h.blurSeq++
	dismiss := h.onDismiss
	childRoot := h.activeChildRoot
	h.onDismiss = nil
	h.parentEng = nil
	h.activeChildRoot = nil
	h.mu.Unlock()

	if childRoot != nil {
		h.closeChildFrom(childRoot, 0)
	}
	h.closeFrom(0)
	if dismiss != nil {
		dismiss()
	}
}

func (h *popupMenuHost) cleanup() {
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
	h.activeChildRoot = nil
	h.onDismiss = nil
	h.parentEng = nil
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
	for _, lvl := range slices.Backward(trayLevels) {
		if lvl != nil {
			all = append(all, lvl)
		}
	}
	for _, lvl := range slices.Backward(levels) {
		if lvl != nil {
			all = append(all, lvl)
		}
	}

	for _, lvl := range all {
		lvl.eng.SetWaker(nil)
		engine.ConfigureThemeHost(lvl.eng, nil)
		engine.ConfigureBackdropHost(lvl.eng, nil)
		lvl.eng.Close()
	}
	for _, lvl := range all {
		if lvl.surf == nil {
			continue
		}
		_ = lvl.surf.Close()
	}
	for _, lvl := range all {
		if lvl.win == nil {
			continue
		}
		lvl.win.Close()
	}
}

const (
	winPopupShadowTop    float32 = 8
	winPopupShadowRight  float32 = 14
	winPopupShadowBottom float32 = 18
	winPopupShadowLeft   float32 = 14
)

func usesClientShadowFrame(lvl *popupLevel) bool {
	return lvl != nil && lvl.eng.Traits().DrawsPopupShadowsInClient && windowTransparentSurface(lvl.win) && !lvl.eng.BackdropActive()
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
				if cur.SystemScheme != parentTheme.SystemScheme || cur.Accent != parentTheme.Accent {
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
	} else {
		pal := menuOverlayThemeFor(lvl.eng.Traits(), lvl.eng.Theme(), false)
		lvl.eng.SetClearColor(pal.popupBg)
	}
}

type floatingMenuViewProps struct {
	Host         *popupMenuHost
	Level        *popupLevel
	ParentEng    *Engine
	Menu         menu.Menu
	OpenSeq      uint64
	FixedWidth   float32
	FixedHeight  float32
	ClientShadow bool
}

var floatingMenuView kitex.Component[floatingMenuViewProps]

func init() {
	floatingMenuView = kitex.FC("FloatingMenuView", renderFloatingMenuView)
}

func renderFloatingMenuView(p floatingMenuViewProps) kitex.Node {
	openSubIdx, setOpenSubIdx := kitex.UseState(-1)
	rowRefs := kitex.UseRef[*map[int]*element.ButtonElement](nil)
	if rowRefs.Current == nil {
		m := make(map[int]*element.ButtonElement)
		rowRefs.Current = &m
	}

	openSubmenu := func(idx int, it menu.Item) {
		btn := (*rowRefs.Current)[idx]
		if btn == nil {
			return
		}
		r, ok := btn.GetBoundingClientRect()
		if !ok {
			return
		}
		if p.Level.isChildPopup {
			setOpenSubIdx(idx)
			p.Host.openChildLevel(p.Level.depth+1, p.Level.rootParent, p.Level.win, p.ParentEng, it.Submenu, r, nil)
			return
		}
		sc, ok := p.Level.win.(platform.ScreenCoordsTarget)
		if !ok {
			return
		}
		pt, ok := sc.ClientToScreen(r.Origin.X+r.Size.Width-2, r.Origin.Y-4)
		if !ok {
			return
		}
		setOpenSubIdx(idx)
		if p.Level.isTrayMenu {
			p.Host.openTrayLevel(p.Level.depth+1, p.ParentEng, it.Submenu, geom.Rect{}, false, pt, false)
			return
		}
		p.Host.openLevel(p.Level.depth+1, p.ParentEng, it.Submenu, pt, nil)
	}

	kitex.UseEffectCleanup(func() func() {
		setOpenSubIdx(-1)
		var subs []event.Subscription
		for i, rawItem := range p.Menu.Items {
			idx := i
			it := rawItem
			btn := (*rowRefs.Current)[idx]
			if btn == nil {
				continue
			}
			subs = append(subs, btn.AddEventListener(event.EventMouseEnter, func(event.Event) {
				if it.Kind == menu.KindSubmenu && !it.Disabled {
					openSubmenu(idx, it)
				} else {
					setOpenSubIdx(-1)
					p.Host.closeFrom(p.Level.depth + 1)
				}
			}))
		}
		return func() {
			for _, sub := range subs {
				sub.Cancel()
			}
		}
	}, p.OpenSeq)

	th := UseTheme()
	backdropActive := UseWindowState(backdropActiveOf)
	tr := UseTraits()
	pal := menuOverlayThemeFor(tr, th, backdropActive)
	panelStyle := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(pal.itemGap).
		MinWidth(style.Px(pal.minWidth)).
		Padding(pal.popupPad).
		Background(pal.popupBg).
		Color(pal.text).
		Border(pal.popupBorder)
	if p.FixedWidth > 0 {
		panelStyle = panelStyle.Width(style.Px(p.FixedWidth))
	}
	if p.FixedHeight > 0 {
		panelStyle = panelStyle.Height(style.Px(p.FixedHeight))
	}

	hasIcons := menuHasIcons(p.Menu)
	hasChecks := menuHasChecks(p.Menu)
	hasSubmenus := menuHasSubmenus(p.Menu)
	shortcutColW := menuShortcutColumnWidth(p.Menu, tr.ShortcutOS)
	rightColW := menuRightColumnWidth(p.Menu, tr.ShortcutOS)
	children := make([]kitex.Node, 0, len(p.Menu.Items))

	for i, rawItem := range p.Menu.Items {
		idx := i
		it := rawItem
		if it.Kind == menu.KindSeparator {
			children = append(children, View(ViewProps{
				Role:  "separator",
				Style: style.S().Height(style.Px(1)).Margin(pal.sepMarginV, pal.sepMarginH).Background(pal.dividerBg),
			}))
			continue
		}
		hover := pal.hoverStyle
		disabled := pal.disabled
		rowPadL := pal.rowPadRight
		if hasChecks {
			rowPadL = pal.rowPadLeft
		}
		rowStyle := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			JustifyContent(style.JustifyBetween).
			Gap(20).
			Width(style.Pct(100)).
			Padding(pal.rowPadV, pal.rowPadRight, pal.rowPadV, rowPadL).
			FontSize(pal.fontSize).
			Color(pal.text).
			Border(style.BorderRounded(1, style.Transparent, pal.rowRadius)).
			Disabled(&disabled)
		if !it.Disabled {
			rowStyle = rowStyle.Hover(&hover)
		}
		if openSubIdx() == idx {
			rowStyle = rowStyle.Merge(pal.focusStyle)
		}

		var rowID string
		if it.ID != "" {
			rowID = "kite-popup-item-" + it.ID
		}

		leftChildren := make([]kitex.Node, 0, 3)
		if hasChecks {
			var checkContent = kitex.Empty()
			if it.Checked {
				checkContent = Image(ImageProps{
					Source: menuCheckIcon(it.Disabled, pal),
					Style:  style.S().Width(style.Px(11)).Height(style.Px(11)),
				})
			}
			leftChildren = append(leftChildren, View(ViewProps{
				Style: menuCheckSlotStyle(it.IsCheckable(), it.Checked, it.Disabled, pal),
			}, checkContent))
		}
		if hasIcons {
			if iconImg := resolveMenuIconImage(it.Icon, it.Disabled, pal); iconImg != nil {
				leftChildren = append(leftChildren, Image(ImageProps{
					Source: iconImg,
					Style:  style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)),
				}))
			} else {
				leftChildren = append(leftChildren, View(ViewProps{
					Style: style.S().Width(style.Px(pal.iconSize)).Height(style.Px(pal.iconSize)),
				}))
			}
		}
		leftChildren = append(leftChildren, Text(TextProps{
			Style: style.S().WhiteSpace(style.WhiteSpaceNoWrap),
		}, kitex.Text(it.Label)))
		leftNode := View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Flex(1, 0, style.Auto).
				Gap(pal.leftGap),
		}, leftChildren...)

		rightNode := renderMenuRightColumn(it, pal, tr.ShortcutOS, hasSubmenus, shortcutColW, rightColW)

		children = append(children, Button(
			ButtonProps{
				ID:       rowID,
				Role:     "menuitem",
				Disabled: it.Disabled,
				Ref: refCallback(func(n kitex.HostNode) {
					if btn, ok := n.(*element.ButtonElement); ok {
						(*rowRefs.Current)[idx] = btn
					} else if n == nil {
						delete(*rowRefs.Current, idx)
					}
				}),
				Style: rowStyle,
				OnPress: func() {
					if it.Disabled {
						return
					}
					if it.Kind == menu.KindSubmenu {
						openSubmenu(idx, it)
						return
					}
					cb := it.OnClick
					p.Host.closeAll()
					if cb != nil {
						if p.ParentEng != nil {
							p.ParentEng.PostMacro(cb)
						} else {
							cb()
						}
					}
				},
			},
			leftNode,
			rightNode,
		))
	}

	if p.ClientShadow {
		panelStyle = panelStyle.BoxShadow(pal.shadow)
		card := View(ViewProps{Role: "menu", Style: panelStyle}, children...)
		return View(ViewProps{
			Style: style.S().
				Display(style.DisplayFlex).
				Padding(winPopupShadowTop, winPopupShadowRight, winPopupShadowBottom, winPopupShadowLeft).
				Background(style.Transparent),
		}, card)
	}

	return View(ViewProps{Role: "menu", Style: panelStyle}, children...)
}
