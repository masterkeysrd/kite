//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
	"github.com/masterkeysrd/kite/internal/gpu/vulkan/shaders"
)

// Descriptor bindings, matching the set declared in shaders/sdf.vert and sdf.frag.
const (
	bindingViewport uint32 = iota
	bindingInstances
	bindingGlyphs
	bindingImages
)

// instanceOffset is where the instance storage range starts inside the frame buffer. Both
// the uniform and the storage binding must respect their device alignment limits, and
// device.checkLimits rejects any device whose requirement exceeds this fixed offset.
const instanceOffset = 256

// pipeline owns the shader modules, render-pass-independent pipeline state, and the single
// descriptor set the driver writes into. A render pass and framebuffer are created per
// attachment layout by target.go, because swapchain images and offscreen images need
// different final layouts.
type pipeline struct {
	vertexModule   uintptr
	fragmentModule uintptr

	setLayout uintptr
	layout    uintptr
	pool      uintptr
	// poolCapacity is how many sets the pool can hand out before it must be recreated. Sets
	// are allocated per batch and released in one vkResetDescriptorPool per frame.
	poolCapacity uint32
	// sets holds this frame's sets, one per batch, refilled by beginFrame.
	sets []uintptr
	// layouts is scratch storage for the per-set layout array vkAllocateDescriptorSets reads.
	layouts []uintptr
	// Per-frame descriptor allocation and write scratch, kept on the heap-owned pipeline so
	// every frame reuses the same backing storage instead of escaping fresh arrays.
	allocateInfo descriptorSetAllocateInfo
	bufferInfo   [2]descriptorBufferInfo
	imageInfos   []descriptorImageInfo
	writes       []writeDescriptorSet
	sampler      uintptr

	graphics uintptr
	// renderPass and graphicsFormat record what the current graphics pipeline was built
	// against, so switching between an offscreen target and a swapchain rebuilds only when
	// the render pass actually differs.
	renderPass     uintptr
	graphicsFormat uint32

	effectClearPass          uintptr
	effectLoadPass           uintptr
	effectFormat             uint32
	effectGraphics           uintptr
	effectReplaceGraphics    uintptr
	swapchainReplaceGraphics uintptr
	swapchainPass            uintptr

	// placeholder holds a 1x1 white view per atlas format. Untextured batches bind these so
	// no sampled descriptor is ever left unset, mirroring the Metal driver's dummy textures.
	placeholder [2]uintptr
}

// atlasFormat maps a scene texture format to the Vulkan format used for its atlas pages.
func atlasFormat(format gpu.TextureFormat) uint32 {
	if format == gpu.FormatRGBA8 {
		return formatR8G8B8A8Unorm
	}
	return formatR8Unorm
}

func placeholderIndex(format gpu.TextureFormat) int {
	if format == gpu.FormatRGBA8 {
		return 1
	}
	return 0
}

// newPipeline compiles the shaders and creates the pipeline-state objects shared by every
// colour format.
func (d *device) newPipeline(a *api, al *allocator, c *commandBuffers, fence *frameFence) (*pipeline, error) {
	p := &pipeline{}
	var err error
	if p.vertexModule, err = createShaderModule(a, d, shaders.Vertex, "vertex"); err != nil {
		p.destroy(a, d)
		return nil, err
	}
	if p.fragmentModule, err = createShaderModule(a, d, shaders.Fragment, "fragment"); err != nil {
		p.destroy(a, d)
		return nil, err
	}
	if err = p.createSamplerAndLayout(a, d); err != nil {
		p.destroy(a, d)
		return nil, err
	}
	if err = p.createPlaceholders(al, c, fence); err != nil {
		p.destroy(a, d)
		return nil, err
	}
	if err = p.createDescriptorPool(a, d, initialDescriptorSets); err != nil {
		p.destroy(a, d)
		return nil, err
	}
	return p, nil
}

// createShaderModule loads an embedded SPIR-V module.
func createShaderModule(a *api, d *device, code []byte, stage string) (uintptr, error) {
	if len(code) == 0 || len(code)%4 != 0 {
		return 0, fmt.Errorf("vulkan: %s module is %d bytes, want a whole number of words", stage, len(code))
	}
	info := shaderModuleCreateInfo{
		SType:    structureTypeShaderModuleCreateInfo,
		CodeSize: uintptr(len(code)),
		PCode:    slicePtr(code),
	}
	var module uintptr
	if err := resultError("vkCreateShaderModule",
		a.createShaderModule(d.logical, &info, 0, &module)); err != nil {
		return 0, err
	}
	runtime.KeepAlive(code)
	return module, nil
}

// createSamplerAndLayout creates the immutable linear/clamp sampler, the descriptor set
// layout that uses it, and the pipeline layout.
func (p *pipeline) createSamplerAndLayout(a *api, d *device) error {
	samplerInfo := samplerCreateInfo{
		SType:        structureTypeSamplerCreateInfo,
		MagFilter:    filterLinear,
		MinFilter:    filterLinear,
		MipmapMode:   samplerMipmapModeNearest,
		AddressModeU: samplerAddressModeClampToEdge,
		AddressModeV: samplerAddressModeClampToEdge,
		AddressModeW: samplerAddressModeClampToEdge,
		BorderColor:  borderColorFloatTransparentBlack,
		MaxLod:       1.0,
	}
	if err := resultError("vkCreateSampler", a.createSampler(d.logical, &samplerInfo, 0, &p.sampler)); err != nil {
		return err
	}

	// Both image bindings sample through the same immutable sampler, which is why the
	// shaders declare combined image samplers and no sampler is ever bound at draw time.
	immutable := [2]uintptr{p.sampler, p.sampler}
	bindings := [4]descriptorSetLayoutBinding{
		{
			Binding: bindingViewport, DescriptorType: descriptorTypeUniformBuffer,
			DescriptorCount: 1, StageFlags: shaderStageVertexBit | shaderStageFragmentBit,
		},
		{
			Binding: bindingInstances, DescriptorType: descriptorTypeStorageBuffer,
			DescriptorCount: 1, StageFlags: shaderStageVertexBit | shaderStageFragmentBit,
		},
		{
			Binding: bindingGlyphs, DescriptorType: descriptorTypeCombinedImageSampler,
			DescriptorCount: 1, StageFlags: shaderStageFragmentBit,
			PImmutableSamplers: uintptr(unsafe.Pointer(&immutable[0])),
		},
		{
			Binding: bindingImages, DescriptorType: descriptorTypeCombinedImageSampler,
			DescriptorCount: 1, StageFlags: shaderStageFragmentBit,
			PImmutableSamplers: uintptr(unsafe.Pointer(&immutable[1])),
		},
	}
	layoutInfo := descriptorSetLayoutCreateInfo{
		SType:        structureTypeDescriptorSetLayoutCreateInfo,
		BindingCount: uint32(len(bindings)),
		PBindings:    uintptr(unsafe.Pointer(&bindings[0])),
	}
	if err := resultError("vkCreateDescriptorSetLayout",
		a.createDescriptorSetLayout(d.logical, &layoutInfo, 0, &p.setLayout)); err != nil {
		return err
	}

	pipelineLayout := pipelineLayoutCreateInfo{
		SType:          structureTypePipelineLayoutCreateInfo,
		SetLayoutCount: 1,
		PSetLayouts:    uintptr(unsafe.Pointer(&p.setLayout)),
	}
	if err := resultError("vkCreatePipelineLayout",
		a.createPipelineLayout(d.logical, &pipelineLayout, 0, &p.layout)); err != nil {
		return err
	}
	runtime.KeepAlive(bindings)
	runtime.KeepAlive(immutable)
	runtime.KeepAlive(layoutInfo)
	runtime.KeepAlive(pipelineLayout)
	return nil
}

// createPlaceholders uploads the 1x1 white texels bound when a batch is untextured.
func (p *pipeline) createPlaceholders(al *allocator, c *commandBuffers, fence *frameFence) error {
	for _, format := range [2]gpu.TextureFormat{gpu.FormatR8, gpu.FormatRGBA8} {
		index := placeholderIndex(format)
		pixels := make([]byte, format.BytesPerPixel())
		for i := range pixels {
			pixels[i] = 0xFF
		}
		view, err := al.uploadPixel(c, fence, atlasFormat(format), pixels)
		if err != nil {
			return err
		}
		p.placeholder[index] = view
	}
	return nil
}

// initialDescriptorSets is the pool capacity at creation; a frame with more batches than the
// pool can serve recreates it at the needed size.
const initialDescriptorSets = 64

// createDescriptorPool creates the pool sets are drawn from. It carries no
// FREE_DESCRIPTOR_SET flag because sets are never freed individually: the whole pool is reset
// once per frame, which is both cheaper and the only legal way to reuse a set whose previous
// draw may already be recorded.
func (p *pipeline) createDescriptorPool(a *api, d *device, capacity uint32) error {
	sizes := [3]descriptorPoolSize{
		{Type: descriptorTypeUniformBuffer, DescriptorCount: capacity},
		{Type: descriptorTypeStorageBuffer, DescriptorCount: capacity},
		{Type: descriptorTypeCombinedImageSampler, DescriptorCount: capacity * 2},
	}
	poolInfo := descriptorPoolCreateInfo{
		SType:         structureTypeDescriptorPoolCreateInfo,
		MaxSets:       capacity,
		PPoolSizes:    uintptr(unsafe.Pointer(&sizes[0])),
		PoolSizeCount: uint32(len(sizes)),
	}
	pool := p.pool
	if err := resultError("vkCreateDescriptorPool",
		a.createDescriptorPool(d.logical, &poolInfo, 0, &pool)); err != nil {
		return err
	}
	if p.pool != 0 {
		a.destroyDescriptorPool(d.logical, p.pool, 0)
	}
	p.pool = pool
	p.poolCapacity = capacity
	runtime.KeepAlive(sizes)
	runtime.KeepAlive(poolInfo)
	return nil
}

// beginFrame resets the pool and allocates one descriptor set per batch. A descriptor set
// must not be updated after a draw command that uses it has been recorded, so each batch gets
// its own set rather than sharing one that is rewritten between draws.
func (p *pipeline) beginFrame(a *api, d *device, batches int) error {
	if batches <= 0 {
		p.sets = p.sets[:0]
		return nil
	}
	if uint32(batches) > p.poolCapacity {
		if err := p.createDescriptorPool(a, d, uint32(batches)); err != nil {
			return err
		}
	} else if err := resultError("vkResetDescriptorPool",
		a.resetDescriptorPool(d.logical, p.pool, 0)); err != nil {
		return err
	}

	if cap(p.layouts) < batches {
		p.layouts = make([]uintptr, batches)
	}
	layouts := p.layouts[:batches]
	for i := range layouts {
		layouts[i] = p.setLayout
	}
	p.allocateInfo = descriptorSetAllocateInfo{
		SType:              structureTypeDescriptorSetAllocateInfo,
		DescriptorPool:     p.pool,
		DescriptorSetCount: uint32(batches),
		PSetLayouts:        slicePtr(layouts),
	}
	if cap(p.sets) < batches {
		p.sets = make([]uintptr, batches)
	}
	p.sets = p.sets[:batches]
	if err := resultError("vkAllocateDescriptorSets",
		a.allocDescriptorSets(d.logical, &p.allocateInfo, &p.sets[0])); err != nil {
		p.sets = p.sets[:0]
		return err
	}
	runtime.KeepAlive(layouts)
	runtime.KeepAlive(p)
	return nil
}

// writeBatches fills every batch's descriptor set in a single vkUpdateDescriptorSets call.
// Every batch in a frame shares the same viewport uniform and instance storage buffer, while
// each batch gets its own glyph and image atlas views.
func (p *pipeline) writeBatches(a *api, d *device, batches []gpubatch.DrawBatch, atl *atlas,
	buffer uintptr, instanceBytes uint64) error {
	n := len(batches)
	if n == 0 {
		return nil
	}
	if n > len(p.sets) {
		return fmt.Errorf("vulkan: %d batches exceed %d allocated descriptor sets", n, len(p.sets))
	}
	if instanceBytes == 0 {
		instanceBytes = uint64(unsafe.Sizeof(gpubatch.Instance{}))
	}
	// The viewport uniform occupies the first instanceOffset bytes, an offset that satisfies
	// the alignment both binding types require.
	p.bufferInfo[0] = descriptorBufferInfo{Buffer: buffer, Offset: 0, Range: instanceOffset}
	p.bufferInfo[1] = descriptorBufferInfo{Buffer: buffer, Offset: instanceOffset, Range: instanceBytes}
	if cap(p.imageInfos) < 2*n {
		p.imageInfos = make([]descriptorImageInfo, 2*n)
	}
	imageInfos := p.imageInfos[:2*n]
	if cap(p.writes) < 4*n {
		p.writes = make([]writeDescriptorSet, 4*n)
	}
	writes := p.writes[:4*n]

	glyphFallback := p.placeholder[placeholderIndex(gpu.FormatR8)]
	imageFallback := p.placeholder[placeholderIndex(gpu.FormatRGBA8)]
	viewportInfoPtr := uintptr(unsafe.Pointer(&p.bufferInfo[0]))
	instanceInfoPtr := uintptr(unsafe.Pointer(&p.bufferInfo[1]))

	for i, batch := range batches {
		glyphs := glyphFallback
		images := imageFallback
		if batch.Textured {
			if view := atl.get(batch.Format, batch.Page); view != 0 {
				if batch.Format == gpu.FormatR8 {
					glyphs = view
				} else {
					images = view
				}
			}
		}
		imgBase := 2 * i
		imageInfos[imgBase] = descriptorImageInfo{ImageView: glyphs, ImageLayout: imageLayoutShaderReadOnlyOptimal}
		imageInfos[imgBase+1] = descriptorImageInfo{ImageView: images, ImageLayout: imageLayoutShaderReadOnlyOptimal}

		set := p.sets[i]
		wBase := 4 * i
		writes[wBase] = writeDescriptorSet{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingViewport,
			DescriptorCount: 1, DescriptorType: descriptorTypeUniformBuffer,
			PBufferInfo: viewportInfoPtr,
		}
		writes[wBase+1] = writeDescriptorSet{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingInstances,
			DescriptorCount: 1, DescriptorType: descriptorTypeStorageBuffer,
			PBufferInfo: instanceInfoPtr,
		}
		writes[wBase+2] = writeDescriptorSet{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingGlyphs,
			DescriptorCount: 1, DescriptorType: descriptorTypeCombinedImageSampler,
			PImageInfo: uintptr(unsafe.Pointer(&imageInfos[imgBase])),
		}
		writes[wBase+3] = writeDescriptorSet{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingImages,
			DescriptorCount: 1, DescriptorType: descriptorTypeCombinedImageSampler,
			PImageInfo: uintptr(unsafe.Pointer(&imageInfos[imgBase+1])),
		}
	}
	a.writeDescriptorSets(d.logical, uint32(len(writes)), &writes[0], 0, 0)
	runtime.KeepAlive(p)
	return nil
}

// bindBatch binds a batch's descriptor set.
func (p *pipeline) bindBatch(a *api, c *commandBuffers, index int) error {
	if index >= len(p.sets) {
		return fmt.Errorf("vulkan: no descriptor set for batch %d of %d", index, len(p.sets))
	}
	a.cmdBindDescriptorSets(c.buffer, pipelineBindPointGraphics, p.layout,
		bindingViewport, 1, &p.sets[index], 0, nil)
	return nil
}

func (p *pipeline) writeEffectSet(a *api, d *device, setIndex int, view0, view1, buffer uintptr, instanceBytes uint64) error {
	if setIndex >= len(p.sets) {
		return fmt.Errorf("vulkan: effect descriptor set %d exceeds %d", setIndex, len(p.sets))
	}
	if view0 == 0 {
		view0 = p.placeholder[placeholderIndex(gpu.FormatR8)]
	}
	if view1 == 0 {
		view1 = p.placeholder[placeholderIndex(gpu.FormatRGBA8)]
	}
	if instanceBytes == 0 {
		instanceBytes = uint64(unsafe.Sizeof(gpubatch.Instance{}))
	}
	p.bufferInfo[0] = descriptorBufferInfo{Buffer: buffer, Offset: 0, Range: instanceOffset}
	p.bufferInfo[1] = descriptorBufferInfo{Buffer: buffer, Offset: instanceOffset, Range: instanceBytes}
	var imgInfos [2]descriptorImageInfo
	imgInfos[0] = descriptorImageInfo{ImageView: view0, ImageLayout: imageLayoutShaderReadOnlyOptimal}
	imgInfos[1] = descriptorImageInfo{ImageView: view1, ImageLayout: imageLayoutShaderReadOnlyOptimal}
	set := p.sets[setIndex]
	writes := [4]writeDescriptorSet{
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingViewport,
			DescriptorCount: 1, DescriptorType: descriptorTypeUniformBuffer,
			PBufferInfo: uintptr(unsafe.Pointer(&p.bufferInfo[0])),
		},
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingInstances,
			DescriptorCount: 1, DescriptorType: descriptorTypeStorageBuffer,
			PBufferInfo: uintptr(unsafe.Pointer(&p.bufferInfo[1])),
		},
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingGlyphs,
			DescriptorCount: 1, DescriptorType: descriptorTypeCombinedImageSampler,
			PImageInfo: uintptr(unsafe.Pointer(&imgInfos[0])),
		},
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingImages,
			DescriptorCount: 1, DescriptorType: descriptorTypeCombinedImageSampler,
			PImageInfo: uintptr(unsafe.Pointer(&imgInfos[1])),
		},
	}
	a.writeDescriptorSets(d.logical, uint32(len(writes)), &writes[0], 0, 0)
	runtime.KeepAlive(imgInfos)
	runtime.KeepAlive(writes)
	runtime.KeepAlive(p)
	return nil
}

func (p *pipeline) ensureEffectPipelines(a *api, d *device, format uint32) error {
	if p.effectLoadPass != 0 && p.effectFormat == format {
		return nil
	}
	p.destroyEffectPipelines(a, d)
	var err error
	if p.effectClearPass, err = d.renderPassWithOp(a, format, imageLayoutUndefined, imageLayoutShaderReadOnlyOptimal, attachmentLoadOpClear); err != nil {
		p.destroyEffectPipelines(a, d)
		return err
	}
	if p.effectLoadPass, err = d.renderPassWithOp(a, format, imageLayoutShaderReadOnlyOptimal, imageLayoutShaderReadOnlyOptimal, attachmentLoadOpLoad); err != nil {
		p.destroyEffectPipelines(a, d)
		return err
	}
	if p.effectGraphics, err = p.buildGraphicsPipeline(a, d, p.effectLoadPass, true); err != nil {
		p.destroyEffectPipelines(a, d)
		return err
	}
	if p.effectReplaceGraphics, err = p.buildGraphicsPipeline(a, d, p.effectLoadPass, false); err != nil {
		p.destroyEffectPipelines(a, d)
		return err
	}
	p.effectFormat = format
	return nil
}

func (p *pipeline) ensureSwapchainReplace(a *api, d *device, renderPass uintptr) error {
	if p.swapchainReplaceGraphics != 0 && p.swapchainPass == renderPass {
		return nil
	}
	if p.swapchainReplaceGraphics != 0 {
		a.destroyPipeline(d.logical, p.swapchainReplaceGraphics, 0)
		p.swapchainReplaceGraphics = 0
	}
	gp, err := p.buildGraphicsPipeline(a, d, renderPass, false)
	if err != nil {
		return err
	}
	p.swapchainReplaceGraphics = gp
	p.swapchainPass = renderPass
	return nil
}

func (p *pipeline) destroyEffectPipelines(a *api, d *device) {
	if p.effectGraphics != 0 {
		a.destroyPipeline(d.logical, p.effectGraphics, 0)
		p.effectGraphics = 0
	}
	if p.effectReplaceGraphics != 0 {
		a.destroyPipeline(d.logical, p.effectReplaceGraphics, 0)
		p.effectReplaceGraphics = 0
	}
	if p.swapchainReplaceGraphics != 0 {
		a.destroyPipeline(d.logical, p.swapchainReplaceGraphics, 0)
		p.swapchainReplaceGraphics = 0
	}
	if p.effectClearPass != 0 {
		a.destroyRenderPass(d.logical, p.effectClearPass, 0)
		p.effectClearPass = 0
	}
	if p.effectLoadPass != 0 {
		a.destroyRenderPass(d.logical, p.effectLoadPass, 0)
		p.effectLoadPass = 0
	}
	p.effectFormat = 0
	p.swapchainPass = 0
}

// createGraphics builds the graphics pipeline against a specific render pass and colour
// format, and keeps the existing one when neither changed.
func (p *pipeline) createGraphics(a *api, d *device, renderPass uintptr, format uint32) error {
	if p.graphics != 0 && p.renderPass == renderPass && p.graphicsFormat == format {
		return nil
	}
	if p.graphics != 0 {
		a.destroyPipeline(d.logical, p.graphics, 0)
		p.graphics = 0
	}
	gp, err := p.buildGraphicsPipeline(a, d, renderPass, true)
	if err != nil {
		return err
	}
	p.graphics = gp
	p.renderPass = renderPass
	p.graphicsFormat = format
	return nil
}

func (p *pipeline) buildGraphicsPipeline(a *api, d *device, renderPass uintptr, blendEnable bool) (uintptr, error) {

	entryPoint := cString(shaderEntryPoint)
	stages := [2]pipelineShaderStageCreateInfo{
		{
			SType:  structureTypePipelineShaderStageCreateInfo,
			Stage:  shaderStageVertexBit,
			Module: p.vertexModule,
			PName:  uintptr(unsafe.Pointer(&entryPoint[0])),
		},
		{
			SType:  structureTypePipelineShaderStageCreateInfo,
			Stage:  shaderStageFragmentBit,
			Module: p.fragmentModule,
			PName:  uintptr(unsafe.Pointer(&entryPoint[0])),
		},
	}
	// No vertex attributes: geometry comes from gl_VertexIndex and the instance buffer.
	vertexInput := pipelineVertexInputStateCreateInfo{
		SType: structureTypePipelineVertexInputStateCreateInfo,
	}
	inputAssembly := pipelineInputAssemblyStateCreateInfo{
		SType:    structureTypePipelineInputAssemblyStateCreateInfo,
		Topology: primitiveTopologyTriangleStrip,
	}
	viewportState := pipelineViewportStateCreateInfo{
		SType:         structureTypePipelineViewportStateCreateInfo,
		ViewportCount: 1,
		ScissorCount:  1,
	}
	rasterizer := pipelineRasterizationStateCreateInfo{
		SType:       structureTypePipelineRasterizationStateCreateInfo,
		PolygonMode: polygonModeFill,
		FrontFace:   frontFaceClockwise,
		CullMode:    cullModeNone,
		LineWidth:   1.0,
	}
	multisample := pipelineMultisampleStateCreateInfo{
		SType:                structureTypePipelineMultisampleStateCreateInfo,
		RasterizationSamples: sampleCount1Bit,
	}
	depthStencil := pipelineDepthStencilStateCreateInfo{
		SType: structureTypePipelineDepthStencilStateCreateInfo,
	}
	// The shaders emit premultiplied colour, so this is the standard premultiplied-alpha
	// over blend: one + destination * (1 - source alpha).
	var blendEnableFlag uint32
	if blendEnable {
		blendEnableFlag = vkTrue
	}
	blend := pipelineColorBlendAttachmentState{
		BlendEnable:         blendEnableFlag,
		SrcColorBlendFactor: blendFactorOne,
		DstColorBlendFactor: blendFactorOneMinusSrcAlpha,
		ColorBlendOp:        blendOpAdd,
		SrcAlphaBlendFactor: blendFactorOne,
		DstAlphaBlendFactor: blendFactorOneMinusSrcAlpha,
		AlphaBlendOp:        blendOpAdd,
		ColorWriteMask:      colorComponentRBit | colorComponentGBit | colorComponentBBit | colorComponentABit,
	}
	colorBlend := pipelineColorBlendStateCreateInfo{
		SType:           structureTypePipelineColorBlendStateCreateInfo,
		AttachmentCount: 1,
		PAttachments:    uintptr(unsafe.Pointer(&blend)),
	}
	dynamicStates := [2]uint32{dynamicStateViewport, dynamicStateScissor}
	dynamic := pipelineDynamicStateCreateInfo{
		SType:             structureTypePipelineDynamicStateCreateInfo,
		DynamicStateCount: uint32(len(dynamicStates)),
		PDynamicStates:    uintptr(unsafe.Pointer(&dynamicStates[0])),
	}

	info := graphicsPipelineCreateInfo{
		SType:               structureTypeGraphicsPipelineCreateInfo,
		StageCount:          uint32(len(stages)),
		PStages:             uintptr(unsafe.Pointer(&stages[0])),
		PVertexInputState:   uintptr(unsafe.Pointer(&vertexInput)),
		PInputAssemblyState: uintptr(unsafe.Pointer(&inputAssembly)),
		PViewportState:      uintptr(unsafe.Pointer(&viewportState)),
		PRasterizationState: uintptr(unsafe.Pointer(&rasterizer)),
		PMultisampleState:   uintptr(unsafe.Pointer(&multisample)),
		PDepthStencilState:  uintptr(unsafe.Pointer(&depthStencil)),
		PColorBlendState:    uintptr(unsafe.Pointer(&colorBlend)),
		PDynamicState:       uintptr(unsafe.Pointer(&dynamic)),
		Layout:              p.layout,
		RenderPass:          renderPass,
		Subpass:             0,
	}
	var gp uintptr
	if err := resultError("vkCreateGraphicsPipelines",
		a.createGraphicsPipelines(d.logical, 0, 1, &info, 0, &gp)); err != nil {
		return 0, err
	}
	for _, keep := range []any{stages, entryPoint, vertexInput, inputAssembly, viewportState,
		rasterizer, multisample, depthStencil, blend, colorBlend, dynamicStates, dynamic, info} {
		runtime.KeepAlive(keep)
	}
	return gp, nil
}

// destroy releases every object the pipeline owns.
func (p *pipeline) destroy(a *api, d *device) {
	if a == nil || d == nil || d.logical == 0 {
		return
	}
	p.destroyEffectPipelines(a, d)
	if p.graphics != 0 {
		a.destroyPipeline(d.logical, p.graphics, 0)
		p.graphics = 0
	}
	if p.pool != 0 {
		a.destroyDescriptorPool(d.logical, p.pool, 0)
		p.pool = 0
		p.poolCapacity = 0
	}
	p.sets = nil
	// The allocator owns the placeholder views along with their images, so the pipeline only
	// forgets them.
	p.placeholder = [2]uintptr{}
	if p.layout != 0 {
		a.destroyPipelineLayout(d.logical, p.layout, 0)
		p.layout = 0
	}
	if p.setLayout != 0 {
		a.destroyDescriptorSetLayout(d.logical, p.setLayout, 0)
		p.setLayout = 0
	}
	if p.sampler != 0 {
		a.destroySampler(d.logical, p.sampler, 0)
		p.sampler = 0
	}
	if p.vertexModule != 0 {
		a.destroyShaderModule(d.logical, p.vertexModule, 0)
		p.vertexModule = 0
	}
	if p.fragmentModule != 0 {
		a.destroyShaderModule(d.logical, p.fragmentModule, 0)
		p.fragmentModule = 0
	}
}
