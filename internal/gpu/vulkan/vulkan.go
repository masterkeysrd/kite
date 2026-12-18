//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

// ErrNoDevice reports that a loader was found but no usable Vulkan device exists.
var ErrNoDevice = errors.New("vulkan: no suitable Vulkan device")

// IsUnavailable reports whether an error from this package means the machine simply cannot
// run Vulkan (no loader, no driver, unsupported platform) as opposed to the driver rejecting
// a valid request. Callers such as optional backends use it to skip rather than fail.
func IsUnavailable(err error) bool {
	return errors.Is(err, ErrUnsupported) || errors.Is(err, ErrNoDevice) || errors.Is(err, errNoLoader)
}

// Driver-side sentinel errors whose wording mirrors the Metal driver so engine-side handling
// stays identical across backends.
var (
	errClosed             = errors.New("vulkan: driver closed")
	errNilScene           = errors.New("vulkan: nil scene")
	errInvalidAtlasUpload = errors.New("vulkan: invalid atlas upload")
	errShortReadback      = errors.New("vulkan: short RGBA destination")
	errNoOffscreenTarget  = errors.New("vulkan: readback requires offscreen target")
	errNoSwapchain        = errors.New("vulkan: surface has no swapchain")
)

// quadVertexCount is the vertex count of the triangle strip each instance draws.
const quadVertexCount = 4

// Driver owns the shared Vulkan GPU context for an application: instance, physical/logical
// device, queue, allocator, atlas pages, and compiled shader/pipeline cache. One Driver
// serves any number of Surfaces.
type Driver struct {
	placements       *gpu.DeviceAtlas
	loader           *loader
	api              *api
	device           *device
	alloc            *allocator
	atlas            *atlas
	pipeline         *pipeline
	transferCmd      *commandBuffers
	transferFence    *frameFence
	extensions       []string
	swapchainEnabled bool

	mu     sync.Mutex
	closed bool
}

var _ gpu.Driver = (*Driver)(nil)

// NewDriver creates an offscreen-capable Vulkan Driver with no window-system extensions.
func NewDriver(opts ...Option) (*Driver, error) {
	return newDriver(nil, nil, applyOptions(opts))
}

// NewSurfaceDriver creates a Vulkan Driver configured for presentation. It requests
// probe.Extensions(), builds a temporary probe VkSurfaceKHR (if probe.Handle == 0 &&
// probe.Create != nil) to select a physical device and queue family that support presenting
// to that display, enables VK_KHR_swapchain, and then destroys the temporary probe surface.
func NewSurfaceDriver(probe SurfaceDesc, opts ...Option) (*Driver, error) {
	if probe.Handle == 0 && probe.Create == nil {
		return nil, errors.New("vulkan: nil surface handle")
	}
	return newDriver(&probe, probe.Extensions(), applyOptions(opts))
}

func applyOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// newDriver brings up instance, device, shared transfer resources, and shared pipeline cache.
func newDriver(probe *SurfaceDesc, instanceExtensions []string, o options) (*Driver, error) {
	l, err := openLoader()
	if err != nil {
		return nil, err
	}
	instance, err := createInstance(l, instanceExtensions, o.validation)
	if err != nil {
		return nil, err
	}
	a, err := l.bindAPI(instance)
	if err != nil {
		l.destroyInstance(instance, 0)
		return nil, err
	}

	var probeHandle uintptr
	var probeCreated bool
	if probe != nil {
		probeHandle = probe.Handle
		if probeHandle == 0 && probe.Create != nil {
			resolve := func(name string) uintptr {
				cName := cString(name)
				defer runtime.KeepAlive(cName)
				return l.getInstanceProcAddr(instance, &cName[0])
			}
			probeHandle, err = probe.Create(instance, resolve)
			if err != nil {
				l.destroyInstance(instance, 0)
				return nil, err
			}
			if probeHandle == 0 {
				l.destroyInstance(instance, 0)
				return nil, errors.New("vulkan: surface factory returned nil handle")
			}
			probeCreated = true
		}
	}

	destroyProbe := func() {
		if probeCreated && probeHandle != 0 && a.destroySurfaceKHRProc != 0 {
			a.destroySurfaceKHR(instance, probeHandle, 0)
			probeHandle = 0
			probeCreated = false
		}
	}

	d := &device{instance: instance}
	if err := d.pickPhysicalDevice(a, probeHandle); err != nil {
		destroyProbe()
		l.destroyInstance(instance, 0)
		return nil, fmt.Errorf("vulkan: %w", err)
	}
	if err := d.checkLimits(); err != nil {
		destroyProbe()
		l.destroyInstance(instance, 0)
		return nil, err
	}
	enableSwapchain := probe != nil
	if err := d.createLogical(a, enableSwapchain); err != nil {
		destroyProbe()
		l.destroyInstance(instance, 0)
		return nil, err
	}
	destroyProbe()

	driver := &Driver{
		loader:           l,
		api:              a,
		device:           d,
		extensions:       instanceExtensions,
		swapchainEnabled: enableSwapchain,
	}
	driver.alloc = newAllocator(d, a)
	driver.atlas = newAtlas(driver.alloc)

	var initErr error
	driver.transferCmd, initErr = d.newCommandBuffers(a)
	if initErr == nil {
		driver.transferFence, initErr = newFrameFence(a, d)
	}
	if initErr == nil {
		driver.pipeline, initErr = d.newPipeline(a, driver.alloc, driver.transferCmd, driver.transferFence)
	}
	if initErr != nil {
		driver.Close()
		return nil, initErr
	}
	return driver, nil
}

// UploadAtlas validates and copies glyph and image atlas regions into shared device images.
func (d *Driver) UploadAtlas(atlas *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	if d == nil {
		return errClosed
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errClosed
	}
	d.placements = atlas
	if len(uploads) == 0 {
		return nil
	}
	return d.atlas.uploadAll(d.transferCmd, d.transferFence, uploads)
}

// Close releases every Vulkan object the driver owns and destroys the instance.
func (d *Driver) Close() error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.loader == nil {
		return nil
	}
	var err error
	if d.transferFence != nil {
		err = d.transferFence.wait(d.api)
	}
	d.closed = true
	logical := d.device != nil && d.device.logical != 0

	if logical {
		// Everything submitted must be complete before the objects it references die.
		if waitErr := resultError("vkDeviceWaitIdle", d.api.deviceWaitIdle(d.device.logical)); waitErr != nil && err == nil {
			err = waitErr
		}
		d.atlas.destroy()
		d.atlas = nil
		if d.pipeline != nil {
			d.pipeline.destroy(d.api, d.device)
			d.pipeline = nil
		}
		d.transferCmd.destroy(d.api, d.device)
		d.transferCmd = nil
		d.transferFence.destroy(d.api, d.device)
		d.transferFence = nil
		d.alloc.freePlaceholders()
		if d.api.destroyDeviceProc != 0 {
			d.api.destroyDevice(d.device.logical, 0)
			d.device.logical = 0
		}
	}

	if d.device != nil && d.device.instance != 0 {
		d.loader.destroyInstance(d.device.instance, 0)
		d.device.instance = 0
	}
	d.loader.handle = 0
	d.loader = nil
	d.api = nil
	d.device = nil
	d.alloc = nil
	d.extensions = nil
	d.swapchainEnabled = false
	return err
}

// NewOffscreenSurface creates an offscreen render target attached to this Driver that ReadRGBA
// can read back.
func (d *Driver) NewOffscreenSurface(widthPx, heightPx int, scaleFactor float32) (*Surface, error) {
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return nil, errors.New("vulkan: invalid target dimensions or scale")
	}
	if d == nil {
		return nil, errClosed
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.device == nil || d.device.logical == 0 {
		return nil, errClosed
	}

	s := &Surface{
		driver: d,
		api:    *d.api,
	}
	s.alloc = newAllocator(d.device, &s.api)

	var err error
	s.commands, err = d.device.newCommandBuffers(&s.api)
	if err == nil {
		s.fence, err = newFrameFence(&s.api, d.device)
	}
	if err == nil {
		s.descriptors, err = newDescriptors(&s.api, d.device)
	}
	if err == nil {
		err = s.resizeLocked(widthPx, heightPx, scaleFactor)
	}
	if err != nil {
		s.closeLocked(false)
		return nil, err
	}
	return s, nil
}

// NewSurface creates a window-system presentation Surface attached to this Driver. When
// widthPx or heightPx is zero, swapchain creation is deferred until the first non-zero Resize.
func (d *Driver) NewSurface(desc SurfaceDesc, widthPx, heightPx int, scaleFactor float32) (*Surface, error) {
	if desc.Handle == 0 && desc.Create == nil {
		return nil, errors.New("vulkan: nil surface handle")
	}
	if widthPx < 0 || heightPx < 0 || scaleFactor < 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return nil, errors.New("vulkan: invalid target dimensions or scale")
	}
	if widthPx > 0 && heightPx > 0 && scaleFactor <= 0 {
		return nil, errors.New("vulkan: invalid target dimensions or scale")
	}
	if d == nil {
		return nil, errClosed
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.device == nil || d.device.logical == 0 {
		return nil, errClosed
	}
	if !d.swapchainEnabled {
		return nil, errors.New("vulkan: driver not created for swapchain presentation")
	}

	handle := desc.Handle
	surfaceCreated := false
	if handle == 0 && desc.Create != nil {
		resolve := func(name string) uintptr {
			cName := cString(name)
			defer runtime.KeepAlive(cName)
			return d.loader.getInstanceProcAddr(d.device.instance, &cName[0])
		}
		var err error
		handle, err = desc.Create(d.device.instance, resolve)
		if err != nil {
			return nil, err
		}
		if handle == 0 {
			return nil, errors.New("vulkan: surface factory returned nil handle")
		}
		surfaceCreated = true
	}

	destroyOwnedHandle := func() {
		if surfaceCreated && handle != 0 && d.api.destroySurfaceKHRProc != 0 {
			d.api.destroySurfaceKHR(d.device.instance, handle, 0)
			handle = 0
		}
	}

	if d.api.getPhysicalDeviceSurfaceSupportKHRProc == 0 {
		destroyOwnedHandle()
		return nil, errors.New("vulkan: vkGetPhysicalDeviceSurfaceSupportKHR unavailable")
	}
	var supported vkBool
	if err := resultError("vkGetPhysicalDeviceSurfaceSupportKHR",
		d.api.getPhysicalDeviceSurfaceSupportKHR(d.device.physical, d.device.queueFamily, handle, &supported)); err != nil {
		destroyOwnedHandle()
		return nil, err
	}
	if supported == vkFalse {
		destroyOwnedHandle()
		return nil, fmt.Errorf("%w: surface unsupported by selected queue family", ErrNoDevice)
	}

	s := &Surface{
		driver:  d,
		api:     *d.api,
		surface: desc,
	}
	s.surface.Handle = handle
	s.alloc = newAllocator(d.device, &s.api)

	var err error
	s.commands, err = d.device.newCommandBuffers(&s.api)
	if err == nil {
		s.fence, err = newFrameFence(&s.api, d.device)
	}
	if err == nil {
		s.descriptors, err = newDescriptors(&s.api, d.device)
	}
	if err == nil && widthPx > 0 && heightPx > 0 {
		err = s.resizeLocked(widthPx, heightPx, scaleFactor)
	}
	if err != nil {
		s.closeLocked(surfaceCreated)
		return nil, err
	}
	return s, nil
}

// Surface is a per-window or offscreen presentation target attached to a Driver. It keeps
// at most one submission in flight using its own command buffer, fence, descriptor pool, and
// value-copied Vulkan dispatch table so multiple Surfaces never collide on scratch state.
type Surface struct {
	driver      *Driver
	api         api
	alloc       *allocator
	surface     SurfaceDesc
	swapchain   *swapchain
	target      *offscreen
	commands    *commandBuffers
	fence       *frameFence
	descriptors *descriptors

	// buffer holds the viewport uniform followed by the instance storage range, and capacity
	// is its byte length.
	buffer   *allocation
	capacity int

	swapchainDirty      bool
	rebuildAfterPresent bool

	scratchA     *effectTarget
	scratchB     *effectTarget
	sceneTarget  *effectTarget
	layerPool    []*effectTarget
	activeLayers []effectSlot

	width  int
	height int

	canvas   backend.Color
	viewport viewport
	scissor  rect2D

	batcher  gpubatch.Batcher
	onResize func(widthPx, heightPx int, scaleFactor float32)
	onClose  func()
	closed   bool
}

var _ gpu.Surface = (*Surface)(nil)

// SetTransparent toggles whether the surface swapchain should request a non-opaque composite
// alpha mode (e.g. PRE_MULTIPLIED for compositor blur). When changed, the swapchain is rebuilt
// on the next Resize or Draw.
func (s *Surface) SetTransparent(transparent bool) error {
	if s == nil || s.closed || s.surface.Handle == 0 || s.surface.Transparent == transparent {
		return nil
	}
	s.surface.Transparent = transparent
	if s.swapchain != nil {
		s.swapchainDirty = true
	}
	return nil
}

// SupportsTransparent reports whether the Vulkan surface advertises a non-opaque composite
// alpha mode (PRE_MULTIPLIED, POST_MULTIPLIED, or INHERIT) capable of compositing
// transparent clear colors over an OS backdrop.
func (s *Surface) SupportsTransparent() bool {
	if s == nil || s.closed || s.surface.Handle == 0 || s.driver == nil {
		return false
	}
	s.driver.mu.Lock()
	defer s.driver.mu.Unlock()
	if s.closed || s.driver.closed || s.driver.device == nil || s.driver.device.logical == 0 {
		return false
	}
	if s.swapchain != nil && s.surface.Transparent && !s.swapchainDirty {
		return s.swapchain.compositeAlpha != compositeAlphaOpaqueBitKhr
	}
	caps, err := surfaceCapabilities(&s.api, s.driver.device, s.surface.Handle)
	if err != nil {
		return false
	}
	const nonOpaque = compositeAlphaPreMultipliedBitKhr | compositeAlphaPostMultipliedBitKhr | compositeAlphaInheritBitKhr
	return caps.SupportedCompositeAlpha&nonOpaque != 0
}

// Resize updates the render target. For a window surface it recreates the swapchain when the
// extent changes; offscreen it rebuilds the colour image, pass and framebuffer.
func (s *Surface) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("vulkan: invalid target dimensions or scale")
	}
	s.driver.mu.Lock()
	defer s.driver.mu.Unlock()
	if s.closed || s.driver.closed || s.driver.device == nil || s.driver.device.logical == 0 {
		return errClosed
	}
	return s.resizeLocked(widthPx, heightPx, scaleFactor)
}

func (s *Surface) resizeLocked(widthPx, heightPx int, scaleFactor float32) error {
	if err := s.finishFrame(); err != nil {
		return err
	}
	if s.surface.Handle != 0 {
		if s.swapchain != nil && !s.swapchainDirty && s.width == widthPx && s.height == heightPx {
			return nil
		}
		if s.onResize != nil {
			s.onResize(widthPx, heightPx, scaleFactor)
		}
		if err := s.createSwapchain(uint32(widthPx), uint32(heightPx)); err != nil {
			return err
		}
		s.swapchainDirty, s.rebuildAfterPresent = false, false
		if s.width != widthPx || s.height != heightPx {
			s.destroyEffectTargets()
		}
		s.width, s.height = widthPx, heightPx
		return nil
	}
	if s.target != nil && s.width == widthPx && s.height == heightPx {
		return nil
	}
	target, err := newOffscreen(&s.api, s.driver.device, s.alloc, uint32(widthPx), uint32(heightPx))
	if err != nil {
		return err
	}
	s.destroyEffectTargets()
	s.target.destroy(&s.api, s.driver.device, s.alloc)
	s.target = target
	s.width, s.height = widthPx, heightPx
	return nil
}

// createSwapchain replaces the swapchain, retiring any previous one via oldSwapchain.
func (s *Surface) createSwapchain(width, height uint32) error {
	d := s.driver.device
	if d == nil || d.logical == 0 {
		return errClosed
	}
	var oldHandle uintptr
	if s.swapchain != nil {
		d.queueMu.Lock()
		result := s.api.deviceWaitIdle(d.logical)
		d.queueMu.Unlock()
		if err := resultError("vkDeviceWaitIdle", result); err != nil {
			return err
		}
		oldHandle = s.swapchain.handle
	}
	chain, err := newSwapchain(&s.api, d, s.surface, width, height, oldHandle)
	if err != nil {
		return err
	}
	s.swapchain.destroy(&s.api, d)
	s.swapchain = chain
	return nil
}

// rebuildSwapchain recreates the swapchain using the current surface capabilities or last
// known dimensions and updates Surface.width/height to the resulting extent.
func (s *Surface) rebuildSwapchain() error {
	if err := s.finishFrame(); err != nil {
		return err
	}
	w, h := uint32(max(s.width, 1)), uint32(max(s.height, 1))
	if err := s.createSwapchain(w, h); err != nil {
		return err
	}
	if s.width != int(s.swapchain.width) || s.height != int(s.swapchain.height) {
		s.destroyEffectTargets()
	}
	s.width, s.height = int(s.swapchain.width), int(s.swapchain.height)
	return nil
}

var _ gpu.DrawnFrame = (*Surface)(nil)

// Draw acquires a swapchain image and submits the scene.
func (s *Surface) Draw(scene *backend.DisplayList) (gpu.DrawnFrame, error) {
	if err := s.draw(scene); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Surface) draw(scene *backend.DisplayList) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	if scene == nil {
		return errNilScene
	}
	s.driver.mu.Lock()
	defer s.driver.mu.Unlock()
	if s.closed || s.driver.closed || s.driver.device == nil || s.driver.device.logical == 0 {
		return errClosed
	}
	if s.surface.Handle != 0 && s.swapchain == nil {
		return errNoSwapchain
	}
	if s.surface.Handle == 0 && s.target == nil {
		return errNoOffscreenTarget
	}
	if err := s.finishFrame(); err != nil {
		return err
	}

	batches := s.batcher.Build(scene, s.driver.placements)
	for _, batch := range batches {
		if !batch.Textured {
			continue
		}
		if s.driver.atlas.get(batch.Format, batch.Page) == 0 {
			return fmt.Errorf("vulkan: atlas page %d format %d not uploaded", batch.Page, batch.Format)
		}
	}
	if err := s.prepareBuffer(scene); err != nil {
		return err
	}

	d := s.driver.device

	renderSurface := func() error {
		if s.swapchain == nil {
			return errNoSwapchain
		}
		if s.onResize != nil && !s.swapchainDirty && !s.rebuildAfterPresent {
			caps, err := surfaceCapabilities(&s.api, d, s.surface.Handle)
			if err != nil {
				return err
			}
			w, h := s.swapchain.width, s.swapchain.height
			extent := resolveSurfaceExtent(w, h, caps)
			s.swapchainDirty = extent.Width != w || extent.Height != h
		}
		if s.swapchainDirty || s.rebuildAfterPresent {
			if err := s.rebuildSwapchain(); err != nil {
				return err
			}
			s.swapchainDirty, s.rebuildAfterPresent = false, false
		}
		state, err := s.swapchain.acquire(&s.api, d)
		if err != nil {
			return err
		}
		if state == swapchainOutOfDate {
			if err := s.rebuildSwapchain(); err != nil {
				return err
			}
			state, err = s.swapchain.acquire(&s.api, d)
			if err != nil {
				return err
			}
			if state == swapchainOutOfDate {
				return resultError("vkAcquireNextImageKHR", errorOutOfDateKhr)
			}
		}
		needsRebuild := state == swapchainSuboptimal

		image := s.swapchain.images[s.swapchain.current]
		err = s.recordFrame(
			scene,
			s.swapchain.renderPass,
			image.framebuffer,
			s.swapchain.width,
			s.swapchain.height,
		)
		if err != nil {
			return err
		}
		err = submitAsync(
			d,
			&s.api,
			s.commands,
			s.fence,
			s.swapchain.acquired,
			s.swapchain.rendered,
		)
		if err != nil {
			return err
		}
		s.swapchainDirty = needsRebuild
		return nil
	}

	if s.surface.Handle != 0 {
		return renderSurface()
	}

	if s.target == nil {
		return errNoOffscreenTarget
	}
	if err := s.recordFrame(scene, s.target.renderPass, s.target.framebuffer,
		s.target.width, s.target.height); err != nil {
		return err
	}
	return submitAndWait(d, &s.api, s.commands, s.fence)
}

// Present queues the submitted image. Only the renderer rebuilds the swapchain.
func (s *Surface) Present() error {
	if s.swapchain == nil {
		return nil
	}
	d := s.driver.device
	d.queueMu.Lock()
	return s.presentLocked(d)
}

// TakeFrameLatency leaves pacing to the window system.
func (*Surface) TakeFrameLatency() (uintptr, bool) { return 0, false }

// TryPresent leaves the image pending if the renderer owns the queue.
func (s *Surface) TryPresent(wake gpu.PresentWake) (bool, error) {
	if s.swapchain == nil {
		return true, nil
	}
	d := s.driver.device
	if !d.queueMu.TryLock() && !d.queueMu.register(wake) {
		return false, nil
	}
	return true, s.presentLocked(d)
}

func (s *Surface) presentLocked(d *device) error {
	state, err := s.swapchain.present(&s.api, d)
	d.queueMu.Unlock()
	if state != swapchainReady {
		s.rebuildAfterPresent = true
		if state == swapchainSuboptimal && err != nil {
			return errors.Join(backend.ErrFrameNotShown, err)
		}
	}
	return err
}

// recordFrame records the clear, the pipeline state and one draw per batch.
func (s *Surface) recordFrame(scene *backend.DisplayList, renderPass, framebuffer uintptr, width, height uint32) error {
	if err := s.commands.begin(&s.api); err != nil {
		return err
	}
	if s.batcher.Effects {
		return s.recordEffects(scene, renderPass, framebuffer, width, height)
	}
	d := s.driver.device
	p := s.driver.pipeline
	gp, err := p.getOrCreateGraphics(&s.api, d, renderPass, s.colorFormat(), true)
	if err != nil {
		return err
	}
	if err := s.descriptors.beginFrame(&s.api, d, p.setLayout, len(s.batcher.Batches)); err != nil {
		return err
	}
	if err := s.descriptors.writeBatches(&s.api, d, s.batcher.Batches, s.driver.atlas,
		p.placeholder, s.buffer.buffer, s.instanceBytes()); err != nil {
		return err
	}

	beginRenderPass(&s.api, s.commands, renderPass, framebuffer, width, height, s.canvas)
	s.api.cmdBindPipeline(s.commands.buffer, pipelineBindPointGraphics, gp)
	// Both are dynamic state, so the target extent is supplied per frame rather than baked
	// into the pipeline.
	s.viewport = s.frameViewport(scene, width, height)
	s.scissor = rect2D{Extent: extent2D{Width: width, Height: height}}
	s.api.cmdSetViewport(s.commands.buffer, 0, 1, &s.viewport)
	s.api.cmdSetScissor(s.commands.buffer, 0, 1, &s.scissor)

	for index, batch := range s.batcher.Batches {
		if err := s.descriptors.bindBatch(&s.api, s.commands, p.layout, index); err != nil {
			return err
		}
		s.api.cmdDraw(s.commands.buffer, quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))
	}
	s.api.cmdEndRenderPass(s.commands.buffer)
	return nil
}

type effectSlot struct {
	view        uintptr
	image       uintptr
	layout      *uint32
	framebuffer uintptr
	target      *effectTarget
}

func (s *Surface) destroyEffectTargets() {
	if s.driver == nil {
		return
	}
	d := s.driver.device
	s.scratchA.destroy(&s.api, d, s.alloc)
	s.scratchA = nil
	s.scratchB.destroy(&s.api, d, s.alloc)
	s.scratchB = nil
	s.sceneTarget.destroy(&s.api, d, s.alloc)
	s.sceneTarget = nil
	for _, t := range s.layerPool {
		t.destroy(&s.api, d, s.alloc)
	}
	s.layerPool = s.layerPool[:0]
}

func (s *Surface) ensureEffectTarget(slot **effectTarget, loadPass uintptr, format, width, height uint32) error {
	if *slot != nil && (*slot).format == format && (*slot).width == width && (*slot).height == height {
		return nil
	}
	(*slot).destroy(&s.api, s.driver.device, s.alloc)
	*slot = nil
	t, err := newEffectTarget(&s.api, s.driver.device, s.alloc, loadPass, format, width, height)
	if err != nil {
		return err
	}
	*slot = t
	return nil
}

func (s *Surface) acquireLayerTarget(loadPass uintptr, format, width, height uint32) (*effectTarget, error) {
	for len(s.layerPool) > 0 {
		last := len(s.layerPool) - 1
		t := s.layerPool[last]
		s.layerPool = s.layerPool[:last]
		if t.format == format && t.width == width && t.height == height {
			return t, nil
		}
		t.destroy(&s.api, s.driver.device, s.alloc)
	}
	return newEffectTarget(&s.api, s.driver.device, s.alloc, loadPass, format, width, height)
}

func (s *Surface) recordSingleEffect(
	setIndex int,
	pass uintptr,
	fb uintptr,
	gp uintptr,
	clear backend.Color,
	view0, view1 uintptr,
	instIdx int,
	width, height uint32,
) error {
	p := s.driver.pipeline
	d := s.driver.device
	if err := s.descriptors.writeEffectSet(&s.api, d, setIndex, p.placeholder, view0, view1, s.buffer.buffer, s.instanceBytes()); err != nil {
		return err
	}
	beginRenderPass(&s.api, s.commands, pass, fb, width, height, clear)
	s.api.cmdBindPipeline(s.commands.buffer, pipelineBindPointGraphics, gp)
	s.api.cmdSetViewport(s.commands.buffer, 0, 1, &s.viewport)
	s.api.cmdSetScissor(s.commands.buffer, 0, 1, &s.scissor)
	if err := s.descriptors.bindBatch(&s.api, s.commands, p.layout, setIndex); err != nil {
		return err
	}
	s.api.cmdDraw(s.commands.buffer, quadVertexCount, 1, 0, uint32(instIdx))
	s.api.cmdEndRenderPass(s.commands.buffer)
	return nil
}

func (s *Surface) recordEffects(scene *backend.DisplayList, finalPass, finalFB uintptr, width, height uint32) error {
	d := s.driver.device
	p := s.driver.pipeline
	format := s.colorFormat()
	ep, err := p.ensureEffectPipelines(&s.api, d, format)
	if err != nil {
		return err
	}
	isSwapchain := s.surface.Handle != 0
	var swapchainReplaceGP uintptr
	if isSwapchain {
		swapchainReplaceGP, err = p.getOrCreateGraphics(&s.api, d, finalPass, format, false)
		if err != nil {
			return err
		}
	}
	if err := s.ensureEffectTarget(&s.scratchA, ep.loadPass, format, width, height); err != nil {
		return err
	}
	if err := s.ensureEffectTarget(&s.scratchB, ep.loadPass, format, width, height); err != nil {
		return err
	}

	var mainSlot effectSlot
	if isSwapchain {
		if err := s.ensureEffectTarget(&s.sceneTarget, ep.loadPass, format, width, height); err != nil {
			return err
		}
		mainSlot = effectSlot{
			view:        s.sceneTarget.block.view,
			image:       s.sceneTarget.block.image,
			layout:      &s.sceneTarget.block.layout,
			framebuffer: s.sceneTarget.framebuffer,
		}
	} else {
		if s.target.effectFB == 0 {
			fb, err := d.framebuffer(&s.api, ep.loadPass, s.target.block.view, width, height)
			if err != nil {
				return err
			}
			s.target.effectFB = fb
		}
		mainSlot = effectSlot{
			view:        s.target.block.view,
			image:       s.target.block.image,
			layout:      &s.target.block.layout,
			framebuffer: s.target.effectFB,
		}
	}

	effectSets := 0
	for _, step := range s.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepBackdropFilter:
			if step.HasBlur {
				effectSets += 3
			} else {
				effectSets += 2
			}
		case gpubatch.StepPopLayer:
			if step.CopyIndex >= 0 {
				effectSets += 2
			}
		}
	}
	if isSwapchain {
		effectSets++
	}

	batchCount := len(s.batcher.Batches)
	if err := s.descriptors.beginFrame(&s.api, d, p.setLayout, batchCount+effectSets); err != nil {
		return err
	}
	if err := s.descriptors.writeBatches(&s.api, d, s.batcher.Batches, s.driver.atlas,
		p.placeholder, s.buffer.buffer, s.instanceBytes()); err != nil {
		return err
	}

	s.viewport = s.frameViewport(scene, width, height)
	s.scissor = rect2D{Extent: extent2D{Width: width, Height: height}}
	s.activeLayers = append(s.activeLayers[:0], mainSlot)
	cur := mainSlot

	passOpen := false
	openPass := func(slot effectSlot, pass uintptr, clear backend.Color) {
		beginRenderPass(&s.api, s.commands, pass, slot.framebuffer, width, height, clear)
		s.api.cmdBindPipeline(s.commands.buffer, pipelineBindPointGraphics, ep.graphics)
		s.api.cmdSetViewport(s.commands.buffer, 0, 1, &s.viewport)
		s.api.cmdSetScissor(s.commands.buffer, 0, 1, &s.scissor)
		passOpen = true
	}
	closePass := func(slot effectSlot) {
		if !passOpen {
			return
		}
		s.api.cmdEndRenderPass(s.commands.buffer)
		*slot.layout = imageLayoutShaderReadOnlyOptimal
		passOpen = false
	}

	openPass(cur, ep.clearPass, backend.Color{})

	nextSet := batchCount
	copyIdx := s.batcher.CopyIndex
	for _, step := range s.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			if !passOpen {
				openPass(cur, ep.loadPass, backend.Color{})
			}
			if err := s.descriptors.bindBatch(&s.api, s.commands, p.layout, step.BatchIndex); err != nil {
				return err
			}
			batch := s.batcher.Batches[step.BatchIndex]
			s.api.cmdDraw(s.commands.buffer, quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))

		case gpubatch.StepBackdropFilter:
			closePass(cur)
			if err := s.recordSingleEffect(nextSet, ep.clearPass, s.scratchA.framebuffer, ep.replaceGraphics, backend.Color{}, 0, cur.view, step.CopyIndex, width, height); err != nil {
				return err
			}
			nextSet++
			if step.HasBlur {
				if err := s.recordSingleEffect(nextSet, ep.clearPass, s.scratchB.framebuffer, ep.replaceGraphics, backend.Color{}, 0, s.scratchA.block.view, step.InstanceIndex, width, height); err != nil {
					return err
				}
				nextSet++
				if err := s.recordSingleEffect(nextSet, ep.loadPass, cur.framebuffer, ep.replaceGraphics, backend.Color{}, s.scratchA.block.view, s.scratchB.block.view, step.InstanceIndex+1, width, height); err != nil {
					return err
				}
				nextSet++
			} else {
				if err := s.recordSingleEffect(nextSet, ep.loadPass, cur.framebuffer, ep.replaceGraphics, backend.Color{}, s.scratchA.block.view, 0, step.InstanceIndex, width, height); err != nil {
					return err
				}
				nextSet++
			}

		case gpubatch.StepPushLayer:
			closePass(cur)
			layerT, err := s.acquireLayerTarget(ep.loadPass, format, width, height)
			if err != nil {
				return err
			}
			cur = effectSlot{
				view:        layerT.block.view,
				image:       layerT.block.image,
				layout:      &layerT.block.layout,
				framebuffer: layerT.framebuffer,
				target:      layerT,
			}
			s.activeLayers = append(s.activeLayers, cur)
			openPass(cur, ep.clearPass, backend.Color{})

		case gpubatch.StepPopLayer:
			closePass(cur)
			if len(s.activeLayers) <= 1 {
				continue
			}
			src := s.activeLayers[len(s.activeLayers)-1]
			s.activeLayers = s.activeLayers[:len(s.activeLayers)-1]
			cur = s.activeLayers[len(s.activeLayers)-1]
			if step.CopyIndex >= 0 {
				if err := s.recordSingleEffect(nextSet, ep.clearPass, s.scratchA.framebuffer, ep.replaceGraphics, backend.Color{}, 0, cur.view, step.CopyIndex, width, height); err != nil {
					s.layerPool = append(s.layerPool, src.target)
					return err
				}
				nextSet++
				if err := s.recordSingleEffect(nextSet, ep.loadPass, cur.framebuffer, ep.replaceGraphics, backend.Color{}, s.scratchA.block.view, src.view, step.InstanceIndex, width, height); err != nil {
					s.layerPool = append(s.layerPool, src.target)
					return err
				}
				nextSet++
			}
			s.layerPool = append(s.layerPool, src.target)
		}
	}

	closePass(cur)
	for len(s.activeLayers) > 1 {
		last := len(s.activeLayers) - 1
		s.layerPool = append(s.layerPool, s.activeLayers[last].target)
		s.activeLayers = s.activeLayers[:last]
	}

	if isSwapchain {
		return s.recordSingleEffect(nextSet, finalPass, finalFB, swapchainReplaceGP,
			s.canvas, 0, mainSlot.view, copyIdx, width, height)
	}
	transitionImage(&s.api, s.commands, s.target.block.image, &s.target.block.layout,
		pipelineStageTransferBit, accessTransferReadBit, imageLayoutTransferSrcOptimal)
	return nil
}

// colorFormat is the format the current render pass targets.
func (s *Surface) colorFormat() uint32 {
	if s.swapchain != nil {
		return s.swapchain.format
	}
	return offscreenFormat
}

// instanceBytes is the byte length of the instance storage range for the built batch.
func (s *Surface) instanceBytes() uint64 {
	return uint64(len(s.batcher.Instances)) * uint64(unsafe.Sizeof(gpubatch.Instance{}))
}

// prepareBuffer grows the combined uniform/instance buffer when needed and writes this
// frame's contents into it.
func (s *Surface) prepareBuffer(scene *backend.DisplayList) error {
	instances := s.batcher.Instances
	required := instanceOffset + len(instances)*int(unsafe.Sizeof(gpubatch.Instance{}))
	if required > s.capacity {
		capacity := max(required, 2*s.capacity, minFrameBufferCapacity)
		block, err := s.alloc.newBuffer(uint64(capacity),
			bufferUsageUniformBufferBit|bufferUsageStorageBufferBit, true)
		if err != nil {
			return fmt.Errorf("vulkan: frame buffer of %d bytes: %w", capacity, err)
		}
		s.alloc.free(s.buffer)
		s.buffer = block
		s.capacity = capacity
	}
	if s.buffer == nil || s.buffer.mapped == nil {
		return errors.New("vulkan: frame buffer unavailable")
	}

	size, scale := scene.Viewport()
	viewport := gpubatch.ViewportUniform{
		Size:  [2]float32{size.Width, size.Height},
		Scale: scale,
	}
	uniform := mappedSlice[gpubatch.ViewportUniform](s.buffer.mapped, 1)
	uniform[0] = viewport
	copy(mappedSlice[gpubatch.Instance](unsafe.Add(s.buffer.mapped, instanceOffset), len(instances)), instances)
	return s.alloc.flush(s.buffer, 0, uint64(required))
}

// minFrameBufferCapacity is the size allocated on first use, so a handful of glyphs does not
// force a reallocation on the next frame.
const minFrameBufferCapacity = 64 * 1024

// SetFrameCanvas supplies the fill outside the frame on fixed-extent surfaces.
func (s *Surface) SetFrameCanvas(c backend.Color) { s.canvas = c }

func (s *Surface) frameViewport(scene *backend.DisplayList, width, height uint32) viewport {
	if s.swapchain == nil {
		return viewportOf(width, height)
	}
	size, scale := scene.Viewport()
	return viewportOf(
		uint32(math.Round(float64(size.Width*scale))),
		uint32(math.Round(float64(size.Height*scale))),
	)
}

// viewportOf builds the viewport covering a whole target. Vulkan's depth range is 0..1.
func viewportOf(width, height uint32) viewport {
	return viewport{Width: float32(width), Height: float32(height), MinDepth: 0, MaxDepth: 1}
}

// finishFrame waits for the submission in flight on this Surface, if any.
func (s *Surface) finishFrame() error {
	if s.fence == nil {
		return nil
	}
	return s.fence.wait(&s.api)
}

// ReadRGBA copies the offscreen target into dst as RGBA8.
func (s *Surface) ReadRGBA(dst []byte) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	s.driver.mu.Lock()
	defer s.driver.mu.Unlock()
	if s.closed || s.driver.closed || s.driver.device == nil || s.driver.device.logical == 0 {
		return errClosed
	}
	if s.target == nil {
		return errNoOffscreenTarget
	}
	if err := s.finishFrame(); err != nil {
		return err
	}
	return s.driver.device.readback(&s.api, s.alloc, s.commands, s.fence, s.target, dst)
}

// Close releases every per-surface Vulkan object (swapchain, targets, commands, fence,
// buffer, descriptor pool, VkSurfaceKHR) without tearing down the shared Driver.
func (s *Surface) Close() error {
	if s == nil || s.closed {
		return nil
	}
	if s.driver == nil {
		s.closed = true
		return nil
	}
	drv := s.driver
	drv.mu.Lock()
	err := s.closeLocked(true)
	drv.mu.Unlock()
	return err
}

func (s *Surface) closeLocked(destroyOwnedSurface bool) error {
	if s.closed {
		return nil
	}
	s.closed = true
	var err error
	driver := s.driver
	if driver != nil && !driver.closed && driver.device != nil && driver.device.logical != 0 {
		d := driver.device
		err = s.finishFrame()
		if s.swapchain != nil && s.api.queueWaitIdleProc != 0 && d.queue != 0 {
			d.queueMu.Lock()
			result := s.api.queueWaitIdle(d.queue)
			d.queueMu.Unlock()
			if waitErr := resultError("vkQueueWaitIdle", result); waitErr != nil && err == nil {
				err = waitErr
			}
		}
		s.swapchain.destroy(&s.api, d)
		s.swapchain = nil
		s.destroyEffectTargets()
		s.target.destroy(&s.api, d, s.alloc)
		s.target = nil
		s.commands.destroy(&s.api, d)
		s.commands = nil
		s.fence.destroy(&s.api, d)
		s.fence = nil
		s.alloc.free(s.buffer)
		s.buffer = nil
		s.capacity = 0
		if s.descriptors != nil {
			s.descriptors.destroy(&s.api, d)
			s.descriptors = nil
		}
		if destroyOwnedSurface && s.surface.Handle != 0 && s.api.destroySurfaceKHRProc != 0 && d.instance != 0 {
			s.api.destroySurfaceKHR(d.instance, s.surface.Handle, 0)
			s.surface.Handle = 0
		}
	}
	if s.onClose != nil {
		s.onClose()
		s.onClose = nil
	}
	*s = Surface{closed: true}
	return err
}
