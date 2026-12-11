package present

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Renderer is the drawing half of a backend: one shared GPU driver and the
// swapchains of its windows. Uploads that arrive before the first swapchain
// exists wait for it, because Linux and the browser create their driver
// together with the first swapchain.
type Renderer struct {
	drv  gpu.Driver
	open func(backend.Window) (gpu.Surface, error)

	mu      sync.Mutex
	chains  map[*Swapchain]struct{}
	started bool
	pending []backend.TextureUpload
	closed  bool
}

// NewRenderer returns a renderer with no driver; call [Renderer.Bind] before
// the first frame.
func NewRenderer() *Renderer {
	return &Renderer{chains: map[*Swapchain]struct{}{}}
}

// Bind sets the GPU driver and the function that opens one drawing surface
// per window.
func (r *Renderer) Bind(
	drv gpu.Driver,
	open func(backend.Window) (gpu.Surface, error),
) {
	r.drv, r.open = drv, open
}

// UploadTextures applies the uploads to the driver, or keeps a copy until the
// first swapchain exists.
func (r *Renderer) UploadTextures(uploads []backend.TextureUpload) error {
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

func (r *Renderer) openChain(sc *Swapchain) (gpu.Surface, error) {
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

func (r *Renderer) forget(sc *Swapchain) {
	r.mu.Lock()
	delete(r.chains, sc)
	r.mu.Unlock()
}

// Close frees every swapchain still open, then the driver.
func (r *Renderer) Close() error {
	r.mu.Lock()
	r.closed = true
	left := r.chains
	r.chains = map[*Swapchain]struct{}{}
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

// Swapchain is the drawing state of one window. It is created with the window
// but opens its GPU surface on the first frame, sizes it from the frame's
// viewport, and is freed when the window closes. Window wrappers embed it so
// the window gains BeginFrame, EndFrame, SetTransparent and
// SupportsTransparent.
type Swapchain struct {
	r   *Renderer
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

var _ transparentSurface = (*Swapchain)(nil)

// NewSwapchain returns the swapchain of one window. Call [Swapchain.Attach]
// before the first frame.
func (r *Renderer) NewSwapchain() *Swapchain { return &Swapchain{r: r} }

// Attach sets the window the swapchain draws for and the function that
// delivers its raw events.
func (c *Swapchain) Attach(win backend.Window, emit func(backend.RawEvent)) {
	c.win, c.emit = win, emit
}

func (c *Swapchain) ensure() error {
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
func (c *Swapchain) BeginFrame() backend.Surface {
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
func (c *Swapchain) finish() {
	c.done = c.begun
	if c.emit != nil {
		c.emit(&backend.RawFrameEvent{Done: c.done})
	}
}

// EndFrame draws the frame begun by BeginFrame, creating the swapchain on
// first use and resizing it when the frame's pixel size or scale changes.
func (c *Swapchain) EndFrame() error {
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

func (c *Swapchain) transparent() transparentSurface {
	if c.ensure() != nil {
		return nil
	}
	ts, _ := c.surf.(transparentSurface)
	return ts
}

// SupportsTransparent reports whether the swapchain can composite with
// per-pixel transparency.
func (c *Swapchain) SupportsTransparent() bool {
	ts := c.transparent()
	return ts != nil && ts.SupportsTransparent()
}

// SetTransparent turns per-pixel transparency of the swapchain on or off.
func (c *Swapchain) SetTransparent(transparent bool) {
	if ts := c.transparent(); ts != nil {
		ts.SetTransparent(transparent)
	}
}

// Release frees the swapchain; the window's Close calls it first.
func (c *Swapchain) Release() {
	c.r.forget(c)
	_ = c.free()
}

func (c *Swapchain) free() error {
	c.closed = true
	c.active = nil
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
