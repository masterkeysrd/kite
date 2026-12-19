package host

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/engine"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/focus"
	"github.com/masterkeysrd/kite/internal/focus/spatial"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/internal/styler"
	"github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/internal/term/bitmap"
	"github.com/masterkeysrd/kite/internal/term/cursor"
	"github.com/masterkeysrd/kite/internal/term/paint"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/internal/trace"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

// DefaultWorkers is the number of worker goroutines in the pool when not
// configured explicitly.
const DefaultWorkers = 4

// DefaultMacroTaskBudget is the maximum number of macrotasks drained per
// frame.
const DefaultMacroTaskBudget = 1024

// DefaultMacroTaskDuration is the wall-clock budget for the macrotask drain
// phase per frame.
const DefaultMacroTaskDuration = 4 * time.Millisecond

// UnlimitedMacroTaskDuration disables the wall-clock budget during macrotask
// draining (draining remains bounded by MacroTaskBudget). Intended for
// deterministic headless tests.
const UnlimitedMacroTaskDuration time.Duration = -1

// MinFrameInterval is the minimum elapsed time between two consecutive frames.
// Frame requests within this window coalesce into a single frame.
const MinFrameInterval = 8 * time.Millisecond

// MouseMode configures what level of mouse event the backend enables.
type MouseMode uint8

const (
	// MouseModeOff disables all mouse event reporting.
	MouseModeOff MouseMode = iota
	// MouseModeClick enables button-press event only.
	MouseModeClick
	// MouseModeDrag enables drag event (motion while button held, default).
	MouseModeDrag
	// MouseModeTrack enables full motion tracking including hover event.
	MouseModeTrack
)

// Terminal orchestrates the five-phase frame pipeline (Tasks → Style → Layout →
// Paint → Sync), the worker pool, and the macrotask / microtask queues.
//
// Terminal must be used from a single main goroutine for all render-tree
// operations; the worker pool runs concurrent goroutines for user-submitted
// task only.
type Terminal struct {
	layout     *engine.DocumentLayout[style.Style, style.Computed, *paint.Canvas]
	document   dom.Document
	renderView *render.RenderView

	// paintEngine drives the Paint pipeline.
	paintEngine *paint.PaintEngine
	frames      terminalTarget

	// dispatcher performs 3-phase event dispatch.
	dispatcher *internaldom.Dispatcher

	// synthesizer converts raw backend input into structured events.
	synthesizer *internalevent.Synthesizer

	// focusManager owns focus state and scope stack.
	focusManager *focus.Manager

	// backend is the output target.
	backend backend.Backend

	// scheduler manages background tasks and task queues.
	scheduler *engine.Scheduler

	// clock provides injectable time.
	clock Clock
	paced bool

	cursor          cursorState
	pendingCursor   cursorState
	frameCursorLive bool

	// clipboard manages pending asynchronous clipboard operations.
	clipboard clipboardState

	// mouseMode is the active mouse-event level.
	mouseMode MouseMode

	// caps is the terminal capability snapshot.
	caps backend.Caps

	// colorScheme is the terminal color scheme snapshot.
	colorScheme style.ColorScheme

	// frameRequested is set when RequestFrame / RequestFrameAt has been
	// called since the last frame was committed.
	frameRequested atomic.Bool

	// nextFrameAt is the scheduled time for the next frame (from
	// RequestFrameAt). Zero means "as soon as possible".
	nextFrameAt time.Time
	pacingUntil time.Time

	// shutdownTimeout bounds how long Stop waits for pending jobs.
	shutdownTimeout time.Duration

	// lastCursorState tracks the hardware cursor state from the previous frame.
	lastCursorState cursorRecord

	cursorWasOverridden bool

	// onFrameRenderedHooks are called after every frame is committed.
	onFrameRenderedHooks []func()
	presentCount         uint64

	// onStopHooks are called when the engine is stopping.
	stopHooksMu sync.Mutex
	onStopHooks []func()

	dispatchPathBuf []event.EventTarget
	scrollablesBuf  []event.Scrollable
	paintCtx        paint.Context
	textHitTester   layout.TextHitTester
	layoutPathBuf   []layout.Node

	pipeline *engine.Pipeline[style.Style, style.Computed, *paint.Canvas]
	loop     engine.Loop[backend.RawEvent]
	wheelSum backend.RawMouseEvent

	activeElements []internaldom.DirtyElement
	scrollbars     engine.ScrollbarController

	executing             atomic.Bool
	repaintAfterExec      atomic.Bool
	terminalGate          sync.Mutex
	backendLifecycleMu    sync.Mutex
	state                 terminalState
	closeCh               chan struct{}
	inline                bool
	hasProgramResume      atomic.Bool
	preserveProgramResume atomic.Bool

	debugMu          sync.RWMutex
	nodeKeys         map[dom.Node]string
	nodesByKey       map[string]dom.Node
	nextNodeKey      uint64
	forcedPseudo     map[dom.Node]style.PseudoState
	highlightedNode  dom.Node
	pickerMouseTrack bool
}

// Options configures an Engine.
type Options struct {
	// Clipboard overrides the backend's default OSC 52 clipboard when non-nil.
	Clipboard terminal.Clipboard
	// NumWorkers is the size of the worker pool (default DefaultWorkers).
	NumWorkers int
	// MacroTaskBudget caps macrotasks per frame by count (default DefaultMacroTaskBudget).
	MacroTaskBudget int
	// MacroTaskDuration caps macrotasks per frame by wall clock (default DefaultMacroTaskDuration).
	// Set to UnlimitedMacroTaskDuration (or any negative duration) to disable the wall-clock cap.
	MacroTaskDuration time.Duration
	// Clock is the injectable time source. Defaults to RealClock().
	Clock Clock
	// ShutdownTimeout bounds how long Stop waits for pending jobs before
	// forcing exit. Default is 5 seconds.
	ShutdownTimeout time.Duration
	// Profiler enables the high-level phase profiling and deep-tree tracing.
	Profiler bool
	// Inline enables inline mode (relative cursor, dynamic height, no alt-screen).
	Inline bool
}

var _ dom.Loop = (*TerminalProxy)(nil)

// New creates an Engine configured with the given backend and options.
//
// Call Engine.Run to start the event loop (blocking), or call Engine.Frame
// directly for testing.
func New(b backend.Backend, opts Options) *Terminal {
	numWorkers := opts.NumWorkers
	if numWorkers <= 0 {
		numWorkers = DefaultWorkers
	}
	macroTaskBudget := opts.MacroTaskBudget
	if macroTaskBudget <= 0 {
		macroTaskBudget = DefaultMacroTaskBudget
	}
	macroTaskDuration := opts.MacroTaskDuration
	if macroTaskDuration == 0 {
		macroTaskDuration = DefaultMacroTaskDuration
	} else if macroTaskDuration < 0 {
		macroTaskDuration = 0
	}
	clk := opts.Clock
	if clk == nil {
		clk = RealClock()
	}
	shutdownTimeout := opts.ShutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = 5 * time.Second
	}

	doc := internaldom.NewDocumentWithBody(element.NewBody())
	e := &Terminal{
		inline:          opts.Inline,
		renderView:      render.NewRenderView(),
		document:        doc,
		paintEngine:     paint.NewPaintEngine(),
		backend:         b,
		clock:           clk,
		shutdownTimeout: shutdownTimeout,
		mouseMode:       MouseModeDrag,
		closeCh:         make(chan struct{}),
		dispatchPathBuf: make([]event.EventTarget, 0, 32),
		scrollablesBuf:  make([]event.Scrollable, 0, 32),
		textHitTester:   cursor.FragmentHitTester{},
		layoutPathBuf:   make([]layout.Node, 0, 32),
		scrollbars:      engine.ScrollbarController{SnapScroll: true},
	}

	e.SetMouseMode(e.mouseMode)
	b.SetInline(opts.Inline)
	if opts.Inline {
		e.mouseMode = MouseModeOff
	}
	e.renderView.SetInline(opts.Inline)

	e.scheduler = engine.NewScheduler(numWorkers, clk, macroTaskDuration, e.RequestFrame)
	e.installProfilerHooks()

	e.dispatcher = internaldom.NewDispatcher()
	e.renderView.MediaDependent = term.HasMediaRules
	e.renderView.SetViewportSize(geom.SizeAs[float32](b.Size()))

	if d := internaldom.AsDirty(e.document); d != nil {
		d.MarkNeedsSync()
	}
	e.focusManager = focus.NewManager(e.document, e.dispatcher)

	e.frames.host = e
	strategies := engine.Port[style.Style, style.Computed, *paint.Canvas]{
		Resolver:         styler.NewResolver(term.NewStyleSpec(e.styleSpecOptions())),
		Context:          term.NewLayoutContext(),
		Painter:          &terminalPainter{host: e},
		Target:           &e.frames,
		RootOffset:       e.inlineRootOffset,
		TextHitTester:    e.textHitTester,
		TransformOffset:  e.termTransformOffset,
		HasAnyTransform:  e.paintEngine.HasAnyTransform,
		CanPruneSubtree:  e.paintEngine.CanPruneHitTest,
		ScrollOffset:     termScrollOffset,
		ScrollbarHitTest: termScrollbarHitTest,
	}
	e.pipeline = engine.NewPipeline(e.document, e.renderView, e.focusManager, strategies)
	e.pipeline.SetPaintWakeup(e.RequestFrame)
	e.layout = e.pipeline.DocumentLayout()
	if opts.Profiler {
		e.StartProfiling()
	}
	e.loop = engine.Loop[backend.RawEvent]{
		Inbox:           engine.NewInbox(e.Classify),
		Handler:         e,
		Host:            e,
		Runner:          e.pipeline,
		Clock:           e,
		Pacer:           e,
		Preparation:     e,
		Scheduler:       e.scheduler,
		MacroTaskBudget: macroTaskBudget,
	}
	e.loop.SetDone(e.closeCh)
	internaldom.SetFocusHandle(e.document, e.focusManager)
	provider := opts.Clipboard
	if provider == nil {
		provider = &ClipboardProxy{e: e}
	}

	proxy := &TerminalProxy{e: e, clipboard: provider}
	terminal.SetOnDocument(doc, proxy)
	doc.OwnerLoop = proxy
	doc.Dispatcher = e.dispatcher
	doc.Callbacks = &e.loop
	doc.ScrollSteps = &e.loop
	doc.SetLayout(&domLayoutProxy{DocumentLayout: e.layout, e: e})
	e.caps = b.Caps()
	e.colorScheme = e.caps.ColorScheme
	size := b.Size()
	initial := internalevent.DocumentFacts{Shown: true}
	initial.Theme.Scheme = e.colorScheme
	initial.Viewport = internalevent.RawResize{
		Width: float32(size.Width), Height: float32(size.Height),
	}
	e.synthesizer = internalevent.NewSynthesizer(e.layout, e, internalevent.SynthesizerOptions{
		Clock:       e.clock,
		ClickRadius: internalevent.CellTolerance,
		Initial:     initial,
	})

	e.document.AddEventListener(event.EventSelectionChange, func(ev event.Event) {
		if e.renderView != nil {
			e.renderView.MarkDirty(render.DirtyPaint)
		}
		e.RequestFrame()
	})

	return e
}

// RenderView returns the root render object owned by this engine.
func (e *Terminal) RenderView() *render.RenderView { return e.renderView }

// Document returns the logical document root.
func (e *Terminal) Document() dom.Document { return e.document }

// PaintEngine returns the internal paint engine.
func (e *Terminal) PaintEngine() *paint.PaintEngine { return e.paintEngine }

// IsInline reports whether inline mode is enabled.
func (e *Terminal) IsInline() bool { return e.inline }

// AddEventListener registers fn as a listener for event of type typ on target.
// It returns a Subscription that can be used to remove the listener.
func (e *Terminal) AddEventListener(target any, typ event.EventType, fn event.Listener, opts ...event.Option) event.Subscription {
	var et event.EventTarget
	switch t := target.(type) {
	case event.EventTarget:
		et = t
	case render.Object:
		et = t.EventTarget()
	}

	if et == nil {
		return nil
	}

	return et.AddEventListener(typ, fn, opts...)
}

// Mount replaces the document body with an imperative tree and resets the
// focus scope. Appending to the existing body does neither.
func (e *Terminal) Mount(root dom.Element) {
	internaldom.SetBody(e.document, root)
	e.focusManager.ResetScope()
}

// FocusedTarget returns the currently focused event target, or nil.
// It satisfies the event.FocusReader interface.
func (e *Terminal) FocusedTarget() event.EventTarget {
	if e.focusManager == nil {
		return nil
	}
	return e.focusManager.Current()
}

// Tracer returns the engine's active tracer, or nil if profiling is disabled.
func (e *Terminal) Tracer() *trace.Tracer {
	return e.pipeline.Tracer.Load()
}

// WithProfiler enables or disables the engine's built-in profiler.
func WithProfiler(enabled bool) func(*Options) {
	return func(o *Options) {
		o.Profiler = enabled
	}
}

func (e *Terminal) installProfilerHooks() {
	e.scheduler.OnJobSubmit = func(name string) func() {
		tracer := e.Tracer()
		if tracer == nil {
			return noop
		}
		return tracer.BeginThread("JobSubmit:"+name, 1)
	}
	e.scheduler.OnJobRun = func(name string, workerID int) func() {
		tracer := e.Tracer()
		if tracer == nil {
			return noop
		}
		return tracer.BeginThread("JobRun:"+name, workerID+1)
	}
}

// StartProfiling starts a new frame and background-job recording.
func (e *Terminal) StartProfiling() {
	e.pipeline.Tracer.Store(trace.NewTracer())
}

// StopProfiling stops recording and returns the accumulated tracer.
// If profiling is inactive, it returns nil.
func (e *Terminal) StopProfiling() *trace.Tracer {
	return e.pipeline.Tracer.Swap(nil)
}

// FocusManager returns the engine's focus.Manager so that tests and
// application code can drive focus programmatically (e.g. simulate a
// mousedown-to-focus or query the currently focused node).
func (e *Terminal) FocusManager() *focus.Manager { return e.focusManager }

// MoveCaret moves the global selection caret in the specified direction.
// If the caret hits the edge of the focused element, it shifts focus spatially.
// It returns true if a transition occurred.
func (e *Terminal) MoveCaret(dir dom.Direction) bool {
	res := e.focusManager.MoveCaret(dir)
	e.RequestFrame()
	return res
}

// NavigateFocus shifts DOM focus in the specified direction within the active focus scope.
// It returns true if focus successfully shifted to a new element.
func (e *Terminal) NavigateFocus(dir dom.Direction) bool {
	res := e.focusManager.NavigateFocus(dir)
	e.RequestFrame()
	return res
}

func (e *Terminal) HitTest(x, y int) event.EventTarget {
	return e.layout.HitTest(float32(x), float32(y))
}

// Caps returns the terminal capability snapshot probed at startup.
func (e *Terminal) Caps() backend.Caps { return e.caps }

// Scheduler returns the engine's task scheduler.
func (e *Terminal) Scheduler() terminal.Scheduler { return e.scheduler }

// Cursor returns the CursorController that widgets use to drive cursor state.
func (e *Terminal) Cursor() *CursorController {
	return &CursorController{host: e}
}

// SetMouseMode configures the mouse-event level. The backend toggles the
// relevant terminal protocol; the engine carries the policy.
//
// SetMouseMode must be called from the main goroutine.
func (e *Terminal) SetMouseMode(mode MouseMode) {
	e.debugMu.Lock()
	e.mouseMode = mode
	tracking := e.pickerMouseTrack
	e.debugMu.Unlock()
	if setter, ok := e.backend.(backend.MouseModeSetter); ok {
		if tracking {
			setter.SetMouseMode(backend.MouseSupportTrack)
		} else {
			setter.SetMouseMode(backend.MouseSupport(mode))
		}
	}
}

// SetTitle sets the terminal window title. It is a no-op when Caps.Title is
// false.
//
// SetTitle must be called from the main goroutine.
func (e *Terminal) SetTitle(s string) {
	if !e.caps.Title {
		return
	}
	kitelog.Debug("engine: set title", slog.String("title", s))
	e.backend.SetTitle(s)
}

// Bell emits a BEL character. It is a no-op when Caps.Bell is false.
//
// Bell must be called from the main goroutine.
func (e *Terminal) Bell() {
	if !e.caps.Bell {
		return
	}
	kitelog.Debug("engine: bell")
	e.backend.Bell()
}

// SetProgressBar updates the terminal window tab's native progress bar.
// It is a no-op if Caps.ProgressBar is false.
//
// SetProgressBar must be called from the main goroutine.
func (e *Terminal) SetProgressBar(state backend.ProgressBarState, percentage int) {
	if !e.caps.ProgressBar {
		return
	}
	kitelog.Debug("engine: set progress bar", slog.Int("state", int(state)), slog.Int("percentage", percentage))
	e.backend.SetProgressBar(state, percentage)
}

// SetProgramStatus reports the program status to the terminal using OSC 7501.
// It is a no-op if Caps.ProgramStatus is false.
//
// SetProgramStatus must be called from the main goroutine.
func (e *Terminal) SetProgramStatus(status *backend.ProgramStatus) {
	if !e.caps.ProgramStatus {
		return
	}
	e.backend.SetProgramStatus(status)
}

// SetProgramResume reports the command to resume this process using OSC 7577.
// It is a no-op if Caps.ProgramResume is false.
//
// SetProgramResume must be called from the main goroutine.
func (e *Terminal) SetProgramResume(resume *backend.ProgramResume) {
	if !e.caps.ProgramResume {
		return
	}
	e.hasProgramResume.Store(resume != nil)
	e.backend.SetProgramResume(resume)
}

// DebugXRay reports whether the visual layout debugging overlay is enabled.
func (e *Terminal) DebugXRay() bool {
	return e.paintEngine.DebugXRay
}

// SetDebugXRay toggles the visual layout debugging overlay.
func (e *Terminal) SetDebugXRay(enabled bool) {
	e.paintEngine.DebugXRay = enabled
	// Force a repaint so the overlay appears even if the DOM hasn't changed.
	if e.renderView != nil {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
	e.RequestFrame()
}

// RequestFrame schedules a frame wake-up as soon as possible (after at least
// MinFrameInterval has elapsed since the last frame). Consecutive calls within
// MinFrameInterval coalesce.
//
// RequestFrame is safe to call from any goroutine.
func (e *Terminal) RequestFrame() {
	e.frameRequested.Store(true)
	e.loop.Wake()
}

func (e *Terminal) RequestAnimationFrame(fn func(time.Time)) func() {
	return e.loop.RequestAnimationFrame(fn)
}

var _ engine.InputHandler[backend.RawEvent] = (*Terminal)(nil)
var _ engine.FrameHost = (*Terminal)(nil)
var _ engine.FrameTime = (*Terminal)(nil)
var _ engine.FramePacer = (*Terminal)(nil)
var _ engine.FramePreparation = (*Terminal)(nil)

// FrameState samples terminal ownership and pending cursor updates on the loop.
func (e *Terminal) FrameState() engine.FrameState {
	return engine.FrameState{
		Paused:    e.executing.Load(),
		Requested: e.frameRequested.Load() || e.cursorWasOverridden,
	}
}

// Now samples the terminal clock for animation callbacks.
func (e *Terminal) Now() time.Time { return e.clock.Now() }

// Deadline returns the next timed frame request on the terminal loop.
func (e *Terminal) Deadline() time.Time { return e.nextFrameAt }

// Advance updates active terminal animations on the loop.
func (e *Terminal) Advance() {
	if e.paintEngine.HasActiveAnimation && e.renderView != nil {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
}

// OnFrameRendered registers a hook to be called after every frame is committed.
func (e *Terminal) OnFrameRendered(fn func()) {
	e.onFrameRenderedHooks = append(e.onFrameRenderedHooks, fn)
}

type terminalState uint8

const (
	terminalSetup terminalState = iota
	terminalRunning
	terminalStopped
)

// OnStop registers cleanup from any goroutine. The loop runs hooks in task
// scope so they can mutate the DOM. After shutdown the caller runs fn inline.
func (e *Terminal) OnStop(fn func()) {
	if fn == nil {
		return
	}
	e.stopHooksMu.Lock()
	if e.state == terminalStopped {
		e.stopHooksMu.Unlock()
		fn()
		return
	}
	e.onStopHooks = append(e.onStopHooks, fn)
	e.stopHooksMu.Unlock()
}

// RequestFrameAt schedules a frame wake-up at time t. If t is before
// time.Now() the frame is scheduled immediately.
//
// RequestFrameAt must be called from the main goroutine.
func (e *Terminal) RequestFrameAt(t time.Time) {
	if !t.After(e.clock.Now()) {
		e.RequestFrame()
		return
	}
	if e.nextFrameAt.IsZero() || t.Before(e.nextFrameAt) {
		e.nextFrameAt = t
		e.loop.Wake()
	}
}

// Post schedules a microtask for the next checkpoint on the document loop.
//
// Post is safe to call from any goroutine.
func (e *Terminal) Post(fn func()) {
	e.scheduler.QueueMicrotask(fn)
}

// PostMacro queues a task for an input-free iteration of the document loop.
//
// PostMacro is safe to call from any goroutine.
func (e *Terminal) PostMacro(fn func()) {
	e.loop.PostMacro(fn)
}

func (e *Terminal) SetTimeout(fn func(), delay time.Duration) *Timer {
	return e.scheduler.SetTimeout(fn, delay)
}
func (e *Terminal) SetInterval(fn func(), interval time.Duration) *Timer {
	return e.scheduler.SetInterval(fn, interval)
}

// Frame manually steps the terminal through one rendering opportunity.
func (e *Terminal) Frame() {
	if e.executing.Load() {
		return
	}
	defer e.recoverFrame()
	defer e.frames.release()
	if err := e.loop.Frame(e.Tracer()); err != nil {
		kitelog.Warn("failed to end frame", "error", err)
	}
}

// Idle reports whether no immediate document work remains. Only the goroutine
// manually driving the terminal may call it, between frames.
func (e *Terminal) Idle() bool {
	if e.paintEngine.HasActiveAnimation && !e.loop.HasPendingRAF() {
		return e.loop.FrameClean()
	}
	return e.loop.Idle()
}

// FrameDelay reports the time until the terminal can start another frame.
func (e *Terminal) FrameDelay() time.Duration {
	if !e.paced {
		return 0
	}

	return e.pacingUntil.Sub(e.clock.Now())
}

// BeforeFrame starts pacing and prepares cursor state on the terminal loop.
func (e *Terminal) BeforeFrame() {
	if e.paced {
		e.pacingUntil = e.clock.Now().Add(MinFrameInterval)
	}
	e.frameRequested.Store(false)
	e.nextFrameAt = time.Time{}
	if e.repaintAfterExec.Swap(false) {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
	e.cursor = e.pendingCursor
	e.pendingCursor = cursorState{}
	e.frameCursorLive = true
}

// AfterFrame publishes cursor state and invokes frame observers on the loop.
func (e *Terminal) AfterFrame() {
	e.cursorWasOverridden = e.cursor.active
	e.frameCursorLive = false

	for _, fn := range e.onFrameRenderedHooks {
		e.loop.Invoke(fn)
	}
}

// cursorRecord duplicates the backend-internal state for tracking changes in the engine.
type cursorRecord struct {
	Visible bool
	X, Y    int
	Shape   backend.CursorShape
	Color   color.Color
}

func (e *Terminal) updateHardwareCursor(next cursorRecord) {
	if next == e.lastCursorState {
		return
	}

	e.lastCursorState = next
	if !next.Visible {
		e.backend.ShowCursor(false)
		return
	}

	e.backend.SetCursorPos(next.X, next.Y)
	e.backend.SetCursorShape(next.Shape)
	if next.Color != nil && next.Color != style.TerminalDefault {
		e.backend.SetCursorColor(next.Color)
	}
	e.backend.ShowCursor(true)
}

func (e *Terminal) inlineRootOffset() layout.Point {
	root := e.renderView
	if root == nil {
		return layout.Point{}
	}
	offset := root.Offset()
	if !e.inline {
		return offset
	}
	viewport := root.ViewportSize()
	if viewport.Height > 0 {
		if frag := root.Fragment(); frag != nil && frag.Size.Height > layout.Unit(viewport.Height) {
			offset.Y -= frag.Size.Height - layout.Unit(viewport.Height)
		}
	}
	return offset
}

func mapCursorShape(s style.CursorShape) backend.CursorShape {
	switch s {
	case style.CursorBlock:
		return backend.CursorBlock
	case style.CursorBar:
		return backend.CursorBar
	case style.CursorUnderline:
		return backend.CursorUnderline
	default:
		return backend.CursorBlock
	}
}

// Clear clears the terminal and scrollback without unmounting the document,
// and schedules a repaint of the active UI.
func (e *Terminal) Clear() {
	e.backend.Clear()
	e.renderView.MarkDirty(render.DirtyPaint)
	e.RequestFrame()
}

// InsertAbove renders an arbitrary dom.Node (detached from the main document)
// into a *backend.Buffer and inserts it above the next active frame.
func (e *Terminal) InsertAbove(node dom.Node) {
	if node == nil {
		return
	}
	if internaldom.CheckPhases {
		defer internaldom.EnterPhase(e.document, internaldom.Sync)()
	}
	ro := e.pipeline.CreateSubtree(node)
	defer e.pipeline.ForgetSubtree(ro)
	if internaldom.CheckPhases {
		defer internaldom.EnterPhase(e.document, internaldom.Style)()
	}
	e.pipeline.Resolver.ResolveTree(ro, nil, false)

	viewport := e.renderView.ViewportSize()
	if viewport.Width <= 0 {
		viewport.Width = float32(e.backend.Size().Width)
	}
	if viewport.Width <= 0 {
		viewport.Width = 80
	}
	if viewport.Height <= 0 {
		viewport.Height = float32(e.backend.Size().Height)
	}
	if viewport.Height <= 0 {
		viewport.Height = 24
	}

	viewportSize := layout.Sz(layout.Unit(viewport.Width), layout.Unit(viewport.Height))
	space := layout.NewConstraintSpaceBuilder(viewportSize).
		SetContainingSpace(viewportSize).
		SetContainerSpace(viewportSize).
		SetIsFixedInlineSize(true).
		SetIsFixedBlockSize(false).
		ToConstraintSpace()

	layoutCtx := term.NewLayoutContext()
	layoutCtx.Tracer = e.Tracer()
	if internaldom.CheckPhases {
		defer internaldom.EnterPhase(e.document, internaldom.Layout)()
	}
	frag := render.LayoutSubtree(layoutCtx, ro, space)

	if frag != nil && frag.Size.Height > 0 && frag.Size.Width > 0 {
		buf := backend.NewBuffer(int(viewport.Width), int(frag.Size.Height))
		var canvas paint.Canvas
		canvas.Bind(buf)
		canvas.SetColorScheme(e.colorScheme)
		ctx := paint.Context{Tracer: e.Tracer()}
		if internaldom.CheckPhases {
			defer internaldom.EnterPhase(e.document, internaldom.Paint)()
		}
		e.paintEngine.PaintFragment(&ctx, frag, layout.Point{}, &canvas)
		e.paintEngine.ResolveBorders(&ctx, &canvas)

		if inserter, ok := e.backend.(backend.FrameInserter); ok {
			inserter.InsertAboveForFrame(buf)
		} else {
			e.backend.InsertAbove(buf)
		}
		if e.renderView != nil {
			e.renderView.MarkDirty(render.DirtyPaint)
		}
		e.RequestFrame()
	}
}

// recoverFrame is a deferred function that catches panics in the frame loop.
// It restores the terminal, logs the panic and stack trace, and re-panics so
// the process exits with a usable terminal.
func (e *Terminal) recoverFrame() {
	if v := recover(); v != nil {
		kitelog.Error("engine: panic in frame loop",
			slog.Any("panic", v),
			slog.String("stack", string(debug.Stack())),
		)
		e.Stop()
		panic(v)
	}
}

func noop() {}

func (e *Terminal) Dump(path string) error {
	size := e.backend.Size()
	rawText := make([]string, size.Height)

	// Capture the current visible state by re-painting into a temporary buffer.
	// We cannot use e.backend.BeginFrame() because it returns an empty surface.
	prevHover := e.paintEngine.HoveredScrollbar
	prevActive := e.paintEngine.ActiveScrollbar
	e.paintEngine.HoveredScrollbar = engine.ScrollbarTarget{}
	e.paintEngine.ActiveScrollbar = engine.ScrollbarTarget{}
	defer func() {
		e.paintEngine.HoveredScrollbar = prevHover
		e.paintEngine.ActiveScrollbar = prevActive
	}()

	fb := &paint.Canvas{}
	fb.Bind(backend.NewBuffer(size.Width, size.Height))
	fb.SetColorScheme(e.colorScheme)
	root := e.renderView
	e.paintEngine.PaintFragment(nil, root.Fragment(), e.inlineRootOffset(), fb)
	for _, overlay := range root.Overlays() {
		offset := overlay.Offset()
		e.paintEngine.PaintFragment(nil, overlay.Fragment(), offset, fb)
	}
	e.paintEngine.ResolveBorders(nil, fb)

	for y := 0; y < size.Height; y++ {
		var line strings.Builder
		for x := 0; x < size.Width; x++ {
			c := fb.CellAt(x, y)
			if c.Content == "" {
				line.WriteRune(' ')
			} else {
				line.WriteString(c.Content)
			}
		}
		rawText[y] = line.String()
	}

	type nodeDump struct {
		Name     string      `json:"name"`
		Kind     string      `json:"kind"`
		Data     string      `json:"data,omitempty"`
		Size     string      `json:"size,omitempty"`
		Children []*nodeDump `json:"children,omitempty"`
	}

	var dumpNode func(n dom.Node) *nodeDump
	dumpNode = func(n dom.Node) *nodeDump {
		d := &nodeDump{
			Name: n.NodeName(),
			Kind: n.Kind().String(),
		}
		if tn, ok := n.(dom.TextNode); ok {
			d.Data = tn.Data()
		}

		if ro := e.RenderObject(n); ro != nil {
			if frag := ro.Fragment(); frag != nil {
				d.Size = fmt.Sprintf("%dx%d", frag.Size.Width, frag.Size.Height)
			}
		}

		for child := range n.ChildNodes() {
			d.Children = append(d.Children, dumpNode(child))
		}
		return d
	}

	data := struct {
		ScreenSize struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"screen_size"`
		RawText        []string    `json:"raw_text"`
		DOMTree        *nodeDump   `json:"dom_tree"`
		Overlays       []*nodeDump `json:"overlays,omitempty"`
		Cursor         cursorRecord
		Fragments      *layout.Fragment
		SelectedText   string                `json:"selected_text,omitempty"`
		SelectionRects []paint.SelectionRect `json:"selection_rects,omitempty"`
	}{
		ScreenSize: struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		}{Width: size.Width, Height: size.Height},
		RawText: rawText,
		Cursor:  e.lastCursorState,
		DOMTree: dumpNode(e.document),
	}

	for overlay := range e.document.Overlays() {
		data.Overlays = append(data.Overlays, dumpNode(overlay))
	}
	data.Fragments = root.Fragment()

	data.SelectedText = e.document.Selection().String()
	data.SelectionRects = e.resolveSelection()

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(data)
}

// Done closes when shutdown is requested. Run returns after cleanup.
func (e *Terminal) Done() <-chan struct{} {
	return e.closeCh
}

// HasPendingTasks reports whether the engine's scheduler has any queued
// microtasks or macrotasks waiting to be drained.
func (e *Terminal) HasPendingTasks() bool {
	return e.scheduler.HasPendingTasks()
}

// Stop requests shutdown from any goroutine. While Run owns the document,
// it performs teardown before returning. Otherwise Stop tears down inline.
func (e *Terminal) Stop() {
	e.stopHooksMu.Lock()
	select {
	case <-e.closeCh:
		e.stopHooksMu.Unlock()
		return
	default:
		close(e.closeCh)
	}
	if e.state == terminalRunning {
		e.stopHooksMu.Unlock()
		return
	}
	e.shutdownLocked()
}

// shutdownLocked releases stopHooksMu before calling user code. Publishing
// closure with the snapshot prevents a racing registration from being lost.
func (e *Terminal) shutdownLocked() {
	e.state = terminalStopped
	hooks := e.onStopHooks
	e.onStopHooks = nil
	e.stopHooksMu.Unlock()

	defer func() {
		e.backendLifecycleMu.Lock()
		defer e.backendLifecycleMu.Unlock()

		if e.caps.ProgramResume && e.hasProgramResume.Swap(false) && !e.preserveProgramResume.Load() {
			e.backend.SetProgramResume(nil)
		}
		e.backend.Restore()
	}()

	e.loop.RunLifecycle(func() {
		for _, fn := range hooks {
			fn()
		}
	})
	e.loop.ClearRAF()
	e.scheduler.Stop(e.shutdownTimeout)
}

func (e *Terminal) startBackend() (bool, error) {
	e.backendLifecycleMu.Lock()
	defer e.backendLifecycleMu.Unlock()

	select {
	case <-e.closeCh:
		return false, nil
	default:
	}

	if err := e.backend.Start(); err != nil {
		return false, err
	}

	e.stopHooksMu.Lock()
	defer e.stopHooksMu.Unlock()
	if e.state != terminalSetup {
		return false, nil
	}
	e.state = terminalRunning
	return true, nil
}

// Run starts the engine's main event loop. It blocks until Stop is called,
// ctx is canceled, or the backend signals exit. A callback panic propagates
// after the engine stops and restores the terminal.
func (e *Terminal) Run(ctx context.Context) error {
	started, err := e.startBackend()
	if !started {
		return err
	}

	// Only Run can safely unmount the DOM once it owns the loop. A worker
	// calling Stop signals this goroutine instead of running hooks itself.
	defer func() {
		e.stopHooksMu.Lock()
		select {
		case <-e.closeCh:
		default:
			close(e.closeCh)
		}
		e.shutdownLocked()
	}()

	defer e.frames.release()
	e.loop.Input = e.backend.Events()
	e.paced = true
	err = e.loop.Run(ctx)
	select {
	case <-e.closeCh:
	default:
		e.preserveProgramResume.Store(true)
	}
	return err
}

// ProcessRawEvent converts a raw backend event into a sequence of DOM events
// and dispatches them through the tree. It is used primarily for testing
// and for custom event-loop implementations.
func (e *Terminal) ProcessRawEvent(raw backend.RawEvent) {
	e.EnsureFreshLayout()
	e.processRawEvent(raw)
}

func (e *Terminal) dispatchEvent(ev event.Event) {
	switch evt := ev.(type) {
	case *event.MouseEvent:
		e.dispatchMouseEvent(evt)
	case *event.WheelEvent:
		e.dispatchWheelEvent(evt)
	case *event.KeyEvent:
		e.dispatchKeyEvent(evt)
	case *event.ColorSchemeEvent:
		e.handleColorScheme(evt)
	case *event.ResizeEvent:
		e.handleResize(evt)
	case *event.WindowFocusEvent:
		if e.document != nil {
			e.dispatcher.Dispatch(evt, []event.EventTarget{e.document})
		}
	case *terminal.ProgramStatusSupportEvent:
		e.caps.ProgramStatus = true
		if e.document != nil {
			e.dispatcher.Dispatch(evt, []event.EventTarget{e.document})
		}
	case *event.ClipboardEvent:
		e.dispatchClipboardEvent(evt)
	default:
		e.dispatchGenericEvent(ev)
	}
}

func (e *Terminal) dispatchClipboardEvent(ce *event.ClipboardEvent) {
	if ce.Type() != event.EventPaste {
		e.dispatchGenericEvent(ce)
		return
	}

	host := terminal.FromDocument(e.document)
	if host == nil {
		e.dispatchGenericEvent(ce)
		return
	}

	cb := host.Clipboard()
	if cb == nil {
		e.dispatchGenericEvent(ce)
		return
	}

	ctx := scheduler.WithTask(context.Background(), e.scheduler)
	onEngineResult(e, cb.ListFormats(ctx), func(formats []string, err error) {
		if err != nil {
			e.dispatchGenericEvent(ce)
			return
		}

		var missing []string
		for _, mime := range formats {
			if _, ok := ce.Items[mime]; !ok {
				missing = append(missing, mime)
			}
		}

		remaining := len(missing)
		if remaining == 0 {
			e.dispatchGenericEvent(ce)
			return
		}

		for _, mime := range missing {
			onEngineResult(e, cb.Read(ctx, mime), func(data []byte, err error) {
				if err == nil && len(data) > 0 {
					ce.Items[mime] = data
				}

				remaining--
				if remaining == 0 {
					e.dispatchGenericEvent(ce)
				}
			})
		}
	})
}

func onEngineResult[T any](e *Terminal, result *promise.Promise[T], fn func(T, error)) {
	result.Then(func(value T) {
		e.scheduler.QueueMicrotask(func() {
			fn(value, nil)
		})
	}, func(err error) {
		e.scheduler.QueueMicrotask(func() {
			var zero T
			fn(zero, err)
		})
	})
}

func (e *Terminal) dispatchGenericEvent(ev event.Event) {
	// For generic events (paste, etc), dispatch to focused element.
	var target dom.Node = e.focusManager.Current()
	if target == nil {
		// Fallback to document for global events.
		target = e.document
	}

	if target != nil {
		path := nodeAncestorPath(target)
		e.dispatcher.Dispatch(ev, path)
	}
}

func (e *Terminal) processRawEvent(raw backend.RawEvent) {
	evts := e.processInput(raw)
	_, isAsyncClipResp := raw.(*backend.RawClipboardEvent)
	if osc, ok := raw.(*backend.RawOscEvent); ok && osc.Code == 52 {
		isAsyncClipResp = true
	}

	var lastKeyDown *event.KeyEvent
	for _, ev := range evts {
		if ke, ok := ev.(*event.KeyEvent); ok && ke.Type() == event.EventKeyDown {
			lastKeyDown = ke
		}
		if lastKeyDown != nil && lastKeyDown.DefaultPrevented() {
			continue
		}
		if ce, ok := ev.(*event.ClipboardEvent); ok {
			if isAsyncClipResp && ce.Type() == event.EventPaste {
				if e.clipboard.resolvePending(ce.Items) {
					continue
				}
			}
		}
		e.dispatchEvent(ev)
	}
}

func (e *Terminal) dispatchWheelEvent(ev *event.WheelEvent) {
	target := ev.OriginalTarget()
	if target == nil {
		return
	}
	if node, ok := target.(dom.Node); ok {
		e.setLocalWheelCoords(ev, node)
		e.dispatchPathBuf = nodeAncestorPathBuf(node, e.dispatchPathBuf)
		e.scrollablesBuf = e.resolveScrollablesBuf(e.dispatchPathBuf, e.scrollablesBuf)
		e.dispatcher.DispatchWheel(ev, e.dispatchPathBuf, e.scrollablesBuf)
		e.scrollbars.RefreshHover(
			ev.Screen.X, ev.Screen.Y, e.layout.HitTestScrollbar, e.RenderObject,
		)
	}
}

func (e *Terminal) setLocalWheelCoords(ev *event.WheelEvent, target dom.Node) {
	v := e.document.Layout()
	if v == nil {
		return
	}
	if bounds, found := v.GetBoundingClientRect(target); found {
		ev.Local = e.localPoint(target, geom.Point{
			X: ev.Screen.X - bounds.Origin.X,
			Y: ev.Screen.Y - bounds.Origin.Y,
		})
	}
}

func (e *Terminal) resolveScrollable(target event.EventTarget) event.Scrollable {
	// 1. Author-registered or Widget-provided Scrollable.
	if sc, ok := target.(event.Scrollable); ok {
		return sc
	}

	// 2. Framework default if the target's element is a scroll container.
	var el dom.Element
	if n, ok := target.(dom.Element); ok {
		el = n
	} else if n, ok := target.(dom.Node); ok {
		el = n.ParentElement()
	}

	if el == nil {
		return nil
	}

	ro := e.RenderObject(el)
	if ro == nil {
		return nil
	}

	cs := term.ComputedStyle(ro)
	if cs == nil {
		return nil
	}

	if term.IsScrollContainer(cs) {
		return dom.DefaultScroller(el)
	}

	return nil
}

func (e *Terminal) clearActiveElements() {
	for i, de := range e.activeElements {
		de.SetActive(false)
		e.activeElements[i] = nil
	}
	e.activeElements = e.activeElements[:0]
}

func (e *Terminal) dispatchMouseEvent(ev *event.MouseEvent) {
	if ev.Type() == event.EventMouseUp && ev.Button == event.ButtonLeft {
		e.clearActiveElements()
	}

	target := ev.OriginalTarget()
	if target == nil {
		if ev.Type() == event.EventMouseUp && e.document != nil {
			e.dispatcher.Dispatch(ev, []event.EventTarget{e.document})
		}
		return
	}
	node, ok := target.(dom.Node)
	if !ok {
		return
	}
	e.setLocalMouseCoords(ev, node)

	switch ev.Type() {
	case event.EventMouseEnter:
		if de := internaldom.AsDirtyElement(node); de != nil {
			de.SetHovered(true)
		}
	case event.EventMouseLeave:
		if de := internaldom.AsDirtyElement(node); de != nil {
			de.SetHovered(false)
		}
	case event.EventMouseDown:
		if ev.Button == event.ButtonLeft {
			e.clearActiveElements()
			for cur := node; cur != nil; cur = cur.Parent() {
				if dis, ok := internaldom.Outer(cur).(dom.Disableable); ok && dis.IsDisabled() {
					continue
				}
				if de := internaldom.AsDirtyElement(cur); de != nil {
					de.SetActive(true)
					e.activeElements = append(e.activeElements, de)
				}
			}
		}
	}

	var path []event.EventTarget
	if ev.Type() == event.EventMouseEnter || ev.Type() == event.EventMouseLeave {
		path = []event.EventTarget{node}
	} else {
		path = nodeAncestorPath(node)
	}

	e.dispatcher.Dispatch(ev, path)

	// Move focus to the clicked node if it is focusable and the event
	// was a mousedown that was not cancelled by a listener. Focus on
	// mousedown (not click) matches browser behaviour: the element
	// becomes focused as soon as the button is pressed, so that key
	// events fired before the button is released already land on the
	// right target. Listeners may call ev.PreventDefault() on the
	// mousedown to opt out.
	if ev.Type() == event.EventMouseDown && !ev.DefaultPrevented() {
		focused := false
		if el, ok := node.(dom.Element); ok {
			if e.focusManager.SetFocus(el, focus.ReasonPointer) {
				focused = true
			}
		}
		if !focused {
			e.focusManager.Blur()
		}
	}
}

func (e *Terminal) resolveScrollablesBuf(path []event.EventTarget, buf []event.Scrollable) []event.Scrollable {
	buf = buf[:0]
	for _, t := range path {
		buf = append(buf, e.resolveScrollable(t))
	}
	return buf
}

func nodeAncestorPath(n dom.Node) []event.EventTarget {
	return nodeAncestorPathBuf(n, nil)
}

func nodeAncestorPathBuf(n dom.Node, buf []event.EventTarget) []event.EventTarget {
	buf = buf[:0]
	for cur := n; cur != nil; {
		buf = append(buf, cur)
		parent := cur.Parent()
		if parent != nil {
			cur = parent

			continue
		}
		// 1. Cross UA shadow boundary: jump from UARoot to host element.
		// EventTarget() on a UAT node returns its host (ADR-0036).
		if et := cur.EventTarget(); et != nil {
			if host, ok := et.(dom.Node); ok && host != cur {
				cur = host

				continue
			}
		}

		// 2. Cross Overlay boundary: jump from Overlay to Anchor.
		if ov, ok := cur.(interface{ Anchor() dom.Element }); ok {
			if anchor := ov.Anchor(); anchor != nil {
				if aNode, ok := anchor.(dom.Node); ok {
					cur = aNode

					continue
				}
			}
		}

		// check if it is the document
		if doc := cur.OwnerDocument(); doc != nil && cur != doc {
			cur = doc

			continue
		}

		break
	}
	// Reverse to get root → n order.
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return buf
}

func (e *Terminal) dispatchKeyEvent(ev *event.KeyEvent) {
	var path []event.EventTarget
	if focused := e.focusManager.Current(); focused != nil {
		path = nodeAncestorPath(focused)
	} else {
		// Nothing is focused yet. Auto-focus the first focusable element in
		// DOM tree order so the very first keystroke lands somewhere useful
		// (mirrors browser behaviour). If no candidate exists, fall back to
		// dispatching on the document.
		if e.focusManager.Next() {
			path = nodeAncestorPath(e.focusManager.Current())
		} else {
			path = []event.EventTarget{e.document}
		}
	}

	e.dispatcher.Dispatch(ev, path)
	if !ev.DefaultPrevented() {
		e.handleDefaultKeyAction(ev)
	}
}

func (e *Terminal) ColorScheme() style.ColorScheme { return e.colorScheme }

func (e *Terminal) SetColorScheme(scheme style.ColorScheme) {
	for _, ev := range e.synthesizer.Process(&internalevent.RawColorScheme{Scheme: scheme}) {
		e.dispatchEvent(ev)
	}
}

func (e *Terminal) handleColorScheme(ev *event.ColorSchemeEvent) {
	if ev.Scheme == e.colorScheme {
		return
	}
	e.colorScheme = ev.Scheme
	if e.renderView != nil {
		e.renderView.MarkDirty(render.DirtyPaint)
	}
	e.renderView.InvalidateMediaStyles()
	if e.document != nil {
		e.dispatcher.Dispatch(ev, []event.EventTarget{e.document})
	}
	e.RequestFrame()
}

func (e *Terminal) handleResize(ev *event.ResizeEvent) {
	viewport := geom.Size{Width: ev.Width, Height: ev.Height}
	cells := geom.SizeAs[int](viewport)
	e.backend.Resize(cells)
	e.renderView.SetViewportSize(viewport)
	if e.document != nil {
		e.dispatcher.Dispatch(ev, []event.EventTarget{e.document})
	}
	e.RequestFrame()
}

func (e *Terminal) resolveSelection() []paint.SelectionRect {
	sel := e.document.Selection()
	if sel == nil || sel.RangeCount() == 0 {
		return nil
	}
	root := e.renderView.Fragment()
	if root == nil {
		return nil
	}

	doc, ok := e.document.(*internaldom.Document)
	if !ok {
		return nil
	}
	nodeOrder := doc.PreorderOrders()
	source := render.NewSelectionSource(sel, nodeOrder)

	overlays := e.renderView.Overlays()
	ovSels := make([]render.OverlaySelection, len(overlays))
	for i, ov := range overlays {
		el, _ := ov.LogicalNode().(dom.Element)
		ovSels[i] = render.OverlaySelection{
			Element:  el,
			Fragment: ov.Fragment(),
			Offset:   ov.Offset(),
		}
	}

	rs := render.ResolveSelection(root, ovSels, source, nodeOrder, 1)
	if len(rs) == 0 {
		return nil
	}
	offset := e.inlineRootOffset()
	ps := make([]paint.SelectionRect, len(rs))
	for i, r := range rs {
		ps[i] = paint.SelectionRect{
			Rect: geom.RectAs[int](r.Rect.Translate(offset)),
			Fg:   r.Fg,
			Bg:   r.Bg,
		}
	}
	return ps
}

func (e *Terminal) handleDefaultKeyAction(ev *event.KeyEvent) {
	// Tab navigation, etc.
	switch {
	case ev.MatchString("tab"):
		e.focusManager.Next()
	case ev.MatchString("shift+tab"):
		e.focusManager.Previous()
	case ev.MatchString("up"), ev.MatchString("down"), ev.MatchString("left"), ev.MatchString("right"):
		dir := spatial.DirectionDown
		switch {
		case ev.MatchString("up"):
			dir = spatial.DirectionUp
		case ev.MatchString("left"):
			dir = spatial.DirectionLeft
		case ev.MatchString("right"):
			dir = spatial.DirectionRight
		}
		e.MoveCaret(dir)
	}
}

func (e *Terminal) setLocalMouseCoords(ev *event.MouseEvent, target dom.Node) {
	v := e.document.Layout()
	if v == nil {
		return
	}
	if bounds, found := v.GetBoundingClientRect(target); found {
		ev.Local = e.localPoint(target, geom.Point{
			X: ev.Screen.X - bounds.Origin.X,
			Y: ev.Screen.Y - bounds.Origin.Y,
		})
	}
}

func (e *Terminal) localPoint(target dom.Node, pt geom.Point) geom.Point {
	r, ok := e.RenderObject(target).(*render.Replaced)
	if !ok || r.Fragment() == nil {
		return pt
	}
	if grid, ok := r.Source.Content.(*bitmap.Grid); ok {
		inset := term.CanvasBounds(r.Fragment(), geom.CellPoint{}).Origin
		pt.X = (pt.X - float32(inset.X)) * float32(grid.Scale.Width)
		pt.Y = (pt.Y - float32(inset.Y)) * float32(grid.Scale.Height)
	}
	return pt
}

func (e *Terminal) RenderObject(n dom.Node) render.Object {
	return e.pipeline.RenderObject(n)
}

func (e *Terminal) setRenderObject(n dom.Node, ro render.Object) {
	e.pipeline.SetRenderObject(n, ro)
}

// EnsureFreshLayout forces an immediate Sync and Layout pass if the DOM or
// Render tree is dirty. This guarantees that subsequent reads of layout data
// (like element bounds or cursor positions) are accurate. This is analogous to
// forced synchronous layout in web browsers.
func (e *Terminal) EnsureFreshLayout() {
	e.pipeline.EnsureFreshLayout()
}
