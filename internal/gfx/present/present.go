package present

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gpu"
)

var errRendererClosed = errors.New("gfx: renderer closed")

// Renderer is the drawing half of a backend: one shared GPU driver and the
// swapchains of its windows. One GPU goroutine, started on first use, is the
// only code that touches the driver and its surfaces; every other goroutine
// hands it work through one FIFO queue, so drivers need no thread safety of
// their own and an upload queued before a frame is applied before it.
type Renderer struct {
	mainQueue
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
	chains  map[*Swapchain]struct{}
	started bool
	pending []backend.TextureUpload
	quit    bool

	errMu     sync.Mutex
	uploadErr error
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

// call runs fn on the GPU goroutine and waits for it. It reports false when
// the renderer closed before fn ran.
func (r *Renderer) call(fn func()) bool {
	ran := make(chan struct{})
	if !r.enqueue(func() {
		fn()
		close(ran)
	}) {
		return false
	}
	select {
	case <-ran:
		return true
	case <-r.done:
		select {
		case <-ran:
			return true
		default:
			return false
		}
	}
}

func (r *Renderer) run() {
	defer close(r.done)
	for !r.quit {
		r.qmu.Lock()
		batch := r.queue
		r.queue = nil
		r.qmu.Unlock()
		if len(batch) == 0 {
			<-r.signal
			continue
		}
		for _, fn := range batch {
			fn()
			if r.quit {
				break
			}
		}
	}
}

// UploadTextures copies the uploads and queues them for the driver without
// waiting for the GPU. Uploads that arrive before the first swapchain exists
// are kept until it does. An error the driver reports is returned by the next
// frame of any window. It is safe from any goroutine.
func (r *Renderer) UploadTextures(uploads []backend.TextureUpload) error {
	cp := make([]backend.TextureUpload, len(uploads))
	for i, u := range uploads {
		u.Pixels = slices.Clone(u.Pixels)
		cp[i] = u
	}
	if !r.enqueue(func() { r.applyUploads(cp) }) {
		return errRendererClosed
	}
	return nil
}

// applyUploads runs on the GPU goroutine.
func (r *Renderer) applyUploads(uploads []backend.TextureUpload) {
	if !r.started {
		r.pending = append(r.pending, uploads...)
		return
	}
	r.noteUploadErr(r.drv.UploadAtlas(uploads))
}

func (r *Renderer) noteUploadErr(err error) {
	if err == nil {
		return
	}
	r.errMu.Lock()
	r.uploadErr = errors.Join(r.uploadErr, err)
	r.errMu.Unlock()
}

func (r *Renderer) takeUploadErr() error {
	r.errMu.Lock()
	defer r.errMu.Unlock()
	err := r.uploadErr
	r.uploadErr = nil
	return err
}

// openChain opens the drawing surface of sc and applies the uploads that
// waited for it. It runs on the GPU goroutine.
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
		return nil, errors.New("gfx: renderer has no driver")
	}
	surf, err := r.open(sc.win)
	if err != nil {
		return nil, err
	}
	r.started = true
	r.chains[sc] = struct{}{}
	pending := r.pending
	r.pending = nil
	if len(pending) > 0 {
		if err := r.drv.UploadAtlas(pending); err != nil {
			return surf, err
		}
	}
	return surf, nil
}

// Close finishes the queued work, frees every swapchain still open, then the
// driver, and stops the GPU goroutine. It is safe to call more than once.
func (r *Renderer) Close() error {
	r.closeOnce.Do(func() {
		r.qmu.Lock()
		r.closing = true
		wasRunning := r.running
		if wasRunning {
			r.push(r.shutdown)
		}
		r.qmu.Unlock()
		if !wasRunning {
			if r.drv != nil {
				r.closeErr = r.drv.Close()
			}
			return
		}
		r.wakeLoop()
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
	r.pending = nil
	if r.drv != nil {
		err = errors.Join(err, r.drv.Close())
	}
	r.closeErr = err
	r.quit = true
}

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

// framePoolSize bounds the rotating list pool. Only one recording or drawing
// may own a list at a time.
const framePoolSize = 2

// Swapchain is the drawing state of one window. It is created with the window
// but opens its GPU surface on the first frame, on the renderer's GPU
// goroutine, sizes it from the frame's viewport, and is freed when the window
// closes. Window wrappers embed it so the window gains BeginFrame, EndFrame,
// SetTransparent and SupportsTransparent.
//
// BeginFrame and EndFrame run on the window's frame-loop goroutine and never
// wait for the GPU.
type Swapchain struct {
	r   *Renderer
	win backend.Window

	lifecycle
	presented func()

	mu       sync.Mutex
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
	atlas         *gpu.DeviceAtlas
	drv           gpu.Driver
	surf          gpu.Surface
	sized         bool
	width, height int
	scale         float32
}

var _ transparentSurface = (*Swapchain)(nil)

// NewSwapchain returns the swapchain of one window. Call [Swapchain.Attach]
// before the first frame.
func (r *Renderer) NewSwapchain() *Swapchain { return &Swapchain{r: r} }

// Attach sets the window the swapchain draws for and the function that
// delivers its raw events. It must be called before the first frame.
func (c *Swapchain) Attach(win backend.Window, emit func(backend.RawEvent)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.win, c.inbox = win, emitter(emit)
	if c.ticks == nil {
		c.ticks = &refresh{window: c, period: time.Second / 60}
	}
	c.firstToken()
}

// OnPresented sets fn to run on the GPU goroutine after every frame that
// rendered without error, before the frame is reported done.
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
func (c *Swapchain) EndFrame() error {
	c.mu.Lock()
	list := c.active
	c.active = nil
	if list == nil {
		c.mu.Unlock()
		return errors.New("gfx: EndFrame without BeginFrame")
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
		return err
	}
	if !c.first {
		c.draw(list)
		c.mu.Unlock()
		return err
	}
	c.first = false
	c.state = stateHidden
	c.kept = list
	if !c.r.enqueue(func() { c.define(list) }) {
		c.busy[c.slot] = false
		c.kept = nil
		c.mu.Unlock()
		return errors.Join(err, errRendererClosed)
	}
	if pending := c.early; pending != nil {
		c.early = nil
		c.generation++
		c.change(*pending)
	} else {
		c.mu.Unlock()
	}
	return err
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
	err := errors.Join(c.r.takeUploadErr(), c.render(list))
	if err == nil && c.presented != nil {
		c.presented()
	}
	c.Presented(err)
}

// render opens the surface on first use, resizes it when the frame's pixel
// size or scale changes, and renders.
func (c *Swapchain) render(list *backend.DisplayList) error {
	if err := c.ensure(); err != nil {
		return err
	}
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
		return err
	}
	return c.surf.Render(list)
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

// transparent runs fn with the swapchain's transparency control on the GPU
// goroutine and waits for it. fn receives nil when there is none.
func (c *Swapchain) transparent(fn func(transparentSurface)) {
	c.r.call(func() {
		if c.ensure() != nil {
			fn(nil)
			return
		}
		ts, _ := c.surf.(transparentSurface)
		fn(ts)
	})
}

// SupportsTransparent reports whether the swapchain can composite with
// per-pixel transparency.
func (c *Swapchain) SupportsTransparent() bool {
	var ok bool
	c.transparent(func(ts transparentSurface) {
		ok = ts != nil && ts.SupportsTransparent()
	})
	return ok
}

// SetTransparent turns per-pixel transparency of the swapchain on or off.
func (c *Swapchain) SetTransparent(transparent bool) {
	c.transparent(func(ts transparentSurface) {
		if ts != nil {
			ts.SetTransparent(transparent)
		}
	})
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

type alphaSurface interface {
	NeedsAlphaSurface() bool
}

// WindowHasAlpha reports whether win's drawing surface needs an alpha channel:
// something shows through the window (its backdrop is not opaque), or the
// platform needs alpha for the window's shape.
func WindowHasAlpha(win backend.Window) bool {
	if bt, ok := win.(backend.Backdropper); ok && bt.BackdropActive() {
		return true
	}
	if as, ok := win.(alphaSurface); ok {
		return as.NeedsAlphaSurface()
	}
	return false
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
