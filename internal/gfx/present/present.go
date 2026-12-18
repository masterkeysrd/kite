package present

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
)

var errRendererClosed = &backend.BackendError{Err: errors.New("gfx: renderer closed")}

// Renderer runs uploads, drawing and teardown in FIFO order on one GPU
// goroutine. A platform window owns each drawn frame until completion.
type Renderer struct {
	// Observe wraps jobs before enqueue for a headless driver's idle accounting.
	Observe    func(func()) func()
	windows    int
	drv        gpu.Driver
	atlas      *gpu.DeviceAtlas
	openDevice func(backend.Window) (DeviceSurface, error)
	open       func(backend.Window) (gpu.Surface, error)

	qmu     sync.Mutex
	queue   []func()
	signal  chan struct{}
	running bool
	closing bool
	done    chan struct{}

	closeOnce sync.Once
	closeErr  error

	// Owned by the GPU goroutine.
	chains map[*Swapchain]struct{}
	quit   bool
}

// NewRenderer returns a renderer with no driver; call [Renderer.Bind] before
// the first frame.
func NewRenderer() *Renderer {
	return &Renderer{
		chains: map[*Swapchain]struct{}{},
		signal: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
}

// Bind sets the GPU driver and the function that opens one drawing surface
// per window. The function runs on the GPU goroutine.
func (r *Renderer) Bind(
	drv gpu.Driver,
	open func(backend.Window) (gpu.Surface, error),
) {
	r.drv, r.open = drv, open
	r.atlas = gpu.NewDeviceAtlas(2048)
}

// DeviceSurface is a surface with a private device. Closing it frees both.
type DeviceSurface interface {
	gpu.Surface
	gpu.Driver
}

// BindDevices opens a separate device and surface for each window on its
// first drawn frame. All devices still use the backend's one GPU goroutine.
func (r *Renderer) BindDevices(open func(backend.Window) (DeviceSurface, error)) {
	r.openDevice = open
}

// enqueue appends fn to the work queue and wakes the GPU goroutine, starting
// it on first use. It never blocks on the GPU and reports false once the
// renderer is closing.
func (r *Renderer) enqueue(fn func()) bool {
	r.qmu.Lock()
	if r.closing {
		r.qmu.Unlock()
		return false
	}
	if r.Observe != nil {
		fn = r.Observe(fn)
	}
	r.push(fn)
	r.qmu.Unlock()
	r.wakeLoop()
	return true
}

// push appends fn and starts the goroutine. The caller holds qmu.
func (r *Renderer) push(fn func()) {
	r.queue = append(r.queue, fn)
	if !r.running {
		r.running = true
		go r.run()
	}
}

func (r *Renderer) wakeLoop() {
	select {
	case r.signal <- struct{}{}:
	default:
	}
}

func (r *Renderer) run() {
	defer close(r.done)

	var batch []func()
	for !r.quit {
		r.qmu.Lock()
		if len(r.queue) == 0 {
			r.qmu.Unlock()
			<-r.signal

			continue
		}
		batch, r.queue = r.queue, batch[:0]
		r.qmu.Unlock()

		for _, fn := range batch {
			fn()
			if r.quit {
				break
			}
		}
		clear(batch)
	}
}

// openChain opens the drawing surface on the GPU goroutine.
func (r *Renderer) openChain(sc *Swapchain) (gpu.Surface, error) {
	if r.openDevice != nil {
		surf, err := r.openDevice(sc.win)
		if err != nil {
			return nil, err
		}
		sc.drv = surf
		r.chains[sc] = struct{}{}
		return surf, nil
	}
	sc.drv = r.drv
	if r.open == nil {
		return nil, &backend.BackendError{Err: errors.New("gfx: renderer has no driver")}
	}
	surf, err := r.open(sc.win)
	if err != nil {
		return nil, err
	}
	r.chains[sc] = struct{}{}
	return surf, nil
}

// Close finishes the queued work, frees every swapchain still open, then the
// driver, and stops the GPU goroutine. It is safe to call more than once.
func (r *Renderer) Close() error {
	r.closeOnce.Do(func() {
		r.qmu.Lock()
		r.closing = true
		r.push(r.shutdown)
		r.qmu.Unlock()
		r.wakeLoop()
		// Event loop rules, exception 3: Backend.Close joins the renderer
		// after all windows have closed. No presentation needs the app thread.
		<-r.done
	})
	return r.closeErr
}

// shutdown runs last on the GPU goroutine.
func (r *Renderer) shutdown() {
	var err error
	for sc := range r.chains {
		err = errors.Join(err, sc.closeSurface())
	}
	r.chains = map[*Swapchain]struct{}{}
	if r.drv != nil {
		err = errors.Join(err, r.drv.Close())
	}
	r.closeErr = err
	r.quit = true
}

// framePoolSize bounds the rotating list pool. Only one recording or drawing
// may own a list at a time.
const framePoolSize = 2

// Swapchain owns one window's drawing state. The GPU goroutine opens the
// surface for backdrop negotiation or the first frame, sizes it from the
// viewport and releases it when the window closes.
//
// BeginFrame and EndFrame run on the window's frame-loop goroutine and never
// wait for the GPU.
type Swapchain struct {
	r   *Renderer
	win presentingWindow
	lifecycle
	frameToken   *backend.RawBeginFrameEvent
	repaintToken *backend.RawBeginFrameEvent
	drawJob      func()
	drawing      *backend.DisplayList
	done         func(error)
	presented    func()

	mu       sync.Mutex
	answers  []*answerSlot
	pool     [framePoolSize]*backend.DisplayList
	busy     [framePoolSize]bool
	next     int
	active   *backend.DisplayList
	slot     int
	role     roleState
	awaiting bool
	err      error
	closed   bool

	closeErr error

	// Owned by the GPU goroutine.
	canvas        backend.Color
	atlas         *gpu.DeviceAtlas
	drv           gpu.Driver
	surf          gpu.Surface
	sized         bool
	width, height int
	scale         float32
}

var _ platform.ResizeTarget = (*Swapchain)(nil)

// NewSwapchain returns the swapchain of one window. Call [Swapchain.Attach]
// before the first frame.
func (r *Renderer) NewSwapchain() *Swapchain {
	c := &Swapchain{
		r:            r,
		frameToken:   &backend.RawBeginFrameEvent{},
		repaintToken: &backend.RawBeginFrameEvent{Repaint: true},
	}
	c.drawJob = func() {
		list := c.drawing
		c.drawing = nil
		c.renderJob(list)
	}

	return c
}

// WindowsClosed reports on the app thread whether all native closes have run.
func (r *Renderer) WindowsClosed() bool { return r.windows == 0 }

type emitter func(backend.RawEvent)

func (e emitter) Post(raw backend.RawEvent) { e(raw) }

var _ backend.Inbox = emitter(nil)

type presentingWindow interface {
	backend.Window
	platform.Presenter
	// DisplayTicks binds the window's refresh source once on the app thread.
	DisplayTicks(platform.TickTarget) platform.TickSource
}

// Attach registers a window on the app thread before the first frame.
func (c *Swapchain) Attach(win presentingWindow, emit func(backend.RawEvent)) {
	c.r.windows++
	ticks := win.DisplayTicks(c)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.win, c.inbox = win, emitter(emit)
	c.done = c.Presented
	c.ticks = ticks
	c.firstToken()
}

// OnPresented sets a nonblocking hook for successful platform completion,
// before the next token or pending window change.
func (c *Swapchain) OnPresented(fn func()) { c.presented = fn }

// BeginFrame consumes a live token and snapshots its generation. It returns
// nil without a token or while a previous recording is still open. The host
// sets the viewport from its own size.
func (c *Swapchain) BeginFrame() backend.Surface {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.state != stateTokenOut || c.active != nil {
		return nil
	}
	for i := range framePoolSize {
		slot := (c.next + i) % framePoolSize
		if c.busy[slot] {
			continue
		}
		list := c.pool[slot]
		if list == nil {
			list = backend.NewDisplayList()
			c.pool[slot] = list
		}
		c.next = (slot + 1) % framePoolSize
		list.Reset()
		list.SetViewport(geom.Size{}, 1)
		c.active, c.slot = list, slot
		c.state, c.recorded = stateRecording, c.generation
		c.busy[slot] = true
		return list
	}
	return nil
}

// EndFrame queues the frame begun by BeginFrame for the GPU goroutine and
// returns without waiting for it. It returns the error an earlier frame
// found, once.
func (c *Swapchain) EndFrame() (backend.FrameOutcome, error) {
	c.mu.Lock()
	list := c.active
	c.active = nil
	if list == nil {
		c.mu.Unlock()
		return backend.FrameDiscarded, errors.New("gfx: EndFrame without BeginFrame")
	}
	err := c.err
	c.err = nil
	if c.state != stateRecording || c.recorded != c.generation {
		var defs *backend.DisplayList
		for id, data := range list.Defines() {
			if defs == nil {
				defs = backend.NewDisplayList()
			}
			defs.DefineTexture(id, data)
		}
		if defs != nil && !c.r.enqueue(func() { c.define(defs) }) {
			err = errors.Join(err, errRendererClosed)
		}
		c.busy[c.slot] = false
		c.mu.Unlock()
		return backend.FrameDiscarded, err
	}
	if !c.first {
		c.draw(list)
		if c.state != stateDrawing {
			err = errors.Join(err, c.err)
			c.err = nil
			c.mu.Unlock()
			return backend.FrameDiscarded, err
		}
		c.mu.Unlock()
		return backend.FrameSubmitted, err
	}
	c.first = false
	c.state = stateHidden
	c.kept = list
	if !c.r.enqueue(func() { c.define(list) }) {
		c.busy[c.slot] = false
		c.kept = nil
		c.mu.Unlock()
		return backend.FrameDiscarded, errors.Join(err, errRendererClosed)
	}
	if pending := c.early; pending != nil {
		c.early = nil
		c.generation++
		c.change(*pending)
	} else {
		c.mu.Unlock()
	}
	return backend.FrameKept, err
}

func (c *Swapchain) define(list *backend.DisplayList) {
	if c.atlas == nil {
		c.atlas = c.r.atlas
		if c.atlas == nil {
			c.atlas = gpu.NewDeviceAtlas(2048)
		}
	}
	c.atlas.Apply(list)
}

func (c *Swapchain) renderJob(list *backend.DisplayList) {
	c.define(list)
	if err := c.prepare(list); err != nil {
		c.Presented(err)
		return
	}
	f, err := c.surf.Draw(list)
	if err != nil {
		c.Presented(err)
		return
	}
	c.win.Present(f, c.done)
	if c.alphaEnabled && !c.surf.SupportsTransparent() {
		c.alphaEnabled = false
		c.publishAlpha(false)
		if c.owner != nil {
			c.owner.correctBackdrop(func(bool) {})
		}
	}
}

// SetFrameCanvas orders native buffer fill changes before subsequent draws.
func (c *Swapchain) SetFrameCanvas(color backend.Color) {
	c.r.enqueue(func() { c.canvas = color })
}

func (c *Swapchain) prepare(list *backend.DisplayList) error {
	if err := c.ensure(); err != nil {
		return err
	}
	c.surf.SetFrameCanvas(c.canvas)
	vp, scale := list.Viewport()
	w := int(math.Round(float64(vp.Width * scale)))
	h := int(math.Round(float64(vp.Height * scale)))
	if !c.sized || w != c.width || h != c.height || scale != c.scale {
		if err := c.surf.Resize(w, h, scale); err != nil {
			return err
		}
		c.sized, c.width, c.height, c.scale = true, w, h, scale
	}
	if err := c.atlas.Upload(c.drv); err != nil {
		return &backend.BackendError{Err: err}
	}
	return nil
}

// ensure opens the surface when it does not exist yet. It runs on the GPU
// goroutine.
func (c *Swapchain) ensure() error {
	if c.surf != nil {
		return nil
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return errors.New("gfx: window closed")
	}
	surf, err := c.r.openChain(c)
	c.surf = surf
	return err
}

type alphaRequest struct {
	mode alphaMode
	done func(bool)
}

func (c *Swapchain) requestAlpha(req alphaRequest) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.closing {
		if req.done != nil {
			req.done(false)
		}
		return
	}
	if c.state == stateDrawing || c.state == stateWaiting {
		c.alphaPending = append(c.alphaPending, req)
		return
	}
	c.r.enqueue(func() { c.negotiate(req) })
}

type alphaMode uint8

const (
	alphaOpaque alphaMode = iota
	alphaTransparent
)

func (c *Swapchain) negotiate(req alphaRequest) {
	ok := false
	err := c.ensure()
	if err == nil {
		err = c.surf.SetTransparent(req.mode == alphaTransparent)
	}
	if err == nil && req.mode == alphaTransparent {
		ok = c.surf.SupportsTransparent()
		if !ok {
			err = c.surf.SetTransparent(false)
		}
		if err == nil {
			c.publishAlpha(ok)
		}
	}
	if err != nil {
		c.mu.Lock()
		c.recordFailure(err)
		c.mu.Unlock()
	}
	c.alphaEnabled = ok
	if req.done != nil {
		req.done(ok)
	}
}

// publishAlpha stores the answer, then posts the change after releasing the
// lock, so a receiver that reads Capabilities sees the new set.
func (c *Swapchain) publishAlpha(ok bool) {
	c.mu.Lock()
	changed := !c.alphaKnown || ok != c.alphaSupported
	c.alphaKnown, c.alphaSupported = true, ok
	post := changed && !c.closed && !c.closing
	inbox, win := c.inbox, c.win
	owner := c.owner
	c.mu.Unlock()
	if post {
		if owner != nil {
			win = owner
		}
		inbox.Post(&backend.RawCapsChangeEvent{Caps: win.Capabilities()})
	}
}

// Release queues teardown after any drawing completes.
func (c *Swapchain) Release() {
	c.Request(Close, nil)
}

// closeSurface frees the surface. It runs on the GPU goroutine and marks the
// swapchain closed.
func (c *Swapchain) closeSurface() error {
	c.mu.Lock()
	c.closed = true
	c.ticks.Pause()
	c.state = stateChanging
	if c.kept != nil {
		c.busy[c.slot] = false
		c.kept = nil
	}
	c.mu.Unlock()
	surf := c.surf
	c.surf = nil
	if surf == nil {
		return nil
	}
	return surf.Close()
}

// WindowHasAlpha reads the initial native requirements before opening the driver surface.
func WindowHasAlpha(win backend.Window) bool {
	w, ok := win.(*composed)
	if !ok {
		return false
	}
	f := w.Facts()
	return f.Backdrop || f.Alpha
}

type nativeSurfaceWindow interface {
	NativeSurface() handle.Surface
}

// NativeSurface returns the native drawing target win exposes.
func NativeSurface(win backend.Window) (handle.Surface, error) {
	nw, ok := win.(nativeSurfaceWindow)
	if !ok {
		return nil, fmt.Errorf("gfx: window %T does not expose a native surface", win)
	}
	return nw.NativeSurface(), nil
}
