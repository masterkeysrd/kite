//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"unsafe"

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
	errNoSwapchain        = errors.New("vulkan: driver has no swapchain")
)

// quadVertexCount is the vertex count of the triangle strip each instance draws.
const quadVertexCount = 4

// Driver renders GPU scenes with Vulkan, either into an offscreen image or onto a surface
// supplied by an outer port. It keeps at most one submission in flight, which is why a single
// command buffer, fence and descriptor set cover every frame.
type Driver struct {
	loader   *loader
	api      *api
	device   *device
	alloc    *allocator
	atlas    *atlas
	pipeline *pipeline
	commands *commandBuffers
	fence    *frameFence

	// buffer holds the viewport uniform followed by the instance storage range, and capacity
	// is its byte length.
	buffer   *allocation
	capacity int

	target         *offscreen
	swapchain      *swapchain
	surface        Surface
	swapchainDirty bool
	extensions     []string

	scratchA     *effectTarget
	scratchB     *effectTarget
	sceneTarget  *effectTarget
	layerPool    []*effectTarget
	activeLayers []effectSlot

	width  int
	height int

	viewport viewport
	scissor  rect2D

	batcher  gpubatch.Batcher
	onResize func(widthPx, heightPx int, scaleFactor float32)
	onClose  func()
	closed   bool
}

var _ gpu.Driver = (*Driver)(nil)

// NewOffscreenDriver renders into a driver-owned image that ReadRGBA can read back.
func NewOffscreenDriver(widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	return newDriver(nil, nil, widthPx, heightPx, scaleFactor)
}

// NewSurfaceDriver renders onto a surface supplied by an outer port. When widthPx or
// heightPx is zero, the driver defers swapchain creation until the first non-zero Resize.
func NewSurfaceDriver(surface Surface, widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	if surface.Handle == 0 && surface.Create == nil {
		return nil, errors.New("vulkan: nil surface handle")
	}
	if widthPx < 0 || heightPx < 0 || scaleFactor < 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return nil, errors.New("vulkan: invalid target dimensions or scale")
	}
	if widthPx > 0 && heightPx > 0 && scaleFactor <= 0 {
		return nil, errors.New("vulkan: invalid target dimensions or scale")
	}
	return newDriver(&surface, surface.Extensions(), widthPx, heightPx, scaleFactor)
}

// newDriver brings up instance, optional surface, device, pipeline and target. A nil
// surface selects the offscreen target sized by width/height/scale.
func newDriver(surface *Surface, instanceExtensions []string, width, height int, scale float32) (*Driver, error) {
	l, err := openLoader()
	if err != nil {
		return nil, err
	}
	instance, err := createInstance(l, instanceExtensions, validationRequested())
	if err != nil {
		return nil, err
	}
	a, err := l.bindAPI(instance)
	if err != nil {
		l.destroyInstance(instance, 0)
		return nil, err
	}

	var surfaceHandle uintptr
	var surfaceCreated bool
	if surface != nil {
		surfaceHandle = surface.Handle
		if surfaceHandle == 0 && surface.Create != nil {
			resolve := func(name string) uintptr {
				cName := cString(name)
				defer runtime.KeepAlive(cName)
				return l.getInstanceProcAddr(instance, &cName[0])
			}
			surfaceHandle, err = surface.Create(instance, resolve)
			if err != nil {
				l.destroyInstance(instance, 0)
				return nil, err
			}
			if surfaceHandle == 0 {
				l.destroyInstance(instance, 0)
				return nil, errors.New("vulkan: surface factory returned nil handle")
			}
			surfaceCreated = true
		}
	}

	cleanupPreDriver := func() {
		if surfaceCreated && surfaceHandle != 0 && a.destroySurfaceKHRProc != 0 {
			a.destroySurfaceKHR(instance, surfaceHandle, 0)
		}
		l.destroyInstance(instance, 0)
	}

	d := &device{instance: instance}
	if err := d.pickPhysicalDevice(a, surfaceHandle); err != nil {
		cleanupPreDriver()
		return nil, fmt.Errorf("vulkan: %w", err)
	}
	if err := d.checkLimits(); err != nil {
		cleanupPreDriver()
		return nil, err
	}
	if err := d.createLogical(a, surfaceHandle); err != nil {
		cleanupPreDriver()
		return nil, err
	}

	driver := &Driver{
		loader:     l,
		api:        a,
		device:     d,
		extensions: instanceExtensions,
	}
	if surface != nil {
		driver.surface = *surface
		driver.surface.Handle = surfaceHandle
	}
	driver.alloc = newAllocator(d, a)
	driver.atlas = newAtlas(driver.alloc)

	var initErr error
	driver.commands, initErr = d.newCommandBuffers(a)
	if initErr == nil {
		driver.fence, initErr = newFrameFence(a, d)
	}
	if initErr == nil {
		driver.pipeline, initErr = d.newPipeline(a, driver.alloc, driver.commands, driver.fence)
	}
	if initErr == nil {
		if surface != nil {
			if width > 0 && height > 0 {
				initErr = driver.Resize(width, height, scale)
			}
		} else {
			initErr = driver.Resize(width, height, scale)
		}
	}
	if initErr != nil {
		driver.Close()
		return nil, initErr
	}
	return driver, nil
}

// validationRequested reports whether the caller asked for validation layers. The Metal port
// has no equivalent switch; validation here is opt-in because layer overhead is measurable.
func validationRequested() bool {
	return os.Getenv(validationEnvVar) != ""
}

// validationEnvVar enables the Khronos validation layer when set to any non-empty value.
const validationEnvVar = "KITE_VULKAN_VALIDATION"

// SetTransparent toggles whether the surface swapchain should request a
// non-opaque composite alpha mode (e.g. PRE_MULTIPLIED for compositor blur).
// When changed, the swapchain is rebuilt on the next Resize or Render.
func (d *Driver) SetTransparent(transparent bool) {
	if d == nil || d.closed || d.surface.Handle == 0 {
		return
	}
	if d.surface.Transparent == transparent {
		return
	}
	d.surface.Transparent = transparent
	if d.swapchain != nil {
		d.swapchainDirty = true
	}
}

// SupportsTransparent reports whether the Vulkan surface advertises a
// non-opaque composite alpha mode (PRE_MULTIPLIED, POST_MULTIPLIED, or
// INHERIT) capable of compositing transparent clear colors over an OS backdrop.
func (d *Driver) SupportsTransparent() bool {
	if d == nil || d.closed || d.surface.Handle == 0 {
		return false
	}
	if d.swapchain != nil && d.surface.Transparent && !d.swapchainDirty {
		return d.swapchain.compositeAlpha != compositeAlphaOpaqueBitKhr
	}
	caps, err := surfaceCapabilities(d.api, d.device, d.surface.Handle)
	if err != nil {
		return false
	}
	const nonOpaque = compositeAlphaPreMultipliedBitKhr | compositeAlphaPostMultipliedBitKhr | compositeAlphaInheritBitKhr
	return caps.SupportedCompositeAlpha&nonOpaque != 0
}

// Resize updates the render target. For a surface it recreates the swapchain when the extent
// changes; offscreen it rebuilds the colour image, pass and framebuffer.
func (d *Driver) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if d.closed {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("vulkan: invalid target dimensions or scale")
	}
	if err := d.finishFrame(); err != nil {
		return err
	}
	if d.surface.Handle != 0 {
		if d.swapchain != nil && !d.swapchainDirty && d.width == widthPx && d.height == heightPx {
			return nil
		}
		if d.onResize != nil {
			d.onResize(widthPx, heightPx, scaleFactor)
		}
		if err := d.createSwapchain(uint32(widthPx), uint32(heightPx)); err != nil {
			return err
		}
		d.swapchainDirty = false
		if d.width != widthPx || d.height != heightPx {
			d.destroyEffectTargets()
		}
		d.width, d.height = widthPx, heightPx
		return nil
	}
	if d.target != nil && d.width == widthPx && d.height == heightPx {
		return nil
	}
	target, err := newOffscreen(d.api, d.device, d.alloc, uint32(widthPx), uint32(heightPx))
	if err != nil {
		return err
	}
	d.destroyEffectTargets()
	d.target.destroy(d.api, d.device, d.alloc)
	d.target = target
	d.width, d.height = widthPx, heightPx
	return nil
}

// createSwapchain replaces the swapchain, retiring any previous one via oldSwapchain.
func (d *Driver) createSwapchain(width, height uint32) error {
	if d.device.logical == 0 {
		return errClosed
	}
	var oldHandle uintptr
	if d.swapchain != nil {
		if err := resultError("vkDeviceWaitIdle", d.api.deviceWaitIdle(d.device.logical)); err != nil {
			return err
		}
		oldHandle = d.swapchain.handle
	}
	chain, err := newSwapchain(d.api, d.device, d.surface, width, height, oldHandle)
	if err != nil {
		return err
	}
	d.swapchain.destroy(d.api, d.device)
	d.swapchain = chain
	return nil
}

// rebuildSwapchain recreates the swapchain using the current surface capabilities or last
// known dimensions and updates Driver.width/height to the resulting extent.
func (d *Driver) rebuildSwapchain() error {
	if err := d.finishFrame(); err != nil {
		return err
	}
	w, h := uint32(max(d.width, 1)), uint32(max(d.height, 1))
	if err := d.createSwapchain(w, h); err != nil {
		return err
	}
	d.width, d.height = int(d.swapchain.width), int(d.swapchain.height)
	return nil
}

// UploadAtlas validates and copies glyph and image atlas regions into device images.
func (d *Driver) UploadAtlas(uploads []gpu.AtlasUpload) error {
	if d.closed {
		return errClosed
	}
	if len(uploads) == 0 {
		return nil
	}
	if err := d.finishFrame(); err != nil {
		return err
	}
	return d.atlas.uploadAll(d.commands, d.fence, uploads)
}

// Render records and submits one frame for the scene.
func (d *Driver) Render(scene *gpu.Scene) error {
	if d.closed {
		return errClosed
	}
	if scene == nil {
		return errNilScene
	}
	if d.surface.Handle != 0 && d.swapchain == nil {
		return errNoSwapchain
	}
	if d.surface.Handle == 0 && d.target == nil {
		return errNoOffscreenTarget
	}
	if err := d.finishFrame(); err != nil {
		return err
	}
	batches := d.batcher.Build(scene)
	for _, batch := range batches {
		if !batch.Textured {
			continue
		}
		if d.atlas.get(batch.Format, batch.Page) == 0 {
			return fmt.Errorf("vulkan: atlas page %d format %d not uploaded", batch.Page, batch.Format)
		}
	}
	if err := d.prepareBuffer(scene); err != nil {
		return err
	}

	if d.surface.Handle != 0 {
		if d.swapchain == nil {
			return errNoSwapchain
		}
		if d.swapchainDirty {
			if err := d.rebuildSwapchain(); err != nil {
				return err
			}
			d.swapchainDirty = false
		}
		state, err := d.swapchain.acquire(d.api, d.device)
		if err != nil {
			return err
		}
		if state == swapchainOutOfDate {
			if err := d.rebuildSwapchain(); err != nil {
				return err
			}
			state, err = d.swapchain.acquire(d.api, d.device)
			if err != nil {
				return err
			}
			if state == swapchainOutOfDate {
				return resultError("vkAcquireNextImageKHR", errorOutOfDateKhr)
			}
		}
		needsRebuild := state == swapchainSuboptimal

		image := d.swapchain.images[d.swapchain.current]
		if err := d.recordFrame(scene, d.swapchain.renderPass, image.framebuffer,
			d.swapchain.width, d.swapchain.height); err != nil {
			return err
		}
		if err := submitAsync(d.device, d.api, d.commands, d.fence,
			d.swapchain.acquired, d.swapchain.rendered); err != nil {
			return err
		}
		presentState, err := d.swapchain.present(d.api, d.device)
		if err != nil {
			return err
		}
		if needsRebuild || presentState != swapchainReady {
			return d.rebuildSwapchain()
		}
		return nil
	}
	if d.target == nil {
		return errNoOffscreenTarget
	}
	if err := d.recordFrame(scene, d.target.renderPass, d.target.framebuffer,
		d.target.width, d.target.height); err != nil {
		return err
	}
	return submitAndWait(d.device, d.api, d.commands, d.fence)
}

// recordFrame records the clear, the pipeline state and one draw per batch.
func (d *Driver) recordFrame(scene *gpu.Scene, renderPass, framebuffer uintptr, width, height uint32) error {
	if err := d.commands.begin(d.api); err != nil {
		return err
	}
	if scene.HasEffects() {
		return d.recordEffects(scene, renderPass, framebuffer, width, height)
	}
	if err := d.pipeline.createGraphics(d.api, d.device, renderPass, d.colorFormat()); err != nil {
		return err
	}
	if err := d.pipeline.beginFrame(d.api, d.device, len(d.batcher.Batches)); err != nil {
		return err
	}
	if err := d.pipeline.writeBatches(d.api, d.device, d.batcher.Batches, d.atlas,
		d.buffer.buffer, d.instanceBytes()); err != nil {
		return err
	}

	beginRenderPass(d.api, d.commands, renderPass, framebuffer, width, height, scene.ClearColor())
	d.api.cmdBindPipeline(d.commands.buffer, pipelineBindPointGraphics, d.pipeline.graphics)
	// Both are dynamic state, so the target extent is supplied per frame rather than baked
	// into the pipeline.
	d.viewport = viewportOf(width, height)
	d.scissor = rect2D{Extent: extent2D{Width: width, Height: height}}
	d.api.cmdSetViewport(d.commands.buffer, 0, 1, &d.viewport)
	d.api.cmdSetScissor(d.commands.buffer, 0, 1, &d.scissor)

	for index, batch := range d.batcher.Batches {
		if err := d.pipeline.bindBatch(d.api, d.commands, index); err != nil {
			return err
		}
		d.api.cmdDraw(d.commands.buffer, quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))
	}
	d.api.cmdEndRenderPass(d.commands.buffer)
	return nil
}

type effectSlot struct {
	view        uintptr
	image       uintptr
	layout      *uint32
	framebuffer uintptr
	target      *effectTarget
}

func (d *Driver) destroyEffectTargets() {
	d.scratchA.destroy(d.api, d.device, d.alloc)
	d.scratchA = nil
	d.scratchB.destroy(d.api, d.device, d.alloc)
	d.scratchB = nil
	d.sceneTarget.destroy(d.api, d.device, d.alloc)
	d.sceneTarget = nil
	for _, t := range d.layerPool {
		t.destroy(d.api, d.device, d.alloc)
	}
	d.layerPool = d.layerPool[:0]
}

func (d *Driver) ensureEffectTarget(slot **effectTarget, format, width, height uint32) error {
	if *slot != nil && (*slot).width == width && (*slot).height == height {
		return nil
	}
	(*slot).destroy(d.api, d.device, d.alloc)
	*slot = nil
	t, err := newEffectTarget(d.api, d.device, d.alloc, d.pipeline.effectLoadPass, format, width, height)
	if err != nil {
		return err
	}
	*slot = t
	return nil
}

func (d *Driver) acquireLayerTarget(format, width, height uint32) (*effectTarget, error) {
	for len(d.layerPool) > 0 {
		last := len(d.layerPool) - 1
		t := d.layerPool[last]
		d.layerPool = d.layerPool[:last]
		if t.width == width && t.height == height {
			return t, nil
		}
		t.destroy(d.api, d.device, d.alloc)
	}
	return newEffectTarget(d.api, d.device, d.alloc, d.pipeline.effectLoadPass, format, width, height)
}

func (d *Driver) recordSingleEffect(
	setIndex int,
	pass uintptr,
	fb uintptr,
	gp uintptr,
	clear gpu.Color,
	view0, view1 uintptr,
	instIdx int,
	width, height uint32,
) error {
	if err := d.pipeline.writeEffectSet(d.api, d.device, setIndex, view0, view1, d.buffer.buffer, d.instanceBytes()); err != nil {
		return err
	}
	beginRenderPass(d.api, d.commands, pass, fb, width, height, clear)
	d.api.cmdBindPipeline(d.commands.buffer, pipelineBindPointGraphics, gp)
	d.api.cmdSetViewport(d.commands.buffer, 0, 1, &d.viewport)
	d.api.cmdSetScissor(d.commands.buffer, 0, 1, &d.scissor)
	if err := d.pipeline.bindBatch(d.api, d.commands, setIndex); err != nil {
		return err
	}
	d.api.cmdDraw(d.commands.buffer, quadVertexCount, 1, 0, uint32(instIdx))
	d.api.cmdEndRenderPass(d.commands.buffer)
	return nil
}

func (d *Driver) recordEffects(scene *gpu.Scene, finalPass, finalFB uintptr, width, height uint32) error {
	format := d.colorFormat()
	if err := d.pipeline.ensureEffectPipelines(d.api, d.device, format); err != nil {
		return err
	}
	isSwapchain := d.surface.Handle != 0
	if isSwapchain {
		if err := d.pipeline.ensureSwapchainReplace(d.api, d.device, finalPass); err != nil {
			return err
		}
	}
	if err := d.ensureEffectTarget(&d.scratchA, format, width, height); err != nil {
		return err
	}
	if err := d.ensureEffectTarget(&d.scratchB, format, width, height); err != nil {
		return err
	}

	var mainSlot effectSlot
	if isSwapchain {
		if err := d.ensureEffectTarget(&d.sceneTarget, format, width, height); err != nil {
			return err
		}
		mainSlot = effectSlot{
			view:        d.sceneTarget.block.view,
			image:       d.sceneTarget.block.image,
			layout:      &d.sceneTarget.block.layout,
			framebuffer: d.sceneTarget.framebuffer,
		}
	} else {
		if d.target.effectFB == 0 {
			fb, err := d.device.framebuffer(d.api, d.pipeline.effectLoadPass, d.target.block.view, width, height)
			if err != nil {
				return err
			}
			d.target.effectFB = fb
		}
		mainSlot = effectSlot{
			view:        d.target.block.view,
			image:       d.target.block.image,
			layout:      &d.target.block.layout,
			framebuffer: d.target.effectFB,
		}
	}

	effectSets := 0
	for _, step := range d.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepBackdropFilter:
			if step.HasBlur {
				effectSets += 3
			} else {
				effectSets += 2
			}
		case gpubatch.StepPopBlend:
			if step.CopyIndex >= 0 {
				effectSets += 2
			}
		}
	}
	if isSwapchain {
		effectSets++
	}

	batchCount := len(d.batcher.Batches)
	if err := d.pipeline.beginFrame(d.api, d.device, batchCount+effectSets); err != nil {
		return err
	}
	if err := d.pipeline.writeBatches(d.api, d.device, d.batcher.Batches, d.atlas,
		d.buffer.buffer, d.instanceBytes()); err != nil {
		return err
	}

	d.viewport = viewportOf(width, height)
	d.scissor = rect2D{Extent: extent2D{Width: width, Height: height}}
	d.activeLayers = append(d.activeLayers[:0], mainSlot)
	cur := mainSlot

	passOpen := false
	openPass := func(slot effectSlot, pass uintptr, clear gpu.Color) {
		beginRenderPass(d.api, d.commands, pass, slot.framebuffer, width, height, clear)
		d.api.cmdBindPipeline(d.commands.buffer, pipelineBindPointGraphics, d.pipeline.effectGraphics)
		d.api.cmdSetViewport(d.commands.buffer, 0, 1, &d.viewport)
		d.api.cmdSetScissor(d.commands.buffer, 0, 1, &d.scissor)
		passOpen = true
	}
	closePass := func(slot effectSlot) {
		if !passOpen {
			return
		}
		d.api.cmdEndRenderPass(d.commands.buffer)
		*slot.layout = imageLayoutShaderReadOnlyOptimal
		passOpen = false
	}

	openPass(cur, d.pipeline.effectClearPass, scene.ClearColor())

	nextSet := batchCount
	copyIdx := d.batcher.CopyIndex
	for _, step := range d.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			if !passOpen {
				openPass(cur, d.pipeline.effectLoadPass, gpu.Color{})
			}
			if err := d.pipeline.bindBatch(d.api, d.commands, step.BatchIndex); err != nil {
				return err
			}
			batch := d.batcher.Batches[step.BatchIndex]
			d.api.cmdDraw(d.commands.buffer, quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))

		case gpubatch.StepBackdropFilter:
			closePass(cur)
			if err := d.recordSingleEffect(nextSet, d.pipeline.effectClearPass, d.scratchA.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, 0, cur.view, step.CopyIndex, width, height); err != nil {
				return err
			}
			nextSet++
			if step.HasBlur {
				if err := d.recordSingleEffect(nextSet, d.pipeline.effectClearPass, d.scratchB.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, 0, d.scratchA.block.view, step.InstanceIndex, width, height); err != nil {
					return err
				}
				nextSet++
				if err := d.recordSingleEffect(nextSet, d.pipeline.effectLoadPass, cur.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, d.scratchA.block.view, d.scratchB.block.view, step.InstanceIndex+1, width, height); err != nil {
					return err
				}
				nextSet++
			} else {
				if err := d.recordSingleEffect(nextSet, d.pipeline.effectLoadPass, cur.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, d.scratchA.block.view, 0, step.InstanceIndex, width, height); err != nil {
					return err
				}
				nextSet++
			}

		case gpubatch.StepPushBlend:
			closePass(cur)
			layerT, err := d.acquireLayerTarget(format, width, height)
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
			d.activeLayers = append(d.activeLayers, cur)
			openPass(cur, d.pipeline.effectClearPass, gpu.Color{})

		case gpubatch.StepPopBlend:
			closePass(cur)
			if len(d.activeLayers) <= 1 {
				continue
			}
			src := d.activeLayers[len(d.activeLayers)-1]
			d.activeLayers = d.activeLayers[:len(d.activeLayers)-1]
			cur = d.activeLayers[len(d.activeLayers)-1]
			if step.CopyIndex >= 0 {
				if err := d.recordSingleEffect(nextSet, d.pipeline.effectClearPass, d.scratchA.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, 0, cur.view, step.CopyIndex, width, height); err != nil {
					d.layerPool = append(d.layerPool, src.target)
					return err
				}
				nextSet++
				if err := d.recordSingleEffect(nextSet, d.pipeline.effectLoadPass, cur.framebuffer, d.pipeline.effectReplaceGraphics, gpu.Color{}, d.scratchA.block.view, src.view, step.InstanceIndex, width, height); err != nil {
					d.layerPool = append(d.layerPool, src.target)
					return err
				}
				nextSet++
			}
			d.layerPool = append(d.layerPool, src.target)
		}
	}

	closePass(cur)
	for len(d.activeLayers) > 1 {
		last := len(d.activeLayers) - 1
		d.layerPool = append(d.layerPool, d.activeLayers[last].target)
		d.activeLayers = d.activeLayers[:last]
	}

	if isSwapchain {
		return d.recordSingleEffect(nextSet, finalPass, finalFB, d.pipeline.swapchainReplaceGraphics, gpu.Color{}, 0, mainSlot.view, copyIdx, width, height)
	}
	transitionImage(d.api, d.commands, d.target.block.image, &d.target.block.layout,
		pipelineStageTransferBit, accessTransferReadBit, imageLayoutTransferSrcOptimal)
	return nil
}

// colorFormat is the format the current render pass targets.
func (d *Driver) colorFormat() uint32 {
	if d.swapchain != nil {
		return d.swapchain.format
	}
	return offscreenFormat
}

// instanceBytes is the byte length of the instance storage range for the built batch.
func (d *Driver) instanceBytes() uint64 {
	return uint64(len(d.batcher.Instances)) * uint64(unsafe.Sizeof(gpubatch.Instance{}))
}

// prepareBuffer grows the combined uniform/instance buffer when needed and writes this
// frame's contents into it.
func (d *Driver) prepareBuffer(scene *gpu.Scene) error {
	instances := d.batcher.Instances
	required := instanceOffset + len(instances)*int(unsafe.Sizeof(gpubatch.Instance{}))
	if required > d.capacity {
		capacity := max(required, 2*d.capacity, minFrameBufferCapacity)
		block, err := d.alloc.newBuffer(uint64(capacity),
			bufferUsageUniformBufferBit|bufferUsageStorageBufferBit, true)
		if err != nil {
			return fmt.Errorf("vulkan: frame buffer of %d bytes: %w", capacity, err)
		}
		d.alloc.free(d.buffer)
		d.buffer = block
		d.capacity = capacity
	}
	if d.buffer == nil || d.buffer.mapped == nil {
		return errors.New("vulkan: frame buffer unavailable")
	}

	viewport := gpubatch.ViewportUniform{
		Size:  [2]float32{scene.Viewport().Width, scene.Viewport().Height},
		Scale: scene.ScaleFactor(),
	}
	uniform := mappedSlice[gpubatch.ViewportUniform](d.buffer.mapped, 1)
	uniform[0] = viewport
	copy(mappedSlice[gpubatch.Instance](unsafe.Add(d.buffer.mapped, instanceOffset), len(instances)), instances)
	return d.alloc.flush(d.buffer, 0, uint64(required))
}

// minFrameBufferCapacity is the size allocated on first use, so a handful of glyphs does not
// force a reallocation on the next frame.
const minFrameBufferCapacity = 64 * 1024

// viewportOf builds the viewport covering a whole target. Vulkan's depth range is 0..1.
func viewportOf(width, height uint32) viewport {
	return viewport{Width: float32(width), Height: float32(height), MinDepth: 0, MaxDepth: 1}
}

// finishFrame waits for the submission in flight, if any.
func (d *Driver) finishFrame() error {
	if d.fence == nil {
		return nil
	}
	return d.fence.wait(d.api)
}

// ReadRGBA copies the offscreen target into dst as RGBA8.
func (d *Driver) ReadRGBA(dst []byte) error {
	if d.closed {
		return errClosed
	}
	if d.target == nil {
		return errNoOffscreenTarget
	}
	if err := d.finishFrame(); err != nil {
		return err
	}
	return d.device.readback(d.api, d.alloc, d.commands, d.fence, d.target, dst)
}

// Close releases every Vulkan object the driver owns and destroys the instance.
func (d *Driver) Close() error {
	if d.closed || d.loader == nil {
		return nil
	}
	err := d.finishFrame()
	d.closed = true
	logical := d.device != nil && d.device.logical != 0

	if logical {
		// Everything submitted must be complete before the objects it references die.
		if waitErr := resultError("vkDeviceWaitIdle", d.api.deviceWaitIdle(d.device.logical)); waitErr != nil && err == nil {
			err = waitErr
		}
		d.swapchain.destroy(d.api, d.device)
		d.swapchain = nil
		d.destroyEffectTargets()
		d.target.destroy(d.api, d.device, d.alloc)
		d.target = nil
		d.atlas.destroy()
		d.commands.destroy(d.api, d.device)
		d.commands = nil
		d.fence.destroy(d.api, d.device)
		d.fence = nil
		d.alloc.free(d.buffer)
		d.buffer = nil
		d.capacity = 0
		if d.pipeline != nil {
			d.pipeline.destroy(d.api, d.device)
			d.pipeline = nil
		}
		d.alloc.freePlaceholders()
	}

	if d.device != nil && d.device.logical != 0 && d.api.destroyDeviceProc != 0 {
		d.api.destroyDevice(d.device.logical, 0)
		d.device.logical = 0
	}
	if d.surface.Handle != 0 && d.api.destroySurfaceKHRProc != 0 {
		d.api.destroySurfaceKHR(d.device.instance, d.surface.Handle, 0)
		d.surface.Handle = 0
	}
	if d.onClose != nil {
		d.onClose()
		d.onClose = nil
	}
	if d.device != nil && d.device.instance != 0 {
		d.loader.destroyInstance(d.device.instance, 0)
		d.device.instance = 0
	}
	d.loader.handle = 0
	*d = Driver{closed: true}
	return err
}
