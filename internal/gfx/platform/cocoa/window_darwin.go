//go:build darwin

package cocoa

import (
	"errors"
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
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

const panelAnchorGap float32 = 4

type Window struct {
	app            appkit.Application
	native         appkit.Window
	view           appkit.View
	effectView     appkit.VisualEffectView
	glassView      appkit.GlassEffectView
	layer          mtl.Layer
	wakeEvent      appkit.Event
	handler        contract.Handler
	cursor         style.CursorShape
	batch          wakeBatch
	closed         atomic.Bool
	disposed       atomic.Bool
	running        bool
	cursorSet      bool
	title          string
	role           contract.WindowRole
	frameless      bool
	hideOnBlur     bool
	nonActivating  bool
	hidden         bool
	backdrop       theme.Backdrop
	backdropActive bool
	pref           theme.Preference
	lastTheme      theme.Theme
	lastThemeSet   bool
	pinned         atomic.Bool
	positioned     atomic.Bool
	visible        atomic.Bool
	focused        atomic.Bool
	needFrame      atomic.Bool
	appOwner       *App
	menuBarCleanup func()
	imeRect        geom.Rect
	imeActive      bool
	imeRectSet     bool
	markedLen      uint64
	markedSelected appkit.Range
	inKeyDown      bool
	imeHandledKey  bool
	keyDownMod     key.Mod
	keyDownRepeat  bool
}

var (
	_ contract.Window                   = (*Window)(nil)
	_ contract.IMETarget                = (*Window)(nil)
	_ contract.MenuBarTarget            = (*Window)(nil)
	_ contract.ContextMenuTarget        = (*Window)(nil)
	_ contract.PanelTarget              = (*Window)(nil)
	_ contract.ScreenCoordsTarget       = (*Window)(nil)
	_ contract.ThemeTarget              = (*Window)(nil)
	_ contract.BackdropTarget           = (*Window)(nil)
	_ contract.TransparentSurfaceTarget = (*Window)(nil)
)

func OpenWindow(opts contract.WindowOptions) (contract.Window, error) {
	return openWindow(opts, nil)
}

func openWindow(opts contract.WindowOptions, appOwner *App) (*Window, error) {
	if err := initialize(); err != nil {
		return nil, err
	}

	defer foundation.LockThreadWithPool()()
	if !foundation.IsMainThread() {
		return nil, errors.New("cocoa: OpenWindow requires the main thread")
	}

	defaults := contract.DefaultWindowOptions()
	if opts == (contract.WindowOptions{}) {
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
		app:           appkit.SharedApplication(),
		title:         opts.Title,
		role:          opts.Role,
		hideOnBlur:    opts.HideOnBlur,
		nonActivating: opts.NonActivating,
		hidden:        opts.Hidden,
		appOwner:      appOwner,
	}
	if appOwner == nil {
		if opts.Role == contract.WindowRolePanel {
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

	frameless := opts.Frameless || opts.Role == contract.WindowRolePanel
	w.frameless = frameless
	mask := appkit.WindowStyleBorderless
	if !frameless {
		mask = appkit.WindowStyleTitled | appkit.WindowStyleClosable | appkit.WindowStyleMiniaturizable
	}
	if opts.Resizable {
		mask |= appkit.WindowStyleResizable
	}

	w.native = appkit.NewWindow(frame, mask, appkit.BackingStoreBuffered)
	if w.native.IsNil() {
		return nil, errors.New("cocoa: cannot create NSWindow")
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
	w.view.SetWantsLayer(true)
	w.layer.SetContentsGravityTopLeft()
	w.view.SetLayer(w.layer)
	panelRadius := float64(10)
	if material, ok := backdropMaterial(opts.Backdrop); ok {
		if opts.Role == contract.WindowRolePanel && appkit.GlassEffectAvailable() {
			gv := appkit.NewGlassEffectView(frame)
			if !gv.IsNil() {
				panelRadius = 13
				gv.SetStyle(glassStyleForBackdrop(opts.Backdrop))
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
		} else {
			ev := appkit.NewVisualEffectView(frame)
			if !ev.IsNil() {
				ev.SetMaterial(material)
				ev.SetBlendingMode(appkit.VisualEffectBlendingModeBehindWindow)
				ev.SetState(w.visualEffectState())
				ev.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
				if opts.Role == contract.WindowRolePanel {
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

	if opts.Role == contract.WindowRolePanel {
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

	if opts.Role != contract.WindowRolePanel {
		w.native.Center()
	}
	w.resize()

	if opts.MenuBar != nil {
		w.SetMenuBar(*opts.MenuBar)
	} else if appOwner == nil && opts.Role != contract.WindowRolePanel {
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

var _ contract.MenuStylePreference = (*Window)(nil)

// HasNativeMenuBar reports true on macOS, where the global NSMenu bar is always available.
func (w *Window) HasNativeMenuBar() bool {
	return true
}

// PreferNativeMenus reports true on macOS, where the global NSMenu menu bar
// and native context menus are the platform-idiomatic default.
func (w *Window) PreferNativeMenus() bool {
	return true
}

func (w *Window) SetMenuBar(m menu.Menu) {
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
		appName = contract.DefaultWindowOptions().Title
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
	if w.role == contract.WindowRolePanel && !w.positioned.Load() {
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
	if w.role == contract.WindowRolePanel {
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
	if w.role == contract.WindowRolePanel {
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

	var reducedMotion, highContrast bool
	if ws, err := appkit.SharedWorkspace(); err == nil && !ws.IsNil() {
		reducedMotion = ws.AccessibilityDisplayShouldReduceMotion()
		highContrast = ws.AccessibilityDisplayShouldIncreaseContrast()
	}

	return theme.Theme{
		SystemScheme:  sysScheme,
		Preference:    w.pref,
		Accent:        appkit.ControlAccentColor(),
		ReducedMotion: reducedMotion,
		HighContrast:  highContrast,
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

func glassStyleForBackdrop(b theme.Backdrop) int {
	if b == theme.BackdropWindow || b == theme.BackdropSidebar {
		return appkit.GlassEffectStyleClear
	}
	return appkit.GlassEffectStyleRegular
}

func (w *Window) SetBackdrop(b theme.Backdrop) bool {
	if w.closed.Load() || w.native.IsNil() || !foundation.IsMainThread() {
		return w.backdropActive
	}
	material, ok := backdropMaterial(b)
	if !ok {
		if !w.glassView.IsNil() {
			w.glassView.SetContentView(appkit.View{})
			w.native.SetContentView(w.view)
			w.native.MakeFirstResponder(w.view)
			w.glassView.Release()
			w.glassView = appkit.GlassEffectView{}
			if w.role == contract.WindowRolePanel {
				w.layer.SetCornerRadius(10)
				w.native.InvalidateShadow()
			}
		}
		if !w.effectView.IsNil() {
			w.native.SetContentView(w.view)
			w.native.MakeFirstResponder(w.view)
			w.effectView.Release()
			w.effectView = appkit.VisualEffectView{}
			if w.role == contract.WindowRolePanel {
				w.native.InvalidateShadow()
			} else {
				if w.frameless {
					w.native.SetOpaque(true)
				}
				w.layer.SetOpaque(true)
			}
		}
		w.backdrop = theme.BackdropNone
		w.backdropActive = false
		return false
	}

	if !w.glassView.IsNil() {
		w.glassView.SetStyle(glassStyleForBackdrop(b))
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
	if w.role == contract.WindowRolePanel && appkit.GlassEffectAvailable() {
		gv := appkit.NewGlassEffectView(frame)
		if gv.IsNil() {
			return w.backdropActive
		}
		gv.SetStyle(glassStyleForBackdrop(b))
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
	if w.role == contract.WindowRolePanel {
		ev.SetCornerRadius(10)
	}
	w.view.SetAutoresizingMask(appkit.ViewWidthSizable | appkit.ViewHeightSizable)
	w.native.SetContentView(ev.View())
	w.view.SetFrame(foundation.Rect{Size: frame.Size})
	ev.AddSubview(w.view)
	w.native.MakeFirstResponder(w.view)
	if w.frameless {
		w.native.SetOpaque(false)
		w.native.SetClearBackground()
	}
	w.layer.SetOpaque(false)
	w.effectView = ev
	w.backdrop = b
	w.backdropActive = true
	if w.role == contract.WindowRolePanel {
		w.native.InvalidateShadow()
	}
	return true
}

func (w *Window) TransparentSurface() bool {
	return w.backdropActive || w.role == contract.WindowRolePanel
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

func (w *Window) Run(h contract.Handler) error {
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
