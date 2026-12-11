//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"fmt"
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"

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

// pipelineKey identifies a cached graphics pipeline by target colour format and blend mode.
// In Vulkan a VkPipeline is compatible with any render pass having a matching attachment format
// and sample count, so offscreen and swapchain passes of the same format share one pipeline.
type pipelineKey struct {
	format      uint32
	blendEnable bool
}

// effectPipelines caches the offscreen effect render passes and graphics pipelines for one
// colour format.
type effectPipelines struct {
	clearPass       uintptr
	loadPass        uintptr
	graphics        uintptr
	replaceGraphics uintptr
}

func (ep *effectPipelines) destroy(a *api, d *device) {
	if ep == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	if ep.graphics != 0 {
		a.destroyPipeline(d.logical, ep.graphics, 0)
		ep.graphics = 0
	}
	if ep.replaceGraphics != 0 {
		a.destroyPipeline(d.logical, ep.replaceGraphics, 0)
		ep.replaceGraphics = 0
	}
	if ep.clearPass != 0 {
		a.destroyRenderPass(d.logical, ep.clearPass, 0)
		ep.clearPass = 0
	}
	if ep.loadPass != 0 {
		a.destroyRenderPass(d.logical, ep.loadPass, 0)
		ep.loadPass = 0
	}
}

// pipeline owns the shared shader modules, immutable sampler, descriptor/pipeline layouts,
// placeholder views, and cached graphics/effect pipelines on a Driver.
type pipeline struct {
	vertexModule   uintptr
	fragmentModule uintptr

	setLayout uintptr
	layout    uintptr
	sampler   uintptr

	graphics map[pipelineKey]uintptr
	effects  map[uint32]*effectPipelines

	// placeholder holds a 1x1 white view per atlas format. Untextured batches bind these so
	// no sampled descriptor is ever left unset, mirroring the Metal driver's dummy textures.
	placeholder [2]uintptr
}

// descriptors owns one Surface's descriptor pool and per-frame allocation/write scratch so
// resetting descriptors on one Surface never disturbs another Surface's in-flight frame.
type descriptors struct {
	pool uintptr
	// poolCapacity is how many sets the pool can hand out before it must be recreated. Sets
	// are allocated per batch and released in one vkResetDescriptorPool per frame.
	poolCapacity uint32
	// sets holds this frame's sets, one per batch, refilled by beginFrame.
	sets []uintptr
	// layouts is scratch storage for the per-set layout array vkAllocateDescriptorSets reads.
	layouts []uintptr
	// Per-frame descriptor allocation and write scratch, kept on the heap-owned descriptors so
	// every frame reuses the same backing storage instead of escaping fresh arrays.
	allocateInfo descriptorSetAllocateInfo
	bufferInfo   [2]descriptorBufferInfo
	imageInfos   []descriptorImageInfo
	writes       []writeDescriptorSet
}

// atlasFormat maps a scene texture format to the Vulkan format used for its atlas pages.
func atlasFormat(format backend.TextureFormat) uint32 {
	if format == backend.FormatRGBA8 {
		return formatR8G8B8A8Unorm
	}
	return formatR8Unorm
}

func placeholderIndex(format backend.TextureFormat) int {
	if format == backend.FormatRGBA8 {
		return 1
	}
	return 0
}

// newPipeline compiles the shaders and creates the pipeline-state objects shared by every
// colour format and surface on a Driver.
func (d *device) newPipeline(a *api, al *allocator, c *commandBuffers, fence *frameFence) (*pipeline, error) {
	p := &pipeline{
		graphics: make(map[pipelineKey]uintptr, 4),
		effects:  make(map[uint32]*effectPipelines, 2),
	}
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
	for _, format := range [2]backend.TextureFormat{backend.FormatR8, backend.FormatRGBA8} {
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

// newDescriptors allocates a per-surface descriptor pool and scratch buffers.
func newDescriptors(a *api, d *device) (*descriptors, error) {
	ds := &descriptors{}
	if err := ds.createPool(a, d, initialDescriptorSets); err != nil {
		return nil, err
	}
	return ds, nil
}

// createPool creates the pool sets are drawn from. It carries no FREE_DESCRIPTOR_SET flag
// because sets are never freed individually: the whole pool is reset once per frame, which is
// both cheaper and the only legal way to reuse a set whose previous draw may already be recorded.
func (ds *descriptors) createPool(a *api, d *device, capacity uint32) error {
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
	pool := ds.pool
	if err := resultError("vkCreateDescriptorPool",
		a.createDescriptorPool(d.logical, &poolInfo, 0, &pool)); err != nil {
		return err
	}
	if ds.pool != 0 {
		a.destroyDescriptorPool(d.logical, ds.pool, 0)
	}
	ds.pool = pool
	ds.poolCapacity = capacity
	runtime.KeepAlive(sizes)
	runtime.KeepAlive(poolInfo)
	return nil
}

// beginFrame resets the pool and allocates one descriptor set per batch. A descriptor set
// must not be updated after a draw command that uses it has been recorded, so each batch gets
// its own set rather than sharing one that is rewritten between draws.
func (ds *descriptors) beginFrame(a *api, d *device, setLayout uintptr, batches int) error {
	if batches <= 0 {
		ds.sets = ds.sets[:0]
		return nil
	}
	if uint32(batches) > ds.poolCapacity {
		if err := ds.createPool(a, d, uint32(batches)); err != nil {
			return err
		}
	} else if err := resultError("vkResetDescriptorPool",
		a.resetDescriptorPool(d.logical, ds.pool, 0)); err != nil {
		return err
	}

	if cap(ds.layouts) < batches {
		ds.layouts = make([]uintptr, batches)
	}
	layouts := ds.layouts[:batches]
	for i := range layouts {
		layouts[i] = setLayout
	}
	ds.allocateInfo = descriptorSetAllocateInfo{
		SType:              structureTypeDescriptorSetAllocateInfo,
		DescriptorPool:     ds.pool,
		DescriptorSetCount: uint32(batches),
		PSetLayouts:        slicePtr(layouts),
	}
	if cap(ds.sets) < batches {
		ds.sets = make([]uintptr, batches)
	}
	ds.sets = ds.sets[:batches]
	if err := resultError("vkAllocateDescriptorSets",
		a.allocDescriptorSets(d.logical, &ds.allocateInfo, &ds.sets[0])); err != nil {
		ds.sets = ds.sets[:0]
		return err
	}
	runtime.KeepAlive(layouts)
	runtime.KeepAlive(ds)
	return nil
}

// writeBatches fills every batch's descriptor set in a single vkUpdateDescriptorSets call.
// Every batch in a frame shares the same viewport uniform and instance storage buffer, while
// each batch gets its own glyph and image atlas views.
func (ds *descriptors) writeBatches(a *api, d *device, batches []gpubatch.DrawBatch, atl *atlas,
	placeholder [2]uintptr, buffer uintptr, instanceBytes uint64) error {
	n := len(batches)
	if n == 0 {
		return nil
	}
	if n > len(ds.sets) {
		return fmt.Errorf("vulkan: %d batches exceed %d allocated descriptor sets", n, len(ds.sets))
	}
	if instanceBytes == 0 {
		instanceBytes = uint64(unsafe.Sizeof(gpubatch.Instance{}))
	}
	// The viewport uniform occupies the first instanceOffset bytes, an offset that satisfies
	// the alignment both binding types require.
	ds.bufferInfo[0] = descriptorBufferInfo{Buffer: buffer, Offset: 0, Range: instanceOffset}
	ds.bufferInfo[1] = descriptorBufferInfo{Buffer: buffer, Offset: instanceOffset, Range: instanceBytes}
	if cap(ds.imageInfos) < 2*n {
		ds.imageInfos = make([]descriptorImageInfo, 2*n)
	}
	imageInfos := ds.imageInfos[:2*n]
	if cap(ds.writes) < 4*n {
		ds.writes = make([]writeDescriptorSet, 4*n)
	}
	writes := ds.writes[:4*n]

	glyphFallback := placeholder[placeholderIndex(backend.FormatR8)]
	imageFallback := placeholder[placeholderIndex(backend.FormatRGBA8)]
	viewportInfoPtr := uintptr(unsafe.Pointer(&ds.bufferInfo[0]))
	instanceInfoPtr := uintptr(unsafe.Pointer(&ds.bufferInfo[1]))

	for i, batch := range batches {
		glyphs := glyphFallback
		images := imageFallback
		if batch.Textured {
			if view := atl.get(batch.Format, batch.Page); view != 0 {
				if batch.Format == backend.FormatR8 {
					glyphs = view
				} else {
					images = view
				}
			}
		}
		imgBase := 2 * i
		imageInfos[imgBase] = descriptorImageInfo{ImageView: glyphs, ImageLayout: imageLayoutShaderReadOnlyOptimal}
		imageInfos[imgBase+1] = descriptorImageInfo{ImageView: images, ImageLayout: imageLayoutShaderReadOnlyOptimal}

		set := ds.sets[i]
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
	runtime.KeepAlive(ds)
	return nil
}

// bindBatch binds a batch's descriptor set.
func (ds *descriptors) bindBatch(a *api, c *commandBuffers, layout uintptr, index int) error {
	if index >= len(ds.sets) {
		return fmt.Errorf("vulkan: no descriptor set for batch %d of %d", index, len(ds.sets))
	}
	a.cmdBindDescriptorSets(c.buffer, pipelineBindPointGraphics, layout,
		bindingViewport, 1, &ds.sets[index], 0, nil)
	return nil
}

func (ds *descriptors) writeEffectSet(a *api, d *device, setIndex int, placeholder [2]uintptr,
	view0, view1, buffer uintptr, instanceBytes uint64) error {
	if setIndex >= len(ds.sets) {
		return fmt.Errorf("vulkan: effect descriptor set %d exceeds %d", setIndex, len(ds.sets))
	}
	if view0 == 0 {
		view0 = placeholder[placeholderIndex(backend.FormatR8)]
	}
	if view1 == 0 {
		view1 = placeholder[placeholderIndex(backend.FormatRGBA8)]
	}
	if instanceBytes == 0 {
		instanceBytes = uint64(unsafe.Sizeof(gpubatch.Instance{}))
	}
	ds.bufferInfo[0] = descriptorBufferInfo{Buffer: buffer, Offset: 0, Range: instanceOffset}
	ds.bufferInfo[1] = descriptorBufferInfo{Buffer: buffer, Offset: instanceOffset, Range: instanceBytes}
	var imgInfos [2]descriptorImageInfo
	imgInfos[0] = descriptorImageInfo{ImageView: view0, ImageLayout: imageLayoutShaderReadOnlyOptimal}
	imgInfos[1] = descriptorImageInfo{ImageView: view1, ImageLayout: imageLayoutShaderReadOnlyOptimal}
	set := ds.sets[setIndex]
	writes := [4]writeDescriptorSet{
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingViewport,
			DescriptorCount: 1, DescriptorType: descriptorTypeUniformBuffer,
			PBufferInfo: uintptr(unsafe.Pointer(&ds.bufferInfo[0])),
		},
		{
			SType: structureTypeWriteDescriptorSet, DstSet: set, DstBinding: bindingInstances,
			DescriptorCount: 1, DescriptorType: descriptorTypeStorageBuffer,
			PBufferInfo: uintptr(unsafe.Pointer(&ds.bufferInfo[1])),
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
	runtime.KeepAlive(ds)
	return nil
}

func (ds *descriptors) destroy(a *api, d *device) {
	if ds == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	if ds.pool != 0 {
		a.destroyDescriptorPool(d.logical, ds.pool, 0)
		ds.pool = 0
		ds.poolCapacity = 0
	}
	ds.sets = nil
	ds.layouts = nil
	ds.imageInfos = nil
	ds.writes = nil
}

func (p *pipeline) ensureEffectPipelines(a *api, d *device, format uint32) (*effectPipelines, error) {
	if ep := p.effects[format]; ep != nil {
		return ep, nil
	}
	ep := &effectPipelines{}
	var err error
	if ep.clearPass, err = d.renderPassWithOp(a, format, imageLayoutUndefined, imageLayoutShaderReadOnlyOptimal, attachmentLoadOpClear); err != nil {
		ep.destroy(a, d)
		return nil, err
	}
	if ep.loadPass, err = d.renderPassWithOp(a, format, imageLayoutShaderReadOnlyOptimal, imageLayoutShaderReadOnlyOptimal, attachmentLoadOpLoad); err != nil {
		ep.destroy(a, d)
		return nil, err
	}
	if ep.graphics, err = p.buildGraphicsPipeline(a, d, ep.loadPass, true); err != nil {
		ep.destroy(a, d)
		return nil, err
	}
	if ep.replaceGraphics, err = p.buildGraphicsPipeline(a, d, ep.loadPass, false); err != nil {
		ep.destroy(a, d)
		return nil, err
	}
	p.effects[format] = ep
	return ep, nil
}

// getOrCreateGraphics returns a cached graphics pipeline for (format, blendEnable), building
// it against renderPass on first use.
func (p *pipeline) getOrCreateGraphics(a *api, d *device, renderPass uintptr, format uint32, blendEnable bool) (uintptr, error) {
	key := pipelineKey{format: format, blendEnable: blendEnable}
	if gp := p.graphics[key]; gp != 0 {
		return gp, nil
	}
	gp, err := p.buildGraphicsPipeline(a, d, renderPass, blendEnable)
	if err != nil {
		return 0, err
	}
	p.graphics[key] = gp
	return gp, nil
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
	if p == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	for format, ep := range p.effects {
		ep.destroy(a, d)
		delete(p.effects, format)
	}
	for key, gp := range p.graphics {
		if gp != 0 {
			a.destroyPipeline(d.logical, gp, 0)
		}
		delete(p.graphics, key)
	}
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
