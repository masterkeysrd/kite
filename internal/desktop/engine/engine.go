package engine

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/devtools/inspector"
	port "github.com/masterkeysrd/kite/internal/desktop"
	"github.com/masterkeysrd/kite/internal/desktop/paint"
	"github.com/masterkeysrd/kite/internal/desktop/text"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/engine/frameloop"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/trace"
)

type Options struct {
	Width, Height, ScaleFactor float32
	Fonts                      *text.FontRegistry
	Clipboard                  clipboard.Clipboard
	ColorScheme                event.ColorScheme
	Profiler                   bool
	ClearColor                 style.Color
}

type Engine struct {
	doc                     *internaldom.Document
	view                    *view
	tree                    *render.RenderView
	pipeline                *shared.LayoutPipeline[style.Style, style.Computed]
	loop                    frameloop.FrameLoop
	sched                   *shared.Scheduler
	focus                   *focus.Manager
	dispatch                *event.Dispatcher
	synth                   *input.Synthesizer
	painter                 *paint.Painter
	driver                  gpu.Driver
	options                 Options
	tracer                  *trace.Tracer
	version                 uint64
	requested, closed, xray atomic.Bool
	mu                      sync.Mutex
	waker                   func()
	stop, frames            []func()
	done                    chan struct{}
	hover, active           dom.Node
	err                     error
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

type view struct{ *shared.RenderView }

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
var _ input.FocusReader = (*Engine)(nil)

func New(driver gpu.Driver, opts Options) *Engine {
	if opts.Fonts == nil {
		opts.Fonts = text.NewFontRegistry()
	}
	e := &Engine{
		doc:      internaldom.NewDocument(),
		tree:     render.NewRenderView(),
		dispatch: event.NewDispatcher(),
		driver:   driver,
		options:  opts,
		done:     make(chan struct{}),
	}
	clk := shared.RealClock()
	e.sched = shared.NewScheduler(2, clk, 0, e.RequestFrame)
	e.focus = focus.NewManager(e.doc, e.dispatch)
	internaldom.SetFocusHandle(e.doc, e.focus)
	e.doc.SetHost(e)
	shaper := text.NewShaper(opts.Fonts)
	e.painter = paint.New(opts.Fonts)
	c := opts.ClearColor
	e.painter.Scene.SetClearColor(gpu.RGBA8(c.R, c.G, c.B, c.A))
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
	}
	e.view = &view{RenderView: renderView}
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
		e.tree.MarkDirty(render.DirtyPaint)
		e.RequestFrame()
	})
	e.Resize(opts.Width, opts.Height, opts.ScaleFactor)
	if opts.Profiler {
		e.StartProfiling()
	}
	return e
}

func (e *Engine) Mount(el dom.Element) {
	if b := e.doc.Body(); b != nil {
		e.doc.RemoveChild(b)
	}
	if el != nil {
		e.doc.AppendChild(el)
	}
	e.RequestFrame()
}

func (e *Engine) Resize(w, h, s float32) {
	if s <= 0 {
		s = 1
	}
	e.options.ScaleFactor = s
	e.tree.SetViewportSize(geom.Size{
		Width:  float32(port.PxToUnit(w)),
		Height: float32(port.PxToUnit(h)),
	})
	e.painter.Scene.SetViewport(geom.Size{Width: w, Height: h}, s)
	pixelWidth := int(math.Round(float64(w * s)))
	pixelHeight := int(math.Round(float64(h * s)))
	e.err = e.driver.Resize(pixelWidth, pixelHeight, s)
	e.RequestFrame()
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

func (e *Engine) Clipboard() clipboard.Clipboard {
	return e.options.Clipboard
}

func (e *Engine) ColorScheme() event.ColorScheme {
	return e.options.ColorScheme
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

func (e *Engine) Close() {
	if e.closed.Swap(true) {
		return
	}
	close(e.done)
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
	if err := e.driver.Close(); err != nil {
		e.err = err
	}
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
	if sel == nil || sel.RangeCount() == 0 {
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
	if e.err != nil {
		return
	}
	e.painter.Paint(tree, e.resolveSelection(tree))
	if uploads := e.painter.Atlas.DrainUploads(); len(uploads) > 0 {
		if e.err = e.driver.UploadAtlas(uploads); e.err != nil {
			return
		}
	}
	e.err = e.driver.Render(e.painter.Scene)
	flags := render.DirtyPaint | render.DirtyScroll | render.ChildNeedsPaint
	tree.ClearDirtyRecursive(flags)
	for _, o := range tree.Overlays() {
		o.ClearDirtyRecursive(flags)
	}
}

func (e *Engine) Err() error {
	return e.err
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
	e.RequestFrame()
}

func (e *Engine) OnFrameRendered(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.frames = append(e.frames, fn)
}

func (e *Engine) PostMacro(fn func()) {
	e.sched.QueueMacrotask(fn)
}

func (e *Engine) StartProfiling() {
	e.tracer = trace.NewTracer()
}

func (e *Engine) StopProfiling() *trace.Tracer {
	tracer := e.tracer
	e.tracer = nil
	return tracer
}
