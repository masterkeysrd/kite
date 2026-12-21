package runtime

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

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/theme"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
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

type listeners interface{ internaldom.ListenerStorage }
type realm = internaldom.Realm

// Terminal orchestrates the five-phase frame pipeline (Tasks → Style → Layout →
// Paint → Sync), the worker pool, and the macrotask / microtask queues.
//
// Terminal must be used from a single main goroutine for all render-tree
// operations; the worker pool runs concurrent goroutines for user-submitted
// task only.
type Terminal struct {
	listeners
	realm
	layout        *engine.DocumentLayout[style.Style, style.Computed, *paint.Canvas]
	document      dom.Document
	selectionDrag engine.SelectionDrag
	drag          engine.DragSession
	ghostShown    bool
	renderView    *render.RenderView

	// paintEngine drives the Paint pipeline.
	paintEngine *paint.PaintEngine
	frames      terminalTarget

	// synthesizer converts raw backend input into structured events.
	synthesizer *internalevent.Synthesizer

	focusManager *focus.Manager

	// closeWatchers routes close requests such as Escape to watchers.
	closeWatchers *engine.CloseWatcherManager

	// popovers owns showing popovers and their light dismiss.
	popovers *engine.PopoverManager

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
	preference  theme.Preference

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

	// onStopHooks are called when the terminal is stopping.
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

// Options configures a Terminal.
type Options struct {
	// Clipboard overrides the backend's default OSC 52 clipboard provider
	// when non-nil. The terminal wraps it in its own W3C clipboard.
	Clipboard clipboard.Provider
	// ClipboardPolicy gates the terminal's clipboard. The zero value trusts
	// the application.
	ClipboardPolicy internalclip.Policy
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

type documentLoop struct {
	*Terminal
	internaldom.Changes
	*focus.Manager
}

var _ internaldom.Loop = (*documentLoop)(nil)
var _ internaldom.Runtime = (*documentLoop)(nil)

func (e *documentLoop) Host() dom.Host         { return e.Terminal }
func (e *documentLoop) Loop() internaldom.Loop { return e }
func (e *documentLoop) AssertInTask()          { e.loop.AssertInTask() }

func (e *documentLoop) DispatchState() internaldom.DispatchState {
	return e.loop.DispatchState()
}

func (e *documentLoop) CaretLayout() internaldom.CaretLayout {
	if e.layout == nil {
		return nil
	}

	return e.layout
}

func (e *documentLoop) Geometry() internaldom.Geometry {
	if e.layout == nil {
		return nil
	}

	return e.layout
}

func (e *documentLoop) IsUserSelectable(n dom.Node) bool {
	if e.layout == nil {
		return true
	}

	return e.layout.IsUserSelectable(n)
}

func (e *documentLoop) SetPointerCapture(el dom.Element, pointerID int32) error {
	if e.synthesizer == nil {
		return dom.NotFoundError
	}

	return e.synthesizer.SetPointerCapture(el, pointerID)
}

func (e *documentLoop) ReleasePointerCapture(el dom.Element, pointerID int32) error {
	if e.synthesizer == nil {
		return dom.NotFoundError
	}

	return e.synthesizer.ReleasePointerCapture(el, pointerID)
}

func (e *documentLoop) HasPointerCapture(el dom.Element, pointerID int32) bool {
	return e.synthesizer != nil && e.synthesizer.HasPointerCapture(el, pointerID)
}

// PointerCaptureLeaving releases a capture held by a removed subtree and
// reports lostpointercapture on the document after the removal finishes.
func (e *documentLoop) PointerCaptureLeaving(subtree dom.Node) {
	if e.synthesizer == nil {
		return
	}

	lost := e.synthesizer.CaptureLeaving(subtree)
	if lost == nil {
		return
	}

	e.Post(func() { internaldom.Fire(e.document, lost) })
}

func (e *documentLoop) ShowPopover(el dom.Element, opts dom.PopoverOptions) error {
	return e.popovers.ShowPopover(el, opts)
}

func (e *documentLoop) HidePopover(el dom.Element) error {
	return e.popovers.HidePopover(el)
}

func (e *documentLoop) TogglePopover(
	el dom.Element,
	opts dom.TogglePopoverOptions,
) (bool, error) {
	return e.popovers.TogglePopover(el, opts)
}

func (e *documentLoop) IsPopoverOpen(el dom.Element) bool {
	return e.popovers.IsPopoverOpen(el)
}

func (e *documentLoop) PopoverSource(el dom.Element) dom.Element {
	return e.popovers.PopoverSource(el)
}

func (e *documentLoop) PopoverLeaving(subtree dom.Node) {
	e.popovers.PopoverLeaving(subtree)
}

// New creates a Terminal configured with the given backend and options.
//
// Call Terminal.Run to start the event loop (blocking), or call Terminal.Frame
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

	doc := NewDocument()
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

	storage := new(internaldom.Target)
	internaldom.BindOwner(storage, e.loop.AssertInTask)
	e.listeners = storage
	e.renderView.MediaDependent = term.HasMediaRules
	e.renderView.SetViewportSize(geom.SizeAs[float32](b.Size()))

	if d := internaldom.AsDirty(e.document); d != nil {
		d.MarkNeedsSync()
	}
	e.focusManager = focus.NewManager(
		e.document,
		func(n dom.Node) bool { return e.layout.IsRendered(n) },
	)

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
		AnchorNames:      termAnchorNames,
		InvokeCallback:   e.loop.Invoke,
		RequestFrame:     e.RequestFrame,
		Now:              e.Now,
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
		Driver:          e,
		Runner:          e.pipeline,
		Clock:           e,
		Pacer:           e,
		Preparation:     e,
		TaskContext:     scheduler.WithTask(e.scheduler.Context(), e.scheduler),
		Scheduler:       e.scheduler,
		MacroTaskBudget: macroTaskBudget,
	}
	e.loop.SetDone(e.closeCh)
	e.realm = internaldom.HostRealm(e, e.loop.DispatchState, e.loop.ScheduleTimeout)
	provider := opts.Clipboard
	if provider == nil {
		provider = &ClipboardProxy{e: e}
	}

	e.closeWatchers = engine.NewCloseWatcherManager(e.loop.AssertInTask)
	e.popovers = engine.NewPopoverManager(engine.PopoverConfig{
		AssertInTask: e.loop.AssertInTask,
		PostMacro:    e.PostMacro,
	})
	clipboardTarget := e.NewEventTarget()

	e.clipboard.provider = provider
	e.clipboard.host = internalclip.NewHost(internalclip.HostConfig{
		Provider: provider,
		Loop:     e.scheduler,
		Target:   clipboardTarget,
		Policy:   opts.ClipboardPolicy,
		Now:      e.clock.Now,
		Dispatch: func(ev dom.Event) {
			internaldom.FireLocal(e.loop.DispatchState(), ev, clipboardTarget)
		},
	})
	e.focusManager.BindHost(&documentLoop{
		Terminal: e,
		Changes:  &e.loop,
		Manager:  e.focusManager,
	})
	internaldom.SetDocumentFocus(e.document, true)
	e.clipboard.host.SyncFocus(true)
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
	e.drag = engine.DragSession{
		Document:  e.document,
		Hit:       e.dragHit,
		Bounds:    e.dragBounds,
		Threshold: dragThreshold,
	}

	e.document.AddEventListener(event.EventSelectionChange, func(ev event.Event) {
		if e.renderView != nil {
			e.renderView.MarkDirty(render.DirtyPaint)
		}
		e.RequestFrame()
	})
	e.document.AddEventListener(event.EventCompositionEnd, func(ev event.Event) {
		e.synthesizer.ComposingEnded(ev.Target())
	})

	return e
}

// RenderView returns the root render object owned by this terminal.
func (e *Terminal) RenderView() *render.RenderView { return e.renderView }

// ViewportSize returns the terminal viewport in cells on the terminal loop,
// or the zero size before layout exists.
func (e *Terminal) ViewportSize() geom.Size {
	e.loop.AssertInTask()
	if e.layout == nil {
		return geom.Size{}
	}

	return e.layout.ViewportSize()
}

// Document returns the logical document root.
func (e *Terminal) Document() dom.Document { return e.document }

// NewCloseWatcher creates a watcher for the terminal's close requests.
func (e *Terminal) NewCloseWatcher(opts dom.CloseWatcherOptions) dom.CloseWatcher {
	return e.closeWatchers.New(e, opts)
}

// NewResizeObserver creates an observer of element sizes in the terminal.
func (e *Terminal) NewResizeObserver(cb dom.ResizeObserverCallback) dom.ResizeObserver {
	return e.pipeline.NewResizeObserver(cb)
}

// NewIntersectionObserver creates an observer of element visibility in the
// terminal.
func (e *Terminal) NewIntersectionObserver(
	cb dom.IntersectionObserverCallback,
	options dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	return e.pipeline.NewIntersectionObserver(cb, options)
}

// NewMutationObserver creates an observer of the terminal's document.
func (e *Terminal) NewMutationObserver(cb dom.MutationCallback) dom.MutationObserver {
	return internaldom.NewMutationObserver(e.document, cb)
}

// PaintEngine returns the internal paint engine.
func (e *Terminal) PaintEngine() *paint.PaintEngine { return e.paintEngine }

// IsInline reports whether inline mode is enabled.
func (e *Terminal) IsInline() bool { return e.inline }

// Mount replaces the document body with an imperative tree and resets the
// focus scope. Appending to the existing body does neither.
func (e *Terminal) Mount(root dom.Element) {
	internaldom.SetBody(e.document, root)
	e.focusManager.ResetScope()
}

var _ dom.Host = (*Terminal)(nil)

func (e *Terminal) DispatchEvent(ev event.Event) bool {
	e.loop.AssertInTask()
	return internaldom.DispatchLocal(e.loop.DispatchState(), ev, e)
}

// FocusedTarget returns the currently focused event target, or nil.
// It satisfies the event.FocusReader interface.
func (e *Terminal) FocusedTarget() event.EventTarget {
	if e.focusManager == nil {
		return nil
	}

	if el := e.document.ActiveElement(); e.document.IsElementFocused(el) {
		return el
	}

	return nil
}

// Tracer returns the terminal's active tracer, or nil if profiling is disabled.
func (e *Terminal) Tracer() *trace.Tracer {
	return e.pipeline.Tracer.Load()
}

// WithProfiler enables or disables the terminal's built-in profiler.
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

// MoveCaret moves the caret, shifting focus spatially at a boundary.
// It returns true if focus moved.
func (e *Terminal) MoveCaret(dir dom.Direction) bool {
	defer e.RequestFrame()

	current := e.FocusedTarget()
	if caret, ok := current.(dom.SpatialCaret); ok && !caret.MoveCaret(dir) {
		return false
	}
	if !e.focusManager.NavigateFocus(dir) {
		return false
	}
	if caret, ok := e.FocusedTarget().(dom.SpatialCaret); ok {
		caret.ResetCaret(dir)
	}

	return true
}

func (e *Terminal) HitTest(x, y int) event.EventTarget {
	return e.layout.HitTest(float32(x), float32(y))
}

// Caps returns the terminal capability snapshot probed at startup.
func (e *Terminal) Caps() backend.Caps { return e.caps }

// Scheduler returns the terminal's task scheduler.
func (e *Terminal) Scheduler() terminal.Scheduler { return e.scheduler }

// Cursor returns the CursorController that widgets use to drive cursor state.
func (e *Terminal) Cursor() terminal.Cursor {
	return &CursorController{host: e}
}

// SetMouseMode configures the mouse-event level. The backend toggles the
// relevant terminal protocol; the app carries the policy.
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

// AriaNotify drops the announcement; terminals have no accessibility bridge.
func (e *Terminal) AriaNotify(string, dom.AriaNotifyOptions) {}

func (e *Terminal) RequestAnimationFrame(fn func(time.Time)) func() {
	return e.loop.RequestAnimationFrame(fn)
}

var _ engine.InputHandler[backend.RawEvent] = (*Terminal)(nil)
var _ engine.FrameDriver = (*Terminal)(nil)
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

// OnStop is shorthand for AddEventListener(event.EventStop, ...).
func (e *Terminal) OnStop(fn func()) {
	e.AddEventListener(event.EventStop, func(event.Event) { fn() })
}

// OnClose is shorthand for AddEventListener(event.EventClose, ...).
func (e *Terminal) OnClose(fn func()) {
	e.AddEventListener(event.EventClose, func(event.Event) { fn() })
}

// OnStop registers cleanup from any goroutine. The loop runs hooks in task
// scope so they can mutate the DOM. After shutdown the caller runs fn inline.
func (e *documentLoop) OnStop(fn func()) {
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

// cursorRecord duplicates the backend-internal state for tracking changes in the terminal.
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

// inlineRootOffset is the origin of the main document tree. Inline mode
// anchors the bottom of the tree to the bottom of the viewport. It never reads
// the view's own offset, which the pipeline sets from this value, so repeated
// calls give the same answer.
func (e *Terminal) inlineRootOffset() layout.Point {
	root := e.renderView
	if root == nil || !e.inline {
		return layout.Point{}
	}

	viewport := root.ViewportSize()
	frag := root.Fragment()
	if viewport.Height <= 0 || frag == nil {
		return layout.Point{}
	}

	overflow := frag.Size.Height - layout.Unit(viewport.Height)

	return layout.Point{Y: -max(0, overflow)}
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
	for _, layer := range root.Layers() {
		e.paintEngine.PaintFragment(nil, layer.Fragment(), layer.Offset(), fb)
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

	for overlay := range internaldom.TopLayer(e.document) {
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

// HasPendingTasks reports whether the terminal's scheduler has any queued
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
		internaldom.SetDocumentFocus(e.document, false)
		e.clipboard.host.SyncFocus(false)
		for _, fn := range hooks {
			fn()
		}

		e.loop.DispatchHost(e, event.New(event.EventStop, event.Init{}))
		e.loop.DispatchHost(e, event.New(event.EventClose, event.Init{}))
	})
	e.loop.ClearRAF()
	e.loop.ClearTimeouts()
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

// Run starts the terminal's main event loop. It blocks until Stop is called,
// ctx is canceled, or the backend signals exit. A callback panic propagates
// after the app stops and restores the terminal.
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

func (e *Terminal) dispatchEvent(result internalevent.Result) {
	defer e.syncDragGhost()

	target := result.Destination
	switch evt := result.Event.(type) {
	case *event.PointerEvent:
		if e.drag.Handle(evt) {
			return
		}
		e.dispatchPointerEvent(evt, target)
	case *event.MouseEvent:
		deliver := !e.synthesizer.SuppressedMouse(result)
		if deliver && e.drag.Handle(evt) {
			e.finishDragPress(evt)

			return
		}
		e.dispatchMouseEvent(evt, target, deliver)
	case *event.WheelEvent:
		e.dispatchWheelEvent(evt, target)
	case *event.KeyEvent:
		if e.drag.Handle(evt) {
			return
		}
		e.dispatchKeyEvent(evt, target)
	case *event.ColorSchemeEvent:
		e.handleColorScheme(evt)
	case *event.ResizeEvent:
		e.handleResize(evt)
	case *event.WindowFocusEvent:
		e.loop.DispatchHost(e, evt)
	case *terminal.ProgramStatusSupportEvent:
		e.caps.ProgramStatus = true
		e.loop.DispatchHost(e, evt)
	case *event.CompositionEvent:
		e.dispatchCompositionEvent(result, evt)
	default:
		if target == nil {
			target = e.document
		}
		if node, ok := target.(dom.Node); ok {
			internaldom.Fire(node, evt)
		} else {
			e.loop.DispatchHost(target, evt)
		}
	}
}

// dispatchCompositionEvent dispatches one input method event. A canceled
// session is skipped, the target commits or restores its text before
// compositionend reaches listeners, and a prevented compositionstart cancels
// the session.
func (e *Terminal) dispatchCompositionEvent(
	result internalevent.Result,
	evt *event.CompositionEvent,
) {
	node, ok := result.Destination.(dom.Node)
	if !ok || e.synthesizer.SuppressedComposition(result) {
		return
	}

	internalevent.FinishComposition(result)
	internaldom.Fire(node, evt)

	if evt.Type() == event.EventCompositionStart && evt.DefaultPrevented() {
		e.synthesizer.CancelComposition()
	}
}

func (e *Terminal) processRawEvent(raw backend.RawEvent) {
	if e.handleClipboardInput(raw) {
		return
	}

	var lastKeyDown *event.KeyEvent
	for _, result := range e.processInput(raw) {
		ev := result.Event
		if ke, ok := ev.(*event.KeyEvent); ok && ke.Type() == event.EventKeyDown {
			lastKeyDown = ke
		}
		if lastKeyDown != nil && lastKeyDown.DefaultPrevented() {
			continue
		}
		e.dispatchEvent(result)
	}
}

func (e *Terminal) dispatchWheelEvent(ev *event.WheelEvent, target event.EventTarget) {
	if target == nil {
		return
	}
	if node, ok := target.(dom.Node); ok {
		ev.DeltaMode = event.DeltaLine
		e.setLocalMouseCoords(&ev.MouseEvent, node)
		e.dispatchPathBuf = nodeAncestorPathBuf(node, e.dispatchPathBuf)
		e.scrollablesBuf = e.resolveScrollablesBuf(e.dispatchPathBuf, e.scrollablesBuf)
		engine.DispatchWheel(e.document, ev, e.dispatchPathBuf, e.scrollablesBuf)
		e.scrollbars.RefreshHover(
			ev.Screen.X, ev.Screen.Y, e.layout.HitTestScrollbar, e.RenderObject,
		)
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
		return engine.DefaultScroller(el)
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

// dispatchPointerEvent dispatches one pointer event through the same path a
// compatibility mouse event takes. Enter and leave reach only their element.
// A prevented pointerdown holds back the compatibility mouse events of the
// press.
func (e *Terminal) dispatchPointerEvent(ev *event.PointerEvent, target event.EventTarget) {
	if engine.GrantsUserActivation(ev) {
		e.closeWatchers.NotifyUserActivation()
	}

	toDocument := ev.Type() == event.EventPointerUp || ev.Type() == event.EventLostPointerCapture
	if target == nil && toDocument && e.document != nil {
		internaldom.Dispatch(e.document, ev, nodeAncestorPath(e.document))

		return
	}

	node, ok := target.(dom.Node)
	if !ok {
		return
	}

	e.setLocalMouseCoords(&ev.MouseEvent, node)

	path := []event.EventTarget{node}
	if ev.Bubbles() {
		path = nodeAncestorPath(node)
	}

	if ev.Type() == event.EventPointerDown {
		e.popovers.LightDismissDown(node)
	}

	internaldom.Dispatch(e.document, ev, path)

	if ev.Type() == event.EventPointerUp {
		e.popovers.LightDismissUp(node)
	}

	if ev.Type() == event.EventPointerDown && ev.DefaultPrevented() {
		e.synthesizer.SuppressCompatMouse()
	}
}

// dispatchMouseEvent delivers one mouse event. A compatibility event held
// back by a prevented pointerdown (deliver is false) still updates the hover
// and active state but reaches no listener and runs no default action.
func (e *Terminal) dispatchMouseEvent(
	ev *event.MouseEvent,
	target event.EventTarget,
	deliver bool,
) {
	if deliver && engine.GrantsUserActivation(ev) {
		e.closeWatchers.NotifyUserActivation()
	}

	if ev.Type() == event.EventMouseUp && ev.Button == event.ButtonLeft {
		e.clearActiveElements()
	}

	if target == nil {
		if ev.Type() == event.EventMouseUp && e.document != nil && deliver {
			internaldom.Dispatch(e.document, ev, nodeAncestorPath(e.document))
			e.selectionDrag.Handle(e.document, e.layout, nil, ev)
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
			e.activatePath(node)
		}
	}

	if !deliver {
		return
	}

	var path []event.EventTarget
	if ev.Type() == event.EventMouseEnter || ev.Type() == event.EventMouseLeave {
		path = []event.EventTarget{node}
	} else {
		path = nodeAncestorPath(node)
	}

	internaldom.Dispatch(e.document, ev, path)
	e.selectionDrag.Handle(e.document, e.layout, node, ev)
	e.drag.Press(node, ev)

	// Move focus to the clicked node if it is focusable and the event
	// was a mousedown that was not cancelled by a listener. Focus on
	// mousedown (not click) matches browser behaviour: the element
	// becomes focused as soon as the button is pressed, so that key
	// events fired before the button is released already land on the
	// right target. Listeners may call ev.PreventDefault() on the
	// mousedown to opt out.
	if ev.Type() != event.EventMouseDown || ev.Button != event.ButtonLeft || ev.DefaultPrevented() {
		return
	}
	for cur := node; cur != nil; cur = cur.Parent() {
		if el, ok := cur.(dom.Element); ok && e.focusManager.SetFocus(el, focus.ReasonPointer) {
			return
		}
	}
	e.focusManager.Blur()
}

// dragThreshold is the pointer travel in cells that turns a press on a
// draggable element into a drag.
const dragThreshold float32 = 1

// dragHit resolves a viewport point for the drag session.
func (e *Terminal) dragHit(at geom.Point) dom.Node {
	node, _ := e.HitTest(int(at.X), int(at.Y)).(dom.Node)

	return node
}

// dragBounds returns the viewport border box of el for the drag preview.
func (e *Terminal) dragBounds(el dom.Element) (geom.Rect, bool) {
	return e.layout.BoundingClientRect(el)
}

// syncDragGhost mirrors the drag preview onto the render view and asks for a
// frame while it is shown or has just gone, so it follows the pointer
// without layout work.
func (e *Terminal) syncDragGhost() {
	if e.layout == nil {
		return
	}

	shown := e.layout.SyncDragGhost(e.renderView, &e.drag)
	if shown || e.ghostShown {
		e.RequestFrame()
	}

	e.ghostShown = shown
}

// finishDragPress clears the pressed state a drag that ended at mouse up
// leaves behind, since the mouse up never reached the normal path.
func (e *Terminal) finishDragPress(ev *event.MouseEvent) {
	if ev.Type() == event.EventMouseUp && ev.Button == event.ButtonLeft {
		e.clearActiveElements()
	}
}

func (e *Terminal) activatePath(node dom.Node) {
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

func (e *Terminal) resolveScrollablesBuf(
	path []event.EventTarget,
	buf []event.Scrollable,
) []event.Scrollable {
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
	return internaldom.AppendEventPath(buf[:0], n)
}

func (e *Terminal) dispatchKeyEvent(ev *event.KeyEvent, target event.EventTarget) {
	focused, ok := target.(dom.Node)
	autoFocus := ev.Type() == event.EventKeyDown && !ev.IsComposing && !ev.DefaultPrevented()
	_, isClip := internalevent.ClipboardActionForTerminalKey(ev.Key)
	if !ok && autoFocus && !isClip && !ev.MatchString("tab", "shift+tab") &&
		e.focusManager.FocusNext() {
		focused, _ = e.FocusedTarget().(dom.Node)
	}

	var path []event.EventTarget
	if focused != nil {
		path = nodeAncestorPath(focused)
	} else {
		path = []event.EventTarget{e.document}
	}

	if engine.GrantsUserActivation(ev) {
		e.closeWatchers.NotifyUserActivation()
	}

	internaldom.Dispatch(e.document, ev, path)
	if ev.Type() == event.EventKeyDown && !ev.IsComposing && !ev.DefaultPrevented() {
		e.handleDefaultKeyAction(ev)

		if ev.MatchString("escape") {
			e.closeWatchers.RequestCloseTop()
		}

		if action, ok := internalevent.ClipboardActionForTerminalKey(ev.Key); ok {
			e.runClipboardAction(action, "", false)
		}
	}
}

// ColorScheme returns the effective scheme used for media queries and painting.
func (e *Terminal) ColorScheme() style.ColorScheme { return e.colorScheme }

// SetColorSchemePreference overrides detection during setup or on the host loop.
// PreferenceSystem restores the most recently detected terminal scheme.
func (e *Terminal) SetColorSchemePreference(pref theme.Preference) {
	e.loop.AssertInTask()
	e.preference = pref
	e.resolveColorScheme()
}

func (e *Terminal) handleColorScheme(ev *event.ColorSchemeEvent) {
	e.caps.ColorScheme = ev.Scheme
	e.resolveColorScheme()
}

func (e *Terminal) resolveColorScheme() {
	next := e.preference.Resolve(e.caps.ColorScheme)
	if next == e.colorScheme {
		return
	}

	e.colorScheme = next
	e.renderView.MarkDirty(render.DirtyPaint)
	e.renderView.InvalidateMediaStyles()
	e.loop.DispatchHost(e, event.NewColorSchemeEvent(next))
	e.RequestFrame()
}

func (e *Terminal) handleResize(ev *event.ResizeEvent) {
	viewport := geom.Size{Width: ev.Width, Height: ev.Height}
	cells := geom.SizeAs[int](viewport)
	e.backend.Resize(cells)
	e.renderView.SetViewportSize(viewport)
	if e.document != nil {
		e.loop.DispatchHost(e, ev)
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

	overlays := e.renderView.TopLayer()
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
	offset := e.renderView.Offset()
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
		e.focusManager.FocusNext()
	case ev.MatchString("shift+tab"):
		e.focusManager.FocusPrev()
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
	e.loop.AssertInTask()
	if e.layout == nil {
		return
	}
	if bounds, found := e.layout.BoundingClientRect(target); found {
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

// termAnchorNames reports the CSS anchor-name and position-anchor of ro.
func termAnchorNames(ro render.Object) (anchorName, positionAnchor string) {
	c, _ := ro.Computed().(*style.Computed)
	if c == nil || !c.Anchor.IsSet() {
		return "", ""
	}

	data := c.Anchor.Value()

	return data.AnchorName, data.PositionAnchor
}
