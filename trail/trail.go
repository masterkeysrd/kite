package trail

import (
	"bytes"
	"context"
	"io"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/backend/uv"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/ui"
)

type options struct {
	backend      backend.Backend
	engineOpts   term.Options
	ctrlCExit    bool
	interceptLog bool
}

// Option configures a trail Instance.
type Option func(*options)

// WithBackend specifies a custom backend (e.g. mock.New for testing).
func WithBackend(b backend.Backend) Option {
	return func(o *options) {
		o.backend = b
	}
}

// WithEngineOptions supplies custom term.Options.
func WithEngineOptions(opts term.Options) Option {
	return func(o *options) {
		o.engineOpts = opts
	}
}

// WithCtrlCExit enables or disables automatic exit when Ctrl+C is pressed.
func WithCtrlCExit(enabled bool) Option {
	return func(o *options) {
		o.ctrlCExit = enabled
	}
}

// WithInterceptLog redirects standard log output (log.Default()) above the inline frame during Run.
func WithInterceptLog(enabled bool) Option {
	return func(o *options) {
		o.interceptLog = enabled
	}
}

// ScrollbackEntry records a permanent scrollback flush emitted above the active
// inline frame.
type ScrollbackEntry struct {
	Seq    uint64
	Time   time.Time
	Source string
	Lines  []string
}

// State is a read-only telemetry snapshot of a trail Instance.
type State struct {
	Running       bool
	Exiting       bool
	InterceptLog  bool
	LiveHeight    int
	ViewportWidth int
	TotalFlushes  uint64
	TotalLines    uint64
}

type scrollbackSub struct {
	id uint64
	fn func(ScrollbackEntry)
}

// Instance manages the lifecycle of an inline trail application.
type Instance struct {
	eng          *term.Engine
	container    dom.Element
	root         *kitex.Root
	doneCh       chan struct{}
	runOnce      sync.Once
	runErr       error
	running      atomic.Bool
	interceptLog bool

	exitErr error
	exiting bool
	exitMu  sync.Mutex

	scrollbackMu     sync.RWMutex
	scrollbackNextID uint64
	scrollbackSubs   []scrollbackSub
	scrollbackSubCnt atomic.Int64

	totalFlushes  atomic.Uint64
	totalLines    atomic.Uint64
	liveHeight    atomic.Int64
	viewportWidth atomic.Int64
}

// Compile-time check that Instance implements AppHandle.
var _ AppHandle = (*Instance)(nil)

// Engine returns the underlying Kite Engine.
func (inst *Instance) Engine() *term.Engine {
	return inst.eng
}

// Container returns the root DOM element that hosts the live inline frame.
func (inst *Instance) Container() dom.Element {
	return inst.container
}

// InspectState returns a thread-safe, read-only telemetry snapshot of the instance.
func (inst *Instance) InspectState() State {
	inst.exitMu.Lock()
	exiting := inst.exiting
	inst.exitMu.Unlock()

	return State{
		Running:       inst.running.Load(),
		Exiting:       exiting,
		InterceptLog:  inst.interceptLog,
		LiveHeight:    int(inst.liveHeight.Load()),
		ViewportWidth: int(inst.viewportWidth.Load()),
		TotalFlushes:  inst.totalFlushes.Load(),
		TotalLines:    inst.totalLines.Load(),
	}
}

// OnScrollback registers an observer invoked whenever permanent scrollback output
// is flushed via Static, Println, LogWriter, or InsertAbove. The returned function
// unregisters the observer and is safe to call multiple times. When no observers
// are registered, scrollback emission performs zero allocations.
func (inst *Instance) OnScrollback(fn func(ScrollbackEntry)) func() {
	if fn == nil {
		return func() {}
	}
	inst.scrollbackMu.Lock()
	inst.scrollbackNextID++
	id := inst.scrollbackNextID
	inst.scrollbackSubs = append(inst.scrollbackSubs, scrollbackSub{id: id, fn: fn})
	inst.scrollbackSubCnt.Add(1)
	inst.scrollbackMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			inst.scrollbackMu.Lock()
			for i, sub := range inst.scrollbackSubs {
				if sub.id == id {
					inst.scrollbackSubs = append(inst.scrollbackSubs[:i], inst.scrollbackSubs[i+1:]...)
					inst.scrollbackSubCnt.Add(-1)
					break
				}
			}
			inst.scrollbackMu.Unlock()
		})
	}
}

func (inst *Instance) updateMetrics(measureContainer bool) {
	if inst.eng == nil {
		return
	}
	doc := inst.eng.Document()
	if doc == nil {
		return
	}
	layout := dom.LayoutOf(doc)
	if layout == nil {
		return
	}
	if vp := layout.ViewportSize(); vp.Width > 0 {
		inst.viewportWidth.Store(int64(vp.Width))
	}
	if measureContainer && inst.container != nil {
		if rect, ok := layout.GetBoundingClientRect(inst.container); ok {
			inst.liveHeight.Store(int64(rect.Size.Height))
		}
	}
}

func (inst *Instance) notifyScrollback(entry ScrollbackEntry) {
	inst.scrollbackMu.RLock()
	n := len(inst.scrollbackSubs)
	if n == 0 {
		inst.scrollbackMu.RUnlock()
		return
	}
	if n == 1 {
		fn := inst.scrollbackSubs[0].fn
		inst.scrollbackMu.RUnlock()
		fn(entry)
		return
	}
	var stackBuf [8]func(ScrollbackEntry)
	var fns []func(ScrollbackEntry)
	if n <= len(stackBuf) {
		fns = stackBuf[:n]
	} else {
		fns = make([]func(ScrollbackEntry), n)
	}
	for i, sub := range inst.scrollbackSubs {
		fns[i] = sub.fn
	}
	inst.scrollbackMu.RUnlock()

	for _, fn := range fns {
		fn(entry)
	}
}

func (inst *Instance) emitScrollbackText(source, text string) {
	lineCount := uint64(1 + strings.Count(text, "\n"))
	seq := inst.totalFlushes.Add(1)
	inst.totalLines.Add(lineCount)
	if inst.scrollbackSubCnt.Load() == 0 {
		return
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	inst.notifyScrollback(ScrollbackEntry{
		Seq:    seq,
		Time:   time.Now(),
		Source: source,
		Lines:  lines,
	})
}

func (inst *Instance) emitScrollbackDOM(source string, node dom.Node) {
	if node == nil {
		return
	}
	if inst.scrollbackSubCnt.Load() == 0 {
		lineCount := countNodeLines(node)
		if lineCount == 0 {
			return
		}
		inst.totalFlushes.Add(1)
		inst.totalLines.Add(uint64(lineCount))
		return
	}
	lines := extractNodeLines(node)
	if len(lines) == 0 {
		return
	}
	seq := inst.totalFlushes.Add(1)
	inst.totalLines.Add(uint64(len(lines)))
	inst.notifyScrollback(ScrollbackEntry{
		Seq:    seq,
		Time:   time.Now(),
		Source: source,
		Lines:  lines,
	})
}

func (inst *Instance) insertAboveDOM(node dom.Node, source string) {
	if node == nil {
		return
	}
	inst.eng.InsertAbove(node)
	inst.emitScrollbackDOM(source, node)
}

func isInlineElement(n dom.Node) bool {
	if n == nil {
		return false
	}
	if n.Kind() == dom.KindText || n.NodeName() == "span" {
		return true
	}
	if rs, ok := n.(interface{ RawStyle() style.Style }); ok {
		if d := rs.RawStyle().DisplayOpt(); d.IsSet() {
			switch d.Value() {
			case style.DisplayInline, style.DisplayInlineBlock, style.DisplayInlineFlex:
				return true
			}
		}
	}
	return false
}

func isRowContainer(n dom.Node) bool {
	if isInlineElement(n) {
		return true
	}
	if rs, ok := n.(interface{ RawStyle() style.Style }); ok {
		if dir := rs.RawStyle().FlexDirectionOpt(); dir.IsSet() {
			if dir.Value() == style.FlexRow || dir.Value() == style.FlexRowReverse {
				return true
			}
		}
	}
	return false
}

func extractNodeLines(node dom.Node) []string {
	var lines []string
	var cur strings.Builder
	var hasCur bool
	collectNodeLines(node, &lines, &cur, &hasCur, false)
	if hasCur {
		lines = append(lines, cur.String())
	}
	return lines
}

func collectNodeLines(n dom.Node, lines *[]string, cur *strings.Builder, hasCur *bool, inRow bool) {
	if n == nil {
		return
	}
	if n.Kind() == dom.KindText {
		tn, ok := n.(dom.TextNode)
		if !ok {
			return
		}
		data := tn.Data()
		if data == "" {
			return
		}
		for {
			idx := strings.IndexByte(data, '\n')
			if idx < 0 {
				cur.WriteString(strings.TrimRight(data, "\r"))
				*hasCur = true

				break
			}
			cur.WriteString(strings.TrimRight(data[:idx], "\r"))
			*lines = append(*lines, cur.String())
			cur.Reset()
			*hasCur = false
			data = data[idx+1:]
			if data != "" {
				*hasCur = true
			}
		}
		return
	}

	childInline := isInlineElement(n)
	if !inRow && !childInline && *hasCur {
		*lines = append(*lines, cur.String())
		cur.Reset()
		*hasCur = false
	}

	rowChildren := isRowContainer(n)
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		collectNodeLines(child, lines, cur, hasCur, rowChildren)
	}

	if !inRow && !childInline && *hasCur {
		*lines = append(*lines, cur.String())
		cur.Reset()
		*hasCur = false
	}
}

func countNodeLines(node dom.Node) int {
	var count int
	var hasCur bool
	countNodeLinesWalk(node, &count, &hasCur, false)
	if hasCur {
		count++
	}
	return count
}

func countNodeLinesWalk(n dom.Node, count *int, hasCur *bool, inRow bool) {
	if n == nil {
		return
	}
	if n.Kind() == dom.KindText {
		tn, ok := n.(dom.TextNode)
		if !ok {
			return
		}
		data := tn.Data()
		if data == "" {
			return
		}
		for {
			idx := strings.IndexByte(data, '\n')
			if idx < 0 {
				*hasCur = true

				break
			}
			*count++
			*hasCur = false
			data = data[idx+1:]
			if data != "" {
				*hasCur = true
			}
		}
		return
	}

	childInline := isInlineElement(n)
	if !inRow && !childInline && *hasCur {
		*count++
		*hasCur = false
	}

	rowChildren := isRowContainer(n)
	for child := n.FirstChild(); child != nil; child = child.NextSibling() {
		countNodeLinesWalk(child, count, hasCur, rowChildren)
	}

	if !inRow && !childInline && *hasCur {
		*count++
		*hasCur = false
	}
}

// Exit signals the application to exit with an optional error.
func (inst *Instance) Exit(err error) {
	inst.exitMu.Lock()
	if inst.exitErr == nil && err != nil {
		inst.exitErr = err
	}
	inst.exiting = true
	if !inst.running.Load() {
		select {
		case <-inst.doneCh:
		default:
			close(inst.doneCh)
		}
	}
	inst.exitMu.Unlock()
	inst.eng.RequestFrame()
}

type logWriter struct {
	inst *Instance
	mu   sync.Mutex
	buf  []byte
}

func (w *logWriter) Write(p []byte) (n int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.buf = append(w.buf, p...)
	for {
		idx := bytes.IndexByte(w.buf, '\n')
		if idx < 0 {
			break
		}
		line := string(bytes.TrimRight(w.buf[:idx], "\r"))
		w.buf = w.buf[idx+1:]
		if line != "" {
			w.inst.insertAboveText(line, "log")
		}
	}
	return len(p), nil
}

// LogWriter returns an io.Writer adapter that splits written bytes into lines
// and writes them permanently into the terminal scrollback above the active frame.
func (inst *Instance) LogWriter() io.Writer {
	return &logWriter{inst: inst}
}

// Run executes the application event loop until context cancellation or Exit.
func (inst *Instance) Run(ctx context.Context) error {
	inst.runOnce.Do(func() {
		inst.running.Store(true)
		if inst.interceptLog {
			origWriter := log.Default().Writer()
			lw := inst.LogWriter()
			log.Default().SetOutput(lw)
			defer log.Default().SetOutput(origWriter)
		}
		defer func() {
			inst.running.Store(false)
			select {
			case <-inst.doneCh:
			default:
				close(inst.doneCh)
			}
		}()

		err := inst.eng.Run(ctx)
		inst.exitMu.Lock()
		if inst.exitErr != nil {
			inst.runErr = inst.exitErr
		} else {
			inst.runErr = err
		}
		inst.exitMu.Unlock()
	})

	<-inst.doneCh
	return inst.runErr
}

// WaitUntilExit blocks until the trail application completes and returns its exit error.
func (inst *Instance) WaitUntilExit() error {
	<-inst.doneCh
	inst.exitMu.Lock()
	defer inst.exitMu.Unlock()
	if inst.runErr != nil {
		return inst.runErr
	}
	return inst.exitErr
}

// Rerender updates the root component tree with a new kitex.Node.
func (inst *Instance) Rerender(app kitex.Node) {
	wrapped := appContext.Provider(inst, app)
	if inst.running.Load() {
		inst.eng.Post(func() {
			inst.root.Render(wrapped)
			inst.eng.RequestFrame()
		})
		inst.eng.RequestFrame()
	} else {
		inst.root.Render(wrapped)
		inst.eng.RequestFrame()
	}
}

// Clear clears the terminal and scrollback, then repaints the mounted app
// from the top of the terminal without resetting component state.
func (inst *Instance) Clear() {
	if inst.running.Load() {
		inst.eng.Post(inst.eng.Clear)
		inst.eng.RequestFrame()
	} else {
		inst.eng.Clear()
	}
}

// Unmount unmounts the root VDOM tree (running effect cleanups) and exits the application.
func (inst *Instance) Unmount() {
	if inst.running.Load() {
		inst.eng.Post(func() {
			inst.root.Unmount()
			inst.Exit(nil)
		})
		inst.eng.RequestFrame()
	} else {
		inst.root.Unmount()
		inst.Exit(nil)
	}
}

// Frame runs a render pipeline pass and drains any follow-up pending tasks
// (such as passive effects queued during reconciliation), useful in headless tests.
func (inst *Instance) Frame() {
	const maxFramePasses = 16
	inst.eng.Frame()
	for range maxFramePasses - 1 {
		select {
		case <-inst.eng.Done():
			return
		default:
		}
		if !inst.eng.HasPendingTasks() {
			break
		}
		inst.eng.Frame()
	}
}

// InsertAbove renders a kitex node into a temporary container and permanently
// flushes it to the terminal scrollback above the active inline frame.
func (inst *Instance) InsertAbove(node kitex.Node) {
	inst.insertAboveKitex(node, "insert")
}

func (inst *Instance) insertAboveKitex(node kitex.Node, source string) {
	if node == nil {
		return
	}
	renderNode := func() {
		doc := dom.NewDocument()
		container := element.NewBox(doc)
		wrapped := appContext.Provider(inst, node)
		root := ui.CreateRoot(container)
		defer root.Unmount()
		root.Render(wrapped)
		inst.insertAboveDOM(container, source)
	}

	if inst.running.Load() || kitex.UseHost() != nil {
		inst.eng.Post(renderNode)
		inst.eng.RequestFrame()
	} else {
		renderNode()
	}
}

func (inst *Instance) insertAboveText(text, source string) {
	node := ui.Box(ui.BoxProps{}, kitex.Text(text))
	renderNode := func() {
		doc := dom.NewDocument()
		container := element.NewBox(doc)
		wrapped := appContext.Provider(inst, node)
		root := ui.CreateRoot(container)
		defer root.Unmount()
		root.Render(wrapped)
		inst.eng.InsertAbove(container)
		inst.emitScrollbackText(source, text)
	}

	if inst.running.Load() || kitex.UseHost() != nil {
		inst.eng.Post(renderNode)
		inst.eng.RequestFrame()
	} else {
		renderNode()
	}
}

// Println writes a text line above the inline frame.
func (inst *Instance) Println(text string) {
	inst.insertAboveText(text, "println")
}

func (inst *Instance) Root(app kitex.Node) kitex.Node { return appContext.Provider(inst, app) }

func Attach(eng *term.Engine, container dom.Element) *Instance {
	inst := newInstance(eng, container)
	inst.running.Store(true)
	eng.AddEventListener(event.EventStop, func(event.Event) {
		inst.exitMu.Lock()
		defer inst.exitMu.Unlock()
		inst.running.Store(false)
		select {
		case <-inst.doneCh:
		default:
			close(inst.doneCh)
		}
	})
	return inst
}

func newInstance(eng *term.Engine, container dom.Element) *Instance {
	inst := &Instance{
		eng:       eng,
		container: container,
		root:      ui.CreateRoot(container),
		doneCh:    make(chan struct{}),
	}

	inst.updateMetrics(false)
	if container != eng.Document().Body() {
		eng.AddEventListener(event.EventStop, func(event.Event) { inst.root.Unmount() })
	}

	exitDrainFrames := 0
	eng.OnFrameRendered(func() {
		inst.updateMetrics(true)
		inst.exitMu.Lock()
		exiting := inst.exiting
		inst.exitMu.Unlock()
		if !exiting {
			return
		}
		const maxExitDrainFrames = 16
		if eng.HasPendingTasks() && exitDrainFrames < maxExitDrainFrames {
			exitDrainFrames++
			eng.RequestFrame()
			return
		}
		eng.Stop()
	})

	return inst
}

// New initializes an inline trail Instance for the given root app component.
func New(app kitex.Node, opts ...Option) (*Instance, error) {
	cfg := options{
		ctrlCExit: true,
	}
	for _, opt := range opts {
		opt(&cfg)
	}

	b := cfg.backend
	if b == nil {
		var err error
		b, err = uv.New()
		if err != nil {
			return nil, err
		}
	}

	engOpts := cfg.engineOpts
	engOpts.Inline = true

	eng := term.New(b, term.WithOptions(engOpts))
	// The live frame tracks its content height rather than the viewport height.
	container := element.Box()
	eng.Mount(container)
	inst := newInstance(eng, container)
	inst.interceptLog = cfg.interceptLog
	inst.root.Render(inst.Root(app))

	// Drain the scheduled mount so Static reaches scrollback before New
	// returns. Keep the first live frame pending for the engine loop.
	inst.Frame()
	eng.RequestFrame()

	if cfg.ctrlCExit {
		eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
			if ke, ok := e.(*event.KeyEvent); ok {
				if ke.MatchString("ctrl+c") {
					inst.Exit(nil)
				}
			}
		})
	}

	return inst, nil
}

// Render initializes an inline trail application, starts its event loop in a background
// goroutine, and returns the running Instance.
func Render(ctx context.Context, app kitex.Node, opts ...Option) (*Instance, error) {
	inst, err := New(app, opts...)
	if err != nil {
		return nil, err
	}
	go func() {
		_ = inst.Run(ctx)
	}()
	return inst, nil
}

// Run creates a new Instance and executes its event loop.
func Run(ctx context.Context, app kitex.Node, opts ...Option) error {
	inst, err := New(app, opts...)
	if err != nil {
		return err
	}
	return inst.Run(ctx)
}
