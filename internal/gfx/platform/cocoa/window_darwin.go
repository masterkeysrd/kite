//go:build darwin

package cocoa

import (
	"errors"
	"math"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

const panelAnchorGap float32 = 4

// NSWindow standard-button identifiers (NSWindowButton type, AppKit).
const (
	nsWindowButtonClose       = 0
	nsWindowButtonMiniaturize = 1
	nsWindowButtonZoom        = 2
)

// NSWindowTitleHidden hides the native title text while keeping the
// traffic-light buttons visible and interactive.
const nsWindowTitleHidden = 1

// NSTitlebarSeparatorStyleNone suppresses the hairline separator below the
// transparent titlebar so custom headerbars blend seamlessly with content.
const nsTitlebarSeparatorStyleNone = 1

// NSWindowToolbarStyle values (NSWindowToolbarStyle, AppKit).
const (
	nsWindowToolbarStyleAutomatic = 0
	// nsWindowToolbarStyleUnifiedCompact gives the window a 38pt unified
	// compact titlebar so traffic lights vertically center with a 38pt custom
	// titlebar and contentLayoutRect reports the matching top inset.
	nsWindowToolbarStyleUnifiedCompact = 4
)

// customTitlebarTopInset is the fallback macOS titlebar height used when the
// window's contentLayoutRect is unavailable. It matches the 38pt unified
// compact titlebar height produced by the empty NSToolbar chrome.
const customTitlebarTopInset float32 = 38

// customTitlebarLeadingInset is the fallback leading inset covering the three
// traffic-light buttons when their frames are unavailable.
const customTitlebarLeadingInset float32 = 78

// customTitlebarLeadingPadding adds breathing room after the zoom button.
const customTitlebarLeadingPadding float32 = 8

type Window struct {
	app           appkit.Application
	native        appkit.Window
	view          appkit.View
	toolbar       appkit.Toolbar
	effectView    appkit.VisualEffectView
	glassView     appkit.GlassEffectView
	layer         mtl.Layer
	wakeEvent     appkit.Event
	handler       platform.Handler
	cursor        style.CursorShape
	batch         wakeBatch
	closed        atomic.Bool
	disposed      atomic.Bool
	running       bool
	cursorSet     bool
	title         string
	role          platform.WindowRole
	titleBarStyle platform.TitleBarStyle
	frameless     bool
	hideOnBlur    bool
	nonActivating bool
	hidden        bool
	transparent   bool
	// wantTransparent records the author's opts.Transparent request so
	// SetTitleBarStyle can re-derive per-pixel transparency when the window
	// switches between native and custom titlebar chrome at runtime.
	wantTransparent bool
	macosCfg        platform.MacOSWindowConfig
	opacity         float32
	backdrop        theme.Backdrop
	backdropActive  bool
	pref            theme.Preference
	lastTheme       theme.Theme
	lastThemeSet    bool
	pinned          atomic.Bool
	positioned      atomic.Bool
	visible         atomic.Bool
	focused         atomic.Bool
	needFrame       atomic.Bool
	appOwner        *App
	menuBarCleanup  func()
	imeRect         geom.Rect
	imeActive       bool
	imeRectSet      bool
	markedLen       uint64
	markedSelected  appkit.Range
	inKeyDown       bool
	imeHandledKey   bool
	keyDownMod      key.Mod
	keyDownRepeat   bool
	// pendingDrag arms a deferred window drag: a plain mouseDown on the
	// titlebar must not call PerformWindowDrag immediately (AppKit logs
	// "Window move completed without beginning"); the drag starts on the
	// first mouseDragged event instead.
	pendingDrag bool
}

var (
	_ platform.Window                   = (*Window)(nil)
	_ platform.IMETarget                = (*Window)(nil)
	_ platform.AppMenuTarget            = (*Window)(nil)
	_ platform.ContextMenuTarget        = (*Window)(nil)
	_ platform.PanelTarget              = (*Window)(nil)
	_ platform.ScreenCoordsTarget       = (*Window)(nil)
	_ platform.ThemeTarget              = (*Window)(nil)
	_ platform.BackdropTarget           = (*Window)(nil)
	_ platform.TransparentSurfaceTarget = (*Window)(nil)
	_ platform.OpacityTarget            = (*Window)(nil)
	_ platform.WindowControlsTarget     = (*Window)(nil)
	_ platform.TitleBarTarget           = (*Window)(nil)
)

func OpenWindow(opts platform.WindowOptions) (platform.Window, error) {
	return openWindow(opts, nil)
}

func openWindow(opts platform.WindowOptions, appOwner *App) (*Window, error) {
	if err := initialize(); err != nil {
		return nil, err
	}

	defer foundation.LockThreadWithPool()()
	if !foundation.IsMainThread() {
		return nil, errors.New("cocoa: OpenWindow requires the main thread")
	}

	defaults := platform.DefaultWindowOptions()
	if opts == (platform.WindowOptions{}) {
		opts = defaults
	}
	if opts.Title == "" {
		opts.Title = defaults.Title
	}
	if opts.Width <= 0 {
		opts.Width = defaults.Width
	}
	if opts.Height <= 0 {
		opts.Height = defaults.Height
	}

	w := &Window{
		app:             appkit.SharedApplication(),
		title:           opts.Title,
		role:            opts.Role,
		titleBarStyle:   opts.TitleBarStyle,
		hideOnBlur:      opts.HideOnBlur,
		nonActivating:   opts.NonActivating,
		hidden:          opts.Hidden,
		transparent:     wantsMacOSTransparentSurface(opts),
		wantTransparent: opts.Transparent,
		macosCfg:        opts.MacOS,
		opacity:         1.0,
		appOwner:        appOwner,
	}
	w.opacity = clampInitialOpacity(opts.Opacity)
	if appOwner == nil {
		if opts.Role == platform.WindowRolePanel {
			w.app.SetActivationPolicy(appkit.ActivationPolicyAccessory)
		} else {
			w.app.SetActivationPolicy(appkit.ActivationPolicyRegular)
		}
	}

	frame := foundation.Rect{
		Size: foundation.Size{
			Width:  float64(opts.Width),
			Height: float64(opts.Height),
		},
	}

	frameless := opts.Frameless || opts.Role == platform.WindowRolePanel
	w.frameless = frameless
	customTitlebar := opts.TitleBarStyle == platform.TitleBarCustom && !frameless
	mask := appkit.WindowStyleBorderless
	if !frameless {
		mask = appkit.WindowStyleTitled | appkit.WindowStyleClosable | appkit.WindowStyleMiniaturizable
		if customTitlebar {
			mask |= appkit.WindowStyleFullSizeContentView
		}
	}
	if opts.Resizable {
		mask |= appkit.WindowStyleResizable
	}

	w.native = appkit.NewWindow(frame, mask, appkit.BackingStoreBuffered)
	if w.native.IsNil() {
		return nil, errors.New("cocoa: cannot create NSWindow")
	}
	if customTitlebar {
		w.applyCustomTitlebarChrome(true)
	}

	w.native.SetReleasedWhenClosed(false)
	appkit.SetNonActivating(w.native, opts.NonActivating)
	w.view = appkit.NewView(viewClass, frame)
	w.layer = mtl.NewLayer()
	if w.view.IsNil() || w.layer.IsNil() {
		w.view.Release()
		w.native.Release()
		return nil, errors.New("cocoa: cannot create Metal view")
	}
	if appOwner == nil {
		w.wakeEvent = appkit.NewApplicationDefinedEvent(foundation.Point{})
		if !w.wakeEvent.IsNil() {
			foundation.Retain(w.wakeEvent.ID())
		}
	}

	windows[w.view.ID()] = w
	// SetLayer MUST precede SetWantsLayer(true) so AppKit creates a
	// layer-hosting NSView (letting CAMetalLayer.opaque control transparency
	// instead of a layer-backed view whose backing opacity AppKit overwrites).
	w.layer.SetContentsGravityTopLeft()
	w.view.SetLayer(w.layer)
	w.view.SetWantsLayer(true)
	panelRadius := float64(10)
	resolved, hasBackdrop := resolveMacOSBackdropMaterial(opts.MacOS.BackdropMaterial, opts.Backdrop, opts.Role == platform.WindowRolePanel, appkit.GlassEffectAvailable())
	if hasBackdrop && resolved.glass {
		gv := appkit.NewGlassEffectView(frame)
		if !gv.IsNil() {
			panelRadius = 13
			gv.SetStyle(resolved.style)
			gv.SetCornerRadius(panelRadius)
			gv.SetClipsToBounds(true)
			gv.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
			w.view.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
			gv.SetContentView(w.view)
			w.native.SetContentView(gv.View())
			w.native.SetOpaque(false)
			w.native.SetClearBackground()
			w.layer.SetOpaque(false)
			w.glassView = gv
			w.backdrop = opts.Backdrop
			w.backdropActive = true
		} else {
			w.native.SetContentView(w.view)
		}
	} else if hasBackdrop {
		material := resolved.material
		ev := appkit.NewVisualEffectView(frame)
		if !ev.IsNil() {
			ev.SetMaterial(material)
			ev.SetBlendingMode(appkit.VisualEffectBlendingModeBehindWindow)
			ev.SetState(w.visualEffectState())
			ev.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
			if opts.Role == platform.WindowRolePanel {
				ev.SetCornerRadius(panelRadius)
			}
			w.view.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
			w.native.SetContentView(ev.View())
			ev.AddSubview(w.view)
			if frameless {
				w.native.SetOpaque(false)
				w.native.SetClearBackground()
			}
			w.layer.SetOpaque(false)
			w.effectView = ev
			w.backdrop = opts.Backdrop
			w.backdropActive = true
		} else {
			w.native.SetContentView(w.view)
		}
	} else {
		w.native.SetContentView(w.view)
	}
	w.native.SetDelegate(w.view)
	w.native.MakeFirstResponder(w.view)
	w.native.SetContentMinSize(foundation.Size{
		Width:  float64(opts.MinWidth),
		Height: float64(opts.MinHeight),
	})
	w.native.SetAcceptsMouseMovedEvents(true)
	w.addTrackingArea()
	w.SetTitle(opts.Title)

	w.syncWindowSurfaceOpacity()
	if w.opacity != 1.0 {
		w.native.SetAlphaValue(float64(w.opacity))
	}

	if opts.Role == platform.WindowRolePanel {
		w.native.SetLevel(appkit.WindowLevelFloating)
		w.native.SetCollectionBehavior(
			appkit.WindowCollectionBehaviorCanJoinAllSpaces |
				appkit.WindowCollectionBehaviorTransient |
				appkit.WindowCollectionBehaviorIgnoresCycle,
		)
		w.native.SetHidesOnDeactivate(false)
		w.native.SetOpaque(false)
		w.native.SetClearBackground()
		w.native.SetHasShadow(true)
		w.layer.SetCornerRadius(panelRadius)
		w.layer.SetCornerCurveContinuous()
		w.layer.SetMasksToBounds(true)
		w.layer.SetOpaque(false)
	} else if opts.AlwaysOnTop {
		w.native.SetLevel(appkit.WindowLevelFloating)
	}

	if opts.ColorSchemePreference != theme.PreferenceSystem {
		w.SetColorSchemePreference(opts.ColorSchemePreference)
	}
	w.lastTheme = w.Theme()
	w.lastThemeSet = true

	if opts.Role != platform.WindowRolePanel {
		w.native.Center()
	}
	w.resize()

	if opts.AppMenu != nil {
		w.SetAppMenu(*opts.AppMenu)
	} else if appOwner == nil && opts.Role != platform.WindowRolePanel {
		installMenu(w.app, w.native, opts.Title)
	}
	return w, nil
}

func (w *Window) SurfaceHandle() uintptr {
	return w.layer.Ptr()
}

func (w *Window) Size() (float32, float32, float32) {
	b := w.view.Bounds()
	return float32(b.Size.Width),
		float32(b.Size.Height),
		float32(w.native.BackingScaleFactor())
}

func (w *Window) resize() {
	width, height, scale := w.Size()
	w.layer.SetContentsScale(float64(scale))
	w.layer.SetDrawableSize(foundation.Size{
		Width:  backingPixels(float64(width), float64(scale)),
		Height: backingPixels(float64(height), float64(scale)),
	})
	if w.handler.OnResize != nil {
		w.handler.OnResize(width, height, scale)
	}
}

func (w *Window) SetTitle(s string) {
	w.title = s
	w.native.SetTitle(s)
}

// HasAppMenuHost reports true on macOS, where the global NSMenu bar is always available.
func (w *Window) HasAppMenuHost() bool {
	return true
}

func (w *Window) SetAppMenu(m menu.Menu) {
	if w.closed.Load() || !foundation.IsMainThread() {
		return
	}
	if w.menuBarCleanup != nil {
		w.menuBarCleanup()
		w.menuBarCleanup = nil
	}
	if m.IsEmpty() {
		w.app.SetMainMenu(appkit.Menu{})
		return
	}
	appName := w.title
	if appName == "" {
		appName = platform.DefaultWindowOptions().Title
	}
	norm := normalizeForDarwin(appName, m)
	nsMenu, cleanup := appkit.BuildNSMenu(norm, w.wrapMenuAction)
	if nsMenu.IsNil() {
		if cleanup != nil {
			cleanup()
		}
		return
	}
	w.app.SetMainMenu(nsMenu)
	nsMenu.Release()
	w.menuBarCleanup = cleanup
}

func (w *Window) ShowContextMenu(m menu.Menu, x, y float32) bool {
	if w.closed.Load() || w.view.IsNil() || m.IsEmpty() || !foundation.IsMainThread() {
		return false
	}
	nsMenu, cleanup := appkit.BuildNSMenu(m, w.wrapMenuAction)
	if nsMenu.IsNil() {
		if cleanup != nil {
			cleanup()
		}
		return false
	}
	defer nsMenu.Release()
	defer cleanup()

	bounds := w.view.Bounds()
	ax, ay := contextMenuPointToAppKitView(x, y, bounds.Size.Height)
	nsMenu.PopUp(appkit.MenuItem{}, foundation.Point{X: ax, Y: ay}, w.view)
	return true
}

func (w *Window) wrapMenuAction(fn func()) {
	if fn == nil {
		return
	}
	fn()
	w.Wake()
}

func (w *Window) Show() {
	if w.closed.Load() || w.native.IsNil() {
		return
	}
	if w.role == platform.WindowRolePanel && !w.positioned.Load() {
		w.ShowAnchored(geom.Rect{}, false)
		return
	}
	wasVisible := w.visible.Swap(true)
	if w.nonActivating {
		// Floating menu popup: order front without becoming key window so the
		// parent keeps key/main status (active titlebar, traffic lights).
		w.native.OrderFront()
	} else {
		w.native.MakeKeyAndOrderFront()
		w.app.ActivateIgnoringOtherApps(true)
	}
	if !wasVisible && w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(true)
	}
	w.needFrame.Store(true)
	w.Wake()
}

func (w *Window) Hide() {
	if w.closed.Load() || w.native.IsNil() {
		return
	}
	wasVisible := w.visible.Swap(false)
	w.native.OrderOut()
	if wasVisible && w.handler.OnVisibilityChange != nil {
		w.handler.OnVisibilityChange(false)
	}
}

func (w *Window) Visible() bool {
	return w.visible.Load()
}

func (w *Window) SetSize(width, height float32) {
	if w.closed.Load() || w.native.IsNil() || width <= 0 || height <= 0 {
		return
	}
	if w.role == platform.WindowRolePanel {
		// Keep the top-left corner anchored so auto-height growth expands
		// downward away from the menu bar rather than upward into it.
		cur := w.native.Frame()
		top := cur.Origin.Y + cur.Size.Height
		next := foundation.Rect{
			Origin: foundation.Point{X: cur.Origin.X, Y: top - float64(height)},
			Size:   foundation.Size{Width: float64(width), Height: float64(height)},
		}
		w.native.SetFrame(next, false)
		w.native.InvalidateShadow()
	} else {
		w.native.SetContentSize(foundation.Size{
			Width:  float64(width),
			Height: float64(height),
		})
	}
	w.resize()
	w.needFrame.Store(true)
	w.Wake()
}

func (w *Window) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	if w.closed.Load() || w.native.IsNil() {
		return
	}
	w.positioned.Store(true)
	screens := appkit.Screens()
	if len(screens) > 0 {
		primaryH := screens[0].Frame().Size.Height
		target := selectScreenForAnchor(screens, primaryH, anchor, hasAnchor)
		visible := appkit.AppKitScreenRectToTopLeft(target.VisibleFrame(), primaryH)
		frame := w.native.Frame()
		panelW := float32(frame.Size.Width)
		panelH := float32(frame.Size.Height)
		pos := anchorPanelTopLeft(anchor, hasAnchor, visible, panelW, panelH, panelAnchorGap)
		cx, cy := topLeftToAppKitScreenPoint(pos, primaryH)
		w.native.SetFrameTopLeftPoint(foundation.Point{X: cx, Y: cy})
	}
	w.Show()
}

func (w *Window) ClientToScreen(x, y float32) (geom.Point, bool) {
	if w.closed.Load() || w.native.IsNil() || w.view.IsNil() || !foundation.IsMainThread() {
		return geom.Point{}, false
	}
	screens := appkit.Screens()
	if len(screens) == 0 {
		return geom.Point{}, false
	}
	primaryH := screens[0].Frame().Size.Height
	bounds := w.view.Bounds()
	ax, ay := contextMenuPointToAppKitView(x, y, bounds.Size.Height)
	winRect := w.view.ConvertRectToWindow(foundation.Rect{
		Origin: foundation.Point{X: ax, Y: ay},
	})
	screenRect := w.native.ConvertRectToScreen(winRect)
	topLeft := appkit.AppKitScreenRectToTopLeft(screenRect, primaryH)
	return topLeft.Origin, true
}

func (w *Window) ShowAtScreen(pos geom.Point) {
	if w.closed.Load() || w.native.IsNil() {
		return
	}
	w.positioned.Store(true)
	screens := appkit.Screens()
	if len(screens) > 0 {
		primaryH := screens[0].Frame().Size.Height
		probe := geom.Rect{Origin: pos}
		target := selectScreenForAnchor(screens, primaryH, probe, true)
		visible := appkit.AppKitScreenRectToTopLeft(target.VisibleFrame(), primaryH)
		frame := w.native.Frame()
		panelW := float32(frame.Size.Width)
		panelH := float32(frame.Size.Height)
		clamped := clampPopupTopLeft(pos, visible, panelW, panelH)
		cx, cy := topLeftToAppKitScreenPoint(clamped, primaryH)
		w.native.SetFrameTopLeftPoint(foundation.Point{X: cx, Y: cy})
	}
	w.Show()
}

func selectScreenForAnchor(screens []appkit.Screen, primaryH float64, anchor geom.Rect, hasAnchor bool) appkit.Screen {
	if hasAnchor {
		cx := anchor.Origin.X + anchor.Size.Width/2
		cy := anchor.Origin.Y + anchor.Size.Height/2
		for _, s := range screens {
			r := appkit.AppKitScreenRectToTopLeft(s.Frame(), primaryH)
			if cx >= r.Origin.X && cx <= r.Origin.X+r.Size.Width &&
				cy >= r.Origin.Y && cy <= r.Origin.Y+r.Size.Height {
				return s
			}
		}
	}
	if main := appkit.MainScreen(); !main.IsNil() {
		return main
	}
	return screens[0]
}

func (w *Window) SetPinned(pinned bool) {
	w.pinned.Store(pinned)
}

func (w *Window) SetIMECaretRect(rect geom.Rect, active bool) {
	if w.imeRectSet && w.imeActive == active && (!active || w.imeRect == rect) {
		return
	}
	wasActive := w.imeActive
	w.imeRect = rect
	w.imeActive = active
	w.imeRectSet = true
	if w.view.IsNil() || w.native.IsNil() || !foundation.IsMainThread() {
		if !active {
			w.markedLen = 0
			w.markedSelected = appkit.Range{}
		}
		return
	}
	if !active && (wasActive || w.markedLen > 0) {
		w.markedLen = 0
		w.markedSelected = appkit.Range{}
		w.view.InputContext().DiscardMarkedText()
		return
	}
	if active && w.markedLen > 0 {
		w.view.InputContext().InvalidateCharacterCoordinates()
	}
}

func (w *Window) visualEffectState() int {
	if w.role == platform.WindowRolePanel {
		return appkit.VisualEffectStateActive
	}
	return appkit.VisualEffectStateFollowsWindowActiveState
}

func (w *Window) ColorScheme() event.ColorScheme {
	if w.pref != theme.PreferenceSystem {
		return w.pref.Resolve(theme.SchemeUnknown)
	}
	return appearance(w.view.AppearanceName())
}

func (w *Window) Theme() theme.Theme {
	sysName := ""
	if !w.app.IsNil() {
		sysName = w.app.EffectiveAppearanceName()
	}
	var sysScheme theme.Scheme
	if sysName != "" {
		sysScheme = appearance(sysName)
	} else if !w.view.IsNil() {
		sysScheme = appearance(w.view.AppearanceName())
	}

	var reducedMotion, highContrast, reducedTransparency bool
	if ws, err := appkit.SharedWorkspace(); err == nil && !ws.IsNil() {
		reducedMotion = ws.AccessibilityDisplayShouldReduceMotion()
		highContrast = ws.AccessibilityDisplayShouldIncreaseContrast()
		reducedTransparency = ws.AccessibilityDisplayShouldReduceTransparency()
	}

	return theme.Theme{
		SystemScheme:        sysScheme,
		Preference:          w.pref,
		Accent:              appkit.ControlAccentColor(),
		ReducedMotion:       reducedMotion,
		HighContrast:        highContrast,
		ReducedTransparency: reducedTransparency,
	}.Normalized()
}

func (w *Window) SetColorSchemePreference(pref theme.Preference) {
	w.pref = pref
	if w.lastThemeSet {
		w.lastTheme = w.lastTheme.WithPreference(pref)
	}
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return
	}
	w.native.SetAppearance(appearanceNameForPreference(pref))
}

func (w *Window) BackdropActive() bool {
	return w.backdropActive
}

// clampOpacity clamps opacity into [0, 1], mapping NaN to fully opaque.
func clampOpacity(opacity float32) float32 {
	if math.IsNaN(float64(opacity)) {
		return 1
	}
	if opacity < 0 {
		return 0
	}
	if opacity > 1 {
		return 1
	}
	return opacity
}

// SetOpacity applies whole-window opacity natively via NSWindow.setAlphaValue:.
// It always reports true because macOS can composite any window alpha natively.
func (w *Window) SetOpacity(opacity float32) bool {
	clamped := clampOpacity(opacity)
	w.opacity = clamped
	if !w.closed.Load() && !w.native.IsNil() && foundation.IsMainThread() {
		w.native.SetAlphaValue(float64(clamped))
	}
	return true
}

// Opacity returns the current whole-window opacity in [0, 1].
func (w *Window) Opacity() float32 {
	return w.opacity
}

func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return w.backdropActive
	}
	material, ok := backdropMaterial(b)
	resolved, glassOK := resolveMacOSBackdropMaterial(w.macosCfg.BackdropMaterial, b, w.role == platform.WindowRolePanel, appkit.GlassEffectAvailable())
	if glassOK && resolved.glass {
		ok = true
	}
	if !ok {
		if !w.glassView.IsNil() {
			w.glassView.SetContentView(appkit.View{})
			w.native.SetContentView(w.view)
			w.native.MakeFirstResponder(w.view)
			w.glassView.Release()
			w.glassView = appkit.GlassEffectView{}
			if w.role == platform.WindowRolePanel {
				w.layer.SetCornerRadius(10)
			}
		}
		if !w.effectView.IsNil() {
			w.native.SetContentView(w.view)
			w.native.MakeFirstResponder(w.view)
			w.effectView.Release()
			w.effectView = appkit.VisualEffectView{}
		}
		w.backdrop = theme.BackdropNone
		w.backdropActive = false
		w.syncWindowSurfaceOpacity()
		return false
	}

	if !w.glassView.IsNil() {
		w.glassView.SetStyle(resolved.style)
		w.backdrop = b
		w.backdropActive = true
		return true
	}

	if !w.effectView.IsNil() {
		w.effectView.SetMaterial(material)
		w.effectView.SetState(w.visualEffectState())
		w.backdrop = b
		w.backdropActive = true
		return true
	}

	frame := w.view.Bounds()
	if glassOK && resolved.glass {
		gv := appkit.NewGlassEffectView(frame)
		if gv.IsNil() {
			return w.backdropActive
		}
		gv.SetStyle(resolved.style)
		gv.SetCornerRadius(13)
		gv.SetClipsToBounds(true)
		gv.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
		w.view.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
		w.view.SetFrame(foundation.Rect{Size: frame.Size})
		gv.SetContentView(w.view)
		w.native.SetContentView(gv.View())
		w.native.MakeFirstResponder(w.view)
		w.native.SetOpaque(false)
		w.native.SetClearBackground()
		w.layer.SetCornerRadius(13)
		w.layer.SetCornerCurveContinuous()
		w.layer.SetOpaque(false)
		w.glassView = gv
		w.backdrop = b
		w.backdropActive = true
		w.native.InvalidateShadow()
		return true
	}

	ev := appkit.NewVisualEffectView(frame)
	if ev.IsNil() {
		return w.backdropActive
	}
	ev.SetMaterial(material)
	ev.SetBlendingMode(appkit.VisualEffectBlendingModeBehindWindow)
	ev.SetState(w.visualEffectState())
	ev.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
	if w.role == platform.WindowRolePanel {
		ev.SetCornerRadius(10)
	}
	w.view.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
	w.native.SetContentView(ev.View())
	w.view.SetFrame(foundation.Rect{Size: frame.Size})
	ev.AddSubview(w.view)
	w.native.MakeFirstResponder(w.view)
	w.effectView = ev
	w.backdrop = b
	w.backdropActive = true
	w.syncWindowSurfaceOpacity()
	return true
}

func (w *Window) TransparentSurface() bool {
	return w.backdropActive || w.transparent || w.role == platform.WindowRolePanel
}

// StartDrag begins an OS-driven window move using the current NSEvent. When
// the current event is already a mouseDragged the drag starts immediately;
// otherwise (a plain mouseDown) it arms pendingDrag so the window's
// mouseDragged: handler can hand the event to PerformWindowDrag on the first
// actual drag motion. Calling PerformWindowDrag during mouseDown makes AppKit
// log "Window move completed without beginning" for plain clicks.
func (w *Window) StartDrag() {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return
	}
	ev := w.app.CurrentEvent()
	if ev.IsNil() {
		return
	}
	if ev.Type() == appkit.EventTypeLeftMouseDragged {
		w.pendingDrag = false
		w.native.PerformWindowDrag(ev)
		return
	}
	w.pendingDrag = true
}

// StartResize is a no-op on macOS: NSWindow keeps its native border resize
// handles active even with FullSizeContentView.
func (w *Window) StartResize(platform.ResizeEdge) {}

// Minimize iconifies the window.
func (w *Window) Minimize() {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return
	}
	w.native.Miniaturize()
}

// ToggleMaximize zooms the window when restored and restores it when zoomed.
func (w *Window) ToggleMaximize() {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return
	}
	w.native.Zoom()
}

// Maximized reports whether the window is currently zoomed (maximized).
func (w *Window) Maximized() bool {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return false
	}
	return w.native.IsZoomed()
}

// ControlsOnLeft reports true on macOS, where the traffic-light buttons render
// on the leading (left) edge of the titlebar.
func (w *Window) ControlsOnLeft() bool {
	return true
}

// applyCustomTitlebarChrome installs (custom=true) or removes (custom=false)
// the empty NSToolbar that gives custom-titlebar windows the native 38pt
// unified compact titlebar, vertically centering the traffic-light buttons
// with the custom headerbar. It also toggles the transparent-titlebar
// appearance flags (hidden native title, no separator hairline).
func (w *Window) applyCustomTitlebarChrome(custom bool) {
	if w.native.IsNil() {
		return
	}
	if custom {
		// Content extends under a transparent titlebar: hide the native title
		// text and separator while keeping the traffic-light buttons visible.
		w.native.SetTitlebarAppearsTransparent(true)
		w.native.SetTitleVisibility(nsWindowTitleHidden)
		w.native.SetTitlebarSeparatorStyle(nsTitlebarSeparatorStyleNone)
		// An empty NSToolbar with the unified compact style makes AppKit lay
		// out a 38pt titlebar with the traffic lights vertically centered and
		// contentLayoutRect reporting the matching top inset.
		if w.toolbar.IsNil() {
			tb := appkit.NewToolbar("kite.titlebar")
			if !tb.IsNil() {
				tb.SetShowsBaselineSeparator(false)
				tb.SetVisible(true)
				w.toolbar = tb
			}
		}
		if !w.toolbar.IsNil() {
			w.native.SetToolbar(w.toolbar)
			w.native.SetToolbarStyle(nsWindowToolbarStyleUnifiedCompact)
		}
		return
	}
	w.native.SetToolbar(appkit.Toolbar{})
	w.native.SetToolbarStyle(nsWindowToolbarStyleAutomatic)
	if !w.toolbar.IsNil() {
		w.toolbar.Release()
		w.toolbar = appkit.Toolbar{}
	}
	w.native.SetTitlebarAppearsTransparent(false)
	w.native.SetTitleVisibility(0)
	w.native.SetTitlebarSeparatorStyle(0)
}

// SafeInset returns the content insets covered by native titlebar chrome.
// Native chrome and frameless windows report zero; custom titlebars query
// NSWindow's contentLayoutRect and zoom button frame with standard fallbacks.
func (w *Window) SafeInset() geom.Edges {
	if w.titleBarStyle != platform.TitleBarCustom || w.frameless {
		return geom.Edges{}
	}
	top := customTitlebarTopInset
	left := customTitlebarLeadingInset
	if !w.closed.Load() && !w.native.IsNil() && foundation.IsMainThread() {
		winFrame := w.native.Frame()
		layoutRect := w.native.ContentLayoutRect()
		if winFrame.Size.Height > 0 && layoutRect.Size.Height > 0 {
			if delta := float32(winFrame.Size.Height - layoutRect.Size.Height); delta >= 0 {
				top = delta
			}
		}
		if zoomBtn := w.native.StandardWindowButton(nsWindowButtonZoom); !zoomBtn.IsNil() {
			bf := zoomBtn.Frame()
			if right := float32(bf.Origin.X + bf.Size.Width); right > 0 {
				left = right + customTitlebarLeadingPadding
			}
		}
	}
	return geom.Edges{
		Top:  top,
		Left: left,
	}
}

// HasOverlayControls reports that the traffic lights stay visible when content
// extends under the titlebar. Frameless windows and panels have none.
func (w *Window) HasOverlayControls() bool {
	return !w.frameless
}

// SetTitleBarStyle switches the window between native OS chrome and a custom
// titlebar (content extended under a transparent titlebar) at runtime. It
// returns false for closed, frameless, panel, or off-main-thread windows.
func (w *Window) SetTitleBarStyle(s platform.TitleBarStyle) bool {
	if w.closed.Load() || w.native.IsNil() || w.frameless || w.role == platform.WindowRolePanel || !foundation.IsMainThread() {
		return false
	}
	frame := w.native.Frame()
	mask := w.native.StyleMask()
	if s == platform.TitleBarCustom {
		mask |= appkit.WindowStyleFullSizeContentView
		w.native.SetStyleMask(mask)
	} else {
		mask &^= appkit.WindowStyleFullSizeContentView
		w.native.SetStyleMask(mask)
	}
	w.applyCustomTitlebarChrome(s == platform.TitleBarCustom)
	w.native.SetFrame(frame, true)
	w.native.SetTitle(w.title)
	w.titleBarStyle = s
	w.transparent = w.wantTransparent
	w.syncWindowSurfaceOpacity()
	w.needFrame.Store(true)
	w.resize()
	return true
}

// syncWindowSurfaceOpacity keeps NSWindow opacity/backgroundColor and
// CAMetalLayer.opaque consistent across openWindow, SetBackdrop, and
// SetTitleBarStyle.
func (w *Window) syncWindowSurfaceOpacity() {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return
	}
	wantFullClear := !w.glassView.IsNil() ||
		w.frameless ||
		w.role == platform.WindowRolePanel ||
		(w.transparent && w.titleBarStyle == platform.TitleBarCustom)
	wantNativeTitledTransparent := !wantFullClear && w.transparent && !w.backdropActive
	switch {
	case wantFullClear:
		w.native.SetOpaque(false)
		w.native.SetClearBackground()
	case wantNativeTitledTransparent:
		// macOS skips drawing the system titlebar background when backgroundColor
		// has alpha == 0 (clearColor). Using alpha == 0.001 preserves the native
		// macOS titlebar while keeping the content area visually transparent.
		w.native.SetOpaque(false)
		w.native.SetNearlyClearBackground()
	default:
		w.native.SetOpaque(true)
		w.native.SetDefaultBackground()
	}
	wantLayerTransparent := w.backdropActive || w.transparent || w.role == platform.WindowRolePanel
	w.layer.SetOpaque(!wantLayerTransparent)
	w.native.InvalidateShadow()
}

func (w *Window) input(raw internalevent.RawInput) {
	if w.handler.OnInput != nil {
		w.handler.OnInput(raw)
	}
}

func (w *Window) Wake() {
	if w.closed.Load() {
		return
	}
	if w.appOwner != nil {
		w.needFrame.Store(true)
		w.appOwner.Wake()
		return
	}
	if !w.batch.request() {
		return
	}
	defer foundation.LockThreadWithPool()()
	if !w.wakeEvent.IsNil() {
		w.app.PostEvent(w.wakeEvent, false)
		return
	}
	wakeEvent := appkit.NewApplicationDefinedEvent(foundation.Point{})
	w.app.PostEvent(wakeEvent, false)
}

func (w *Window) Close() {
	w.closed.Store(true)
	if w.appOwner != nil && w.appOwner.running.Load() {
		if foundation.IsMainThread() && !w.native.IsNil() {
			w.native.OrderOut()
		}
		w.appOwner.Wake()
		return
	}
	if !w.running {
		if !w.native.IsNil() {
			w.native.Close()
		}
		w.dispose()
		return
	}
	if !w.native.IsNil() {
		w.native.Close()
	}
}

func (w *Window) dispose() {
	if w.disposed.Swap(true) {
		return
	}
	if w.menuBarCleanup != nil {
		w.menuBarCleanup()
		w.menuBarCleanup = nil
	}
	if !w.view.IsNil() {
		delete(windows, w.view.ID())
	}
	if !w.native.IsNil() {
		appkit.SetNonActivating(w.native, false)
		w.native.SetDelegate(appkit.View{})
		w.native.Release()
	}
	if !w.view.IsNil() {
		w.view.Release()
	}
	if !w.effectView.IsNil() {
		w.effectView.Release()
	}
	if !w.glassView.IsNil() {
		w.glassView.Release()
	}
	if !w.toolbar.IsNil() {
		w.toolbar.Release()
		w.toolbar = appkit.Toolbar{}
	}
	if !w.wakeEvent.IsNil() {
		foundation.Release(w.wakeEvent.ID())
		w.wakeEvent = appkit.Event{}
	}
	w.native = appkit.Window{}
	w.view = appkit.View{}
	w.effectView = appkit.VisualEffectView{}
	w.glassView = appkit.GlassEffectView{}
	w.layer = mtl.Layer{}
}

func (w *Window) Run(h platform.Handler) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if w.closed.Load() || w.running {
		return errors.New("cocoa: window is closed or running")
	}
	if !foundation.IsMainThread() {
		return errors.New("cocoa: Run requires the main thread")
	}
	w.running = true
	w.handler = h
	defer w.dispose()
	func() {
		defer foundation.NewAutoreleasePool().Drain()
		w.app.FinishLaunching()
		if !w.hidden {
			if w.nonActivating {
				w.native.OrderFront()
			} else {
				w.native.MakeKeyAndOrderFront()
				w.app.ActivateIgnoringOtherApps(true)
			}
			if !w.visible.Swap(true) && w.handler.OnVisibilityChange != nil {
				w.handler.OnVisibilityChange(true)
			}
		}
		w.resize()
	}()
	w.Wake()
	for !w.closed.Load() {
		w.iteration()
	}
	return nil
}

func (w *Window) iteration() {
	defer foundation.NewAutoreleasePool().Drain()
	past := foundation.DistantPast()
	until := past
	sleeping := w.batch.beginSleep()
	if sleeping {
		until = foundation.DistantFuture()
	}
	hadEvent := false
	for !w.closed.Load() {
		nativeEvent := w.app.NextEvent(until)
		if sleeping {
			w.batch.endSleep()
			sleeping = false
		}
		if nativeEvent.IsNil() {
			break
		}
		hadEvent = true
		w.app.SendEvent(nativeEvent)
		until = past
	}
	if sleeping {
		w.batch.endSleep()
	}
	appkit.DrainMainQueue()
	if w.closed.Load() {
		return
	}
	if hadEvent {
		w.app.UpdateWindows()
	}
	w.batch.consume()
	if w.handler.OnFrame != nil {
		start := time.Now()
		w.handler.OnFrame()
		if w.batch.pending.Load() {
			time.Sleep(time.Until(start.Add(time.Second / 120)))
		}
	}
}

// clampInitialOpacity normalizes the initial whole-window opacity from
// WindowOptions: values in (0, 1] pass through clamped, while zero (the
// "unset" default) and NaN both mean fully opaque.
func clampInitialOpacity(opacity float32) float32 {
	if opacity <= 0 || math.IsNaN(float64(opacity)) {
		return 1
	}
	if opacity > 1 {
		return 1
	}
	return opacity
}

// noContentLimit is the content size NSWindow treats as unbounded.
const noContentLimit = math.MaxFloat32

// attentionCritical is NSCriticalRequest: the Dock icon bounces until the app
// becomes active.
const attentionCritical = 0

// usable reports whether the native window can be touched from the calling
// thread.
func (w *Window) usable() bool {
	return !w.closed.Load() && !w.native.IsNil() && foundation.IsMainThread()
}

// primaryScreenHeight returns the height AppKit measures its bottom-left
// screen coordinates against.
func primaryScreenHeight() (float64, bool) {
	screens := appkit.Screens()
	if len(screens) == 0 {
		return 0, false
	}
	return screens[0].Frame().Size.Height, true
}

// SetContentSize resizes the content area.
func (w *Window) SetContentSize(width, height float32) {
	if !w.usable() {
		return
	}
	w.SetSize(width, height)
}

// SetSizeLimits bounds the content size the user can resize to.
func (w *Window) SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32) {
	if !w.usable() {
		return
	}
	w.native.SetContentMinSize(foundation.Size{
		Width:  float64(minWidth),
		Height: float64(minHeight),
	})
	maxW, maxH := float64(maxWidth), float64(maxHeight)
	if maxW <= 0 {
		maxW = noContentLimit
	}
	if maxH <= 0 {
		maxH = noContentLimit
	}
	w.native.SetContentMaxSize(foundation.Size{Width: maxW, Height: maxH})
}

// SetResizable adds or removes the resizable style bit.
func (w *Window) SetResizable(resizable bool) {
	if !w.usable() {
		return
	}
	mask := w.native.StyleMask()
	if resizable {
		mask |= appkit.WindowStyleResizable
	} else {
		mask &^= appkit.WindowStyleResizable
	}
	w.native.SetStyleMask(mask)
}

// Position returns the top-left corner of the window frame in logical screen
// points measured from the top-left of the primary screen.
func (w *Window) Position() (geom.Point, bool) {
	if !w.usable() {
		return geom.Point{}, false
	}
	primaryH, ok := primaryScreenHeight()
	if !ok {
		return geom.Point{}, false
	}
	return appkit.AppKitScreenRectToTopLeft(w.native.Frame(), primaryH).Origin, true
}

// SetPosition moves the top-left corner of the window frame.
func (w *Window) SetPosition(x, y float32) {
	if !w.usable() {
		return
	}
	primaryH, ok := primaryScreenHeight()
	if !ok {
		return
	}
	cx, cy := topLeftToAppKitScreenPoint(geom.Point{X: x, Y: y}, primaryH)
	w.native.SetFrameTopLeftPoint(foundation.Point{X: cx, Y: cy})
	w.positioned.Store(true)
}

// currentScreen returns the screen the window is on, or the main screen.
func (w *Window) currentScreen() appkit.Screen {
	if screen := w.native.Screen(); !screen.IsNil() {
		return screen
	}
	return appkit.MainScreen()
}

// Center puts the window in the middle of the work area of its screen.
func (w *Window) Center() {
	if !w.usable() {
		return
	}
	primaryH, ok := primaryScreenHeight()
	screen := w.currentScreen()
	if !ok || screen.IsNil() {
		return
	}
	visible := appkit.AppKitScreenRectToTopLeft(screen.VisibleFrame(), primaryH)
	frame := w.native.Frame()
	w.SetPosition(
		visible.Origin.X+(visible.Size.Width-float32(frame.Size.Width))/2,
		visible.Origin.Y+(visible.Size.Height-float32(frame.Size.Height))/2,
	)
}

// Display describes the screen the window is on.
func (w *Window) Display() (platform.DisplayInfo, bool) {
	if !w.usable() {
		return platform.DisplayInfo{}, false
	}
	primaryH, ok := primaryScreenHeight()
	screen := w.currentScreen()
	if !ok || screen.IsNil() {
		return platform.DisplayInfo{}, false
	}
	return platform.DisplayInfo{
		Bounds:   appkit.AppKitScreenRectToTopLeft(screen.Frame(), primaryH),
		WorkArea: appkit.AppKitScreenRectToTopLeft(screen.VisibleFrame(), primaryH),
		Scale:    float32(w.native.BackingScaleFactor()),
	}, true
}

// SetAlwaysOnTop switches between the floating and the normal window level.
// Panels always float.
func (w *Window) SetAlwaysOnTop(onTop bool) {
	if !w.usable() || w.role == platform.WindowRolePanel {
		return
	}
	level := appkit.WindowLevelNormal
	if onTop {
		level = appkit.WindowLevelFloating
	}
	w.native.SetLevel(level)
}

// SetFullscreen enters or leaves native fullscreen. AppKit animates the
// transition and reports the final size through the window's resize events.
func (w *Window) SetFullscreen(fullscreen bool) {
	if !w.usable() || w.role == platform.WindowRolePanel || w.Fullscreen() == fullscreen {
		return
	}
	w.native.SetCollectionBehavior(appkit.WindowCollectionBehaviorFullScreenPrimary)
	w.native.ToggleFullScreen()
}

// Fullscreen reports whether the window is fullscreen.
func (w *Window) Fullscreen() bool {
	if !w.usable() {
		return false
	}
	return w.native.StyleMask()&appkit.WindowStyleFullScreen != 0
}

// Maximize zooms the window unless it is already zoomed.
func (w *Window) Maximize() {
	if !w.usable() || w.native.IsZoomed() {
		return
	}
	w.native.Zoom()
}

// Restore brings the window back from the Dock, or un-zooms it.
func (w *Window) Restore() {
	if !w.usable() {
		return
	}
	switch {
	case w.native.IsMiniaturized():
		w.native.Deminiaturize()
	case w.native.IsZoomed():
		w.native.Zoom()
	}
}

// Minimized reports whether the window is in the Dock.
func (w *Window) Minimized() bool {
	return w.usable() && w.native.IsMiniaturized()
}

// Focus makes the window key and activates the app.
func (w *Window) Focus() {
	if !w.usable() {
		return
	}
	w.native.MakeKeyAndOrderFront()
	w.app.ActivateIgnoringOtherApps(true)
}

// RequestAttention bounces the Dock icon until the app becomes active.
func (w *Window) RequestAttention() {
	if !w.usable() {
		return
	}
	w.app.RequestUserAttention(attentionCritical)
}
