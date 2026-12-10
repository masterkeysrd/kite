package engine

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
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/devtools/inspector"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/engine/frameloop"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

// Host owns the surface an [Engine] presents to and the loop that drives its
// frames. Run blocks until ctx is cancelled, [Engine.Close] is called, or an
// error occurs. The engine tears itself down after Run returns.
type Host interface {
	Run(ctx context.Context, e *Engine) error
}

// DefaultClearColor is the clear color of an engine whose [Options] leave
// ClearColor unset.
var DefaultClearColor = style.Hex("#edf3f5")

// Options configures an [Engine] created by [New].
type Options struct {
	Width, Height, ScaleFactor float32
	Fonts                      *text.FontRegistry
	Atlas                      *gpu.Atlas
	Clipboard                  clipboard.Clipboard
	ColorScheme                event.ColorScheme
	Theme                      theme.Theme
	ColorSchemePreference      theme.Preference
	Backdrop                   theme.Backdrop
	BackdropActive             bool
	Profiler                   bool
	// ClearColor is the color the surface is cleared to before painting. The
	// zero value means "use the theme": the engine clears to DefaultClearColor
	// and follows the backdrop and transparency state. A non-zero value is
	// explicit and is never overridden.
	ClearColor style.Color
	Host       Host
	AppMenu    menu.Menu
	Tray       tray.Tray
	Hidden     bool
	AutoHeight bool
	// Traits carries the OS behavioural conventions for this engine's UI.
	// Callers in package gfx fill it from host.DefaultTraits(); the engine
	// never selects platform defaults itself.
	Traits platform.Traits
}

type Engine struct {
	doc                                *internaldom.Document
	view                               *view
	tree                               *render.RenderView
	pipeline                           *shared.LayoutPipeline[style.Style, style.Computed]
	loop                               frameloop.FrameLoop
	sched                              *shared.Scheduler
	focus                              *focus.Manager
	dispatch                           *event.Dispatcher
	synth                              *input.Synthesizer
	painter                            *paint.Painter
	driver                             gpu.Driver
	surface                            gpu.Surface
	ownsTargets                        bool
	options                            Options
	caps                               atomic.Uint64
	stateNotify                        atomic.Pointer[func()]
	viewport                           atomic.Pointer[viewportSize]
	owner                              atomic.Pointer[ownerBox]
	tracer                             *trace.Tracer
	version                            uint64
	requested, closed, xray            atomic.Bool
	visible, autoHeight, appMenuHosted atomic.Bool
	mu                                 sync.Mutex
	waker                              func()
	stop, frames, beforePresent        []func()
	done                               chan struct{}
	stopReq                            chan struct{}
	stopOnce, driverOnce               sync.Once
	running                            atomic.Bool
	presentCount                       atomic.Uint64
	hover, active                      dom.Node
	scrollbars                         shared.ScrollbarController
	err                                error
	clock                              shared.Clock
	blink                              caretBlink
	animCancel                         func()
	menuMu                             sync.RWMutex
	appMenu                            menu.Menu
	menuShortcuts                      []menuShortcutBinding
	menuHost                           MenuHost
	appMenuPres                        platform.Presentation
	appMenuSlots                       int
	appMenuSlotRenderers               int
	ctxMenu                            menu.Menu
	ctxMenuPos                         geom.Point
	ctxMenuOpen                        bool
	ctxOnClose                         func()
	menuTrack                          menuTracking
	tray                               tray.Tray
	winCtrlMu                          sync.RWMutex
	winCtrl                            WindowControlsHost
	themeMu                            sync.RWMutex
	theme                              theme.Theme
	themeHost                          ThemeHost
	backdropHost                       BackdropHost
	backdrop                           theme.Backdrop
	backdropActive                     bool
	transparentSurface                 bool
	autoCleared                        bool
	explicitClear                      bool
	opacityMu                          sync.RWMutex
	opacity                            float32
	opacitySet                         bool
	clientOpacity                      bool
	opacityHost                        OpacityHost
	debugMu                            sync.RWMutex
	debugGrid                          float32
	highlightedNode                    dom.Node
	nodeKeys                           map[dom.Node]string
	nodesByKey                         map[string]dom.Node
	nextNodeKey                        uint64
	forcedPseudo                       map[dom.Node]style.PseudoState
}

type fontFrameRunner struct {
	*shared.LayoutPipeline[style.Style, style.Computed]
	fonts   *text.FontRegistry
	version uint64
}

var _ frameloop.FrameRunner = (*fontFrameRunner)(nil)

func (r *fontFrameRunner) RunFrame(t *trace.Tracer) {
	if version := text.RegistryVersion(r.fonts); version != r.version {
		r.version = version
		r.Context.Shaper = text.NewShaper(r.fonts)
		r.View.MarkDirty(render.DirtyLayout)
	}
	r.LayoutPipeline.RunFrame(t)
}

type view struct {
	*shared.RenderView
	e *Engine
}

func (v *view) ColorScheme() style.ColorScheme {
	return v.e.ColorScheme()
}

func (v *view) GetComputedStyle(n dom.Node) *style.Computed {
	v.EnsureFreshLayout()
	if ro := v.RenderObject(n); ro != nil {
		c, _ := ro.Computed().(*style.Computed)
		return c
	}
	return nil
}

var _ animation.FrameScheduler = (*Engine)(nil)
var _ shared.LayoutView = (*view)(nil)
var _ dom.View = (*view)(nil)
var _ shared.Presenter = (*Engine)(nil)
var _ port.InteractionState = (*Engine)(nil)
var _ port.ForcedPseudoProvider = (*Engine)(nil)
var _ port.MediaContextProvider = (*Engine)(nil)
var _ input.FocusReader = (*Engine)(nil)

// New returns an engine presenting through driver and surface. Passing nil
// for either is allowed when the host binds them later with [Engine.Bind];
// until a surface is bound, frames lay out but are not presented.
func New(driver gpu.Driver, surface gpu.Surface, opts Options) *Engine {
	if opts.Fonts == nil {
		opts.Fonts = text.NewFontRegistry()
	}
	initialTheme := opts.Theme
	if opts.ColorScheme != event.ColorSchemeUnknown && initialTheme.SystemScheme == theme.SchemeUnknown && initialTheme.Scheme == theme.SchemeUnknown {
		initialTheme.SystemScheme = opts.ColorScheme
	}
	if opts.ColorSchemePreference != theme.PreferenceSystem {
		initialTheme.Preference = opts.ColorSchemePreference
	}
	initialTheme = initialTheme.Normalized()
	opts.ColorScheme = initialTheme.Scheme

	e := &Engine{
		doc:            internaldom.NewDocument(),
		tree:           render.NewRenderView(),
		dispatch:       event.NewDispatcher(),
		driver:         driver,
		surface:        surface,
		ownsTargets:    driver != nil || surface != nil,
		options:        opts,
		done:           make(chan struct{}),
		stopReq:        make(chan struct{}),
		appMenu:        opts.AppMenu.Clone(),
		tray:           opts.Tray,
		theme:          initialTheme,
		backdrop:       opts.Backdrop,
		backdropActive: opts.BackdropActive,
		explicitClear:  opts.ClearColor != (style.Color{}),
		opacity:        1,
		opacitySet:     true,
	}
	e.menuShortcuts = compileMenuShortcuts(e.appMenu, opts.Traits.ShortcutOS)
	e.visible.Store(!opts.Hidden)
	e.autoHeight.Store(opts.AutoHeight)
	clk := shared.RealClock()
	e.clock = clk
	e.sched = shared.NewScheduler(2, clk, 0, e.RequestFrame)
	e.focus = focus.NewManager(e.doc, e.dispatch)
	internaldom.SetFocusHandle(e.doc, e.focus)
	e.doc.SetHost(e)
	shaper := text.NewShaper(opts.Fonts)
	e.painter = paint.New(opts.Fonts, opts.Atlas)
	c := opts.ClearColor
	if !e.explicitClear {
		c = DefaultClearColor
		e.options.ClearColor = c
	}
	e.painter.Scene.SetClearColor(gpu.RGBA8(c.R, c.G, c.B, c.A))
	e.syncAutoClearColor()
	metrics := port.DefaultLayoutMetrics()
	e.pipeline = &shared.LayoutPipeline[style.Style, style.Computed]{
		Document:  e.doc,
		View:      e.tree,
		Focus:     e.focus,
		Resolver:  styler.NewResolver(port.NewStyleSpec(e)),
		Context:   &layout.Context{Metrics: &metrics, Shaper: shaper},
		Presenter: e,
	}
	e.tree.SetLogicalNode(e.doc)
	e.tree.MediaDependent = port.HasMediaRules
	e.pipeline.SetRenderObject(e.doc, e.tree)
	renderView := &shared.RenderView{
		QuantumScale: port.QuantumPerPixel,
		Tree:         e.tree,
		Document:     e.doc,
		RenderObject: e.pipeline.RenderObject,
		EnsureFreshLayout: func() {
			e.pipeline.EnsureFreshLayout(e.tracer)
		},
		TextHitTester: text.HitTester{},
		RootOffset: func() layout.Point {
			return layout.Point{}
		},
		Version: func() uint64 {
			return e.version
		},
		TransformOffset: gfxTransformOffset,
		HasAnyTransform: func() bool {
			return e.tree.HasDirty(render.DirtyPaint|render.ChildNeedsPaint) || e.painter.HasAnyTransform()
		},
		CanPruneSubtree: func(ro render.Object) bool {
			if e.tree.HasDirty(render.DirtyPaint | render.ChildNeedsPaint) {
				return false
			}
			return e.painter.CanPruneHitTest(ro)
		},
		ScrollOffset:     gfxScrollOffset,
		ScrollbarHitTest: gfxScrollbarHitTest,
	}
	e.view = &view{RenderView: renderView, e: e}
	e.doc.SetDefaultView(e.view)
	e.pipeline.Bounds = e.view.LayoutBounds
	e.loop = frameloop.FrameLoop{
		Runner:    &fontFrameRunner{LayoutPipeline: e.pipeline, fonts: opts.Fonts, version: text.RegistryVersion(opts.Fonts)},
		Clock:     clk,
		Scheduler: e.sched,
		Requested: func() bool {
			return true
		},
		AfterFrame:      e.afterFrame,
		Done:            e.done,
		MacroTaskBudget: math.MaxInt,
	}
	e.synth = input.NewSynthesizer(e.view, e, input.SynthesizerOptions{})
	e.doc.AddEventListener(event.EventSelectionChange, func(event.Event) {
		e.restartCaretBlink()
		e.RequestFrame()
	})
	e.Resize(opts.Width, opts.Height, opts.ScaleFactor)
	if opts.Profiler {
		e.StartProfiling()
	}
	return e
}

func (e *Engine) Mount(el dom.Element) {
	if b := e.doc.Body(); b != nil && !internaldom.IsOverlay(b) {
		e.doc.RemoveChild(b)
	}
	if el != nil {
		e.doc.InsertBefore(el, e.doc.FirstChild())
	}
	e.RequestFrame()
}

func (e *Engine) Resize(w, h, s float32) {
	prevScale := e.options.ScaleFactor
	if e.resize(w, h, s) {
		e.deliver(e.doc, event.NewResizeEvent(w, h))
		e.notifyState()
	} else if prevScale != e.options.ScaleFactor {
		e.notifyState()
	}
	e.RequestFrame()
}

type viewportSize struct{ w, h, scale float32 }

// ViewportSize returns e's content size in logical points and its scale
// factor. Unlike the engine options it is safe to read from any goroutine.
func ViewportSize(e *Engine) (w, h, scale float32) {
	if v := e.viewport.Load(); v != nil {
		return v.w, v.h, v.scale
	}
	return e.options.Width, e.options.Height, e.options.ScaleFactor
}

func (e *Engine) resize(w, h, s float32) bool {
	if s <= 0 {
		s = 1
	}
	prevW, prevH := e.options.Width, e.options.Height
	e.viewport.Store(&viewportSize{w: w, h: h, scale: s})
	e.options.ScaleFactor = s
	e.options.Width, e.options.Height = w, h
	e.tree.SetViewportSize(geom.Size{
		Width:  float32(port.PxToUnit(w)),
		Height: float32(port.PxToUnit(h)),
	})
	e.painter.Scene.SetViewport(geom.Size{Width: w, Height: h}, s)
	if e.surface != nil {
		pixelWidth := int(math.Round(float64(w * s)))
		pixelHeight := int(math.Round(float64(h * s)))
		e.err = e.surface.Resize(pixelWidth, pixelHeight, s)
	}
	return w != prevW || h != prevH
}

// Bind attaches host-owned driver and surface to the engine and sizes the
// surface to the current viewport. Bound targets are owned by the caller and are
// not closed by [Engine.Close]. It must be called before the first presented
// frame and from the goroutine that steps frames.
func (e *Engine) Bind(driver gpu.Driver, surface gpu.Surface) {
	e.driver = driver
	e.surface = surface
	e.ownsTargets = false
	e.Resize(e.options.Width, e.options.Height, e.options.ScaleFactor)
}

// SetClearColor updates the background color used to clear the surface before
// painting subsequent frames.
func (e *Engine) SetClearColor(c style.Color) {
	e.themeMu.Lock()
	e.explicitClear = true
	e.themeMu.Unlock()
	e.options.ClearColor = c
	e.painter.Scene.SetClearColor(gpu.RGBA8(c.R, c.G, c.B, c.A))
	e.syncClearOpacity()
}

// SetColorScheme updates the host's preferred color scheme and restyles the
// document when it changes.
func (e *Engine) SetColorScheme(s event.ColorScheme) {
	e.HandleInput(&input.RawColorScheme{Scheme: s})
}

func (e *Engine) Flush() {
	e.RequestFrame()
	e.StepFrame()
}

func (e *Engine) Document() dom.Document {
	return e.doc
}

func (e *Engine) Scheduler() scheduler.Scheduler {
	return e.sched
}

func (e *Engine) FocusManager() *focus.Manager {
	return e.focus
}

func (e *Engine) FocusedTarget() event.EventTarget {
	return e.focus.Current()
}

func (e *Engine) ScaleFactor() float32 {
	return e.options.ScaleFactor
}

// Caps returns the native window capabilities bound with [Engine.SetCaps].
// It is zero until a host binds a window.
func (e *Engine) Caps() platform.Caps {
	return platform.Caps(e.caps.Load())
}

// SetCaps records the capabilities of the native window driving e.
func (e *Engine) SetCaps(c platform.Caps) {
	e.caps.Store(uint64(c))
}

// Traits returns the OS behavioural conventions this engine's UI renders with.
func (e *Engine) Traits() platform.Traits {
	return e.options.Traits
}

func (e *Engine) Clipboard() clipboard.Clipboard {
	return e.options.Clipboard
}

func (e *Engine) ColorScheme() event.ColorScheme {
	e.themeMu.RLock()
	defer e.themeMu.RUnlock()
	return e.theme.Scheme
}

func (e *Engine) MediaContext() style.MediaContext {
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

func (e *Engine) IsClosed() bool {
	return e.closed.Load()
}

func (e *Engine) OnClose(fn func()) {
	e.OnStop(fn)
}

func (e *Engine) OnStop(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stop = append(e.stop, fn)
}

// Close stops the engine. While [Engine.Run] is active it only asks Run to
// return, and the teardown happens on Run's goroutine so the host's surface is
// never touched from another thread.
func (e *Engine) Close() {
	e.requestStop()
	if e.running.Load() {
		return
	}
	e.shutdown()
}

// Stopping returns a channel that is closed once Close has been called.
func (e *Engine) Stopping() <-chan struct{} {
	return e.stopReq
}

func (e *Engine) requestStop() {
	e.stopOnce.Do(func() { close(e.stopReq) })
	e.mu.Lock()
	wake := e.waker
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}

func (e *Engine) shutdown() {
	if e.closed.Swap(true) {
		return
	}
	close(e.done)
	e.blink.stopTimer()
	if e.animCancel != nil {
		e.animCancel()
		e.animCancel = nil
	}
	e.loop.ClearRAF()
	e.mu.Lock()
	callbacks := e.stop
	e.stop = nil
	e.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
	e.Mount(nil)
	e.sched.Stop(time.Second)
	e.driverOnce.Do(func() {
		if !e.ownsTargets {
			return
		}
		recordErr := func(err error) {
			if err == nil {
				return
			}
			if e.err == nil {
				e.err = err
			} else {
				e.err = errors.Join(e.err, err)
			}
		}
		if e.surface != nil {
			recordErr(e.surface.Close())
		}
		if e.driver != nil && any(e.driver) != any(e.surface) {
			recordErr(e.driver.Close())
		}
	})
}

// Run drives the engine through its host until ctx is cancelled, Close is
// called, or an error occurs, then closes the engine. A cancelled ctx or a
// call to Close ends Run without an error. Run may be called once.
func (e *Engine) Run(ctx context.Context) error {
	if e.options.Host == nil {
		return errors.New("gfx: engine has no host")
	}
	if !e.running.CompareAndSwap(false, true) {
		return errors.New("gfx: engine is already running or has run")
	}
	if e.IsClosed() {
		return e.err
	}
	err := e.options.Host.Run(ctx, e)
	e.shutdown()
	return errors.Join(err, e.err)
}

func (e *Engine) SetWaker(fn func()) {
	e.mu.Lock()
	e.waker = fn
	e.mu.Unlock()
	if fn != nil && e.requested.Load() {
		fn()
	}
}

func (e *Engine) RequestFrame() {
	if e.IsClosed() || e.requested.Swap(true) {
		return
	}
	e.mu.Lock()
	wake := e.waker
	e.mu.Unlock()
	if wake != nil {
		wake()
	}
}

func (e *Engine) StepFrame() bool {
	if e.IsClosed() || !e.requested.Swap(false) {
		return false
	}
	if !e.Visible() {
		e.sched.DrainMacrotasks(math.MaxInt)
		e.sched.DrainMicrotasks()
		if !e.Visible() {
			return true
		}
		e.requested.Store(false)
	}
	e.loop.Frame(e.tracer)
	return true
}

func (e *Engine) RequestAnimationFrame(fn func(time.Time)) func() {
	cancel := e.loop.RequestAnimationFrame(fn)
	if fn != nil {
		e.RequestFrame()
	}
	return cancel
}

func (e *Engine) NeedsPresent(tree *render.RenderView) bool {
	return tree.HasDirty(render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint)
}

// resolveSelection maps the document selection to logical-pixel highlight
// rectangles for the painter.
func (e *Engine) resolveSelection(tree *render.RenderView) []paint.SelectionRect {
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
	overlays := tree.Overlays()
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
				Origin: geom.Point{X: port.UnitToPx(r.Rect.Origin.X), Y: port.UnitToPx(r.Rect.Origin.Y)},
				Size:   geom.Size{Width: port.UnitToPx(r.Rect.Size.Width), Height: port.UnitToPx(r.Rect.Size.Height)},
			},
			Bg: gpu.RGBA8(bg.R, bg.G, bg.B, bg.A),
		}
	}
	return out
}

func (e *Engine) Present(_ *trace.Tracer, tree *render.RenderView, _ bool) {
	if e.err != nil || e.surface == nil {
		return
	}
	e.mu.Lock()
	var pre []func()
	if len(e.beforePresent) > 0 {
		pre = append([]func(){}, e.beforePresent...)
	}
	e.mu.Unlock()
	if len(pre) > 0 {
		for _, fn := range pre {
			fn()
		}
		if e.err != nil {
			return
		}
		e.view.EnsureFreshLayout()
	}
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
	if uploads := e.painter.Atlas.DrainUploads(); len(uploads) > 0 && e.driver != nil {
		if e.err = e.driver.UploadAtlas(uploads); e.err != nil {
			return
		}
	}
	e.err = e.surface.Render(e.painter.Scene)
	if e.err == nil {
		e.presentCount.Add(1)
	}
	flags := render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint
	tree.ClearDirtyRecursive(flags)
	for _, o := range tree.Overlays() {
		o.ClearDirtyRecursive(flags)
	}
	e.updatePaintAnimations()
}

func (e *Engine) updatePaintAnimations() {
	if !e.painter.HasActiveAnimation {
		if e.animCancel != nil {
			e.animCancel()
			e.animCancel = nil
		}
		return
	}
	if e.animCancel != nil {
		return
	}
	e.animCancel = e.RequestAnimationFrame(func(time.Time) {
		e.animCancel = nil
		e.tree.MarkDirty(render.DirtyPaint)
	})
}

func (e *Engine) Err() error {
	return e.err
}

// PresentCount returns the number of frames successfully submitted to the GPU driver.
func PresentCount(e *Engine) uint64 {
	return e.presentCount.Load()
}

func (e *Engine) afterFrame() {
	e.version++
	e.mu.Lock()
	callbacks := append([]func(){}, e.frames...)
	e.mu.Unlock()
	for _, fn := range callbacks {
		fn()
	}
}

func (e *Engine) InspectorTarget() inspector.Target {
	return e
}

func (e *Engine) DebugXRay() bool {
	return e.xray.Load()
}

func (e *Engine) SetDebugXRay(v bool) {
	e.xray.Store(v)
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

func (e *Engine) OnFrameRendered(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.frames = append(e.frames, fn)
}

// OnBeforePresent registers a callback that runs after sync, style, and layout
// complete but before painting and submitting the frame to the GPU driver.
func (e *Engine) OnBeforePresent(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.beforePresent = append(e.beforePresent, fn)
}

// PostMacro schedules fn on the engine's foreground scheduler and wakes the
// frame loop. It is a no-op when fn is nil or the engine is closed.
func (e *Engine) PostMacro(fn func()) {
	if fn == nil || e.IsClosed() {
		return
	}
	e.sched.QueueMacrotask(fn)
	e.RequestFrame()
}

func (e *Engine) StartProfiling() {
	e.tracer = trace.NewTracer()
}

func (e *Engine) StopProfiling() *trace.Tracer {
	tracer := e.tracer
	e.tracer = nil
	return tracer
}
