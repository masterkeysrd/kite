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
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/engine/frameloop"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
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
	Host                       Host
	AppMenu                    menu.Menu
	Tray                       tray.Tray
	Hidden                     bool
	AutoHeight                 bool
	// Traits carries the OS behavioural conventions for this engine's UI.
	// Callers in package gfx fill it from the backend's Traits; the engine
	// never selects platform defaults itself.
	Traits backend.Traits
}

type Engine struct {
	doc                                *internaldom.Document
	view                               *view
	tree                               *render.RenderView
	pipeline                           *pipeline
	loop                               frameloop.FrameLoop
	sched                              *shared.Scheduler
	focus                              *focus.Manager
	dispatch                           *event.Dispatcher
	synth                              *input.Synthesizer
	painter                            *paint.Painter
	uploader                           Uploader
	target                             shared.Target[backend.Surface]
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
	stopOnce                           sync.Once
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
	appMenuPres                        backend.Presentation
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

type pipeline = shared.Pipeline[style.Style, style.Computed, backend.Surface]

type frames struct {
	engine *Engine
}

type fontFrameRunner struct {
	*pipeline
	fonts   *text.FontRegistry
	version uint64
}

var _ frameloop.FrameRunner = (*fontFrameRunner)(nil)

// Render refreshes font metrics before layout when the registry changes.
func (r *fontFrameRunner) Render(t *trace.Tracer) error {
	if version := text.RegistryVersion(r.fonts); version != r.version {
		r.version = version
		r.Context.Shaper = text.NewShaper(r.fonts)
		r.View.MarkDirty(render.DirtyLayout)
	}
	return r.pipeline.Render(t)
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
var _ shared.Painter[backend.Surface] = frames{}
var _ shared.Target[backend.Surface] = frames{}
var _ port.InteractionState = (*Engine)(nil)
var _ port.ForcedPseudoProvider = (*Engine)(nil)
var _ port.MediaContextProvider = (*Engine)(nil)
var _ input.FocusReader = (*Engine)(nil)

// Uploader receives the texture updates the painter produces; the app's
// backend implements it ([backend.App]).
type Uploader interface {
	UploadTextures(uploads []backend.TextureUpload) error
}

// viewportSetter is implemented by surfaces that take their size from the
// engine instead of from a window.
type viewportSetter interface {
	SetViewport(size geom.Size, scale float32)
}

// New returns an engine. Until the host binds a target with [Engine.Bind],
// frames lay out but are not presented.
func New(opts Options) *Engine {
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
		options:        opts,
		done:           make(chan struct{}),
		stopReq:        make(chan struct{}),
		appMenu:        opts.AppMenu.Clone(),
		tray:           opts.Tray,
		theme:          initialTheme,
		backdrop:       opts.Backdrop,
		backdropActive: opts.BackdropActive,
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
	e.syncCanvas()
	metrics := port.DefaultLayoutMetrics()
	e.pipeline = &pipeline{
		Document: e.doc,
		View:     e.tree,
		Focus:    e.focus,
		Resolver: styler.NewResolver(port.NewStyleSpec(e)),
		Context:  &layout.Context{Metrics: &metrics, Shaper: shaper},
		Painter:  frames{e},
		Target:   frames{e},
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
		TransformOffset: transformOffset,
		HasAnyTransform: func() bool {
			return e.tree.HasDirty(render.DirtyPaint|render.ChildNeedsPaint) || e.painter.HasAnyTransform()
		},
		CanPruneSubtree: func(ro render.Object) bool {
			if e.tree.HasDirty(render.DirtyPaint | render.ChildNeedsPaint) {
				return false
			}
			return e.painter.CanPruneHitTest(ro)
		},
		ScrollOffset:     scrollOffset,
		ScrollbarHitTest: scrollbarHitTest,
	}
	e.view = &view{RenderView: renderView, e: e}
	e.doc.SetDefaultView(e.view)
	e.pipeline.Bounds = e.view.LayoutBounds
	e.loop = frameloop.FrameLoop{
		Runner: &fontFrameRunner{
			pipeline: e.pipeline,
			fonts:    opts.Fonts,
			version:  text.RegistryVersion(opts.Fonts),
		},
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
	return w != prevW || h != prevH
}

// Bind attaches the app that receives texture uploads and the window the
// engine presents to. The window sizes its swapchain from the frames it
// receives and frees it when it closes, so the engine owns nothing. It must be
// called before the first presented frame and from the goroutine that steps
// frames.
func (e *Engine) Bind(up Uploader, target shared.Target[backend.Surface]) {
	e.uploader = up
	e.target = target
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
func (e *Engine) Caps() backend.Caps {
	return backend.Caps(e.caps.Load())
}

// SetCaps records the capabilities of the native window driving e.
func (e *Engine) SetCaps(c backend.Caps) {
	e.caps.Store(uint64(c))
}

// Traits returns the OS behavioural conventions this engine's UI renders with.
func (e *Engine) Traits() backend.Traits {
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

// FrameRequested reports whether a frame was requested and not yet stepped.
func (e *Engine) FrameRequested() bool {
	return !e.IsClosed() && e.requested.Load()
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
	if err := e.loop.Frame(e.tracer); err != nil {
		e.err = err
	}
	if e.pipeline.Deferred() && e.target != nil && e.err == nil {
		e.requested.Store(true)
	}
	return true
}

func (e *Engine) RequestAnimationFrame(fn func(time.Time)) func() {
	cancel := e.loop.RequestAnimationFrame(fn)
	if fn != nil {
		e.RequestFrame()
	}
	return cancel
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
			Bg: backend.RGBA8(bg.R, bg.G, bg.B, bg.A),
		}
	}
	return out
}

// BeginFrame applies pending window changes before acquiring the surface.
func (f frames) BeginFrame() backend.Surface {
	e := f.engine
	if e.err != nil || e.target == nil {
		return nil
	}
	e.mu.Lock()
	pre := append([]func(){}, e.beforePresent...)
	e.mu.Unlock()
	if len(pre) > 0 {
		for _, fn := range pre {
			fn()
		}
		if e.err != nil {
			return nil
		}
		e.view.EnsureFreshLayout()
	}
	return e.target.BeginFrame()
}

// Paint records the scene at the window's logical size and scale.
func (f frames) Paint(tree *render.RenderView, surf backend.Surface) {
	e := f.engine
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

// EndFrame flushes texture updates before submitting the recorded scene.
func (f frames) EndFrame() error {
	e := f.engine
	var uploadErr error
	if e.uploader != nil {
		uploadErr = e.painter.Atlas.Flush(e.uploader.UploadTextures)
	}
	endErr := e.target.EndFrame()
	if uploadErr != nil {
		return uploadErr
	}
	if endErr == nil {
		e.presentCount.Add(1)
	}
	e.updatePaintAnimations()
	return endErr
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

// Repaint marks the whole document dirty for paint and requests a frame, for a
// window whose content was lost or never shown. It must run on the engine's
// loop.
func (e *Engine) Repaint() {
	e.tree.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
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
