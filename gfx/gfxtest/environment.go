package gfxtest

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/testutil"
)

// WindowConfig describes a manually stepped document. The zero value is a valid 800×600
// headless engine with embedded fonts, a memory clipboard and the default theme.
type WindowConfig struct {
	// Width and Height are the viewport size in logical pixels. Zero means
	// 800 and 600.
	Width, Height float32
	// ScaleFactor is the number of device pixels per logical pixel. Zero or
	// a negative value means 1.
	ScaleFactor float32
	// Start freezes frame time until Driver.Advance. Zero uses real time.
	Start time.Time
	// App supplies the shared font registry and the StrictClipboard policy.
	App gfx.AppConfig
	// Caps selects the simulated window capabilities.
	Caps backend.Caps
	// Clipboard overrides the default in-memory clipboard provider.
	Clipboard gfx.ClipboardProvider
	// NoClipboard simulates an unavailable provider when Clipboard is nil.
	NoClipboard bool
	// ColorScheme is the operating system's preferred scheme.
	ColorScheme gfx.ColorScheme
	// Theme is the initial theme snapshot.
	Theme gfx.Theme
	// ColorSchemePreference is the app-level scheme override.
	ColorSchemePreference gfx.Preference
	// Backdrop is the initial semantic backdrop; BackdropActive reports
	// whether a native translucent backdrop is active.
	Backdrop       gfx.Backdrop
	BackdropActive bool
	// AppMenu is the initial application menu.
	AppMenu menu.Menu
	// Tray supplies the backend for the stepped application's TrayHandle.
	Tray tray.Tray
	// Hidden starts the engine hidden (not visible).
	Hidden bool
	// Frames receives display lists including texture definitions. Nil discards them.
	Frames Frames
	// Traits sets the simulated desktop conventions.
	Traits backend.Traits
}

// Config selects the headless window and tray for a test.
type Config struct {
	// Headless supplies the viewport, fonts, theme, menu and platform services.
	// The harness records frames unless the caller provides a frame sink.
	Headless WindowConfig
	// NoTray disables the default memory tray when no tray is supplied.
	NoTray bool
}

// FrameSnapshot holds the viewport and draw data captured for a frame.
type FrameSnapshot = gputest.FrameSnapshot

// SceneSnapshot describes one recorded scene.
type SceneSnapshot struct {
	// FrameSnapshot contains the recorded frame data.
	FrameSnapshot
	// CommandCount is the number of draw commands in the frame.
	CommandCount int
}

// CanvasColor returns the canvas the engine paints under the document: the
// background of the frame's first rectangle when it spans the viewport, and
// transparent when the frame starts with anything else, as on a see-through
// window.
func (s SceneSnapshot) CanvasColor() backend.Color {
	if len(s.Commands) == 0 || s.Commands[0].Kind != DrawRect {
		return backend.Color{}
	}
	r := s.RectFor(s.Commands[0])
	if r.Bounds.Origin != (geom.Point{}) || r.Bounds.Size != s.Viewport {
		return backend.Color{}
	}
	return r.Background
}

// DocumentRects excludes the initial viewport canvas from a recorded frame.
func (s SceneSnapshot) DocumentRects() []backend.Rect {
	if s.CanvasColor().A > 0 {
		return s.Rects[1:]
	}
	return s.Rects
}

// Paint describes an element fill before layer compositing.
type Paint struct {
	// Background is transparent when the element emitted no fill.
	Background backend.Color
}

// Brightness returns the mean RGB component of the background.
func (p Paint) Brightness() float32 { c := p.Background; return (c.R + c.G + c.B) / 3 }

// PaintOf reads an element’s last painted background on the test goroutine.
func (e *Environment) PaintOf(el dom.Element) Paint {
	e.t.Helper()
	if el == nil {
		e.t.Fatal("PaintOf: missing element")
		return Paint{}
	}

	return Paint{Background: runtime.Background(e.eng, el)}
}

// Canvas returns the recorded viewport fill on the test goroutine.
func (e *Environment) Canvas() Paint { return Paint{Background: e.LastScene().CanvasColor()} }

// Environment drives a GFX runtime with an in-memory recording driver.
type Environment struct {
	domtest.Queries
	// Window is the headless window under test.
	Window *Window
	// App manages the stepped application's tray registrations.
	App *SteppedApp
	// Driver provides simulated OS and display controls to the test goroutine.
	Driver headless.Driver
	eng    *runtime.Window
	// recorder captures frames and texture definitions from Window.
	recorder *Recorder
	// t receives parser and engine errors.
	t          testing.TB
	user       domtest.User
	projection menuProjection
	// winCtrl simulates native window-control state (maximize, minimize).
	winCtrl *simulatedWindowControls
	// opacity simulates a native whole-window opacity target.
	opacity *simulatedOpacityDriver
}

type simulatedWindowControls struct {
	mu              sync.Mutex
	maximized       bool
	minimized       bool
	controlsOnLeft  bool
	safeInset       geom.Edges
	titleBar        gfx.TitleBarConfig
	regions         []backend.ControlRegion
	dragCount       int
	lastResizeEdge  gfx.ResizeEdge
	closeRequested  bool
	windowMenuCalls []geom.Point
}

// syncState mirrors the simulated state into the engine's cached
// WindowControlsDriver snapshot and reports a window state change so
// ui.UseWindowState consumers re-render.
func (s *simulatedWindowControls) syncState(eng *runtime.Window) {
	s.mu.Lock()
	state := runtime.WindowControlsState{
		Maximized:        s.maximized,
		ControlsOnLeft:   s.controlsOnLeft,
		SafeInset:        s.safeInset,
		TitleBarArea:     s.titleBar.Area,
		TitleBarControls: s.titleBar.Controls,
	}
	s.mu.Unlock()
	runtime.ConfigureWindowControls(eng, func(h *runtime.WindowControlsDriver) {
		h.Maximized = state.Maximized
		h.ControlsOnLeft = state.ControlsOnLeft
		h.SafeInset = state.SafeInset
	})
	runtime.SetTitleBarResolution(eng, state.TitleBarArea, state.TitleBarControls)
	runtime.NotifyStateChange(eng)
}

type simulatedBackdropDriver struct{ eng *runtime.Window }

func (h simulatedBackdropDriver) SetBackdrop(b gfx.Backdrop) {
	h.eng.SetBackdropActive(b != gfx.BackdropOpaque)
}

// simulatedOpacityDriver simulates a native whole-window fade target
// (NSWindow.setAlphaValue:, WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY,
// canvas.style.opacity) for headless opacity tests. It speaks transparency,
// like [backend.OpacityTarget].
type simulatedOpacityDriver struct {
	mu           sync.Mutex
	transparency float32
	supported    bool
	calls        []float32
}

func (s *simulatedOpacityDriver) setTransparency(transparency float32, applied func(native bool)) {
	s.mu.Lock()
	s.calls = append(s.calls, transparency)
	native := s.supported
	if native {
		s.transparency = transparency
	}
	s.mu.Unlock()
	applied(native)
}

func (s *simulatedOpacityDriver) current() float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transparency
}

// New creates a viewport in logical pixels and registers Close with t.Cleanup.
func New(t testing.TB, config Config) *Environment {
	t.Helper()
	cfg := config.Headless
	cfg.AppMenu = cfg.AppMenu.Clone()
	recorder := new(Recorder)
	if cfg.Frames == nil {
		cfg.Frames = recorder
	}
	if cfg.Tray == nil && !config.NoTray {
		cfg.Tray = tray.NewMemoryTray()
	}
	win := NewWindow(t, cfg)
	eng, _ := runtime.FromDocument(win.Document())
	runtime.TrackBackgrounds(eng)
	runtime.ConfigureBackdropDriver(eng, simulatedBackdropDriver{eng: eng})
	gfx.AttachContextMenuFallback(win)
	e := &Environment{
		App:    &win.application,
		Window: win, Driver: win.Driver,
		eng:      eng,
		recorder: recorder,
		t:        t,
		winCtrl:  new(simulatedWindowControls),
		opacity:  new(simulatedOpacityDriver),
	}
	e.Queries = domtest.ForDocument(win.Document(), e.Flush)
	runtime.ConfigureOpacityDriver(eng, &runtime.OpacityDriver{
		OnSetTransparency: e.opacity.setTransparency,
	})
	sim := e.winCtrl
	runtime.ConfigureWindowControls(eng, func(h *runtime.WindowControlsDriver) {
		h.OnStartDrag = func() {
			sim.mu.Lock()
			sim.dragCount++
			sim.mu.Unlock()
		}
		h.OnStartResize = func(edge uint8) {
			sim.mu.Lock()
			sim.lastResizeEdge = gfx.ResizeEdge(edge)
			sim.mu.Unlock()
		}
		h.OnMinimize = func() {
			sim.mu.Lock()
			sim.minimized = true
			sim.mu.Unlock()
			runtime.NotifyStateChange(eng)
		}
		h.OnToggleMaximize = func() {
			sim.mu.Lock()
			sim.maximized = !sim.maximized
			sim.mu.Unlock()
			sim.syncState(eng)
		}
		h.OnClose = func() {
			sim.mu.Lock()
			sim.closeRequested = true
			sim.mu.Unlock()
		}
		h.OnShowWindowMenu = func(x, y float32) {
			sim.mu.Lock()
			sim.windowMenuCalls = append(sim.windowMenuCalls, geom.Point{X: x, Y: y})
			sim.mu.Unlock()
		}
		h.OnMaximized = func() bool {
			sim.mu.Lock()
			defer sim.mu.Unlock()
			return sim.maximized
		}
		h.OnSafeInset = func() geom.Edges {
			sim.mu.Lock()
			defer sim.mu.Unlock()
			return sim.safeInset
		}
		h.OnSetTitleBarStyle = func(style uint8, _ func()) {
			sim.mu.Lock()
			sim.titleBar.Area = gfx.TitleBarAreaNative
			if style == uint8(backend.TitleBarCustom) {
				sim.titleBar.Area = gfx.TitleBarAreaOverlay
			}
			sim.mu.Unlock()
			sim.syncState(eng)
		}
		h.OnSetControlRegions = func(regions []backend.ControlRegion) {
			sim.mu.Lock()
			sim.regions = append([]backend.ControlRegion(nil), regions...)
			sim.mu.Unlock()
		}
	})
	t.Cleanup(e.Close)
	return e
}

// NewTrayPanel creates a tray-panel test environment that starts hidden and
// toggles panel visibility on a left click of the configured tray.
func NewTrayPanel(t testing.TB, cfg Config) *Environment {
	cfg.Headless.Hidden = true
	e := New(t, cfg)
	if h := e.App.TrayHandle; h != nil {
		h.OnClick(func(ev tray.ClickEvent) {
			if ev.Button == mouse.ButtonLeft {
				e.eng.SetVisible(!e.eng.Visible())
			}
		})
	}
	return e
}

// Close releases the engine's resources.
func (e *Environment) Close() {
	e.Window.Close()
}

// Flush processes pending frame work and fails the test on engine errors.
func (e *Environment) Flush() {
	e.t.Helper()
	e.Window.Flush()
	if err := e.eng.Err(); err != nil {
		e.t.Fatal(err)
	}
}

// Resize changes the logical viewport dimensions and scale factor, then flushes.
func (e *Environment) Resize(w, h, s float32) {
	e.eng.Resize(w, h, s)
	e.Flush()
}

// Click presses and releases the left mouse button at (x, y), then flushes.
func (e *Environment) Click(x, y float32) {
	e.eng.SendMouse(x, y, mouse.ButtonLeft, mouse.ActionDown)
	e.eng.SendMouse(x, y, mouse.ButtonLeft, mouse.ActionUp)
	e.Flush()
}

// DoubleClick clicks twice at (x, y), flushing after each click.
func (e *Environment) DoubleClick(x, y float32) {
	e.Click(x, y)
	e.Click(x, y)
}

// MoveTo moves the pointer to (x, y) without pressing a button, then flushes.
func (e *Environment) MoveTo(x, y float32) {
	e.eng.SendMouse(x, y, mouse.ButtonNone, mouse.ActionMove)
	e.Flush()
}

// DragAndDrop drags the left mouse button from (x, y) to (x2, y2), releases it, and flushes.
func (e *Environment) DragAndDrop(x, y, x2, y2 float32) {
	e.eng.SendMouse(x, y, mouse.ButtonLeft, mouse.ActionDown)
	e.eng.SendMouse(x2, y2, mouse.ButtonLeft, mouse.ActionMove)
	e.eng.SendMouse(x2, y2, mouse.ButtonLeft, mouse.ActionUp)
	e.Flush()
}

// Wheel sends wheel deltas (dx, dy) at (x, y) and flushes the engine.
func (e *Environment) Wheel(x, y, dx, dy float32) {
	e.eng.SendWheel(x, y, dx, dy)
	e.Flush()
}

// Play types literal strings or sends bracketed chords such as "<Cmd+a>".
// It flushes after each action and fails the test on an unknown modifier or key.
func (e *Environment) Play(actions ...string) {
	e.t.Helper()
	for _, action := range actions {
		if err := testutil.PlayGfx(action, e.eng.SendKey); err != nil {
			e.t.Fatal(err)
		}
		e.Flush()
	}
}

// Screen searches the window document and its overlays.
func (e *Environment) Screen() domtest.Screen { return e.Queries.Bind(e.t) }

// FrameCount includes frames kept or submitted before the frame callback runs.
func (e *Environment) FrameCount() int {
	return int(runtime.PresentCount(e.eng))
}

// AtlasUploadCount returns the number of distinct recorded texture definitions.
func (e *Environment) AtlasUploadCount() int {
	return len(e.recorder.Definitions())
}

// Definitions returns the read-only textures recorded across frames.
func (e *Environment) Definitions() map[backend.TextureID]backend.TextureData {
	return e.recorder.Definitions()
}

// LastScene returns the most recent frame or a zero snapshot if none was recorded.
func (e *Environment) LastScene() SceneSnapshot {
	return e.recorder.LastScene()
}

// LastDisplayList returns an independent copy of the most recent frame as a
// display list, and whether one was recorded.
func (e *Environment) LastDisplayList() (*backend.DisplayList, bool) {
	return e.recorder.LastList()
}

// Tray returns the configured [tray.MemoryTray], or nil for a different backend or no tray.
func (e *Environment) Tray() *tray.MemoryTray {
	if e.App.TrayHandle == nil {
		return nil
	}

	mt, _ := e.App.TrayHandle.Tray().(*tray.MemoryTray)

	return mt
}

// RegisteredAppMenu returns the registered model independently of presentation.
func (e *Environment) RegisteredAppMenu() menu.Menu {
	return e.eng.AppMenu()
}

// SetAppMenuHosted simulates the resolved application menu presentation of
// the headless test engine: true means an OS menu bar shows the menu
// ([gfx.PresentNative]), false means Kite's ui.AppMenu slot does
// ([gfx.PresentManaged]). It flushes so mounted slots re-render.
func (e *Environment) SetAppMenuHosted(hosted bool) {
	e.t.Helper()
	caps := e.eng.Caps() &^ backend.CapAppMenu
	if hosted {
		caps |= backend.CapAppMenu
	}
	e.eng.SetCaps(caps)
	win := gfx.WindowOf(e.Window.Document())
	win.SetAppMenuForm(win.Config().AppMenu)
	e.Flush()
}

// AppMenuHosted reports whether the simulated OS menu bar shows the
// application menu.
func (e *Environment) AppMenuHosted() bool {
	return runtime.AppMenuHosted(e.eng)
}

// SetAutoHeight marks whether the headless test engine behaves like an
// auto-height panel during layout and ui.CreateRoot.
func (e *Environment) SetAutoHeight(v bool) {
	runtime.SetAutoHeight(e.eng, v)
}

// MeasureContentHeight measures the laid-out content height of the mounted root
// at width in logical pixels.
func (e *Environment) MeasureContentHeight(width float32) float32 {
	return runtime.MeasureContentHeight(e.eng, width)
}

// ClickTray simulates a tray click on the bound [tray.MemoryTray] and flushes.
func (e *Environment) ClickTray(ev tray.ClickEvent) {
	e.t.Helper()
	if mt := e.Tray(); mt != nil {
		mt.Click(ev)
	}
	e.Flush()
}

// SetVisible updates the engine's visibility and flushes.
func (e *Environment) SetVisible(v bool) {
	e.t.Helper()
	e.eng.SetVisible(v)
	e.Flush()
}

// Visible reports whether the engine is currently visible.
func (e *Environment) Visible() bool {
	return e.eng.Visible()
}

// ShowContextMenu opens m at (x, y) and flushes.
func (e *Environment) ShowContextMenu(m menu.Menu, x, y float32) {
	e.t.Helper()
	e.eng.ShowContextMenu(m, x, y)
	e.Flush()
}

// Theme returns the engine's current resolved [gfx.Theme].
func (e *Environment) Theme() gfx.Theme {
	return e.eng.Theme()
}

// SetTheme replaces the simulated OS/app theme snapshot on the headless test
// engine and flushes so components using ui.UseTheme, ui.UseColorScheme,
// or `@media` color-scheme rules update immediately.
func (e *Environment) SetTheme(t gfx.Theme) {
	e.t.Helper()
	e.eng.SetTheme(t)
	e.Flush()
}

// SetColorSchemePreference updates the app-level color-scheme override on the
// headless test engine and flushes.
func (e *Environment) SetColorSchemePreference(p gfx.Preference) {
	e.t.Helper()
	e.eng.SetColorSchemePreference(p)
	e.Flush()
}

// Backdrop returns the headless engine's configured [gfx.Backdrop] preference.
func (e *Environment) Backdrop() gfx.Backdrop {
	return e.eng.Backdrop()
}

// EffectiveBackdrop returns the headless engine's active [gfx.Backdrop], or
// [gfx.BackdropOpaque] when inactive.
func (e *Environment) EffectiveBackdrop() gfx.Backdrop {
	return e.eng.EffectiveBackdrop()
}

// SetBackdrop updates the simulated backdrop material on the headless test
// engine and flushes so components using ui.UseWindowState or
// style.Q().Backdrop() re-render. It reports whether the simulated native
// backdrop is active afterwards.
func (e *Environment) SetBackdrop(b gfx.Backdrop) bool {
	e.t.Helper()
	e.eng.SetBackdrop(b)
	e.Flush()
	return e.eng.BackdropActive()
}

// BackdropActive reports whether the simulated native backdrop is active.
func (e *Environment) BackdropActive() bool {
	return e.eng.BackdropActive()
}

// Opacity returns the headless engine's current whole-window opacity in [0, 1].
func (e *Environment) Opacity() float32 {
	return runtime.Opacity(e.eng)
}

// SetOpacity updates the headless engine's whole-window opacity (clamped to
// [0, 1]) and flushes so components using ui.UseWindowState re-render.
// When [SetNativeOpacitySupported] enabled native opacity simulation, the OS
// applies it natively; otherwise the engine falls back to fading the content
// through a root layer.
func (e *Environment) SetOpacity(opacity float32) {
	e.t.Helper()
	runtime.SetOpacity(e.eng, opacity)
	e.Flush()
}

// ClientOpacityActive reports whether the engine is fading the whole window
// client-side (through a root layer) because the native opacity target
// declined to handle it.
func (e *Environment) ClientOpacityActive() bool {
	return runtime.ClientOpacityActive(e.eng)
}

// SetNativeOpacitySupported toggles whether the simulated native window
// accepts the whole-window fade natively. When false, [SetOpacity] exercises
// the engine's client-side root-layer fallback path.
func (e *Environment) SetNativeOpacitySupported(supported bool) {
	e.opacity.mu.Lock()
	e.opacity.supported = supported
	e.opacity.mu.Unlock()
}

// NativeTransparency returns the transparency last applied by the simulated
// native window, 1 - opacity (only updated when [SetNativeOpacitySupported] is
// enabled).
func (e *Environment) NativeTransparency() float32 {
	return e.opacity.current()
}

// ReducedTransparency reports the headless engine's current
// OS-reported reduce-transparency accessibility flag.
func (e *Environment) ReducedTransparency() bool {
	return e.eng.Theme().ReducedTransparency
}

// SetReducedTransparency updates the simulated OS reduce-transparency
// accessibility flag on the headless engine and flushes so components using
// ui.UseTheme or style.Q().ReducedTransparency() re-render.
func (e *Environment) SetReducedTransparency(v bool) {
	e.t.Helper()
	t := e.eng.Theme()
	t.ReducedTransparency = v
	e.eng.SetTheme(t)
	e.Flush()
}

// SetBackdropActive updates the simulated native backdrop activation state and
// flushes so components using ui.UseWindowState re-render.
func (e *Environment) SetBackdropActive(active bool) {
	e.t.Helper()
	e.eng.SetBackdropActive(active)
	e.Flush()
}

// Maximized reports the simulated window's maximize state.
func (e *Environment) Maximized() bool {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.maximized
}

// SetMaximized updates the simulated window's maximize state, notifying
// ui.UseWindowState consumers, and flushes.
func (e *Environment) SetMaximized(v bool) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.maximized = v
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.eng)
	e.Flush()
}

// Minimized reports whether the simulated window has been minimized.
func (e *Environment) Minimized() bool {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.minimized
}

// SetMinimized updates the simulated window's minimized state and flushes.
func (e *Environment) SetMinimized(v bool) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.minimized = v
	e.winCtrl.mu.Unlock()
	e.Flush()
}

// ControlsOnLeft reports whether the simulated OS caption buttons render on
// the leading (left) edge.
func (e *Environment) ControlsOnLeft() bool {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.controlsOnLeft
}

// SetControlsOnLeft updates the simulated caption-button placement, notifying
// ui.UseWindowState consumers, and flushes.
func (e *Environment) SetControlsOnLeft(v bool) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.controlsOnLeft = v
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.eng)
	e.Flush()
}

// SafeInset returns the simulated content-area insets covered by native
// titlebar chrome.
func (e *Environment) SafeInset() geom.Edges {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.safeInset
}

// SetSafeInset updates the simulated titlebar safe insets, notifying
// ui.UseWindowState consumers, and flushes.
func (e *Environment) SetSafeInset(insets geom.Edges) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.safeInset = insets
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.eng)
	e.Flush()
}

// TitleBar returns the simulated window's resolved titlebar.
func (e *Environment) TitleBar() gfx.TitleBarConfig {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.titleBar
}

// SetTitleBar sets the simulated window's resolved titlebar, as a backend
// would report it after resolution, notifying ui.UseWindowState consumers
// and mounted titlebar slots, and flushes. Controls left at [gfx.PresentAuto]
// stand for the controls Kite draws.
func (e *Environment) SetTitleBar(cfg gfx.TitleBarConfig) {
	e.t.Helper()
	if cfg.Controls == gfx.PresentAuto {
		cfg.Controls = gfx.PresentManaged
	}
	e.winCtrl.mu.Lock()
	e.winCtrl.titleBar = cfg
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.eng)
	e.Flush()
}

// ControlRegions returns the window control rectangles the titlebar last
// published for OS hit testing.
func (e *Environment) ControlRegions() []backend.ControlRegion {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return append([]backend.ControlRegion(nil), e.winCtrl.regions...)
}

// SetActive sets whether the simulated window has focus, as the backend
// reports it, and flushes so titlebars dim or restore.
func (e *Environment) SetActive(active bool) {
	e.t.Helper()
	runtime.SetWindowFocused(e.eng, active)
	ev := event.New(event.EventStateChange, event.Init{})
	runtime.DeliverToHost(e.eng, ev)
	e.Flush()
}

// DragCount returns how many window drags the simulated window received.
func (e *Environment) DragCount() int {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.dragCount
}

// LastResizeEdge returns the most recent resize edge requested on the
// simulated window.
func (e *Environment) LastResizeEdge() gfx.ResizeEdge {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.lastResizeEdge
}

// CloseRequested reports whether the simulated window's close action fired.
func (e *Environment) CloseRequested() bool {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.closeRequested
}

// WindowMenuCalls returns the origins of every window system menu request on
// the simulated window.
func (e *Environment) WindowMenuCalls() []geom.Point {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return append([]geom.Point(nil), e.winCtrl.windowMenuCalls...)
}
