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
)

type textureKey struct {
	format gpu.TextureFormat
	page   uint16
}

var errClosed = errors.New("metal: driver closed")

type Driver struct {
	device      mtl.Device
	queue       mtl.CommandQueue
	pipeline    mtl.RenderPipelineState
	sampler     mtl.SamplerState
	layer       mtl.Layer
	target      mtl.Texture
	buffer      mtl.Buffer
	inFlight    mtl.CommandBuffer
	dummy       [2]mtl.Texture
	pages       map[textureKey]mtl.Texture
	batcher     Batcher
	width       int
	height      int
	capacity    int
	storageMode mtl.StorageMode
}

func NewLayerDriver(metalLayer uintptr) (*Driver, error) {
	if metalLayer == 0 {
		return nil, errors.New("metal: nil CAMetalLayer")
	}
	return newDriver(mtl.LayerFromPtr(metalLayer), 0, 0, 1)
}

func NewOffscreenDriver(widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	return newDriver(mtl.Layer{}, widthPx, heightPx, scaleFactor)
}

func newDriver(layer mtl.Layer, width, height int, scale float32) (*Driver, error) {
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
	if !layer.IsNil() {
		d.layer = layer.Retain()
		layer.SetDevice(device)
		layer.SetPixelFormat(mtl.PixelFormatBGRA8Unorm)
		layer.SetSRGBColorSpace()
		layer.SetFramebufferOnly(true)
		layer.SetDisplaySyncEnabled(true)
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
	return err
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
	d.width, d.height = widthPx, heightPx
	return nil
}

func (d *Driver) finishFrame() error {
	cmd := d.inFlight
	if cmd.IsNil() {
		return nil
	}
	d.inFlight = mtl.CommandBuffer{}
	defer cmd.Release()
	cmd.WaitUntilCompleted()
	return cmd.CheckError("execute frame")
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

func (d *Driver) prepareBuffer(scene *gpu.Scene) error {
	instances := d.batcher.Instances
	required := instanceOffset + len(instances)*int(unsafe.Sizeof(Instance{}))
	if required > d.capacity {
		capacity := max(required, 2*d.capacity)
		buffer := d.device.NewBuffer(capacity, mtl.StorageModeShared)
		if buffer.IsNil() {
			return errors.New("metal: allocate frame buffer failed")
		}
		d.buffer.Release()
		d.buffer = buffer
		d.capacity = capacity
	}
	ptr := d.buffer.Contents()
	view := scene.Viewport()
	*(*[4]float32)(ptr) = [4]float32{view.Width, view.Height, scene.ScaleFactor(), 0}
	copy(unsafe.Slice((*Instance)(unsafe.Add(ptr, instanceOffset)), len(instances)), instances)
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
	if err := d.finishFrame(); err != nil {
		return err
	}
	batches := d.batcher.Build(scene)
	for _, b := range batches {
		if b.Textured && d.pages[textureKey{b.Format, b.Page}].IsNil() {
			return fmt.Errorf("metal: atlas page %d format %d not uploaded", b.Page, b.Format)
		}
	}
	if err := d.prepareBuffer(scene); err != nil {
		return err
	}
	target := d.target
	var drawable mtl.Drawable
	if !d.layer.IsNil() {
		drawable = d.layer.NextDrawable()
		target = drawable.Texture()
	}
	if target.IsNil() {
		return errors.New("metal: acquire render target failed")
	}
	pass := mtl.NewRenderPassDescriptor()
	colorAttachment := pass.ColorAttachment(0)
	colorAttachment.SetTexture(target)
	colorAttachment.SetLoadAction(mtl.LoadActionClear)
	colorAttachment.SetStoreAction(mtl.StoreActionStore)
	clear := scene.ClearColor().Premultiplied()
	colorAttachment.SetClearColor(mtl.ClearColor{
		R: float64(clear.R),
		G: float64(clear.G),
		B: float64(clear.B),
		A: float64(clear.A),
	})
	cmd := d.queue.CommandBuffer()
	encoder := cmd.RenderCommandEncoder(pass)
	if encoder.IsNil() {
		return errors.New("metal: create render encoder failed")
	}
	encoder.SetRenderPipelineState(d.pipeline)
	encoder.SetFragmentSamplerState(d.sampler, 0)
	const viewportSlot, instancesSlot = 0, 1
	encoder.SetVertexBuffer(d.buffer, 0, viewportSlot)
	encoder.SetVertexBuffer(d.buffer, instanceOffset, instancesSlot)
	encoder.SetFragmentBuffer(d.buffer, 0, viewportSlot)
	encoder.SetFragmentBuffer(d.buffer, instanceOffset, instancesSlot)
	const quadVertexCount = 4
	for _, batch := range batches {
		textures := d.dummy
		if batch.Textured {
			textures[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}]
		}
		for slot, tex := range textures {
			encoder.SetFragmentTexture(tex, slot)
		}
		encoder.DrawPrimitives(mtl.PrimitiveTypeTriangleStrip, 0, quadVertexCount, batch.Count, batch.First)
	}
	encoder.EndEncoding()
	if !drawable.IsNil() {
		cmd.PresentDrawable(drawable)
	} else if d.storageMode == mtl.StorageModeManaged {
		blit := cmd.BlitCommandEncoder()
		blit.SynchronizeResource(target)
		blit.EndEncoding()
	}
	d.inFlight = cmd.Retain()
	cmd.Commit()
	if drawable.IsNil() {
		return d.finishFrame()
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
	d.buffer.Release()
	d.target.Release()
	d.sampler.Release()
	d.pipeline.Release()
	d.queue.Release()
	d.layer.Release()
	d.device.Release()
	*d = Driver{}

	return err
}
