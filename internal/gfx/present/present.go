package present

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"sync/atomic"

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

// framePoolSize is the number of display lists a window rotates through: one
// in the GPU goroutine and one being recorded. A window loop keeps one frame
// in flight, so two lists never run out.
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

	// emit delivers the window's raw events to its inbox; presented, when
	// set, runs on the GPU goroutine after each successful render and before
	// the frame is reported done.
	emit      func(backend.RawEvent)
	presented func()

	state atomic.Uint32

	mu     sync.Mutex
	pool   [framePoolSize]*backend.DisplayList
	busy   [framePoolSize]bool
	next   int
	active *backend.DisplayList
	slot   int
	begun  uint64
	err    error
	closed bool

	closeOnce sync.Once
	closeErr  error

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
	c.win, c.emit = win, emit
}

// OnPresented sets fn to run on the GPU goroutine after every frame that
// rendered without error, before the frame is reported done.
func (c *Swapchain) OnPresented(fn func()) { c.presented = fn }

// BeginFrame hands out the next pooled display list, emptied and with an unset
// viewport: the host sets the viewport from its own size, so the swapchain
// never asks the window. It returns nil once the window is closed, while the
// previous frame has not been ended, and while every pooled list is still in
// the GPU goroutine.
func (c *Swapchain) BeginFrame() backend.Surface {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.active != nil {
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
		c.begun++
		return list
	}
	return nil
}

// EndFrame queues the frame begun by BeginFrame for the GPU goroutine and
// returns without waiting for it. It returns the error an earlier frame
// found, once.
func (c *Swapchain) EndFrame() error {
	c.mu.Lock()
	list, slot, n := c.active, c.slot, c.begun
	c.active = nil
	if list == nil {
		c.mu.Unlock()
		return errors.New("gfx: EndFrame without BeginFrame")
	}
	err := c.err
	c.err = nil
	if c.closed {
		c.mu.Unlock()
		return errors.Join(err, errors.New("gfx: window closed"))
	}
	c.busy[slot] = true
	c.mu.Unlock()
	if !c.r.enqueue(func() { c.renderJob(list, slot, n) }) {
		c.mu.Lock()
		c.busy[slot] = false
		c.mu.Unlock()
		return errors.Join(err, errRendererClosed)
	}
	return err
}

const (
	stateShown uint32 = 1 << iota
	stateBlocked
)

// SetShown tells the swapchain whether its window is on screen. A swapchain
// starts hidden: until the first SetShown(true) the GPU goroutine drops every
// ended frame and never opens the surface, so it cannot block presenting to a
// window the OS does not draw. [Swapchain.Observe] drives it from the window's
// visibility events. SetShown never waits and is safe from any goroutine.
func (c *Swapchain) SetShown(shown bool) {
	c.update(func(s uint32) uint32 {
		if shown {
			return s | stateShown
		}
		return s &^ stateShown
	})
}

// SetReady tells the swapchain whether its window can take a buffer now apart
// from being shown, such as a Wayland surface that has a role and has acked its
// first configure. A swapchain starts ready. SetReady never waits and is safe
// from any goroutine.
func (c *Swapchain) SetReady(ready bool) {
	c.update(func(s uint32) uint32 {
		if ready {
			return s &^ stateBlocked
		}
		return s | stateBlocked
	})
}

// update applies fn to the state. While the window is not shown and ready the
// GPU goroutine drops every ended frame without touching the surface and still
// reports it done, so frame pacing never stalls. Each transition to shown and
// ready posts one [backend.RawExposeEvent].
func (c *Swapchain) update(fn func(uint32) uint32) {
	for {
		old := c.state.Load()
		next := fn(old)
		if next == old {
			return
		}
		if !c.state.CompareAndSwap(old, next) {
			continue
		}
		if !canDraw(old) && canDraw(next) && c.emit != nil {
			c.emit(&backend.RawExposeEvent{})
		}
		return
	}
}

func canDraw(state uint32) bool { return state&stateShown != 0 && state&stateBlocked == 0 }

type visibilityInbox struct {
	backend.Inbox
	c *Swapchain
}

func (v visibilityInbox) Post(raw backend.RawEvent) {
	if ev, ok := raw.(*backend.RawVisibilityEvent); ok {
		v.c.SetShown(ev.Visible)
	}
	v.Inbox.Post(raw)
}

// Observe returns an inbox for the platform window that forwards every event
// to in and marks the swapchain shown or hidden on each
// [backend.RawVisibilityEvent]. The swapchain must be attached before the
// window can be shown.
func (c *Swapchain) Observe(in backend.Inbox) backend.Inbox {
	return visibilityInbox{Inbox: in, c: c}
}

// renderJob draws one frame on the GPU goroutine and reports it done. A frame
// of a window that is not shown and ready is dropped, not drawn.
func (c *Swapchain) renderJob(list *backend.DisplayList, slot int, n uint64) {
	if c.atlas == nil {
		c.atlas = c.r.atlas
		if c.atlas == nil {
			c.atlas = gpu.NewDeviceAtlas(2048)
		}
	}
	c.atlas.Apply(list)
	var err error
	drawn := canDraw(c.state.Load())
	if drawn {
		err = errors.Join(c.r.takeUploadErr(), c.render(list))
	}
	c.mu.Lock()
	c.busy[slot] = false
	c.err = errors.Join(c.err, err)
	c.mu.Unlock()
	if drawn && err == nil && c.presented != nil {
		c.presented()
	}
	if c.emit != nil {
		c.emit(&backend.RawFrameEvent{Done: n})
	}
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

// Release stops the swapchain: it closes the surface after the frame in
// flight and waits for that. The window's Close calls it first.
func (c *Swapchain) Release() {
	c.mu.Lock()
	c.closed = true
	c.active = nil
	c.mu.Unlock()
	c.closeOnce.Do(func() {
		if !c.r.call(func() {
			delete(c.r.chains, c)
			c.closeErr = c.closeSurface()
		}) {
			return
		}
	})
}

// closeSurface frees the surface. It runs on the GPU goroutine and marks the
// swapchain closed.
func (c *Swapchain) closeSurface() error {
	c.mu.Lock()
	c.closed = true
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
