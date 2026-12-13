package gfxtest

import (
	"sync"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
	"github.com/masterkeysrd/kite/internal/testutil"
	"github.com/masterkeysrd/kite/kitex"
)

// Option adjusts the [offscreen.Config] of the engine created by [New].
type Option func(*offscreen.Config)

// WithScaleFactor sets the number of device pixels per logical pixel.
func WithScaleFactor(s float32) Option {
	return func(c *offscreen.Config) { c.ScaleFactor = s }
}

// WithClipboard sets the clipboard provider.
func WithClipboard(cb gfx.Clipboard) Option {
	return func(c *offscreen.Config) { c.Clipboard = cb }
}

// WithColorScheme sets the operating system's preferred color scheme.
func WithColorScheme(s gfx.ColorScheme) Option {
	return func(c *offscreen.Config) { c.ColorScheme = s }
}

// WithTheme sets the initial theme snapshot.
func WithTheme(t gfx.Theme) Option {
	return func(c *offscreen.Config) { c.Theme = t }
}

// WithBackdrop sets the initial semantic backdrop and whether a native
// translucent backdrop is active.
func WithBackdrop(b gfx.Backdrop, active bool) Option {
	return func(c *offscreen.Config) {
		c.Backdrop = b
		c.BackdropActive = active
	}
}

// WithFonts sets the font registry used for shaping and rendering.
func WithFonts(f *gfx.FontRegistry) Option {
	return func(c *offscreen.Config) { c.Fonts = f }
}

// WithAppMenu sets the initial application menu.
func WithAppMenu(m menu.Menu) Option {
	return func(c *offscreen.Config) { c.AppMenu = m.Clone() }
}

// WithHidden starts the engine hidden.
func WithHidden(hidden bool) Option {
	return func(c *offscreen.Config) { c.Hidden = hidden }
}

// WithTray binds t instead of the default [tray.MemoryTray].
func WithTray(t tray.Tray) Option {
	return func(c *offscreen.Config) { c.Tray = t }
}

// WithConfig applies fn to the [offscreen.Config] for settings that have no
// dedicated option.
func WithConfig(fn func(*offscreen.Config)) Option {
	return func(c *offscreen.Config) { fn(c) }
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
	r := s.Rects[s.Commands[0].Index]
	if r.Bounds.Origin != (geom.Point{}) || r.Bounds.Size != s.Viewport {
		return backend.Color{}
	}
	return r.Background
}

// Environment drives a GFX engine with an in-memory recording driver.
type Environment struct {
	// Engine is the GFX engine under test.
	Engine *gfx.Engine
	// recorder captures frames and texture definitions from Engine.
	recorder *Recorder
	// root owns the component tree, if Render mounted one.
	root *kitex.Root
	// t receives parser and engine errors.
	t testing.TB
	// winCtrl simulates native window-control state (maximize, minimize).
	winCtrl *simulatedWindowControls
	// opacity simulates a native whole-window opacity target.
	opacity *simulatedOpacityHost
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
// WindowControlsHost snapshot and reports a window state change so
// [gfx.UseWindowState] consumers re-render.
func (s *simulatedWindowControls) syncState(eng *gfx.Engine) {
	s.mu.Lock()
	state := host.WindowControlsState{
		Maximized:        s.maximized,
		ControlsOnLeft:   s.controlsOnLeft,
		SafeInset:        s.safeInset,
		TitleBarArea:     s.titleBar.Area,
		TitleBarControls: s.titleBar.Controls,
	}
	s.mu.Unlock()
	host.ConfigureWindowControls(eng, func(h *host.WindowControlsHost) {
		h.Maximized = state.Maximized
		h.ControlsOnLeft = state.ControlsOnLeft
		h.SafeInset = state.SafeInset
	})
	host.SetTitleBarResolution(eng, state.TitleBarArea, state.TitleBarControls)
	host.NotifyStateChange(eng)
}

type simulatedBackdropHost struct{ eng *gfx.Engine }

func (h simulatedBackdropHost) SetBackdrop(b gfx.Backdrop) {
	h.eng.SetBackdropActive(b != gfx.BackdropOpaque)
}

// simulatedOpacityHost simulates a native whole-window fade target
// (NSWindow.setAlphaValue:, WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY,
// canvas.style.opacity) for headless opacity tests. It speaks transparency,
// like [backend.OpacityTarget].
type simulatedOpacityHost struct {
	mu           sync.Mutex
	transparency float32
	supported    bool
	calls        []float32
}

func (s *simulatedOpacityHost) setTransparency(transparency float32, applied func(native bool)) {
	s.mu.Lock()
	s.calls = append(s.calls, transparency)
	native := s.supported
	if native {
		s.transparency = transparency
	}
	s.mu.Unlock()
	applied(native)
}

func (s *simulatedOpacityHost) current() float32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.transparency
}

// New creates a viewport in logical pixels and registers Close with t.Cleanup.
// It auto-wires a [tray.MemoryTray] unless overridden via [WithTray].
func New(t testing.TB, w, h float32, opts ...Option) *Environment {
	recorder := new(Recorder)
	cfg := offscreen.Config{
		Width:  w,
		Height: h,
		Tray:   tray.NewMemoryTray(),
		Frames: recorder,
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	eng := offscreen.New(cfg)
	host.ConfigureBackdropHost(eng, simulatedBackdropHost{eng: eng})
	gfx.AttachContextMenuFallback(eng)
	e := &Environment{
		Engine:   eng,
		recorder: recorder,
		t:        t,
		winCtrl:  new(simulatedWindowControls),
		opacity:  new(simulatedOpacityHost),
	}
	host.ConfigureOpacityHost(eng, &host.OpacityHost{
		OnSetTransparency: e.opacity.setTransparency,
	})
	sim := e.winCtrl
	host.ConfigureWindowControls(eng, func(h *host.WindowControlsHost) {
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
			host.NotifyStateChange(eng)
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
// wires its [tray.MemoryTray] so left-clicking the tray toggles panel
// visibility automatically.
func NewTrayPanel(t testing.TB, w, h float32, opts ...Option) *Environment {
	allOpts := make([]Option, 0, len(opts)+1)
	allOpts = append(allOpts, WithHidden(true))
	allOpts = append(allOpts, opts...)
	e := New(t, w, h, allOpts...)
	if mt := e.Tray(); mt != nil {
		mt.OnClick(func(ev tray.ClickEvent) {
			if ev.Button == tray.ButtonLeft {
				e.Engine.SetVisible(!e.Engine.Visible())
			}
		})
	}
	return e
}

// Close releases the engine's resources.
func (e *Environment) Close() {
	e.Engine.Close()
}

// Flush processes pending frame work and fails the test on engine errors.
func (e *Environment) Flush() {
	e.t.Helper()
	e.Engine.Flush()
	if err := e.Engine.Err(); err != nil {
		e.t.Fatal(err)
	}
}

// Mount replaces any rendered component tree with el and flushes the engine.
func (e *Environment) Mount(el dom.Element) {
	if e.root != nil {
		e.root.Unmount()
		e.root = nil
	}
	e.Engine.Mount(el)
	e.Flush()
}

// Render reconciles n into the environment's component root and flushes the engine.
func (e *Environment) Render(n kitex.Node) {
	if e.root == nil {
		e.root = gfx.CreateRoot(e.Engine)
	}
	e.root.Render(n)
	e.Flush()
}

// Resize changes the logical viewport dimensions and scale factor, then flushes.
func (e *Environment) Resize(w, h, s float32) {
	e.Engine.Resize(w, h, s)
	e.Flush()
}

// Click presses and releases the left mouse button at (x, y), then flushes.
func (e *Environment) Click(x, y float32) {
	e.Engine.SendMouse(x, y, event.ButtonLeft, false, false)
	e.Engine.SendMouse(x, y, event.ButtonLeft, true, false)
	e.Flush()
}

// DoubleClick clicks twice at (x, y), flushing after each click.
func (e *Environment) DoubleClick(x, y float32) {
	e.Click(x, y)
	e.Click(x, y)
}

// MoveTo moves the pointer to (x, y) without pressing a button, then flushes.
func (e *Environment) MoveTo(x, y float32) {
	e.Engine.SendMouse(x, y, event.ButtonNone, false, true)
	e.Flush()
}

// DragAndDrop drags the left mouse button from (x, y) to (x2, y2), releases it, and flushes.
func (e *Environment) DragAndDrop(x, y, x2, y2 float32) {
	e.Engine.SendMouse(x, y, event.ButtonLeft, false, false)
	e.Engine.SendMouse(x2, y2, event.ButtonLeft, false, true)
	e.Engine.SendMouse(x2, y2, event.ButtonLeft, true, false)
	e.Flush()
}

// Wheel sends wheel deltas (dx, dy) at (x, y) and flushes the engine.
func (e *Environment) Wheel(x, y, dx, dy float32) {
	e.Engine.SendWheel(x, y, dx, dy)
	e.Flush()
}

// Play types literal strings or sends bracketed chords such as "<Cmd+a>".
// It flushes after each action and fails the test on an unknown modifier or key.
func (e *Environment) Play(actions ...string) {
	e.t.Helper()
	for _, action := range actions {
		if err := testutil.PlayGfx(action, e.Engine.SendKey); err != nil {
			e.t.Fatal(err)
		}
		e.Flush()
	}
}

// GetNodeByID returns the first matching element, including in UA subtrees, or nil.
func (e *Environment) GetNodeByID(id string) dom.Element {
	var visit func(dom.Node) dom.Element
	visit = func(n dom.Node) dom.Element {
		if el, ok := n.(dom.Element); ok && el.ID() == id {
			return el
		}
		for c := range internaldom.LayoutChildren(n) {
			if found := visit(c); found != nil {
				return found
			}
		}
		return nil
	}
	return visit(e.Engine.Document())
}

// FrameCount returns the total number of recorded frames.
func (e *Environment) FrameCount() int {
	return e.recorder.FrameCount()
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

// Tray returns the engine's [tray.MemoryTray], or nil if overridden with a
// non-MemoryTray backend.
func (e *Environment) Tray() *tray.MemoryTray {
	mt, _ := e.Engine.Tray().(*tray.MemoryTray)
	return mt
}

// AppMenu returns a clone of the engine's current application menu.
func (e *Environment) AppMenu() menu.Menu {
	return e.Engine.AppMenu()
}

// ContextMenu returns the active fallback context menu, its origin, and
// whether one is open.
func (e *Environment) ContextMenu() (menu.Menu, geom.Point, bool) {
	return host.ContextMenu(e.Engine)
}

// SetAppMenuHosted simulates the resolved application menu presentation of
// the headless test engine: true means an OS menu bar shows the menu
// ([gfx.PresentNative]), false means Kite's [gfx.AppMenu] slot does
// ([gfx.PresentManaged]). It flushes so mounted slots re-render.
func (e *Environment) SetAppMenuHosted(hosted bool) {
	e.t.Helper()
	p := gfx.PresentManaged
	if hosted {
		p = gfx.PresentNative
	}
	host.SetAppMenuPresentation(e.Engine, p)
	e.Flush()
}

// AppMenuHosted reports whether the simulated OS menu bar shows the
// application menu.
func (e *Environment) AppMenuHosted() bool {
	return host.AppMenuHosted(e.Engine)
}

// SetAutoHeight marks whether the headless test engine behaves like an
// auto-height panel during layout and [gfx.CreateRoot].
func (e *Environment) SetAutoHeight(v bool) {
	host.SetAutoHeight(e.Engine, v)
}

// MeasureContentHeight measures the laid-out content height of the mounted root
// at width in logical pixels.
func (e *Environment) MeasureContentHeight(width float32) float32 {
	return host.MeasureContentHeight(e.Engine, width)
}

// TriggerMenu triggers the enabled menu item with id (searching the active
// context menu first, then the menu bar) and flushes the engine.
func (e *Environment) TriggerMenu(id string) bool {
	e.t.Helper()
	ok := e.Engine.TriggerMenu(id)
	e.Flush()
	return ok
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
	e.Engine.SetVisible(v)
	e.Flush()
}

// Visible reports whether the engine is currently visible.
func (e *Environment) Visible() bool {
	return e.Engine.Visible()
}

// ShowContextMenu opens m at (x, y) and flushes.
func (e *Environment) ShowContextMenu(m menu.Menu, x, y float32) {
	e.t.Helper()
	e.Engine.ShowContextMenu(m, x, y)
	e.Flush()
}

// Theme returns the engine's current resolved [gfx.Theme].
func (e *Environment) Theme() gfx.Theme {
	return e.Engine.Theme()
}

// SetTheme replaces the simulated OS/app theme snapshot on the headless test
// engine and flushes so components using [gfx.UseTheme], [gfx.UseColorScheme],
// or `@media` color-scheme rules update immediately.
func (e *Environment) SetTheme(t gfx.Theme) {
	e.t.Helper()
	e.Engine.SetTheme(t)
	e.Flush()
}

// SetColorSchemePreference updates the app-level color-scheme override on the
// headless test engine and flushes.
func (e *Environment) SetColorSchemePreference(p gfx.Preference) {
	e.t.Helper()
	e.Engine.SetColorSchemePreference(p)
	e.Flush()
}

// Backdrop returns the headless engine's configured [gfx.Backdrop] preference.
func (e *Environment) Backdrop() gfx.Backdrop {
	return e.Engine.Backdrop()
}

// EffectiveBackdrop returns the headless engine's active [gfx.Backdrop], or
// [gfx.BackdropOpaque] when inactive.
func (e *Environment) EffectiveBackdrop() gfx.Backdrop {
	return e.Engine.EffectiveBackdrop()
}

// SetBackdrop updates the simulated backdrop material on the headless test
// engine and flushes so components using [gfx.UseWindowState] or
// style.Q().Backdrop() re-render. It reports whether the simulated native
// backdrop is active afterwards.
func (e *Environment) SetBackdrop(b gfx.Backdrop) bool {
	e.t.Helper()
	e.Engine.SetBackdrop(b)
	e.Flush()
	return e.Engine.BackdropActive()
}

// BackdropActive reports whether the simulated native backdrop is active.
func (e *Environment) BackdropActive() bool {
	return e.Engine.BackdropActive()
}

// Opacity returns the headless engine's current whole-window opacity in [0, 1].
func (e *Environment) Opacity() float32 {
	return host.Opacity(e.Engine)
}

// SetOpacity updates the headless engine's whole-window opacity (clamped to
// [0, 1]) and flushes so components using [gfx.UseWindowState] re-render.
// When [SetNativeOpacitySupported] enabled native opacity simulation, the OS
// applies it natively; otherwise the engine falls back to fading the content
// through a root layer.
func (e *Environment) SetOpacity(opacity float32) {
	e.t.Helper()
	host.SetOpacity(e.Engine, opacity)
	e.Flush()
}

// ClientOpacityActive reports whether the engine is fading the whole window
// client-side (through a root layer) because the native opacity target
// declined to handle it.
func (e *Environment) ClientOpacityActive() bool {
	return host.ClientOpacityActive(e.Engine)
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
	return e.Engine.Theme().ReducedTransparency
}

// SetReducedTransparency updates the simulated OS reduce-transparency
// accessibility flag on the headless engine and flushes so components using
// [gfx.UseTheme] or style.Q().ReducedTransparency() re-render.
func (e *Environment) SetReducedTransparency(v bool) {
	e.t.Helper()
	t := e.Engine.Theme()
	t.ReducedTransparency = v
	e.Engine.SetTheme(t)
	e.Flush()
}

// SetBackdropActive updates the simulated native backdrop activation state and
// flushes so components using [gfx.UseWindowState] re-render.
func (e *Environment) SetBackdropActive(active bool) {
	e.t.Helper()
	e.Engine.SetBackdropActive(active)
	e.Flush()
}

// Maximized reports the simulated window's maximize state.
func (e *Environment) Maximized() bool {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.maximized
}

// SetMaximized updates the simulated window's maximize state, notifying
// [gfx.UseWindowState] consumers, and flushes.
func (e *Environment) SetMaximized(v bool) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.maximized = v
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.Engine)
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
// [gfx.UseWindowState] consumers, and flushes.
func (e *Environment) SetControlsOnLeft(v bool) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.controlsOnLeft = v
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.Engine)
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
// [gfx.UseWindowState] consumers, and flushes.
func (e *Environment) SetSafeInset(insets geom.Edges) {
	e.t.Helper()
	e.winCtrl.mu.Lock()
	e.winCtrl.safeInset = insets
	e.winCtrl.mu.Unlock()
	e.winCtrl.syncState(e.Engine)
	e.Flush()
}

// TitleBar returns the simulated window's resolved titlebar.
func (e *Environment) TitleBar() gfx.TitleBarConfig {
	e.winCtrl.mu.Lock()
	defer e.winCtrl.mu.Unlock()
	return e.winCtrl.titleBar
}

// SetTitleBar sets the simulated window's resolved titlebar, as a backend
// would report it after resolution, notifying [gfx.UseWindowState] consumers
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
	e.winCtrl.syncState(e.Engine)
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
	host.SetWindowFocused(e.Engine, active)
	doc := e.Engine.Document()
	ev := event.NewBaseEvent(host.EventWindowStateChange, doc, false)
	host.DeliverToDocument(e.Engine, ev)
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
