//go:build darwin

package metal

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/darwin/mtl"
	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

type textureKey struct {
	format gpu.TextureFormat
	page   uint16
}

var errClosed = errors.New("metal: driver closed")

const frameRingSize = 2

type Driver struct {
	device          mtl.Device
	queue           mtl.CommandQueue
	pipeline        mtl.RenderPipelineState
	replacePipeline mtl.RenderPipelineState
	sampler         mtl.SamplerState
	pass            mtl.RenderPassDescriptor
	colorAttach     mtl.RenderPassColorAttachment
	layer           mtl.Layer
	target          mtl.Texture
	scratchA        mtl.Texture
	scratchB        mtl.Texture
	sceneTarget     mtl.Texture
	layerPool       []mtl.Texture
	activeLayers    []mtl.Texture
	buffers         [frameRingSize]mtl.Buffer
	capacities      [frameRingSize]int
	inFlight        [frameRingSize]mtl.CommandBuffer
	frameSlot       int
	dummy           [2]mtl.Texture
	pages           map[textureKey]mtl.Texture
	batcher         gpubatch.Batcher
	width           int
	height          int
	resized         bool
	storageMode     mtl.StorageMode
}

func NewLayerDriver(metalLayer uintptr) (*Driver, error) {
	return NewLayerDriverWithOptions(metalLayer, false)
}

func NewLayerDriverWithOptions(metalLayer uintptr, transparent bool) (*Driver, error) {
	if metalLayer == 0 {
		return nil, errors.New("metal: nil CAMetalLayer")
	}
	return newDriver(mtl.LayerFromPtr(metalLayer), 0, 0, 1, transparent)
}

func NewOffscreenDriver(widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	return newDriver(mtl.Layer{}, widthPx, heightPx, scaleFactor, false)
}

func newDriver(layer mtl.Layer, width, height int, scale float32, transparent bool) (*Driver, error) {
	defer foundation.LockThreadWithPool()()
	device, err := mtl.CreateSystemDefaultDevice()
	if err != nil {
		return nil, err
	}
	d := &Driver{device: device, pages: make(map[textureKey]mtl.Texture)}
	if device.IsNil() {
		return nil, ErrNoMetalDevice
	}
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
	d.dummy[gpu.FormatR8] = d.texture(mtl.PixelFormatR8Unorm, 1, 1, mtl.TextureUsageShaderRead)
	d.dummy[gpu.FormatRGBA8] = d.texture(mtl.PixelFormatRGBA8Unorm, 1, 1, mtl.TextureUsageShaderRead)
	if d.sampler.IsNil() || d.dummy[gpu.FormatR8].IsNil() || d.dummy[gpu.FormatRGBA8].IsNil() {
		d.Close()
		return nil, errors.New("metal: create sampling resources failed")
	}
	d.pass = mtl.NewRenderPassDescriptor().Retain()
	if d.pass.IsNil() {
		d.Close()
		return nil, errors.New("metal: create render pass descriptor failed")
	}
	d.colorAttach = d.pass.ColorAttachment(0)
	d.colorAttach.SetLoadAction(mtl.LoadActionClear)
	d.colorAttach.SetStoreAction(mtl.StoreActionStore)
	if !layer.IsNil() {
		d.layer = layer.Retain()
		layer.SetDevice(device)
		layer.SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
		layer.SetSRGBColorSpace()
		layer.SetFramebufferOnly(true)
		layer.SetDisplaySyncEnabled(true)
		if transparent {
			layer.SetOpaque(false)
		}
	} else if err := d.Resize(width, height, scale); err != nil {
		d.Close()
		return nil, err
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

func (d *Driver) releaseEffectsTextures() {
	d.scratchA.Release()
	d.scratchA = mtl.Texture{}
	d.scratchB.Release()
	d.scratchB = mtl.Texture{}
	d.sceneTarget.Release()
	d.sceneTarget = mtl.Texture{}
	for _, tex := range d.layerPool {
		tex.Release()
	}
	d.layerPool = d.layerPool[:0]
}

func (d *Driver) ensureEffectTex(slot *mtl.Texture) error {
	if !slot.IsNil() && slot.Width() == d.width && slot.Height() == d.height {
		return nil
	}
	slot.Release()
	tex := d.texture(mtl.PixelFormatBGRA8Unorm, d.width, d.height, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
	if tex.IsNil() {
		return errors.New("metal: create effect scratch texture failed")
	}
	*slot = tex
	return nil
}

func (d *Driver) acquireLayerTexture() (mtl.Texture, error) {
	for len(d.layerPool) > 0 {
		last := len(d.layerPool) - 1
		tex := d.layerPool[last]
		d.layerPool = d.layerPool[:last]
		if tex.Width() == d.width && tex.Height() == d.height {
			return tex, nil
		}
		tex.Release()
	}
	tex := d.texture(mtl.PixelFormatBGRA8Unorm, d.width, d.height, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
	if tex.IsNil() {
		return mtl.Texture{}, errors.New("metal: create blend layer texture failed")
	}
	return tex, nil
}

func (d *Driver) texture(format mtl.PixelFormat, width, height int, usage mtl.TextureUsage) mtl.Texture {
	descriptor := mtl.NewTexture2DDescriptor(format, width, height)
	descriptor.SetStorageMode(d.storageMode)
	descriptor.SetUsage(usage)
	return d.device.NewTexture(descriptor)
}

func (d *Driver) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if d.device.IsNil() {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 || math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("metal: invalid target dimensions or scale")
	}
	defer foundation.LockThreadWithPool()()
	if !d.layer.IsNil() {
		if d.width != 0 && (d.width != widthPx || d.height != heightPx) {
			d.resized = true
		}
		d.layer.SetContentsScale(float64(scaleFactor))
		d.layer.SetDrawableSize(foundation.Size{Width: float64(widthPx), Height: float64(heightPx)})
	} else if d.width != widthPx || d.height != heightPx {
		offscreenTarget := d.texture(mtl.PixelFormatBGRA8Unorm, widthPx, heightPx, mtl.TextureUsageShaderRead|mtl.TextureUsageRenderTarget)
		if offscreenTarget.IsNil() {
			return errors.New("metal: create offscreen texture failed")
		}
		d.target.Release()
		d.target = offscreenTarget
	}
	if d.width != widthPx || d.height != heightPx {
		d.releaseEffectsTextures()
	}
	d.width, d.height = widthPx, heightPx
	return nil
}

func (d *Driver) finishSlot(slot int) error {
	cmd := d.inFlight[slot]
	if cmd.IsNil() {
		return nil
	}
	d.inFlight[slot] = mtl.CommandBuffer{}
	defer cmd.Release()
	cmd.WaitUntilCompleted()
	return cmd.CheckError("execute frame")
}

func (d *Driver) finishFrame() error {
	var firstErr error
	for slot := range d.inFlight {
		if err := d.finishSlot(slot); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (d *Driver) UploadAtlas(uploads []gpu.AtlasUpload) error {
	if d.device.IsNil() {
		return errClosed
	}
	defer foundation.LockThreadWithPool()()
	if len(uploads) == 0 {
		return nil
	}
	if err := d.finishFrame(); err != nil {
		return err
	}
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
			if upload.Format == gpu.FormatRGBA8 {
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

const instanceOffset = 256

func (d *Driver) prepareBuffer(slot int, scene *gpu.Scene) error {
	instances := d.batcher.Instances
	required := instanceOffset + len(instances)*int(unsafe.Sizeof(gpubatch.Instance{}))
	if required > d.capacities[slot] {
		capacity := max(required, 2*d.capacities[slot])
		buffer := d.device.NewBuffer(capacity, mtl.StorageModeShared)
		if buffer.IsNil() {
			return errors.New("metal: allocate frame buffer failed")
		}
		d.buffers[slot].Release()
		d.buffers[slot] = buffer
		d.capacities[slot] = capacity
	}
	ptr := d.buffers[slot].Contents()
	view := scene.Viewport()
	*(*[4]float32)(ptr) = [4]float32{view.Width, view.Height, scene.ScaleFactor(), 0}
	copy(unsafe.Slice((*gpubatch.Instance)(unsafe.Add(ptr, instanceOffset)), len(instances)), instances)
	return nil
}

func (d *Driver) Render(scene *gpu.Scene) error {
	if d.device.IsNil() {
		return errClosed
	}
	defer foundation.LockThreadWithPool()()
	if scene == nil {
		return errors.New("metal: nil scene")
	}
	slot := d.frameSlot
	if err := d.finishSlot(slot); err != nil {
		return err
	}
	batches := d.batcher.Build(scene)
	for _, b := range batches {
		if b.Textured && d.pages[textureKey{b.Format, b.Page}].IsNil() {
			return fmt.Errorf("metal: atlas page %d format %d not uploaded", b.Page, b.Format)
		}
	}
	if err := d.prepareBuffer(slot, scene); err != nil {
		return err
	}
	target := d.target
	var drawable mtl.Drawable
	syncTransaction := false
	if !d.layer.IsNil() {
		if d.resized {
			d.resized = false
			syncTransaction = true
			d.layer.SetPresentsWithTransaction(true)
			defer d.layer.SetPresentsWithTransaction(false)
		}
		drawable = d.layer.NextDrawable()
		target = drawable.Texture()
	}
	if target.IsNil() {
		return errors.New("metal: acquire render target failed")
	}
	cmd := d.queue.CommandBuffer()
	if scene.HasEffects() {
		if err := d.renderEffects(scene, cmd, d.buffers[slot], target, !drawable.IsNil()); err != nil {
			return err
		}
	} else {
		d.colorAttach.SetTexture(target)
		d.colorAttach.SetLoadAction(mtl.LoadActionClear)
		clear := scene.ClearColor().Premultiplied()
		d.colorAttach.SetClearColor(mtl.ClearColor{
			R: float64(clear.R),
			G: float64(clear.G),
			B: float64(clear.B),
			A: float64(clear.A),
		})
		encoder := cmd.RenderCommandEncoder(d.pass)
		d.colorAttach.SetTexture(mtl.Texture{})
		if encoder.IsNil() {
			return errors.New("metal: create render encoder failed")
		}
		encoder.SetRenderPipelineState(d.pipeline)
		encoder.SetFragmentSamplerState(d.sampler, 0)
		const viewportSlot, instancesSlot = 0, 1
		buf := d.buffers[slot]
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
	if !drawable.IsNil() && !syncTransaction {
		cmd.PresentDrawable(drawable)
	} else if drawable.IsNil() && d.storageMode == mtl.StorageModeManaged {
		blit := cmd.BlitCommandEncoder()
		blit.SynchronizeResource(target)
		blit.EndEncoding()
	}
	d.inFlight[slot] = cmd.Retain()
	cmd.Commit()
	if !drawable.IsNil() && syncTransaction {
		cmd.WaitUntilScheduled()
		drawable.Present()
	}
	d.frameSlot = (slot + 1) % frameRingSize
	if drawable.IsNil() {
		return d.finishSlot(slot)
	}
	return nil
}

func (d *Driver) beginPass(
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	target mtl.Texture,
	load mtl.LoadAction,
	clear mtl.ClearColor,
	pipe mtl.RenderPipelineState,
) (mtl.RenderCommandEncoder, error) {
	d.colorAttach.SetTexture(target)
	d.colorAttach.SetLoadAction(load)
	d.colorAttach.SetClearColor(clear)
	enc := cmd.RenderCommandEncoder(d.pass)
	d.colorAttach.SetTexture(mtl.Texture{})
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

func (d *Driver) drawSingleEffect(
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	target mtl.Texture,
	load mtl.LoadAction,
	tex0 mtl.Texture,
	tex1 mtl.Texture,
	instIdx int,
) error {
	enc, err := d.beginPass(cmd, buf, target, load, mtl.ClearColor{}, d.replacePipeline)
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

func (d *Driver) renderEffects(
	scene *gpu.Scene,
	cmd mtl.CommandBuffer,
	buf mtl.Buffer,
	finalTarget mtl.Texture,
	isDrawable bool,
) error {
	if err := d.ensureEffectTex(&d.scratchA); err != nil {
		return err
	}
	if err := d.ensureEffectTex(&d.scratchB); err != nil {
		return err
	}
	mainTarget := finalTarget
	if isDrawable {
		if err := d.ensureEffectTex(&d.sceneTarget); err != nil {
			return err
		}
		mainTarget = d.sceneTarget
	}

	clear := scene.ClearColor().Premultiplied()
	clearColor := mtl.ClearColor{
		R: float64(clear.R),
		G: float64(clear.G),
		B: float64(clear.B),
		A: float64(clear.A),
	}

	d.activeLayers = append(d.activeLayers[:0], mainTarget)
	curTarget := mainTarget
	var curEnc mtl.RenderCommandEncoder
	var err error
	curEnc, err = d.beginPass(cmd, buf, curTarget, mtl.LoadActionClear, clearColor, d.pipeline)
	if err != nil {
		return err
	}

	const quadVertexCount = 4
	batches := d.batcher.Batches
	copyIdx := d.batcher.CopyIndex
	dummy0 := d.dummy[gpu.FormatR8]
	dummy1 := d.dummy[gpu.FormatRGBA8]

	for _, step := range d.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			if curEnc.IsNil() {
				curEnc, err = d.beginPass(cmd, buf, curTarget, mtl.LoadActionLoad, mtl.ClearColor{}, d.pipeline)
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
			if err := d.drawSingleEffect(cmd, buf, d.scratchA, mtl.LoadActionDontCare, dummy0, curTarget, step.CopyIndex); err != nil {
				return err
			}
			if step.HasBlur {
				if err := d.drawSingleEffect(cmd, buf, d.scratchB, mtl.LoadActionDontCare, dummy0, d.scratchA, step.InstanceIndex); err != nil {
					return err
				}
				if err := d.drawSingleEffect(cmd, buf, curTarget, mtl.LoadActionLoad, d.scratchA, d.scratchB, step.InstanceIndex+1); err != nil {
					return err
				}
			} else {
				if err := d.drawSingleEffect(cmd, buf, curTarget, mtl.LoadActionLoad, d.scratchA, dummy1, step.InstanceIndex); err != nil {
					return err
				}
			}

		case gpubatch.StepPushBlend:
			if !curEnc.IsNil() {
				curEnc.EndEncoding()
				curEnc = mtl.RenderCommandEncoder{}
			}
			layerTex, err := d.acquireLayerTexture()
			if err != nil {
				return err
			}
			d.activeLayers = append(d.activeLayers, layerTex)
			curTarget = layerTex
			curEnc, err = d.beginPass(cmd, buf, curTarget, mtl.LoadActionClear, mtl.ClearColor{}, d.pipeline)
			if err != nil {
				return err
			}

		case gpubatch.StepPopBlend:
			if !curEnc.IsNil() {
				curEnc.EndEncoding()
				curEnc = mtl.RenderCommandEncoder{}
			}
			if len(d.activeLayers) <= 1 {
				continue
			}
			srcLayer := d.activeLayers[len(d.activeLayers)-1]
			d.activeLayers = d.activeLayers[:len(d.activeLayers)-1]
			curTarget = d.activeLayers[len(d.activeLayers)-1]
			if step.CopyIndex >= 0 {
				if err := d.drawSingleEffect(cmd, buf, d.scratchA, mtl.LoadActionDontCare, dummy0, curTarget, step.CopyIndex); err != nil {
					d.layerPool = append(d.layerPool, srcLayer)
					return err
				}
				if err := d.drawSingleEffect(cmd, buf, curTarget, mtl.LoadActionLoad, d.scratchA, srcLayer, step.InstanceIndex); err != nil {
					d.layerPool = append(d.layerPool, srcLayer)
					return err
				}
			}
			d.layerPool = append(d.layerPool, srcLayer)
		}
	}

	if !curEnc.IsNil() {
		curEnc.EndEncoding()
		curEnc = mtl.RenderCommandEncoder{}
	}
	for len(d.activeLayers) > 1 {
		last := len(d.activeLayers) - 1
		d.layerPool = append(d.layerPool, d.activeLayers[last])
		d.activeLayers = d.activeLayers[:last]
	}
	if isDrawable {
		if err := d.drawSingleEffect(cmd, buf, finalTarget, mtl.LoadActionDontCare, dummy0, mainTarget, copyIdx); err != nil {
			return err
		}
	}
	return nil
}

func (d *Driver) ReadRGBA(dst []byte) error {
	if d.device.IsNil() {
		return errClosed
	}
	if d.target.IsNil() {
		return errors.New("metal: readback requires offscreen target")
	}
	n := d.width * d.height * 4
	if len(dst) < n {
		return errors.New("metal: short RGBA destination")
	}
	defer foundation.LockThreadWithPool()()
	area := mtl.Region{Size: mtl.Extent{Width: uintptr(d.width), Height: uintptr(d.height), Depth: 1}}
	d.target.GetBytes(unsafe.Pointer(unsafe.SliceData(dst)), gpu.FormatRGBA8.BytesPerPixel()*d.width, area)
	for i := 0; i < n; i += 4 {
		dst[i], dst[i+2] = dst[i+2], dst[i]
	}
	return nil
}

func (d *Driver) Close() error {
	if d.device.IsNil() {
		return nil
	}
	defer foundation.LockThreadWithPool()()
	err := d.finishFrame()

	for _, tex := range d.pages {
		tex.Release()
	}
	for _, tex := range d.dummy {
		tex.Release()
	}
	for i := range d.buffers {
		d.buffers[i].Release()
	}
	d.releaseEffectsTextures()
	d.pass.Release()
	d.target.Release()
	d.sampler.Release()
	d.replacePipeline.Release()
	d.pipeline.Release()
	d.queue.Release()
	d.layer.Release()
	d.device.Release()
	*d = Driver{}

	return err
}
