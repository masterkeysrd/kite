//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
)

const (
	// offscreenFormat is the colour format used when the driver renders to its own image.
	// RGBA order is chosen so ReadRGBA returns bytes in the order gpu expects, with no
	// channel swap the way the BGRA Metal target needs one.
	offscreenFormat = formatR8G8B8A8Unorm

	// subpassContentsInline is VK_SUBPASS_CONTENTS_INLINE: draw commands are recorded
	// directly into the primary command buffer.
	subpassContentsInline = 0
)

// renderPass creates a single-subpass render pass for one colour format and final layout.
// The swapchain and offscreen passes differ only in that final layout, which is why the
// graphics pipeline is rebuilt when the pass changes.
func (d *device) renderPass(a *api, format, finalLayout uint32) (uintptr, error) {
	return d.renderPassWithOp(a, format, imageLayoutUndefined, finalLayout, attachmentLoadOpClear)
}

func (d *device) renderPassWithOp(a *api, format, initialLayout, finalLayout, loadOp uint32) (uintptr, error) {
	attachment := attachmentDescription{
		Format:         format,
		Samples:        sampleCount1Bit,
		LoadOp:         loadOp,
		StoreOp:        attachmentStoreOpStore,
		StencilLoadOp:  attachmentLoadOpDontCare,
		StencilStoreOp: attachmentStoreOpStore,
		InitialLayout:  initialLayout,
		FinalLayout:    finalLayout,
	}
	colorReference := attachmentReference{Attachment: 0, Layout: imageLayoutColorAttachmentOptimal}
	subpass := subpassDescription{
		PipelineBindPoint:    pipelineBindPointGraphics,
		ColorAttachmentCount: 1,
		PColorAttachments:    uintptr(unsafe.Pointer(&colorReference)),
	}
	dependencies := [2]subpassDependency{
		{
			SrcSubpass:    subpassExternal,
			DstSubpass:    0,
			SrcStageMask:  pipelineStageColorAttachmentOutputBit,
			DstStageMask:  pipelineStageColorAttachmentOutputBit,
			DstAccessMask: accessColorAttachmentWriteBit,
		},
		{
			SrcSubpass:    0,
			DstSubpass:    subpassExternal,
			SrcStageMask:  pipelineStageColorAttachmentOutputBit,
			DstStageMask:  pipelineStageColorAttachmentOutputBit,
			SrcAccessMask: accessColorAttachmentWriteBit,
			DstAccessMask: accessColorAttachmentReadBit,
		},
	}
	if finalLayout == imageLayoutShaderReadOnlyOptimal || initialLayout == imageLayoutShaderReadOnlyOptimal {
		dependencies = [2]subpassDependency{
			{
				SrcSubpass:    subpassExternal,
				DstSubpass:    0,
				SrcStageMask:  pipelineStageFragmentShaderBit | pipelineStageColorAttachmentOutputBit,
				DstStageMask:  pipelineStageColorAttachmentOutputBit,
				SrcAccessMask: accessShaderReadBit | accessColorAttachmentWriteBit,
				DstAccessMask: accessColorAttachmentReadBit | accessColorAttachmentWriteBit,
			},
			{
				SrcSubpass:    0,
				DstSubpass:    subpassExternal,
				SrcStageMask:  pipelineStageColorAttachmentOutputBit,
				DstStageMask:  pipelineStageFragmentShaderBit | pipelineStageColorAttachmentOutputBit | pipelineStageTransferBit,
				SrcAccessMask: accessColorAttachmentWriteBit,
				DstAccessMask: accessShaderReadBit | accessColorAttachmentReadBit | accessColorAttachmentWriteBit | accessTransferReadBit,
			},
		}
	}
	info := renderPassCreateInfo{
		SType:           structureTypeRenderPassCreateInfo,
		AttachmentCount: 1,
		PAttachments:    uintptr(unsafe.Pointer(&attachment)),
		SubpassCount:    1,
		PSubpasses:      uintptr(unsafe.Pointer(&subpass)),
		DependencyCount: uint32(len(dependencies)),
		PDependencies:   uintptr(unsafe.Pointer(&dependencies[0])),
	}
	var pass uintptr
	if err := resultError("vkCreateRenderPass",
		a.createRenderPass(d.logical, &info, 0, &pass)); err != nil {
		return 0, err
	}
	runtime.KeepAlive(attachment)
	runtime.KeepAlive(colorReference)
	runtime.KeepAlive(subpass)
	runtime.KeepAlive(dependencies)
	runtime.KeepAlive(info)
	return pass, nil
}

// framebuffer wraps one colour attachment in a render pass.
func (d *device) framebuffer(a *api, renderPass, view uintptr, width, height uint32) (uintptr, error) {
	attachments := [1]uintptr{view}
	info := framebufferCreateInfo{
		SType:           structureTypeFramebufferCreateInfo,
		RenderPass:      renderPass,
		AttachmentCount: 1,
		PAttachments:    uintptr(unsafe.Pointer(&attachments[0])),
		Width:           width,
		Height:          height,
		Layers:          1,
	}
	var framebuffer uintptr
	if err := resultError("vkCreateFramebuffer",
		a.createFramebuffer(d.logical, &info, 0, &framebuffer)); err != nil {
		return 0, err
	}
	runtime.KeepAlive(attachments)
	runtime.KeepAlive(info)
	return framebuffer, nil
}

// offscreen is the driver's own colour image plus the pass and framebuffer that draw into
// it. Its final layout is transfer-source so ReadRGBA can copy it out without an extra
// barrier inside the frame.
type offscreen struct {
	block       *allocation
	renderPass  uintptr
	framebuffer uintptr
	effectFB    uintptr
	width       uint32
	height      uint32
}

// newOffscreen creates the offscreen colour image, pass and framebuffer for a size.
func newOffscreen(a *api, d *device, al *allocator, width, height uint32) (*offscreen, error) {
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("vulkan: invalid offscreen size %dx%d", width, height)
	}
	target := &offscreen{width: width, height: height}
	block, err := al.newImage(width, height, offscreenFormat,
		imageUsageColorAttachmentBit|imageUsageTransferSrcBit|imageUsageSampledBit)
	if err != nil {
		return nil, err
	}
	target.block = block
	view, err := al.imageView(block.image, offscreenFormat)
	if err != nil {
		target.destroy(a, d, al)
		return nil, err
	}
	block.view = view
	if target.renderPass, err = d.renderPass(a, offscreenFormat, imageLayoutTransferSrcOptimal); err != nil {
		target.destroy(a, d, al)
		return nil, err
	}
	if target.framebuffer, err = d.framebuffer(a, target.renderPass, view, width, height); err != nil {
		target.destroy(a, d, al)
		return nil, err
	}
	return target, nil
}

// destroy releases the framebuffer, pass and image. The device must still be alive.
func (t *offscreen) destroy(a *api, d *device, al *allocator) {
	if t == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	if t.effectFB != 0 {
		a.destroyFramebuffer(d.logical, t.effectFB, 0)
		t.effectFB = 0
	}
	if t.framebuffer != 0 {
		a.destroyFramebuffer(d.logical, t.framebuffer, 0)
		t.framebuffer = 0
	}
	if t.renderPass != 0 {
		a.destroyRenderPass(d.logical, t.renderPass, 0)
		t.renderPass = 0
	}
	if t.block != nil && al != nil {
		al.free(t.block)
		t.block = nil
	}
}

type effectTarget struct {
	block       *allocation
	framebuffer uintptr
	format      uint32
	width       uint32
	height      uint32
}

func newEffectTarget(a *api, d *device, al *allocator, renderPass uintptr, format, width, height uint32) (*effectTarget, error) {
	block, err := al.newImage(width, height, format, imageUsageColorAttachmentBit|imageUsageSampledBit)
	if err != nil {
		return nil, err
	}
	view, err := al.imageView(block.image, format)
	if err != nil {
		al.free(block)
		return nil, err
	}
	block.view = view
	fb, err := d.framebuffer(a, renderPass, view, width, height)
	if err != nil {
		al.free(block)
		return nil, err
	}
	return &effectTarget{block: block, framebuffer: fb, format: format, width: width, height: height}, nil
}

func (t *effectTarget) destroy(a *api, d *device, al *allocator) {
	if t == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	if t.framebuffer != 0 {
		a.destroyFramebuffer(d.logical, t.framebuffer, 0)
		t.framebuffer = 0
	}
	if t.block != nil && al != nil {
		al.free(t.block)
		t.block = nil
	}
}

// clearColorValue packs a premultiplied colour into the union Vulkan expects.
func packClearColor(c backend.Color) clearValue {
	return clearValue{words: [4]uint32{
		math.Float32bits(c.R), math.Float32bits(c.G), math.Float32bits(c.B), math.Float32bits(c.A),
	}}
}

// beginRenderPass starts a pass that clears the whole attachment.
func beginRenderPass(a *api, c *commandBuffers, renderPass, framebuffer uintptr, width, height uint32, clear backend.Color) {
	c.clearColor = packClearColor(clear.Premultiplied())
	c.passBegin = renderPassBeginInfo{
		SType:           structureTypeRenderPassBeginInfo,
		RenderPass:      renderPass,
		Framebuffer:     framebuffer,
		RenderArea:      rect2D{Extent: extent2D{Width: width, Height: height}},
		ClearValueCount: 1,
		PClearValues:    uintptr(unsafe.Pointer(&c.clearColor)),
	}
	a.cmdBeginRenderPass(c.buffer, &c.passBegin, subpassContentsInline)
	runtime.KeepAlive(c)
}

// readback copies the offscreen colour image into host memory as RGBA8. The image ends each
// render pass in transfer-source layout, so only the reverse transition is recorded here to
// leave the target ready for the next frame.
func (d *device) readback(a *api, al *allocator, c *commandBuffers, fence *frameFence, target *offscreen, dst []byte) error {
	needed := int(target.width) * int(target.height) * backend.FormatRGBA8.BytesPerPixel()
	if len(dst) < needed {
		return errShortReadback
	}
	buffer, err := al.newBuffer(uint64(needed), bufferUsageTransferDstBit, true)
	if err != nil {
		return err
	}
	defer al.free(buffer)

	if err := c.begin(a); err != nil {
		return err
	}

	region := bufferImageCopy{
		BufferImageHeight: target.height,
		ImageSubresource:  imageSubresourceLayers{AspectMask: imageAspectColorBit, LayerCount: 1},
		ImageExtent:       extent3D{Width: target.width, Height: target.height, Depth: 1},
	}
	a.cmdCopyImageToBuffer(c.buffer, target.block.image, imageLayoutTransferSrcOptimal,
		buffer.buffer, 1, &region)
	// Back to UNDEFINED rather than a readable layout: the next pass clears the whole image,
	// so nothing needs to survive the readback.
	transitionImage(a, c, target.block.image, &target.block.layout,
		pipelineStageTopOfPipeBit, 0, imageLayoutUndefined)

	if err := submitAndWait(d, a, c, fence); err != nil {
		return err
	}
	if err := al.invalidate(buffer, 0, uint64(needed)); err != nil {
		return err
	}
	copy(dst[:needed], mappedSlice[byte](buffer.mapped, needed))
	runtime.KeepAlive(region)
	return nil
}
