//go:build darwin

package metal

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

type textureKey struct {
	format backend.TextureFormat
	page   uint16
}

var errClosed = errors.New("metal: driver closed")

const frameRingSize = 2

// Driver owns the shared Metal GPU device, compiled pipelines, sampler, and
// atlas page textures used by all Surfaces in an application.
type Driver struct {
	placements      *gpu.DeviceAtlas
	mu              sync.RWMutex
	device          mtl.Device
	queue           mtl.CommandQueue
	pipeline        mtl.RenderPipelineState
	replacePipeline mtl.RenderPipelineState
	sampler         mtl.SamplerState
	dummy           [2]mtl.Texture
	pages           map[textureKey]mtl.Texture
	storageMode     mtl.StorageMode
}

// Surface is a per-window CAMetalLayer or offscreen Metal render target
// attached to a shared Driver.
type Surface struct {
	driver       *Driver
	pass         mtl.RenderPassDescriptor
	colorAttach  mtl.RenderPassColorAttachment
	layer        mtl.Layer
	target       mtl.Texture
	scratchA     mtl.Texture
	scratchB     mtl.Texture
	sceneTarget  mtl.Texture
	layerPool    []mtl.Texture
	activeLayers []mtl.Texture
	buffers      [frameRingSize]mtl.Buffer
	capacities   [frameRingSize]int
	inFlight     [frameRingSize]mtl.CommandBuffer
	frameSlot    int
	batcher      gpubatch.Batcher
	width        int
	height       int
	drawable     mtl.Drawable
	closed       bool
}

// NewDriver initializes the shared Metal device, command queue, compiled
// shaders, sampler, and dummy fallback textures.
func NewDriver() (*Driver, error) {
	defer foundation.LockThreadWithPool()()
	device, err := mtl.CreateSystemDefaultDevice()
	if err != nil {
		return nil, err
	}
	if device.IsNil() {
		return nil, ErrNoMetalDevice
	}
	d := &Driver{device: device, pages: make(map[textureKey]mtl.Texture)}
	if !device.HasUnifiedMemory() {
		d.storageMode = mtl.StorageModeManaged
	}
	d.queue = device.NewCommandQueue()
	if d.queue.IsNil() {
		d.Close()
		return nil, errors.New("metal: create command queue failed")
	}
	if err := d.makePipeline(); err != nil {
		d.Close()
		return nil, err
	}
	descriptor := mtl.NewSamplerDescriptor()
	defer descriptor.Release()
	descriptor.SetLinearMinMagFilter()
	d.sampler = device.NewSamplerState(descriptor)
	d.dummy[backend.FormatR8] = d.texture(mtl.PixelFormatR8Unorm, 1, 1, mtl.TextureUsageShaderRead)
	d.dummy[backend.FormatRGBA8] = d.texture(mtl.PixelFormatRGBA8Unorm, 1, 1, mtl.TextureUsageShaderRead)
	if d.sampler.IsNil() || d.dummy[backend.FormatR8].IsNil() || d.dummy[backend.FormatRGBA8].IsNil() {
		d.Close()
		return nil, errors.New("metal: create sampling resources failed")
	}
	return d, nil
}

func (d *Driver) makePipeline() error {
	library, err := d.device.NewLibraryWithSource(shaderSource)
	if err != nil {
		return err
	}
	defer library.Release()
	vertex := library.NewFunction("vertexMain")
	defer vertex.Release()
	fragment := library.NewFunction("fragmentMain")
	defer fragment.Release()

	descriptor := mtl.NewRenderPipelineDescriptor()
	defer descriptor.Release()
	descriptor.SetVertexFunction(vertex)
	descriptor.SetFragmentFunction(fragment)
	colorAttachment := descriptor.ColorAttachment(0)
	colorAttachment.SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
	colorAttachment.EnablePremultipliedAlphaBlending()
	d.pipeline, err = d.device.NewRenderPipelineState(descriptor)
	if err != nil {
		return err
	}

	replaceDesc := mtl.NewRenderPipelineDescriptor()
	defer replaceDesc.Release()
	replaceDesc.SetVertexFunction(vertex)
	replaceDesc.SetFragmentFunction(fragment)
	replaceDesc.ColorAttachment(0).SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
	d.replacePipeline, err = d.device.NewRenderPipelineState(replaceDesc)
	return err
}

func (d *Driver) texture(format mtl.PixelFormat, width, height int, usage mtl.TextureUsage) mtl.Texture {
	descriptor := mtl.NewTexture2DDescriptor(format, width, height)
	descriptor.SetStorageMode(d.storageMode)
	descriptor.SetUsage(usage)
	return d.device.NewTexture(descriptor)
}

// UploadAtlas uploads glyph and image atlas sub-rectangles into the Driver's
// shared GPU atlas textures.
func (d *Driver) UploadAtlas(atlas *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	if d == nil {
		return errClosed
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.device.IsNil() {
		return errClosed
	}
	d.placements = atlas
	if len(uploads) == 0 {
		return nil
	}
	defer foundation.LockThreadWithPool()()
	for _, upload := range uploads {
		w, h := int(upload.Width), int(upload.Height)
		stride := w * upload.Format.BytesPerPixel()
		if stride == 0 || h == 0 || len(upload.Pixels) != stride*h || int(upload.X)+w > int(upload.PageWidth) || int(upload.Y)+h > int(upload.PageHeight) {
			return errors.New("metal: invalid atlas upload")
		}
		key := textureKey{upload.Format, upload.Page}
		tex := d.pages[key]
		if tex.IsNil() || tex.Width() != int(upload.PageWidth) || tex.Height() != int(upload.PageHeight) {
			format := mtl.PixelFormatR8Unorm
			if upload.Format == backend.FormatRGBA8 {
				format = mtl.PixelFormatRGBA8Unorm
			}
			next := d.texture(format, int(upload.PageWidth), int(upload.PageHeight), mtl.TextureUsageShaderRead)
			if next.IsNil() {
				return errors.New("metal: create atlas page failed")
			}
			tex.Release()
			tex = next
			d.pages[key] = tex
		}
		area := mtl.Region{
			Origin: mtl.Origin{X: uintptr(upload.X), Y: uintptr(upload.Y)},
			Size:   mtl.Extent{Width: uintptr(w), Height: uintptr(h), Depth: 1},
		}
		tex.ReplaceRegion(area, unsafe.Pointer(unsafe.SliceData(upload.Pixels)), stride)
	}
	return nil
}

// NewLayerSurface creates a lightweight presentation Surface bound to an
// existing CAMetalLayer.
func (d *Driver) NewLayerSurface(metalLayer uintptr, transparent bool) (*Surface, error) {
	if metalLayer == 0 {
		return nil, errors.New("metal: nil CAMetalLayer")
	}
	if d == nil {
		return nil, errClosed
	}
	defer foundation.LockThreadWithPool()()
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.device.IsNil() {
		return nil, errClosed
	}

	pass := mtl.NewRenderPassDescriptor().Retain()
	if pass.IsNil() {
		return nil, errors.New("metal: create render pass descriptor failed")
	}
	colorAttach := pass.ColorAttachment(0)
	colorAttach.SetLoadAction(mtl.LoadActionClear)
	colorAttach.SetStoreAction(mtl.StoreActionStore)

	layer := mtl.LayerFromPtr(metalLayer).Retain()
	mtl.BeginTransaction()
	layer.SetDevice(d.device)
	layer.SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
	layer.SetSRGBColorSpace()
	layer.SetFramebufferOnly(true)
	layer.SetDisplaySyncEnabled(true)
	layer.SetOpaque(!transparent)
	mtl.CommitTransaction()

	return &Surface{
		driver:      d,
		pass:        pass,
		colorAttach: colorAttach,
		layer:       layer,
	}, nil
}

// NewOffscreenSurface creates a lightweight offscreen render Surface on d.
func (d *Driver) NewOffscreenSurface(widthPx, heightPx int, scaleFactor float32) (*Surface, error) {
	if d == nil {
		return nil, errClosed
	}
	defer foundation.LockThreadWithPool()()
	d.mu.RLock()
	closed := d.device.IsNil()
	d.mu.RUnlock()
	if closed {
		return nil, errClosed
	}

	pass := mtl.NewRenderPassDescriptor().Retain()
	if pass.IsNil() {
		return nil, errors.New("metal: create render pass descriptor failed")
	}
	colorAttach := pass.ColorAttachment(0)
	colorAttach.SetLoadAction(mtl.LoadActionClear)
	colorAttach.SetStoreAction(mtl.StoreActionStore)

	s := &Surface{
		driver:      d,
		pass:        pass,
		colorAttach: colorAttach,
	}
	if err := s.Resize(widthPx, heightPx, scaleFactor); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Close releases all shared Metal GPU resources owned by d. Surfaces created
// from d must be closed separately before or independently of d.Close.
func (d *Driver) Close() error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.device.IsNil() {
		return nil
	}
	defer foundation.LockThreadWithPool()()

	for _, tex := range d.pages {
		tex.Release()
	}
	for _, tex := range d.dummy {
		tex.Release()
	}
	d.sampler.Release()
	d.replacePipeline.Release()
	d.pipeline.Release()
	d.queue.Release()
	d.device.Release()

	d.pages = nil
	d.dummy = [2]mtl.Texture{}
	d.sampler = mtl.SamplerState{}
	d.replacePipeline = mtl.RenderPipelineState{}
	d.pipeline = mtl.RenderPipelineState{}
	d.queue = mtl.CommandQueue{}
	d.device = mtl.Device{}
	d.storageMode = 0
	return nil
}

func (s *Surface) releaseEffectsTextures() {
	s.scratchA.Release()
	s.scratchA = mtl.Texture{}
	s.scratchB.Release()
	s.scratchB = mtl.Texture{}
	s.sceneTarget.Release()
	s.sceneTarget = mtl.Texture{}
	for _, tex := range s.layerPool {
		tex.Release()
	}
	s.layerPool = s.layerPool[:0]
}

func (s *Surface) ensureEffectTex(d *Driver, slot *mtl.Texture) error {
	if !slot.IsNil() && slot.Width() == s.width && slot.Height() == s.height {
		return nil
	}
	slot.Release()
	tex := d.texture(mtl.PixelFormatBGRA8Unorm, s.width, s.height, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
	if tex.IsNil() {
		return errors.New("metal: create effect scratch texture failed")
	}
	*slot = tex
	return nil
}

func (s *Surface) acquireLayerTexture(d *Driver) (mtl.Texture, error) {
	for len(s.layerPool) > 0 {
		last := len(s.layerPool) - 1
		tex := s.layerPool[last]
		s.layerPool = s.layerPool[:last]
		if tex.Width() == s.width && tex.Height() == s.height {
			return tex, nil
		}
		tex.Release()
	}
	tex := d.texture(mtl.PixelFormatBGRA8Unorm, s.width, s.height, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
	if tex.IsNil() {
		return mtl.Texture{}, errors.New("metal: create blend layer texture failed")
	}
	return tex, nil
}

func (s *Surface) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 || math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("metal: invalid target dimensions or scale")
	}
	defer foundation.LockThreadWithPool()()
	d := s.driver
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.device.IsNil() {
		return errClosed
	}

	if !s.layer.IsNil() {
		mtl.BeginTransaction()
		s.layer.SetPresentsWithTransaction(true)
		s.layer.SetContentsScale(float64(scaleFactor))
		s.layer.SetDrawableSize(foundation.Size{Width: float64(widthPx), Height: float64(heightPx)})
		mtl.CommitTransaction()
	} else if s.width != widthPx || s.height != heightPx {
		offscreenTarget := d.texture(mtl.PixelFormatBGRA8Unorm, widthPx, heightPx, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
		if offscreenTarget.IsNil() {
			return errors.New("metal: create offscreen texture failed")
		}
		s.target.Release()
		s.target = offscreenTarget
	}
	if s.width != widthPx || s.height != heightPx {
		s.releaseEffectsTextures()
	}
	s.width, s.height = widthPx, heightPx
	return nil
}

func (s *Surface) finishSlot(slot int) error {
	cmd := s.inFlight[slot]
	if cmd.IsNil() {
		return nil
	}
	s.inFlight[slot] = mtl.CommandBuffer{}
	defer cmd.Release()
	cmd.WaitUntilCompleted()
	return cmd.CheckError("execute frame")
}

func (s *Surface) finishFrame() error {
	var firstErr error
	for slot := range s.inFlight {
		if err := s.finishSlot(slot); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

const instanceOffset = 256

func (s *Surface) prepareBuffer(d *Driver, slot int, scene *backend.DisplayList) error {
	instances := s.batcher.Instances
	required := instanceOffset + len(instances)*int(unsafe.Sizeof(gpubatch.Instance{}))
	if required > s.capacities[slot] {
		capacity := max(required, 2*s.capacities[slot])
		buffer := d.device.NewBuffer(capacity, mtl.StorageModeShared)
		if buffer.IsNil() {
			return errors.New("metal: allocate frame buffer failed")
		}
		s.buffers[slot].Release()
		s.buffers[slot] = buffer
		s.capacities[slot] = capacity
	}
	ptr := s.buffers[slot].Contents()
	view, scale := scene.Viewport()
	*(*[4]float32)(ptr) = [4]float32{view.Width, view.Height, scale, 0}
	copy(unsafe.Slice((*gpubatch.Instance)(unsafe.Add(ptr, instanceOffset)), len(instances)), instances)
	return nil
}

var _ gpu.DrawnFrame = (*Surface)(nil)

// SetFrameCanvas leaves exposed regions to the native view.
func (*Surface) SetFrameCanvas(backend.Color) {}

// Draw submits the scene and retains the drawable across the thread hop.
func (s *Surface) Draw(scene *backend.DisplayList) (gpu.DrawnFrame, error) {
	if err := s.draw(scene); err != nil {
		return nil, err
	}
	return s, nil
}

// TakeFrameLatency leaves pacing to the display link.
func (*Surface) TakeFrameLatency() (uintptr, bool) { return 0, false }

// TryPresent submits the scheduled drawable without a queue lock.
func (s *Surface) TryPresent(gpu.PresentWake) (bool, error) { return true, s.Present() }

// Present presents the scheduled drawable in the caller's transaction.
func (s *Surface) Present() error {
	if !s.drawable.IsNil() {
		s.drawable.Present()
		foundation.Release(s.drawable.ID())
		s.drawable = mtl.Drawable{}
	}
	return nil
}

func (s *Surface) draw(scene *backend.DisplayList) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	if scene == nil {
		return errors.New("metal: nil scene")
	}
	defer foundation.LockThreadWithPool()()
	slot := s.frameSlot
	if err := s.finishSlot(slot); err != nil {
		return err
	}

	d := s.driver
	d.mu.RLock()
	unlocked := false
	defer func() {
		if !unlocked {
			d.mu.RUnlock()
		}
	}()
	if d.device.IsNil() {
		return errClosed
	}

	batches := s.batcher.Build(scene, d.placements)
	for _, b := range batches {
		if b.Textured && d.pages[textureKey{b.Format, b.Page}].IsNil() {
			return fmt.Errorf("metal: atlas page %d format %d not uploaded", b.Page, b.Format)
		}
	}
	if err := s.prepareBuffer(d, slot, scene); err != nil {
		return err
	}
	target := s.target
	var drawable mtl.Drawable
	if !s.layer.IsNil() {
		drawable = s.layer.NextDrawable()
		target = drawable.Texture()
	}
	if target.IsNil() {
		return errors.New("metal: acquire render target failed")
	}
	cmd := d.queue.CommandBuffer()
	if cmd.IsNil() {
		return &backend.BackendError{Err: errors.New("metal: command queue unavailable")}
	}
	if s.batcher.Effects {
		if err := s.renderEffects(d, cmd, s.buffers[slot], target, !drawable.IsNil()); err != nil {
			return err
		}
	} else {
		s.colorAttach.SetTexture(target)
		s.colorAttach.SetLoadAction(mtl.LoadActionClear)
		s.colorAttach.SetClearColor(mtl.ClearColor{})
		encoder := cmd.RenderCommandEncoder(s.pass)
		s.colorAttach.SetTexture(mtl.Texture{})
		if encoder.IsNil() {
			return errors.New("metal: create render encoder failed")
		}
		encoder.SetRenderPipelineState(d.pipeline)
		encoder.SetFragmentSamplerState(d.sampler, 0)
		const viewportSlot, instancesSlot = 0, 1
		buf := s.buffers[slot]
		encoder.SetVertexBuffer(buf, 0, viewportSlot)
		encoder.SetVertexBuffer(buf, instanceOffset, instancesSlot)
		encoder.SetFragmentBuffer(buf, 0, viewportSlot)
		encoder.SetFragmentBuffer(buf, instanceOffset, instancesSlot)
		const quadVertexCount = 4
		for _, batch := range batches {
			textures := d.dummy
			if batch.Textured {
				textures[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}]
			}
			for texSlot, tex := range textures {
				encoder.SetFragmentTexture(tex, texSlot)
			}
			encoder.DrawPrimitives(mtl.PrimitiveTypeTriangleStrip, 0, quadVertexCount, batch.Count, batch.First)
		}
		encoder.EndEncoding()
	}
	if drawable.IsNil() && d.storageMode == mtl.StorageModeManaged {
		blit := cmd.BlitCommandEncoder()
		blit.SynchronizeResource(target)
		blit.EndEncoding()
	}
	s.inFlight[slot] = cmd.Retain()
	cmd.Commit()
	if !drawable.IsNil() {
		cmd.WaitUntilScheduled()
		foundation.Retain(drawable.ID())
		s.drawable = drawable
	}
	s.frameSlot = (slot + 1) % frameRingSize

	d.mu.RUnlock()
	unlocked = true
	if drawable.IsNil() {
		return s.finishSlot(slot)
	}
	return nil
}

func (s *Surface) beginPass(
	d *Driver,
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	target mtl.Texture,
	load mtl.LoadAction,
	clear mtl.ClearColor,
	pipe mtl.RenderPipelineState,
) (mtl.RenderCommandEncoder, error) {
	s.colorAttach.SetTexture(target)
	s.colorAttach.SetLoadAction(load)
	s.colorAttach.SetClearColor(clear)
	enc := cmd.RenderCommandEncoder(s.pass)
	s.colorAttach.SetTexture(mtl.Texture{})
	if enc.IsNil() {
		return mtl.RenderCommandEncoder{}, errors.New("metal: create render encoder failed")
	}
	enc.SetRenderPipelineState(pipe)
	enc.SetFragmentSamplerState(d.sampler, 0)
	const viewportSlot, instancesSlot = 0, 1
	enc.SetVertexBuffer(buf, 0, viewportSlot)
	enc.SetVertexBuffer(buf, instanceOffset, instancesSlot)
	enc.SetFragmentBuffer(buf, 0, viewportSlot)
	enc.SetFragmentBuffer(buf, instanceOffset, instancesSlot)
	return enc, nil
}

func (s *Surface) drawSingleEffect(
	d *Driver,
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	target mtl.Texture,
	load mtl.LoadAction,
	tex0 mtl.Texture,
	tex1 mtl.Texture,
	instIdx int,
) error {
	enc, err := s.beginPass(d, cmd, buf, target, load, mtl.ClearColor{}, d.replacePipeline)
	if err != nil {
		return err
	}
	enc.SetFragmentTexture(tex0, 0)
	enc.SetFragmentTexture(tex1, 1)
	const quadVertexCount = 4
	enc.DrawPrimitives(mtl.PrimitiveTypeTriangleStrip, 0, quadVertexCount, 1, instIdx)
	enc.EndEncoding()
	return nil
}

func (s *Surface) renderEffects(
	d *Driver,
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	finalTarget mtl.Texture,
	isDrawable bool,
) error {
	if err := s.ensureEffectTex(d, &s.scratchA); err != nil {
		return err
	}
	if err := s.ensureEffectTex(d, &s.scratchB); err != nil {
		return err
	}
	mainTarget := finalTarget
	if isDrawable {
		if err := s.ensureEffectTex(d, &s.sceneTarget); err != nil {
			return err
		}
		mainTarget = s.sceneTarget
	}

	s.activeLayers = append(s.activeLayers[:0], mainTarget)
	curTarget := mainTarget
	var curEnc mtl.RenderCommandEncoder
	var err error
	curEnc, err = s.beginPass(d, cmd, buf, curTarget, mtl.LoadActionClear, mtl.ClearColor{}, d.pipeline)
	if err != nil {
		return err
	}

	const quadVertexCount = 4
	batches := s.batcher.Batches
	copyIdx := s.batcher.CopyIndex
	dummy0 := d.dummy[backend.FormatR8]
	dummy1 := d.dummy[backend.FormatRGBA8]

	for _, step := range s.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			if curEnc.IsNil() {
				curEnc, err = s.beginPass(d, cmd, buf, curTarget, mtl.LoadActionLoad, mtl.ClearColor{}, d.pipeline)
				if err != nil {
					return err
				}
			}
			batch := batches[step.BatchIndex]
			textures := d.dummy
			if batch.Textured {
				textures[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}]
			}
			for texSlot, tex := range textures {
				curEnc.SetFragmentTexture(tex, texSlot)
			}
			curEnc.DrawPrimitives(mtl.PrimitiveTypeTriangleStrip, 0, quadVertexCount, batch.Count, batch.First)

		case gpubatch.StepBackdropFilter:
			if !curEnc.IsNil() {
				curEnc.EndEncoding()
				curEnc = mtl.RenderCommandEncoder{}
			}
			if err := s.drawSingleEffect(d, cmd, buf, s.scratchA, mtl.LoadActionDontCare, dummy0, curTarget, step.CopyIndex); err != nil {
				return err
			}
			if step.HasBlur {
				if err := s.drawSingleEffect(d, cmd, buf, s.scratchB, mtl.LoadActionDontCare, dummy0, s.scratchA, step.InstanceIndex); err != nil {
					return err
				}
				if err := s.drawSingleEffect(d, cmd, buf, curTarget, mtl.LoadActionLoad, s.scratchA, s.scratchB, step.InstanceIndex+1); err != nil {
					return err
				}
			} else {
				if err := s.drawSingleEffect(d, cmd, buf, curTarget, mtl.LoadActionLoad, s.scratchA, dummy1, step.InstanceIndex); err != nil {
					return err
				}
			}

		case gpubatch.StepPushLayer:
			if !curEnc.IsNil() {
				curEnc.EndEncoding()
				curEnc = mtl.RenderCommandEncoder{}
			}
			layerTex, err := s.acquireLayerTexture(d)
			if err != nil {
				return err
			}
			s.activeLayers = append(s.activeLayers, layerTex)
			curTarget = layerTex
			curEnc, err = s.beginPass(d, cmd, buf, curTarget, mtl.LoadActionClear, mtl.ClearColor{}, d.pipeline)
			if err != nil {
				return err
			}

		case gpubatch.StepPopLayer:
			if !curEnc.IsNil() {
				curEnc.EndEncoding()
				curEnc = mtl.RenderCommandEncoder{}
			}
			if len(s.activeLayers) <= 1 {
				continue
			}
			srcLayer := s.activeLayers[len(s.activeLayers)-1]
			s.activeLayers = s.activeLayers[:len(s.activeLayers)-1]
			curTarget = s.activeLayers[len(s.activeLayers)-1]
			if step.CopyIndex >= 0 {
				if err := s.drawSingleEffect(d, cmd, buf, s.scratchA, mtl.LoadActionDontCare, dummy0, curTarget, step.CopyIndex); err != nil {
					s.layerPool = append(s.layerPool, srcLayer)
					return err
				}
				if err := s.drawSingleEffect(d, cmd, buf, curTarget, mtl.LoadActionLoad, s.scratchA, srcLayer, step.InstanceIndex); err != nil {
					s.layerPool = append(s.layerPool, srcLayer)
					return err
				}
			}
			s.layerPool = append(s.layerPool, srcLayer)
		}
	}

	if !curEnc.IsNil() {
		curEnc.EndEncoding()
		curEnc = mtl.RenderCommandEncoder{}
	}
	for len(s.activeLayers) > 1 {
		last := len(s.activeLayers) - 1
		s.layerPool = append(s.layerPool, s.activeLayers[last])
		s.activeLayers = s.activeLayers[:last]
	}
	if isDrawable {
		if err := s.drawSingleEffect(d, cmd, buf, finalTarget, mtl.LoadActionDontCare, dummy0, mainTarget, copyIdx); err != nil {
			return err
		}
	}
	return nil
}

func (s *Surface) ReadRGBA(dst []byte) error {
	if s == nil || s.closed || s.driver == nil {
		return errClosed
	}
	d := s.driver
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.device.IsNil() {
		return errClosed
	}
	if s.target.IsNil() {
		return errors.New("metal: readback requires offscreen target")
	}
	n := s.width * s.height * 4
	if len(dst) < n {
		return errors.New("metal: short RGBA destination")
	}
	defer foundation.LockThreadWithPool()()
	area := mtl.Region{Size: mtl.Extent{Width: uintptr(s.width), Height: uintptr(s.height), Depth: 1}}
	s.target.GetBytes(unsafe.Pointer(unsafe.SliceData(dst)), backend.FormatRGBA8.BytesPerPixel()*s.width, area)
	for i := 0; i < n; i += 4 {
		dst[i], dst[i+2] = dst[i+2], dst[i]
	}
	return nil
}

// SetTransparent toggles whether the layer-backed surface composites with
// per-pixel alpha so the host window's transparent backdrop shows through.
// Offscreen surfaces without a CAMetalLayer ignore the request.
func (s *Surface) SetTransparent(transparent bool) error {
	if s == nil || s.layer.IsNil() {
		return nil
	}
	defer foundation.LockThreadWithPool()()
	mtl.BeginTransaction()
	s.layer.SetOpaque(!transparent)
	mtl.CommitTransaction()
	return nil
}

// SupportsTransparent reports whether the Metal surface owns a CAMetalLayer
// capable of non-opaque per-pixel alpha compositing.
func (s *Surface) SupportsTransparent() bool {
	return s != nil && !s.layer.IsNil()
}

// Close releases all per-surface Metal resources without affecting the shared Driver.
func (s *Surface) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	defer foundation.LockThreadWithPool()()
	err := s.finishFrame()

	for i := range s.buffers {
		s.buffers[i].Release()
		s.buffers[i] = mtl.Buffer{}
		s.capacities[i] = 0
	}
	s.releaseEffectsTextures()
	s.activeLayers = nil
	s.pass.Release()
	s.pass = mtl.RenderPassDescriptor{}
	s.colorAttach = mtl.RenderPassColorAttachment{}
	s.target.Release()
	s.target = mtl.Texture{}
	s.layer.Release()
	s.layer = mtl.Layer{}
	s.driver = nil
	s.width = 0
	s.height = 0
	s.frameSlot = 0
	return err
}
