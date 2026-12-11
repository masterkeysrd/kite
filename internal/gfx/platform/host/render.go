package host

import (
	"errors"
	"math"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// renderer is the drawing half of a native app: one shared GPU driver and the
// swapchains of its windows. Uploads that arrive before the first swapchain
// exists wait for it, because Linux and the browser create their driver
// together with the first swapchain.
type renderer struct {
	drv  gpu.Driver
	open func(backend.Window) (gpu.Surface, error)

	mu      sync.Mutex
	chains  map[*swapchain]struct{}
	started bool
	pending []backend.TextureUpload
	closed  bool
}

func newRenderer() *renderer {
	return &renderer{chains: map[*swapchain]struct{}{}}
}

func (r *renderer) bind(
	drv gpu.Driver,
	open func(backend.Window) (gpu.Surface, error),
) {
	r.drv, r.open = drv, open
}

// UploadTextures applies the uploads to the driver, or keeps a copy until the
// first swapchain exists.
func (r *renderer) UploadTextures(uploads []backend.TextureUpload) error {
	r.mu.Lock()
	if !r.started && !r.closed {
		for _, u := range uploads {
			u.Pixels = slices.Clone(u.Pixels)
			r.pending = append(r.pending, u)
		}
		r.mu.Unlock()
		return nil
	}
	r.mu.Unlock()
	return r.drv.UploadAtlas(uploads)
}

func (r *renderer) openChain(sc *swapchain) (gpu.Surface, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, errors.New("gfx: renderer closed")
	}
	r.mu.Unlock()
	surf, err := r.open(sc.win)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.started = true
	r.chains[sc] = struct{}{}
	pending := r.pending
	r.pending = nil
	r.mu.Unlock()
	if len(pending) > 0 {
		if err := r.drv.UploadAtlas(pending); err != nil {
			return surf, err
		}
	}
	return surf, nil
}

func (r *renderer) forget(sc *swapchain) {
	r.mu.Lock()
	delete(r.chains, sc)
	r.mu.Unlock()
}

// close frees every swapchain still open, then the driver.
func (r *renderer) close() error {
	r.mu.Lock()
	r.closed = true
	left := r.chains
	r.chains = map[*swapchain]struct{}{}
	r.pending = nil
	r.mu.Unlock()
	var err error
	for sc := range left {
		err = errors.Join(err, sc.free())
	}
	if r.drv != nil {
		err = errors.Join(err, r.drv.Close())
	}
	return err
}

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

// framePoolSize is the number of display lists a window rotates through. A
// frame is drawn synchronously at EndFrame today, so one list is in use at a
// time; the second keeps a list the driver may still read untouched.
const framePoolSize = 2

// swapchain is the drawing state of one window. It is created with the window
// but opens its GPU surface on the first frame, sizes it from the frame's
// viewport, and is freed when the window closes. Wrappers embed it so the
// window gains BeginFrame, EndFrame, SetTransparent and SupportsTransparent.
type swapchain struct {
	r   *renderer
	win backend.Window

	pool   [framePoolSize]*backend.DisplayList
	next   int
	active *backend.DisplayList

	surf          gpu.Surface
	sized         bool
	width, height int
	scale         float32
	closed        bool

	// begun counts the frames handed out by BeginFrame, from 1; done is the
	// highest frame that is on screen or dropped. emit reports done as a
	// [backend.RawFrameEvent].
	begun, done uint64
	emit        func(backend.RawEvent)
}

func (r *renderer) newSwapchain() *swapchain { return &swapchain{r: r} }

var _ transparentSurface = (*swapchain)(nil)

func (c *swapchain) ensure() error {
	if c.surf != nil {
		return nil
	}
	if c.closed {
		return errors.New("gfx: window closed")
	}
	surf, err := c.r.openChain(c)
	c.surf = surf
	return err
}

// BeginFrame hands out the next pooled display list, emptied and sized to the
// window. It returns nil once the window is closed or while the previous
// frame has not been ended.
func (c *swapchain) BeginFrame() backend.Surface {
	if c.closed || c.active != nil {
		return nil
	}
	list := c.pool[c.next]
	if list == nil {
		list = backend.NewDisplayList()
		c.pool[c.next] = list
	}
	c.next = (c.next + 1) % framePoolSize
	list.Reset()
	width, height, scale := c.win.Size()
	list.SetViewport(geom.Size{Width: width, Height: height}, scale)
	c.active = list
	c.begun++
	return list
}

// finish marks the frame in flight as done, drawn or dropped, and tells the
// app, which may then reuse the buffer and the texture regions the frame used.
func (c *swapchain) finish() {
	c.done = c.begun
	if c.emit != nil {
		c.emit(&backend.RawFrameEvent{Done: c.done})
	}
}

// EndFrame draws the frame begun by BeginFrame, creating the swapchain on
// first use and resizing it when the frame's pixel size or scale changes.
func (c *swapchain) EndFrame() error {
	list := c.active
	c.active = nil
	if list == nil {
		return errors.New("gfx: EndFrame without BeginFrame")
	}
	defer c.finish()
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
	return c.surf.Render(list)
}

func (c *swapchain) transparent() transparentSurface {
	if c.ensure() != nil {
		return nil
	}
	ts, _ := c.surf.(transparentSurface)
	return ts
}

// SupportsTransparent reports whether the swapchain can composite with
// per-pixel transparency.
func (c *swapchain) SupportsTransparent() bool {
	ts := c.transparent()
	return ts != nil && ts.SupportsTransparent()
}

// SetTransparent turns per-pixel transparency of the swapchain on or off.
func (c *swapchain) SetTransparent(transparent bool) {
	if ts := c.transparent(); ts != nil {
		ts.SetTransparent(transparent)
	}
}

// release frees the swapchain; the window's Close calls it first.
func (c *swapchain) release() {
	c.r.forget(c)
	_ = c.free()
}

func (c *swapchain) free() error {
	c.closed = true
	c.active = nil
	surf := c.surf
	c.surf = nil
	if surf == nil {
		return nil
	}
	return surf.Close()
}
