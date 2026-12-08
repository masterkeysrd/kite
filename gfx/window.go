package gfx

import (
	"context"
	"runtime"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// ErrUnsupportedPlatform is returned by [Engine.Run] when a [Window] host
// cannot open a window on the current operating system.
var ErrUnsupportedPlatform = platform.ErrUnsupportedPlatform

type windowConfig struct {
	platform.WindowOptions
	clearColor    style.Color
	clearColorSet bool
	menuStyle     MenuStyle
}

// WindowOption configures a [Window] host.
type WindowOption func(*windowConfig)

// WithCanvasID selects the browser canvas element a [Window] draws into on
// js/wasm.
func WithCanvasID(id string) WindowOption {
	return func(c *windowConfig) {
		c.CanvasID = id
	}
}

// WithTitle sets the window title.
func WithTitle(title string) WindowOption {
	return func(c *windowConfig) {
		c.Title = title
	}
}

// WithSize sets the initial width and height of the content area in points.
func WithSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.Width, c.Height = w, h
	}
}

// WithMinSize sets the minimum width and height of the content area in points.
func WithMinSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.MinWidth, c.MinHeight = w, h
	}
}

// WithResizable controls whether the user can resize the window.
func WithResizable(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Resizable = v
	}
}

// WithFrameless controls whether the window omits its native frame.
func WithFrameless(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Frameless = v
	}
}

// WithClearColor sets the color used to clear the window before drawing.
func WithClearColor(v style.Color) WindowOption {
	return func(c *windowConfig) {
		c.clearColor = v
		c.clearColorSet = true
	}
}

// WithBackdrop requests a native translucent OS backdrop for the window
// (macOS vibrancy, Windows 11 Mica/Acrylic, KDE Wayland blur), falling back to
// an opaque surface where unsupported.
func WithBackdrop(b Backdrop) WindowOption {
	return func(c *windowConfig) {
		c.Backdrop = b
	}
}

// WithColorSchemePreference configures the window's initial color-scheme
// override ([PreferenceSystem], [PreferenceLight], or [PreferenceDark]).
func WithColorSchemePreference(p Preference) WindowOption {
	return func(c *windowConfig) {
		c.ColorSchemePreference = p
	}
}

// WithMenuBar sets the initial native menu bar for the window.
func WithMenuBar(m menu.Menu) WindowOption {
	cloned := m.Clone()
	return func(c *windowConfig) {
		c.MenuBar = &cloned
	}
}

// WithMenuStyle selects whether the window delegates menus to the OS or renders
// them with Kite's GPU overlay components.
func WithMenuStyle(s MenuStyle) WindowOption {
	return func(c *windowConfig) {
		c.menuStyle = s
	}
}

type windowHost struct {
	cfg windowConfig
}

var _ Host = (*windowHost)(nil)

// Window returns a host that draws into a native window, or into a canvas on
// js/wasm. Nothing opens until [Engine.Run]. Opening the window, the macOS
// main-thread requirement and [ErrUnsupportedPlatform] are reported by Run.
//
// The engine uses system fonts, the OS clipboard and the window's color scheme
// and scale factor unless options override the fonts or clipboard. On macOS,
// call Run on the main OS thread.
func Window(opts ...WindowOption) Host {
	h := &windowHost{cfg: windowConfig{
		WindowOptions: platform.DefaultWindowOptions(),
		clearColor:    style.Hex("#edf3f5"),
	}}
	for _, opt := range opts {
		if opt != nil {
			opt(&h.cfg)
		}
	}
	return h
}

func (h *windowHost) configure(o *Options) {
	o.Width, o.Height = h.cfg.Width, h.cfg.Height
	o.ClearColor = h.cfg.clearColor
	o.ExplicitClearColor = h.cfg.clearColorSet
	o.Backdrop = h.cfg.Backdrop
	o.ColorSchemePreference = h.cfg.ColorSchemePreference
	o.Fonts = NewSystemFontRegistry()
	o.Clipboard = clipboard.New()
	if h.cfg.MenuBar != nil {
		o.MenuBar = h.cfg.MenuBar.Clone()
	}
}

func (h *windowHost) driver() Driver   { return nil }
func (h *windowHost) surface() Surface { return nil }

func (h *windowHost) Run(ctx context.Context, eng *Engine) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	// Pin the goroutine to one OS thread for the full window lifecycle (OpenWindow through
	// Close) so single-threaded native toolkits (AppKit, GTK/libdecor, Win32) never see
	// calls migrate across OS threads.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	winOpts := h.cfg.WindowOptions
	if !shouldPassInitialNativeMenuBar(h.cfg.menuStyle) {
		winOpts.MenuBar = nil
	} else if winOpts.MenuBar != nil {
		wrapped := wrapMenuCallbacks(eng, *winOpts.MenuBar)
		winOpts.MenuBar = &wrapped
	}

	win, err := platform.OpenWindow(winOpts)
	if err != nil {
		return err
	}
	defer win.Close()

	drv, err := newDriver(win, false)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := drv.Close(); err == nil {
			err = cerr
		}
	}()

	surf, err := drv.OpenSurface(win)
	if err != nil {
		return err
	}
	// Close surface before driver, and driver before win.
	defer func() {
		if cerr := surf.Close(); err == nil {
			err = cerr
		}
	}()
	defer eng.Close()

	eng.Bind(drv, surf)

	w, ht, scale := win.Size()
	eng.SetWaker(win.Wake)
	defer eng.SetWaker(nil)

	syncWindowTheme(win, eng, surf)
	defer engine.ConfigureThemeHost(eng, nil)
	defer engine.ConfigureBackdropHost(eng, nil)
	eng.Resize(w, ht, scale)
	if eng.Err() != nil {
		return nil
	}

	wireWindowMenuTargets(win, eng, h.cfg.menuStyle)
	defer clearWindowMenuTargets(eng)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-eng.Stopping():
		case <-done:
			return
		}
		win.Wake()
	}()

	stopping := func() bool {
		select {
		case <-ctx.Done():
			return true
		case <-eng.Stopping():
			return true
		default:
			return false
		}
	}
	imeTarget, hasIME := win.(contract.IMETarget)
	frameSync, _ := win.(contract.FrameSyncTarget)
	var lastIMERect geom.Rect
	var lastIMEActive bool
	return win.Run(platform.Handler{
		OnInput:            eng.HandleInput,
		OnResize:           eng.Resize,
		OnVisibilityChange: eng.SetVisible,
		OnFrame: func() {
			if stopping() {
				if frameSync != nil {
					frameSync.EndFrame(false)
				}
				win.Close()
				return
			}
			before := engine.PresentCount(eng)
			eng.StepFrame()
			if frameSync != nil {
				frameSync.EndFrame(engine.PresentCount(eng) != before)
			}
			if eng.Err() != nil {
				win.Close()
				return
			}
			win.SetCursor(eng.HoveredCursor())
			if hasIME {
				rect, active := eng.IMECaretRect()
				if active != lastIMEActive || (active && rect != lastIMERect) {
					lastIMERect, lastIMEActive = rect, active
					imeTarget.SetIMECaretRect(rect, active)
				}
			}
		},
	})
}

func shouldPassInitialNativeMenuBar(pref MenuStyle) bool {
	return pref == MenuStyleNative || (pref == MenuStyleAuto && runtime.GOOS == "darwin")
}

func hasNativeMenuBar(win platform.Window) bool {
	if p, ok := win.(contract.MenuStylePreference); ok {
		return p.HasNativeMenuBar()
	}
	_, ok := win.(contract.MenuBarTarget)
	return ok
}

func resolveMenuStyle(win platform.Window, pref MenuStyle) MenuStyle {
	switch pref {
	case MenuStyleCustom:
		return MenuStyleCustom
	case MenuStyleNative:
		if hasNativeMenuBar(win) {
			return MenuStyleNative
		}
		if _, ok := win.(contract.ContextMenuTarget); ok {
			return MenuStyleNative
		}
		return MenuStyleCustom
	default:
		if p, ok := win.(contract.MenuStylePreference); ok {
			if p.HasNativeMenuBar() && p.PreferNativeMenus() {
				return MenuStyleNative
			}
			return MenuStyleCustom
		}
		if _, ok := win.(contract.MenuBarTarget); ok {
			return MenuStyleNative
		}
		if _, ok := win.(contract.ContextMenuTarget); ok {
			return MenuStyleNative
		}
		return MenuStyleCustom
	}
}

func wireWindowMenuTargets(win platform.Window, eng *Engine, menuStyle MenuStyle) {
	AttachContextMenuFallback(eng)
	effective := resolveMenuStyle(win, menuStyle)
	engine.SetNativeMenus(eng, effective == MenuStyleNative && hasNativeMenuBar(win))
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnMenuBar = nil
		h.OnContextMenu = nil
		h.OnWindowMenu = nil
		if effective != MenuStyleCustom {
			if mb, ok := win.(contract.MenuBarTarget); ok {
				h.OnMenuBar = func(m menu.Menu) {
					mb.SetMenuBar(wrapMenuCallbacks(eng, m))
				}
			}
			if cm, ok := win.(contract.ContextMenuTarget); ok {
				h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
					return cm.ShowContextMenu(wrapMenuCallbacks(eng, m), x, y)
				}
			}
		}
		if wm, ok := win.(contract.WindowMenuTarget); ok {
			h.OnWindowMenu = wm.ShowWindowMenu
		}
	})
	if effective != MenuStyleCustom {
		if mb, ok := win.(contract.MenuBarTarget); ok {
			if cur := eng.MenuBar(); !cur.IsEmpty() {
				mb.SetMenuBar(wrapMenuCallbacks(eng, cur))
			}
		}
	}
}

func clearWindowMenuTargets(eng *Engine) {
	unregisterFloatingDropdown(eng.Document())
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnMenuBar = nil
		h.OnContextMenu = nil
		h.OnWindowMenu = nil
	})
}

func wrapMenuCallbacks(eng *Engine, m menu.Menu) menu.Menu {
	out := m.Clone()
	wrapMenuItems(eng, out.Items)
	return out
}

func wrapMenuItems(eng *Engine, items []menu.Item) {
	for i := range items {
		if fn := items[i].OnClick; fn != nil {
			cb := fn
			items[i].OnClick = func() {
				eng.PostMacro(cb)
			}
		}
		if len(items[i].Submenu.Items) > 0 {
			wrapMenuItems(eng, items[i].Submenu.Items)
		}
	}
}

type surfaceDriver interface {
	Driver
	OpenSurface(win platform.Window) (Surface, error)
}

func windowTransparentSurface(win platform.Window) bool {
	if ts, ok := win.(contract.TransparentSurfaceTarget); ok {
		return ts.TransparentSurface()
	}
	return false
}

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

type surfaceBackdropHost struct {
	target  contract.BackdropTarget
	surface transparentSurface
}

func (h surfaceBackdropHost) SetBackdrop(b theme.Backdrop) bool {
	if b != theme.BackdropNone && h.surface != nil && !h.surface.SupportsTransparent() {
		_ = h.target.SetBackdrop(theme.BackdropNone)
		h.surface.SetTransparent(false)
		return false
	}
	active := h.target.SetBackdrop(b)
	if h.surface != nil {
		h.surface.SetTransparent(active)
	}
	return active
}

func syncWindowTheme(win platform.Window, eng *Engine, surf Surface) {
	var t Theme
	if tt, ok := win.(contract.ThemeTarget); ok {
		t = tt.Theme()
		engine.ConfigureThemeHost(eng, tt)
	} else {
		t = Theme{SystemScheme: win.ColorScheme()}.Normalized()
	}
	ts, _ := surf.(transparentSurface)
	backdropActive := false
	if bt, ok := win.(contract.BackdropTarget); ok {
		backdropActive = bt.BackdropActive()
		if backdropActive && ts != nil && !ts.SupportsTransparent() {
			_ = bt.SetBackdrop(theme.BackdropNone)
			ts.SetTransparent(false)
			backdropActive = false
		} else if ts != nil {
			ts.SetTransparent(backdropActive)
		}
		if ts != nil {
			engine.ConfigureBackdropHost(eng, surfaceBackdropHost{target: bt, surface: ts})
		} else {
			engine.ConfigureBackdropHost(eng, bt)
		}
	}
	if ts != nil {
		eng.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
			if be, ok := ev.(*theme.BackdropEvent); ok {
				if be.Active && !ts.SupportsTransparent() {
					ts.SetTransparent(false)
					eng.SetBackdropActive(false)
					return
				}
				ts.SetTransparent(be.Active)
			}
		})
	}
	engine.SyncInitialTheme(eng, t, backdropActive)
}
