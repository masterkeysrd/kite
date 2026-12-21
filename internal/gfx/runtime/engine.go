package runtime

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

// Loop returns the document loop used by a native or offscreen window.
func Loop(e *Window) *engine.Loop[backend.RawEvent] { return &e.loop }

// SetFrameClock binds animation, paint and caret samples before the loop starts.
func SetFrameClock(e *Window, clock interface{ Now() time.Time }) {
	e.clock = clock
	if e.pipeline != nil {
		e.pipeline.RestartClock()
	}
}

// Start transfers the document to its own goroutine until Close requests shutdown.
func Start(e *Window, stopped func(error)) {
	e.running.Store(true)
	e.tokenRequired = true
	if e.target != nil && !e.Visible() {
		e.initialFrame = true
	}
	go func() {
		err := e.loop.Run(context.Background())
		e.loop.RunLifecycle(func() {
			e.shutdown()
			stopped(err)
		})
	}()
}

// Activate prepares a retained document on its loop before the load event.
func Activate(e *Window, fonts *text.FontRegistry) {
	runner := e.loop.Runner.(*fontFrameRunner)
	if runner.fonts != fonts {
		runner.fonts = fonts
		runner.version = text.RegistryVersion(fonts)
		runner.Context.Shaper = newLayoutShaper(fonts, e.pipeline)
		e.tree.MarkDirty(render.DirtyLayout)
	}
	*e.painter = *paint.NewShared(fonts, e.options.Rasters)
	w, h, scale := ViewportSize(e)
	e.resize(w, h, scale)
	e.syncCanvas()
	e.initialFrame = true
	e.tokenRequired = true
	e.Repaint()
}

// RunSession runs one native binding on the document goroutine. Closing done
// ends the binding without unmounting the tree or disposing its scheduler.
func RunSession(e *Window, done <-chan struct{}) error {
	e.loop.RunLifecycle(func() { e.beginSession(done) })
	err := e.loop.Run(context.Background())
	e.loop.RunLifecycle(e.endSession)
	return err
}

// OpenError dispatches a single failure on the dormant document's loop.
func OpenError(e *Window) {
	e.loop.RunLifecycle(func() {
		e.emit(event.New(event.EventOpenError, event.Init{}))
	})
}

func (e *Window) beginSession(done <-chan struct{}) {
	e.loop.SetDone(done)
	e.sched.Activate()
	e.loop.DrainSetup(e.sched.PendingMacrotasks())
	load := event.New(event.EventLoad, event.Init{})
	internaldom.FireLocal(e.loop.DispatchState(), load, e.doc)
}

func (e *Window) endSession() {
	NotifyClose(e)
	e.loop.ClearTimeouts()
	e.sched.Suspend()
	e.loop.ResetInput()
	e.sessionInput = nil
	e.loop.SetDone(e.stopReq)
	e.target, e.canvas, e.show = nil, nil, nil
	e.visible.Store(false)
	e.synth.Process(&input.RawVisibility{Visible: false})
}

// Driver owns the surface a [Window] presents to and the loop that drives its
// frames. Run blocks until ctx is cancelled, [Window.Close] is called, or an
// error occurs. The engine tears itself down after Run returns.
type Driver interface {
	Run(ctx context.Context, e *Window) error
}

// PlatformServices shares immutable conventions, the app's clipboard provider
// and its live tray capability. Each window binds its own view of them with
// its host-bound [clipboard.Clipboard].
type PlatformServices struct {
	provider  clipboard.Provider
	hub       *internalclip.Hub
	clipboard *internalclip.Host
	traits    backend.Traits
	supported *atomic.Bool
	policy    internalclip.Policy
}

// NewPlatformServices captures app resources before any document loop starts.
// A nil provider means the app has no clipboard.
func NewPlatformServices(
	provider clipboard.Provider,
	traits backend.Traits,
	supported *atomic.Bool,
) *PlatformServices {
	services := &PlatformServices{provider: provider, traits: traits, supported: supported}
	if provider != nil {
		services.hub = internalclip.NewHub()
	}

	return services
}

// ClipboardProvider returns the app's shared clipboard provider, or nil
// without one, from any goroutine.
func (p *PlatformServices) ClipboardProvider() clipboard.Provider { return p.provider }

// Clipboard returns the W3C clipboard of the window that owns p, or nil when
// the app has no clipboard provider or p belongs to no window.
func (p *PlatformServices) Clipboard() clipboard.Clipboard {
	if p.clipboard == nil {
		return nil
	}

	return p.clipboard
}

// NotifyClipboardChange reports a change of the shared clipboard to every
// window of the app. It does nothing without a clipboard provider and is safe
// from any goroutine.
func (p *PlatformServices) NotifyClipboardChange() {
	if p.hub != nil {
		p.hub.Notify()
	}
}

// SetClipboardPolicy selects the clipboard permission policy of every window
// bound afterwards. Call it before any window starts.
func (p *PlatformServices) SetClipboardPolicy(policy internalclip.Policy) {
	p.policy = policy
}

// NotifyClipboardActivation records a trusted key or pointer press as user
// activation of this window's clipboard. It runs on the window loop.
func (p *PlatformServices) NotifyClipboardActivation() {
	if p.clipboard != nil {
		p.clipboard.NotifyActivation()
	}
}

// syncClipboardFocus tells the window's clipboard whether the window has
// system focus. It runs on the window loop.
func (p *PlatformServices) syncClipboardFocus(focused bool) {
	if p.clipboard != nil {
		p.clipboard.SyncFocus(focused)
	}
}

// bindClipboard returns a copy of p whose clipboard belongs to one host. The
// copy shares the provider, traits and tray capability.
func (p *PlatformServices) bindClipboard(
	loop scheduler.Scheduler,
	target dom.EventTarget,
	dispatch func(dom.Event),
	now func() time.Time,
) *PlatformServices {
	bound := *p
	bound.clipboard = nil

	if p.provider != nil {
		bound.clipboard = internalclip.NewHost(internalclip.HostConfig{
			Provider: p.provider,
			Loop:     loop,
			Target:   target,
			Hub:      p.hub,
			Policy:   p.policy,
			Now:      now,
			Dispatch: dispatch,
		})
	}

	return &bound
}

// Traits returns the app's platform conventions from any goroutine.
func (p *PlatformServices) Traits() backend.Traits { return p.traits }

// SupportsTray reads the capability published by the polling thread.
func (p *PlatformServices) SupportsTray() bool {
	return p.supported != nil && p.supported.Load()
}

// Options configures a [Window] created by [New].
type Options struct {
	// Viewport and document resources.
	Width, Height, ScaleFactor float32
	Fonts                      *text.FontRegistry
	Rasters                    *paint.RasterCache
	Platform                   *PlatformServices

	// Initial appearance.
	ColorScheme           theme.Scheme
	Theme                 theme.Theme
	ColorSchemePreference theme.Preference
	Backdrop              theme.Backdrop
	BackdropActive        bool

	// Runtime bindings and startup policy.
	Profiler   bool
	Driver     Driver
	AppMenu    menu.Menu
	Hidden     bool
	Dormant    bool
	AutoHeight bool
}

type listeners interface{ internaldom.ListenerStorage }

type realm = internaldom.Realm

type Window struct {
	listeners
	realm

	// Document and rendering pipeline.
	doc           *internaldom.Document
	layout        *windowLayout
	tree          *render.RenderView
	pipeline      *pipeline
	loop          engine.Loop[backend.RawEvent]
	sched         *engine.Scheduler
	clipQueue     engine.ClipboardQueue
	closeWatchers *engine.CloseWatcherManager
	popovers      *engine.PopoverManager
	focus         *focus.Manager
	eventHost     dom.Host
	steppedApp    event.EventTarget
	synth         *input.Synthesizer
	painter       *paint.Painter
	selectionDrag engine.SelectionDrag
	drag          engine.DragSession
	a11y          accessibility
	ghostShown    bool

	// Native frame binding for the active session.
	target        frameTarget
	canvas        WindowTarget
	ready         bool
	show          func()
	sessionInput  func(backend.RawEvent)
	layoutPopups  func()
	initialFrame  bool
	tokenRequired bool
	overlayLoop   bool

	// Configuration and cross-goroutine snapshots.
	options                            Options
	caps                               atomic.Uint64
	stateNotify                        atomic.Pointer[func()]
	viewport                           atomic.Pointer[viewportSize]
	owner                              atomic.Pointer[ownerBox]
	paused                             atomic.Bool
	requested, closed, xray            atomic.Bool
	visible, autoHeight, appMenuHosted atomic.Bool

	// Loop callbacks and shutdown signals.
	mu                          sync.Mutex
	waker                       func()
	inspectPopup                func(*Window)
	stop, frames, beforePresent []func()
	done                        chan struct{}
	stopReq                     chan struct{}
	stopOnce                    sync.Once
	running                     atomic.Bool
	presentCount                atomic.Uint64

	// Interaction state owned by the document loop.
	hover, active dom.Node
	scrollbars    engine.ScrollbarController
	err           error
	clock         interface{ Now() time.Time }
	blink         caretBlink

	// Menu bindings.
	menuSlots            bindingObservers
	menuMu               sync.RWMutex
	appMenu              menu.Menu
	menuShortcuts        []menuShortcutBinding
	menuDriver           MenuDriver
	appMenuPres          backend.Presentation
	appMenuForm          resolve.AppMenuForm
	appMenuSlots         int
	appMenuSlotRenderers int
	ctxMenu              menu.Menu
	ctxMenuPos           geom.Point
	ctxMenuOpen          bool
	ctxOnClose           func()
	menuTrack            menuTracking

	// Window controls and appearance.
	winCtrlMu      sync.RWMutex
	winCtrl        WindowControlsDriver
	themeMu        sync.RWMutex
	theme          theme.Theme
	themeDriver    ThemeDriver
	backdropDriver BackdropDriver
	backdrop       theme.Backdrop
	backdropActive bool
	opacityMu      sync.RWMutex
	opacity        float32
	opacitySet     bool
	clientOpacity  bool
	opacityDriver  OpacityDriver

	// Inspector state.
	debugMu         sync.RWMutex
	debugGrid       float32
	highlightedNode dom.Node
	nodeKeys        map[dom.Node]string
	nodesByKey      map[string]dom.Node
	nextNodeKey     uint64
	forcedPseudo    map[dom.Node]style.PseudoState
}

type pipeline = engine.Pipeline[style.Style, style.Computed, backend.Surface]

type frames struct {
	host *Window
}

type fontFrameRunner struct {
	*pipeline
	fonts   *text.FontRegistry
	version uint64
}

var _ engine.FrameRunner = (*fontFrameRunner)(nil)

// Render refreshes font metrics before layout when the registry changes.
func (r *fontFrameRunner) Render(t *trace.Tracer) error {
	if version := text.RegistryVersion(r.fonts); version != r.version {
		r.version = version
		r.Context.Shaper = newLayoutShaper(r.fonts, r.pipeline)
		r.View.MarkDirty(render.DirtyLayout)
	}
	return r.pipeline.Render(t)
}

type windowLayout = engine.DocumentLayout[style.Style, style.Computed, backend.Surface]

// GetComputedStyle returns a copy of n's resolved style, or false if absent.
// Call on the document loop. It may refresh pending style and layout.
func (e *Window) GetComputedStyle(n dom.Node) (style.Computed, bool) {
	e.loop.AssertInTask()
	if n != nil && n.IsConnected() {
		if c := e.computedStyle(n); c != nil {
			return *c, true
		}
	}

	return style.Computed{}, false
}

func (e *Window) computedStyle(n dom.Node) *style.Computed {
	e.pipeline.EnsureFreshLayout()

	return pipelineStyle(e.pipeline, n)
}

func pipelineStyle(p *pipeline, n dom.Node) *style.Computed {
	if ro := p.RenderObject(n); ro != nil {
		c, _ := ro.Computed().(*style.Computed)

		return c
	}

	return nil
}

func newLayoutShaper(fonts *text.FontRegistry, p *pipeline) *text.Shaper {
	shaper := text.NewShaper(fonts)
	shaper.LookupStyle = func(n dom.Node) *style.Computed {
		return pipelineStyle(p, n)
	}

	return shaper
}

var _ animation.FrameScheduler = (*Window)(nil)
var _ engine.InputLayout = (*windowLayout)(nil)
var _ internaldom.Loop = (*Window)(nil)
var _ engine.Painter[backend.Surface] = frames{}
var _ engine.Target[backend.Surface] = frames{}
var _ port.InteractionState = (*Window)(nil)
var _ port.ForcedPseudoProvider = (*Window)(nil)
var _ port.MediaContextProvider = (*Window)(nil)
var _ input.FocusReader = (*Window)(nil)

// viewportSetter is implemented by surfaces that take their size from the
// engine instead of from a window.
type viewportSetter interface {
	SetViewport(size geom.Size, scale float32)
}

// New constructs a standalone window that hosts its own document.
func New(opts Options) *Window {
	e := NewForHandle(opts)
	BindSteppedHost(e, e, nil)

	return e
}

// NewForHandle builds an engine for a handle that calls BindHost before publication.
func NewForHandle(opts Options) *Window {
	if opts.Platform == nil {
		opts.Platform = &PlatformServices{}
	}

	if opts.Fonts == nil && !opts.Dormant {
		opts.Fonts = text.NewFontRegistry()
	}
	if opts.ScaleFactor <= 0 {
		opts.ScaleFactor = 1
	}
	appearance := opts.initialTheme()
	opts.ColorScheme = appearance.Scheme
	e := newDocumentWindow(opts, appearance)
	e.initDocument()
	version := e.initPipeline()
	e.initLoop(version)
	e.initInput()
	e.Resize(opts.Width, opts.Height, opts.ScaleFactor)
	if opts.Profiler {
		e.StartProfiling()
	}
	return e
}

func (opts Options) initialTheme() theme.Theme {
	initialTheme := opts.Theme
	unknown := initialTheme.SystemScheme == theme.SchemeUnknown &&
		initialTheme.Scheme == theme.SchemeUnknown
	if opts.ColorScheme != theme.SchemeUnknown && unknown {
		initialTheme.SystemScheme = opts.ColorScheme
	}
	if opts.ColorSchemePreference != theme.PreferenceSystem {
		initialTheme.Preference = opts.ColorSchemePreference
	}
	return initialTheme.Normalized()
}

// NewDocument creates a GFX document. A nil window gives it a standalone body.
func NewDocument(window *Window) *internaldom.Document {
	body := &documentBody{window: window}
	body.Init(body, "body")

	return internaldom.NewDocumentWithBody(body)
}

func newDocumentWindow(opts Options, initialTheme theme.Theme) *Window {
	e := &Window{
		tree:           render.NewRenderView(),
		options:        opts,
		done:           make(chan struct{}),
		stopReq:        make(chan struct{}),
		appMenu:        opts.AppMenu.Clone(),
		theme:          initialTheme,
		backdrop:       opts.Backdrop,
		backdropActive: opts.BackdropActive,
		opacity:        1,
		opacitySet:     true,
	}
	e.doc = NewDocument(e)
	e.menuShortcuts = compileMenuShortcuts(e.appMenu, opts.Platform.Traits().ShortcutOS)
	e.visible.Store(!opts.Hidden)
	e.autoHeight.Store(opts.AutoHeight)
	return e
}

// FromDocument returns the GFX runtime driving the document's host loop.
func FromDocument(doc dom.Document) (*Window, bool) {
	w, ok := internaldom.LoopFor(doc).(*Window)

	return w, ok
}

// ViewportSize returns the window viewport on the window loop, or the zero
// size before layout exists.
func (e *Window) ViewportSize() geom.Size {
	e.loop.AssertInTask()
	if e.layout == nil {
		return geom.Size{}
	}

	return e.layout.ViewportSize()
}

func (e *Window) initDocument() {
	clk := engine.RealClock()
	e.clock = clk
	e.sched = engine.NewScheduler(2, clk, 0, e.RequestFrame)
	e.listeners = new(internaldom.Target)
	internaldom.BindOwner(e, e.loop.AssertInTask)
	e.focus = focus.NewManager(
		e.doc,
		func(n dom.Node) bool { return e.layout.IsRendered(n) },
	)
	if e.options.Dormant {
		e.sched.Suspend()
	}
}

func (e *Window) initPipeline() uint64 {
	opts := e.options
	e.painter = paint.NewShared(opts.Fonts, opts.Rasters)
	e.syncCanvas()
	metrics := port.DefaultLayoutMetrics()
	e.tree.MediaDependent = port.HasMediaRules
	strategies := engine.Port[style.Style, style.Computed, backend.Surface]{
		Resolver:         styler.NewResolver(port.NewStyleSpec(e)),
		Context:          &layout.Context{Metrics: &metrics},
		Painter:          frames{e},
		Target:           frames{e},
		QuantumScale:     port.QuantumPerPixel,
		TextHitTester:    text.HitTester{},
		TransformOffset:  transformOffset,
		HasAnyTransform:  e.painter.HasAnyTransform,
		CanPruneSubtree:  e.painter.CanPruneHitTest,
		ScrollOffset:     scrollOffset,
		ScrollbarHitTest: scrollbarHitTest,
		AnchorNames:      anchorNames,
		DevicePixelRatio: e.ScaleFactor,
		InvokeCallback:   e.loop.Invoke,
		RequestFrame:     e.RequestFrame,
		Now:              e.Now,
	}
	e.pipeline = engine.NewPipeline(e.doc, e.tree, e.focus, strategies)
	e.layout = e.pipeline.DocumentLayout()
	if opts.Fonts == nil {
		return 0
	}

	e.pipeline.Context.Shaper = newLayoutShaper(opts.Fonts, e.pipeline)

	return text.RegistryVersion(opts.Fonts)
}

func (e *Window) initLoop(version uint64) {
	e.loop = engine.Loop[backend.RawEvent]{
		Runner: &fontFrameRunner{
			pipeline: e.pipeline,
			fonts:    e.options.Fonts,
			version:  version,
		},
		Clock:           e,
		Preparation:     e,
		Driver:          e,
		Handler:         e,
		TaskContext:     scheduler.WithTask(e.sched.Context(), e.sched),
		Scheduler:       e.sched,
		Inbox:           engine.NewInbox(e.Classify),
		MacroTaskBudget: math.MaxInt,
	}
	e.loop.SetDone(e.stopReq)
	e.realm = internaldom.HostRealm(e, e.loop.DispatchState, e.loop.ScheduleTimeout)
	e.closeWatchers = engine.NewCloseWatcherManager(e.loop.AssertInTask)
	e.popovers = engine.NewPopoverManager(engine.PopoverConfig{
		AssertInTask: e.loop.AssertInTask,
		PostMacro:    e.PostMacro,
	})
	clipboardTarget := e.NewEventTarget()
	e.options.Platform = e.options.Platform.bindClipboard(
		e.sched,
		clipboardTarget,
		func(ev dom.Event) {
			internaldom.FireLocal(e.loop.DispatchState(), ev, clipboardTarget)
		},
		func() time.Time { return e.clock.Now() },
	)
}

var _ engine.InputHandler[backend.RawEvent] = (*Window)(nil)
var _ engine.FrameDriver = (*Window)(nil)
var _ engine.FrameTime = (*Window)(nil)

// SetSessionInput binds native input before a session starts. Nil restores direct input.
func SetSessionInput(e *Window, dispatch func(backend.RawEvent)) {
	e.sessionInput = dispatch
}

// RequireFrameTokens gates native frames on backend tokens before the loop starts.
func RequireFrameTokens(e *Window) { e.tokenRequired = true }

// FrameState permits the initial frame before a native window becomes visible.
func (e *Window) FrameState() engine.FrameState {
	return engine.FrameState{
		Hidden:        !e.initialFrame && !e.Visible(),
		Paused:        !e.overlayLoop && e.paused.Load(),
		Requested:     e.FrameRequested(),
		TokenRequired: e.tokenRequired,
	}
}

// SetPopupLayout installs the overlay sizing step on the owning window loop.
func SetPopupLayout(e *Window, layout func()) { e.layoutPopups = layout }

// BeforeFrame consumes the outstanding request before sizing overlay popups.
func (e *Window) BeforeFrame() {
	e.requested.Store(false)
	if e.layoutPopups != nil {
		e.layoutPopups()
	}
}

// Tracer returns the active pipeline tracer on the window loop.
func (e *Window) Tracer() *trace.Tracer { return e.pipeline.Tracer.Load() }

var _ engine.FramePreparation = (*Window)(nil)

var _ input.Clock = (*Window)(nil)

// Now samples the document's input and frame clock on the window loop.
func (e *Window) Now() time.Time { return e.clock.Now() }

func (e *Window) initInput() {
	opts := e.options
	menuAction := mouse.ActionDown
	if opts.Platform.Traits().ContextMenuTiming == backend.ContextMenuOnRelease {
		menuAction = mouse.ActionUp
	}
	e.synth = input.NewSynthesizer(e.layout, e, input.SynthesizerOptions{
		Clock:               e,
		DoubleClickInterval: opts.Platform.Traits().DoubleClickInterval,
		ContextMenuAction:   menuAction,
		ClickRadius:         input.PixelTolerance,
		Initial: input.DocumentFacts{
			Shown: !opts.Hidden,
			Theme: e.theme,
			Backdrop: input.RawBackdrop{
				Active: opts.BackdropActive, Material: e.EffectiveBackdrop(),
			},
			Viewport: input.RawResize{
				Width: opts.Width, Height: opts.Height, Scale: opts.ScaleFactor,
			},
		},
	})
	e.drag = engine.DragSession{
		Document:  e.doc,
		Hit:       e.dragHit,
		Bounds:    e.dragBounds,
		Viewport:  e.dragViewport,
		Threshold: dragThreshold,
	}
	e.doc.AddEventListener(event.EventSelectionChange, func(event.Event) {
		e.restartCaretBlink()
		e.RequestFrame()
	})
	e.doc.AddEventListener(event.EventCompositionEnd, func(ev event.Event) {
		e.synth.ComposingEnded(ev.Target())
	})
}

type documentBody struct {
	element.Custom[documentBody]
	window *Window
}

var _ element.Element = (*documentBody)(nil)

// OverlayHost returns an adopted popup body's original host on its owning
// document loop, or nil for ordinary elements and unadopted bodies.
func OverlayHost(n dom.Node) *Window {
	if b, ok := n.(*documentBody); ok && b.window != nil && b.OwnerDocument() != b.window.doc {
		return b.window
	}
	return nil
}

func (b *documentBody) DefaultStyle() style.Style {
	s := style.S().Width(style.Pct(100))
	if b.window == nil {
		return s.Height(style.Pct(100))
	}
	if AutoHeight(b.window) {
		return s
	}
	if b.OwnerDocument() != b.window.doc {
		_, height, _ := ViewportSize(b.window)
		return s.Height(style.Px(height))
	}
	return s.Height(style.Pct(100))
}

func (e *Window) Mount(el dom.Element) {
	body := e.doc.Body()
	for body.FirstChild() != nil {
		body.RemoveChild(body.FirstChild())
	}
	if el != nil && el != body {
		body.AppendChild(el)
	}
	e.RequestFrame()
}

func (e *Window) Resize(w, h, s float32) {
	e.resize(w, h, s)
	if body := e.doc.Body(); body.OwnerDocument() != e.doc && !AutoHeight(e) {
		internaldom.AsDirtyElement(body).MarkStyleDirty()
	}
	size := input.RawResize{Width: w, Height: h, Scale: e.options.ScaleFactor}
	if events := e.synth.Process(&size); len(events) != 0 {
		e.emit(events[0].Event)
		e.notifyState()
	}
	e.RequestFrame()
}

type viewportSize struct{ w, h, scale float32 }

// ReportedViewport includes size changes pending delivery on the window loop.
func ReportedViewport(e *Window) (w, h, scale float32) {
	if raw, ok := e.loop.PendingResize(); ok {
		size := raw.(*backend.RawResizeEvent)
		scale = size.Scale
		if scale <= 0 {
			scale = 1
		}
		return size.Width, size.Height, scale
	}
	return ViewportSize(e)
}

// ViewportSize returns the applied content size and scale from any goroutine.
func ViewportSize(e *Window) (w, h, scale float32) {
	if v := e.viewport.Load(); v != nil {
		return v.w, v.h, v.scale
	}
	return e.options.Width, e.options.Height, e.options.ScaleFactor
}

func (e *Window) resize(w, h, s float32) {
	if s <= 0 {
		s = 1
	}
	e.viewport.Store(&viewportSize{w: w, h: h, scale: s})
	e.options.ScaleFactor = s
	e.options.Width, e.options.Height = w, h
	e.setLayoutViewport(w, h)
	e.painter.Scene.SetViewport(geom.Size{Width: w, Height: h}, s)
}

func (e *Window) setLayoutViewport(w, h float32) {
	e.tree.SetViewportSize(geom.Size{
		Width:  float32(port.PxToUnit(w)),
		Height: float32(port.PxToUnit(h)),
	})
}

type frameTarget interface {
	// BeginFrame lends the host a surface or returns nil without a token.
	BeginFrame() backend.Surface
	// EndFrame returns the host's recording outcome without waiting for a draw.
	EndFrame() (backend.FrameOutcome, error)
}

type offscreenTarget struct{ engine.Target[backend.Surface] }

func (t offscreenTarget) EndFrame() (backend.FrameOutcome, error) {
	if err := t.Target.EndFrame(); err != nil {
		return backend.FrameDiscarded, err
	}
	return backend.FrameSubmitted, nil
}

// WindowTarget receives frames and the color of exposed native pixels.
type WindowTarget interface {
	frameTarget
	// MapPoint maps content to screen points asynchronously from the document loop.
	MapPoint(geom.Point, func(geom.Point, bool))
	// SetCanvasColor forwards the host's current fill without blocking it.
	SetCanvasColor(backend.Color)
}

// BindWindow attaches a native frame target and synchronizes its initial fill
// on the host before its first frame.
func BindWindow(e *Window, target WindowTarget) {
	e.target, e.canvas = target, target
	e.ready, e.show = false, nil
	e.syncCanvas()
}

// OnReady installs the default show action before the host's first frame.
func OnReady(e *Window, show func()) { e.show = show }

// Ready reports on the host loop whether the backend retained the first frame.
func Ready(e *Window) bool { return e.ready }

// Bind attaches a frame-only target on the host before the first frame.
func (e *Window) Bind(target engine.Target[backend.Surface]) {
	e.target, e.canvas = nil, nil
	if target != nil {
		e.target = offscreenTarget{target}
	}
	e.syncCanvas()
}

// SetColorScheme updates the host's preferred color scheme and restyles the
// document when it changes.
func (e *Window) SetColorScheme(s theme.Scheme) {
	snapshot := e.Theme()
	snapshot.SystemScheme, snapshot.Scheme = s, s
	e.HandleInput(&input.RawTheme{Theme: snapshot})
}

func (e *Window) Flush() {
	e.RequestFrame()
	e.StepFrame()
}

// RequestQuit asks the host for permission on its loop.
func RequestQuit(e *Window) bool {
	ev := event.NewCloseRequestEvent(event.CloseReasonQuit)
	e.emit(ev)
	return !ev.DefaultPrevented()
}

// NotifyClose fires the final host event on the window loop.
func NotifyClose(e *Window) {
	SetWindowFocused(e, false)
	e.synth.Process(&input.RawFocus{Focused: false})
	e.emit(event.New(event.EventClose, event.Init{}))
}

func (e *Window) Document() dom.Document {
	return e.doc
}

// NewCloseWatcher creates a watcher for the window's close requests.
func (e *Window) NewCloseWatcher(opts dom.CloseWatcherOptions) dom.CloseWatcher {
	return e.closeWatchers.New(e, opts)
}

// NewResizeObserver creates an observer of element sizes in the window.
func (e *Window) NewResizeObserver(cb dom.ResizeObserverCallback) dom.ResizeObserver {
	return e.pipeline.NewResizeObserver(cb)
}

// NewIntersectionObserver creates an observer of element visibility in the
// window.
func (e *Window) NewIntersectionObserver(
	cb dom.IntersectionObserverCallback,
	options dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	return e.pipeline.NewIntersectionObserver(cb, options)
}

// NewMutationObserver creates an observer of the window's document.
func (e *Window) NewMutationObserver(cb dom.MutationCallback) dom.MutationObserver {
	return internaldom.NewMutationObserver(e.doc, cb)
}

func (e *Window) Scheduler() scheduler.Scheduler {
	return e.sched
}

func (e *Window) FocusedTarget() event.EventTarget {
	if el := e.doc.ActiveElement(); e.doc.IsElementFocused(el) {
		return el
	}

	return nil
}

func (e *Window) ScaleFactor() float32 {
	return e.options.ScaleFactor
}

// Caps returns the native window capabilities bound with [Window.SetCaps].
// It is zero until a host binds a window.
func (e *Window) Caps() backend.Caps {
	return backend.Caps(e.caps.Load())
}

// SetCaps records the capabilities of the native window driving e.
func (e *Window) SetCaps(c backend.Caps) {
	e.caps.Store(uint64(c))
}

// Platform returns the services shared by all engines in the app.
func (e *Window) Platform() *PlatformServices {
	return e.options.Platform
}

func (e *Window) ColorScheme() theme.Scheme {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.theme.Scheme
}

func (e *Window) MediaContext() style.MediaContext {
	e.themeMu.RLock()
	reducedTransparency := e.theme.ReducedTransparency
	e.themeMu.RUnlock()
	return style.MediaContext{
		Viewport:            geom.Size{Width: e.options.Width, Height: e.options.Height},
		ColorScheme:         e.ColorScheme(),
		Backdrop:            e.EffectiveBackdrop(),
		ReducedTransparency: reducedTransparency,
	}
}

func (e *Window) IsClosed() bool {
	return e.closed.Load()
}

func (e *Window) OnClose(fn func()) {
	e.OnStop(fn)
}

// OnStop accepts registrations from any goroutine. Shutdown runs hooks on
// the document loop in task scope for DOM cleanup. Late hooks run inline.
func (e *Window) OnStop(fn func()) {
	if fn == nil {
		return
	}
	e.mu.Lock()
	if e.IsClosed() {
		e.mu.Unlock()
		fn()
		return
	}
	e.stop = append(e.stop, fn)
	e.mu.Unlock()
}

// Close stops the engine. While [Window.Run] is active it only asks Run to
// return, and the teardown happens on Run's goroutine so the host's surface is
// never touched from another thread.
func (e *Window) Close() {
	e.requestStop()
	if e.running.Load() {
		return
	}
	e.loop.RunLifecycle(e.shutdown)
}

// WorkerContext ends when the document scheduler shuts down.
func (e *Window) WorkerContext() context.Context { return e.sched.Context() }

// CancelWorkers stops admission even for retained, closed windows.
func (e *Window) CancelWorkers() { e.sched.Cancel() }

// WaitWorkers joins workers after the native pump has finished.
func (e *Window) WaitWorkers() { e.sched.Wait() }

// Stopping returns a channel that is closed once Close has been called.
func (e *Window) Stopping() <-chan struct{} {
	return e.stopReq
}

func (e *Window) requestStop() {
	e.stopOnce.Do(func() { close(e.stopReq) })
	e.mu.Lock()
	wake := e.waker
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}

func (e *Window) shutdown() {
	if e.closed.Swap(true) {
		return
	}
	SetWindowFocused(e, false)
	defer e.loop.ClearTimeouts()
	close(e.done)
	e.blink.stopTimer()
	e.loop.ClearRAF()
	e.mu.Lock()
	callbacks := e.stop
	e.stop = nil
	e.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
	e.Mount(nil)
	if e.options.Dormant {
		e.sched.Cancel()
		return
	}
	e.sched.Stop(time.Second)
}

// Run drives the engine through its driver until ctx is cancelled, Close is
// called, or an error occurs, then closes the engine. A cancelled ctx or a
// call to Close ends Run without an error. Run may be called once.
func (e *Window) Run(ctx context.Context) error {
	if e.options.Driver == nil {
		return errors.New("gfx: engine has no driver")
	}
	if !e.running.CompareAndSwap(false, true) {
		return errors.New("gfx: engine is already running or has run")
	}
	if e.IsClosed() {
		return e.err
	}
	err := e.options.Driver.Run(ctx, e)
	e.loop.RunLifecycle(e.shutdown)
	return errors.Join(err, e.err)
}

// BindOverlay runs a dormant popup's queued setup and subsequent posts on
// the adopting document loop. Call once on that loop, after moving the body.
func BindOverlay(e, owner *Window) {
	e.overlayLoop = true
	e.sched.Activate()
	drain := func() {
		e.requested.Store(false)
		if !e.IsClosed() && !e.paused.Load() {
			e.loop.DrainSetup(e.sched.PendingMacrotasks())
		}
	}
	e.SetWaker(func() { owner.PostMacro(drain) })
	e.RequestFrame()
}

func (e *Window) SetWaker(fn func()) {
	e.mu.Lock()
	e.waker = fn
	e.mu.Unlock()
	if fn != nil && e.requested.Load() {
		fn()
	}
}

func (e *Window) RequestFrame() {
	if e.IsClosed() {
		return
	}
	already := e.requested.Swap(true)
	e.loop.Wake()
	if already {
		return
	}
	e.mu.Lock()
	wake := e.waker
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}

// FrameRequested reports whether a frame was requested and not yet stepped.
func (e *Window) FrameRequested() bool {
	return !e.IsClosed() && e.requested.Load()
}

// Pause suspends task processing and rendering until Resume.
func (e *Window) Pause() {
	e.paused.Store(true)
	e.loop.Wake()
}

// Resume restarts a paused loop and requests a frame.
func (e *Window) Resume() {
	if e.paused.Swap(false) {
		e.RequestFrame()
	}
}

func (e *Window) StepFrame() bool {
	if e.paused.Load() {
		return false
	}
	if e.IsClosed() || (!e.requested.Load() && !e.loop.TimeoutDue()) {
		return false
	}
	if !e.Visible() {
		e.requested.Store(false)
	}
	if err := e.loop.Frame(e.pipeline.Tracer.Load()); err != nil {
		e.err = err
	}
	if e.pipeline.Deferred() && e.target != nil && e.err == nil {
		e.requested.Store(true)
	}
	return true
}

func (e *Window) RequestAnimationFrame(fn func(time.Time)) func() {
	cancel := e.loop.RequestAnimationFrame(fn)
	if fn != nil {
		e.RequestFrame()
	}
	return cancel
}

// resolveSelection maps the document selection to logical-pixel highlight
// rectangles for the painter.
func (e *Window) resolveSelection(tree *render.RenderView) []paint.SelectionRect {
	sel := e.doc.Selection()
	hasExpanded := false
	for i := range sel.RangeCount() {
		if r := sel.GetRangeAt(i); r != nil && !r.IsCollapsed() {
			hasExpanded = true
			break
		}
	}
	if !hasExpanded {
		return nil
	}
	root := tree.Fragment()
	if root == nil {
		return nil
	}
	nodeOrder := e.doc.PreorderOrders()
	source := render.NewSelectionSource(sel, nodeOrder)
	overlays := tree.TopLayer()
	ovSels := make([]render.OverlaySelection, len(overlays))
	for i, ov := range overlays {
		el, _ := ov.LogicalNode().(dom.Element)
		ovSels[i] = render.OverlaySelection{
			Element:  el,
			Fragment: ov.Fragment(),
			Offset:   ov.Offset(),
		}
	}
	rs := render.ResolveSelection(root, ovSels, source, nodeOrder, port.QuantumPerPixel)
	return selectionRects(rs)
}

func selectionRects(rs []render.SelectionRect) []paint.SelectionRect {
	if len(rs) == 0 {
		return nil
	}
	out := make([]paint.SelectionRect, len(rs))
	for i, r := range rs {
		bg, ok := r.Bg.(style.Color)
		if !ok {
			bg = style.DefaultSelectionBackground
		}
		out[i] = paint.SelectionRect{
			Rect: geom.Rect{
				Origin: geom.Point{
					X: port.UnitToPx(r.Rect.Origin.X),
					Y: port.UnitToPx(r.Rect.Origin.Y),
				},
				Size: geom.Size{
					Width:  port.UnitToPx(r.Rect.Size.Width),
					Height: port.UnitToPx(r.Rect.Size.Height),
				},
			},
			Bg: backend.RGBA8(bg.R, bg.G, bg.B, bg.A),
		}
	}
	return out
}

// BeginFrame applies pending window changes before acquiring the surface.
func (f frames) BeginFrame() backend.Surface {
	e := f.host
	if e.err != nil || e.target == nil {
		return nil
	}
	e.mu.Lock()
	pre := append([]func(){}, e.beforePresent...)
	e.mu.Unlock()
	if len(pre) > 0 {
		for _, fn := range pre {
			e.loop.Invoke(fn)
		}
		if e.err != nil {
			return nil
		}
		e.layout.EnsureFreshLayout()
	}
	return e.target.BeginFrame()
}

// Paint records the scene at the window's logical size and scale.
func (f frames) Paint(tree *render.RenderView, surf backend.Surface) {
	e := f.host
	if vs, ok := surf.(viewportSetter); ok {
		w, h, s := ViewportSize(e)
		vs.SetViewport(geom.Size{Width: w, Height: h}, s)
	}
	e.painter.Scene.Begin(surf)
	e.updateCaretBlink()
	e.painter.DebugXRay = e.xray.Load()
	e.painter.DebugGrid = e.DebugGrid()
	if hl := e.HighlightedNode(); hl != nil {
		e.painter.HighlightTarget = e.pipeline.RenderObject(hl)
	} else {
		e.painter.HighlightTarget = nil
	}
	e.painter.HoveredScrollbar = e.scrollbars.HoveredTarget(e.pipeline.RenderObject)
	e.painter.ActiveScrollbar = e.scrollbars.ActiveTarget(e.pipeline.RenderObject)
	e.painter.Now = e.clock.Now()
	e.painter.Paint(tree, e.resolveSelection(tree))
	e.painter.Scene.End()
}

// EndFrame submits the recorded scene including its texture definitions.
func (f frames) EndFrame() error {
	e := f.host
	outcome, endErr := e.target.EndFrame()
	if outcome == backend.FrameKept || outcome == backend.FrameSubmitted {
		e.presentCount.Add(1)
	}
	if outcome == backend.FrameKept && !e.ready {
		e.ready = true
		e.initialFrame = false
		ev := event.New(event.EventReadyToShow, event.Init{Cancelable: true})
		e.emit(ev)
		if !ev.DefaultPrevented() && e.show != nil && !e.IsClosed() {
			e.show()
		}
	}
	if e.painter.HasActiveAnimation {
		e.RequestFrame()
	}
	return endErr
}

// Advance invalidates paint for active window animations on the loop.
func (e *Window) Advance() {
	if e.painter.HasActiveAnimation {
		e.tree.MarkDirty(render.DirtyPaint)
	}
}

func (e *Window) Err() error {
	return e.err
}

// Repaint marks the whole document dirty for paint and requests a frame, for a
// window whose content was lost or never shown. It must run on the engine's
// loop.
func (e *Window) Repaint() {
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

// PresentCount returns the number of frames successfully submitted to the GPU driver.
func PresentCount(e *Window) uint64 {
	return e.presentCount.Load()
}

// AfterFrame invokes window frame observers on the loop.
func (e *Window) AfterFrame() {
	if e.a11y.publish != nil {
		e.loop.Invoke(e.a11y.publish)
	}

	e.mu.Lock()
	callbacks := append([]func(){}, e.frames...)
	e.mu.Unlock()
	for _, fn := range callbacks {
		e.loop.Invoke(fn)
	}
}

// OnInspectPopup sets the popup setup hook on the parent document loop.
func (e *Window) OnInspectPopup(fn func(*Window)) { e.inspectPopup = fn }

// InspectPopup registers a child document before its loop starts.
func (e *Window) InspectPopup(child *Window) {
	if e.inspectPopup != nil {
		e.inspectPopup(child)
	}
}

// InspectionFrame reports presentation progress and immediate work on the loop.
func (e *Window) InspectionFrame() (uint64, bool) {
	return PresentCount(e), e.loop.Idle()
}

// InspectWindow maps the content origin, excluding any native title bar.
func (e *Window) InspectWindow(done func(*inspector.Window)) {
	answer := func(origin *geom.Point) {
		w, h, scale := ViewportSize(e)
		e.winCtrlMu.Lock()
		focused := !e.winCtrl.Inactive
		e.winCtrlMu.Unlock()
		done(&inspector.Window{
			Origin: origin, Size: geom.Size{Width: w, Height: h},
			Scale: scale, Caps: uint64(e.Caps()), Focused: focused,
		})
	}
	if e.canvas == nil || !e.Caps().Has(backend.CapScreenCoords) {
		answer(nil)

		return
	}
	e.canvas.MapPoint(geom.Point{}, func(p geom.Point, ok bool) {
		e.PostMacro(func() {
			if ok {
				answer(&p)
			} else {
				answer(nil)
			}
		})
	})
}

func (e *Window) InspectorTarget() inspector.Target {
	return e
}

func (e *Window) DebugXRay() bool {
	return e.xray.Load()
}

func (e *Window) SetDebugXRay(v bool) {
	e.xray.Store(v)
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

func (e *Window) OnFrameRendered(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.frames = append(e.frames, fn)
}

// OnBeforePresent registers a callback that runs after sync, style, and layout
// complete but before painting and submitting the frame to the GPU driver.
func (e *Window) OnBeforePresent(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.beforePresent = append(e.beforePresent, fn)
}

// PostMacro schedules fn on the engine's foreground scheduler and wakes the
// frame loop. It is a no-op when fn is nil or the engine is closed.
func (e *Window) PostMacro(fn func()) {
	if fn == nil || e.IsClosed() {
		return
	}
	e.sched.QueueMacrotask(fn)
	e.loop.Wake()
}

func (e *Window) StartProfiling() {
	e.pipeline.Tracer.Store(trace.NewTracer())
}

func (e *Window) StopProfiling() *trace.Tracer {
	return e.pipeline.Tracer.Swap(nil)
}

// anchorNames reports the CSS anchor-name and position-anchor of ro.
func anchorNames(ro render.Object) (anchorName, positionAnchor string) {
	c, _ := ro.Computed().(*style.Computed)
	if c == nil || !c.Anchor.IsSet() {
		return "", ""
	}

	data := c.Anchor.Value()

	return data.AnchorName, data.PositionAnchor
}
