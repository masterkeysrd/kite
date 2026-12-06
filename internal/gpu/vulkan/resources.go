//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

// allocation is a device memory block bound to one buffer or image. The driver creates a
// handful of these per resize rather than per frame, so one allocation per object keeps the
// lifetime rules obvious and avoids sub-allocation bookkeeping.
type allocation struct {
	memory uintptr
	buffer uintptr
	image  uintptr
	view   uintptr
	size   uint64
	// layout tracks the image's real layout so every barrier names the layout the image is
	// actually in. It is meaningless for buffers, which have none.
	layout uint32
	// mapped stays valid for the object's lifetime when set, which turns per-frame buffer
	// updates into a memcpy.
	mapped unsafe.Pointer
	// coherent is false when writes through mapped need an explicit flush before the device
	// reads them.
	coherent bool
}

// allocator creates device memory and the objects bound to it.
type allocator struct {
	device *device
	api    *api

	// placeholders keeps the 1x1 atlas stand-alones alive until Close, when every other
	// object that samples them is already gone.
	placeholders []*allocation
}

func newAllocator(d *device, a *api) *allocator { return &allocator{device: d, api: a} }

// newBuffer creates a buffer and binds memory satisfying usage. With hostVisible the memory
// is mapped immediately so the frame buffer can be written in place.
func (al *allocator) newBuffer(size uint64, usage uint32, hostVisible bool) (*allocation, error) {
	if size == 0 {
		return nil, errors.New("vulkan: zero-sized buffer")
	}
	info := bufferCreateInfo{
		SType:       structureTypeBufferCreateInfo,
		Size:        size,
		Usage:       usage,
		SharingMode: sharingModeExclusive,
	}
	var buffer uintptr
	if err := resultError("vkCreateBuffer",
		al.api.createBuffer(al.device.logical, &info, 0, &buffer)); err != nil {
		return nil, err
	}

	var requirements memoryRequirements
	al.api.getBufferMemoryRequirements(al.device.logical, buffer, &requirements)

	wanted := uint32(memoryPropertyDeviceLocalBit)
	if hostVisible {
		wanted = memoryPropertyHostVisibleBit | memoryPropertyHostCoherentBit
	}
	block, err := al.allocate(requirements, wanted, hostVisible)
	if err != nil {
		al.api.destroyBuffer(al.device.logical, buffer, 0)
		return nil, err
	}
	if err := resultError("vkBindBufferMemory",
		al.api.bindBufferMemory(al.device.logical, buffer, block.memory, 0)); err != nil {
		al.free(block)
		al.api.destroyBuffer(al.device.logical, buffer, 0)
		return nil, err
	}
	block.buffer = buffer
	block.size = size
	return block, nil
}

// newImage creates a single-mip 2D image in an optimal tiling layout.
func (al *allocator) newImage(width, height uint32, format uint32, usage uint32) (*allocation, error) {
	if width == 0 || height == 0 {
		return nil, fmt.Errorf("vulkan: invalid image size %dx%d", width, height)
	}
	info := imageCreateInfo{
		SType:       structureTypeImageCreateInfo,
		ImageType:   imageType2D,
		Format:      format,
		Extent:      extent3D{Width: width, Height: height, Depth: 1},
		MipLevels:   1,
		ArrayLayers: 1,
		Samples:     sampleCount1Bit,
		Tiling:      imageTilingOptimal,
		Usage:       usage,
		SharingMode: sharingModeExclusive,
		// UNDEFINED lets the driver skip any conversion; the layout is transitioned
		// explicitly before first use.
		InitialLayout: imageLayoutUndefined,
	}
	var image uintptr
	if err := resultError("vkCreateImage",
		al.api.createImage(al.device.logical, &info, 0, &image)); err != nil {
		return nil, err
	}

	var requirements memoryRequirements
	al.api.getImageMemoryRequirements(al.device.logical, image, &requirements)
	block, err := al.allocate(requirements, memoryPropertyDeviceLocalBit, false)
	if err != nil {
		al.api.destroyImage(al.device.logical, image, 0)
		return nil, err
	}
	if err := resultError("vkBindImageMemory",
		al.api.bindImageMemory(al.device.logical, image, block.memory, 0)); err != nil {
		al.free(block)
		al.api.destroyImage(al.device.logical, image, 0)
		return nil, err
	}
	block.image = image
	block.size = requirements.Size
	return block, nil
}

func (al *allocator) allocate(requirements memoryRequirements, wanted uint32, mapMemory bool) (*allocation, error) {
	// A host-visible allocation prefers a coherent heap so mapped writes need no flush, but
	// falls back rather than failing on a device whose only host-visible type is non-coherent.
	preferences := []uint32{wanted}
	if wanted&memoryPropertyHostVisibleBit != 0 && wanted&memoryPropertyHostCoherentBit != 0 {
		preferences = append(preferences, memoryPropertyHostVisibleBit)
	}
	index, chosen, err := al.device.memoryTypeIndexPreferring(requirements.MemoryTypeBits, preferences...)
	if err != nil {
		return nil, err
	}
	info := memoryAllocateInfo{
		SType:           structureTypeMemoryAllocateInfo,
		AllocationSize:  requirements.Size,
		MemoryTypeIndex: index,
	}
	block := &allocation{size: requirements.Size, coherent: chosen.coherent()}
	if err := resultError("vkAllocateMemory",
		al.api.allocateMemory(al.device.logical, &info, 0, &block.memory)); err != nil {
		return nil, err
	}
	if mapMemory {
		var address unsafe.Pointer
		if err := resultError("vkMapMemory",
			al.api.mapMemory(al.device.logical, block.memory, 0, wholeSize, 0, &address)); err != nil {
			al.api.freeMemory(al.device.logical, block.memory, 0)
			block.memory = 0
			return nil, err
		}
		block.mapped = address
	}
	return block, nil
}

// free destroys the bound object, unmaps and releases the memory.
func (al *allocator) free(block *allocation) {
	if block == nil || al == nil || al.api == nil || al.device == nil || al.device.logical == 0 {
		return
	}
	if block.view != 0 {
		al.api.destroyImageView(al.device.logical, block.view, 0)
		block.view = 0
	}
	if block.mapped != nil {
		al.api.unmapMemory(al.device.logical, block.memory)
		block.mapped = nil
	}
	if block.buffer != 0 {
		al.api.destroyBuffer(al.device.logical, block.buffer, 0)
		block.buffer = 0
	}
	if block.image != 0 {
		al.api.destroyImage(al.device.logical, block.image, 0)
		block.image = 0
	}
	if block.memory != 0 {
		al.api.freeMemory(al.device.logical, block.memory, 0)
		block.memory = 0
	}
}

// flush makes host writes visible on drivers without coherent memory; a no-op otherwise.
func (al *allocator) flush(block *allocation, offset, size uint64) error {
	if block == nil || block.mapped == nil || block.coherent {
		return nil
	}
	return al.mappedRange("vkFlushMappedMemoryRanges", block, offset, size,
		al.api.flushMappedMemoryRanges)
}

// invalidate makes device writes visible to the host on drivers without coherent memory. The
// spec requires the range to start on a NonCoherentAtomSize boundary and cover the whole
// region, so both ends are snapped outward.
func (al *allocator) invalidate(block *allocation, offset, size uint64) error {
	if block == nil || block.mapped == nil || block.coherent {
		return nil
	}
	atom := al.device.properties.Limits.NonCoherentAtomSize
	if atom == 0 {
		atom = 1
	}
	aligned := offset &^ (atom - 1)
	end := (offset + size + atom - 1) &^ (atom - 1)
	if end > block.size {
		end = block.size
	}
	return al.mappedRange("vkInvalidateMappedMemoryRanges", block, aligned, end-aligned,
		al.api.invalidateMappedMemoryRanges)
}

// mappedRange issues one host-memory coherence command over a block.
func (al *allocator) mappedRange(op string, block *allocation, offset, size uint64,
	call func(uintptr, uint32, *mappedMemoryRange) vkResult) error {
	if size == 0 {
		return nil
	}
	rangeInfo := mappedMemoryRange{
		SType:  structureTypeMappedMemoryRange,
		Memory: block.memory,
		Offset: offset,
		Size:   size,
	}
	return resultError(op, call(al.device.logical, 1, &rangeInfo))
}

// uploadPixel creates a 1x1 sampled image filled with the given texel, used for the
// placeholder bound when a batch has no atlas page.
func (al *allocator) uploadPixel(c *commandBuffers, fence *frameFence, format uint32, pixels []byte) (uintptr, error) {
	block, err := al.newImage(1, 1, format, imageUsageSampledBit|imageUsageTransferDstBit)
	if err != nil {
		return 0, err
	}
	if err := al.transferBatch(c, fence, []imageUpload{{
		block:  block,
		format: format,
		width:  1,
		height: 1,
		stride: len(pixels),
		pixels: pixels,
	}}); err != nil {
		al.free(block)
		return 0, err
	}
	view, err := al.imageView(block.image, format)
	if err != nil {
		al.free(block)
		return 0, err
	}
	block.view = view
	// The driver only needs the view; the block is retained here so the image and its memory
	// outlive every pipeline that samples it.
	al.placeholders = append(al.placeholders, block)
	return view, nil
}

// freePlaceholders releases every image created by uploadPixel.
func (al *allocator) freePlaceholders() {
	for _, block := range al.placeholders {
		al.free(block)
	}
	al.placeholders = nil
}

// createImageView creates a full-range 2D view over an image.
func createImageView(a *api, d *device, image uintptr, format uint32) (uintptr, error) {
	info := imageViewCreateInfo{
		SType:    structureTypeImageViewCreateInfo,
		Image:    image,
		ViewType: imageViewType2D,
		Format:   format,
		Components: componentMapping{
			R: componentSwizzleIdentity, G: componentSwizzleIdentity,
			B: componentSwizzleIdentity, A: componentSwizzleIdentity,
		},
		SubresourceRange: imageSubresourceRange{
			AspectMask: imageAspectColorBit, LevelCount: 1, LayerCount: 1,
		},
	}
	var view uintptr
	if err := resultError("vkCreateImageView",
		a.createImageView(d.logical, &info, 0, &view)); err != nil {
		return 0, err
	}
	return view, nil
}

// imageView creates a view over an image owned by this allocator.
func (al *allocator) imageView(image uintptr, format uint32) (uintptr, error) {
	return createImageView(al.api, al.device, image, format)
}

// imageUpload describes one sub-rectangle copy into an already-created image.
type imageUpload struct {
	block  *allocation
	format uint32
	x      uint32
	y      uint32
	width  uint32
	height uint32
	stride int
	pixels []byte
}

// alignUp rounds n up to the next multiple of align (when align > 1).
func alignUp(n, align uint64) uint64 {
	if align <= 1 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}

// transferBatch packs every upload into one staging buffer, records one copy command per
// destination image into the driver's command buffer, and submits once. Batching avoids
// spinning up per-glyph command pools, fences and GPU command slabs during text bursts.
func (al *allocator) transferBatch(c *commandBuffers, fence *frameFence, items []imageUpload) error {
	if len(items) == 0 {
		return nil
	}
	baseAlign := al.device.properties.Limits.OptimalBufferCopyOffsetAlignment
	if baseAlign < 4 {
		baseAlign = 4
	}

	offsets := make([]uint64, len(items))
	var total uint64
	for i, item := range items {
		bpp := bytesPerPixelFor(item.format)
		if bpp == 0 {
			return fmt.Errorf("vulkan: unsupported upload format %d", item.format)
		}
		size := uint64(item.stride) * uint64(item.height)
		if uint64(len(item.pixels)) < size {
			return fmt.Errorf("vulkan: upload has %d bytes, want %d", len(item.pixels), size)
		}
		align := baseAlign
		if uint64(bpp) > align {
			align = uint64(bpp)
		}
		offset := alignUp(total, align)
		offsets[i] = offset
		total = offset + size
	}
	if total == 0 {
		return nil
	}

	staging, err := al.newBuffer(total, bufferUsageTransferSrcBit, true)
	if err != nil {
		return err
	}
	defer al.free(staging)

	mapped := mappedSlice[byte](staging.mapped, int(total))
	for i, item := range items {
		size := uint64(item.stride) * uint64(item.height)
		copy(mapped[offsets[i]:offsets[i]+size], item.pixels[:size])
	}
	if err := al.flush(staging, 0, total); err != nil {
		return err
	}

	// Group regions by destination image so each page transitions once and receives one
	// vkCmdCopyBufferToImage with all of its regions.
	type imageGroup struct {
		block   *allocation
		regions []bufferImageCopy
	}
	var groups []imageGroup
	groupIndex := make(map[*allocation]int, 4)
	for i, item := range items {
		idx, ok := groupIndex[item.block]
		if !ok {
			idx = len(groups)
			groupIndex[item.block] = idx
			groups = append(groups, imageGroup{block: item.block})
		}
		bpp := bytesPerPixelFor(item.format)
		groups[idx].regions = append(groups[idx].regions, bufferImageCopy{
			BufferOffset:      offsets[i],
			BufferRowLength:   uint32(item.stride / bpp),
			BufferImageHeight: item.height,
			ImageSubresource:  imageSubresourceLayers{AspectMask: imageAspectColorBit, LayerCount: 1},
			ImageOffset:       offset3D{X: int32(item.x), Y: int32(item.y)},
			ImageExtent:       extent3D{Width: item.width, Height: item.height, Depth: 1},
		})
	}

	if err := c.begin(al.api); err != nil {
		return err
	}
	for i := range groups {
		transitionImage(al.api, c, groups[i].block.image, &groups[i].block.layout,
			pipelineStageTransferBit, accessTransferWriteBit, imageLayoutTransferDstOptimal)
	}
	for i := range groups {
		regions := groups[i].regions
		al.api.cmdCopyBufferToImage(c.buffer, staging.buffer, groups[i].block.image,
			imageLayoutTransferDstOptimal, uint32(len(regions)), &regions[0])
	}
	for i := range groups {
		transitionImage(al.api, c, groups[i].block.image, &groups[i].block.layout,
			pipelineStageFragmentShaderBit, accessShaderReadBit, imageLayoutShaderReadOnlyOptimal)
	}
	err = submitAndWait(al.device, al.api, c, fence)
	runtime.KeepAlive(groups)
	return err
}

// transitionImage records a layout change and updates the tracked layout in place. Vulkan
// requires a barrier's oldLayout to equal the layout the image is really in, which is why
// every image the driver or a swapchain owns carries one.
func transitionImage(a *api, c *commandBuffers, image uintptr, layout *uint32,
	dstStage, dstAccess, newLayout uint32) {
	if *layout == newLayout {
		return
	}
	barrier := imageMemoryBarrier{
		SType:               structureTypeImageMemoryBarrier,
		SrcAccessMask:       layoutAccess(*layout),
		DstAccessMask:       dstAccess,
		OldLayout:           *layout,
		NewLayout:           newLayout,
		SrcQueueFamilyIndex: queueFamilyIgnored,
		DstQueueFamilyIndex: queueFamilyIgnored,
		Image:               image,
		SubresourceRange: imageSubresourceRange{
			AspectMask: imageAspectColorBit, LevelCount: 1, LayerCount: 1,
		},
	}
	a.cmdPipelineBarrier(c.buffer, layoutStage(*layout), dstStage, 0, 0, nil, 0, nil, 1, &barrier)
	*layout = newLayout
}

// layoutStage is the pipeline stage that must have finished before an image leaves its
// current layout.
func layoutStage(layout uint32) uint32 {
	switch layout {
	case imageLayoutShaderReadOnlyOptimal:
		return pipelineStageFragmentShaderBit
	case imageLayoutColorAttachmentOptimal:
		return pipelineStageColorAttachmentOutputBit
	case imageLayoutTransferSrcOptimal, imageLayoutTransferDstOptimal:
		return pipelineStageTransferBit
	case imageLayoutPresentSrcKhr:
		return pipelineStageBottomOfPipeBit
	default:
		// UNDEFINED and PREINITIALIZED content is discarded, so there is nothing to wait on.
		return pipelineStageTopOfPipeBit
	}
}

// layoutAccess is the access mask an image's current layout implies.
func layoutAccess(layout uint32) uint32 {
	switch layout {
	case imageLayoutShaderReadOnlyOptimal:
		return accessShaderReadBit
	case imageLayoutColorAttachmentOptimal:
		return accessColorAttachmentWriteBit
	case imageLayoutTransferSrcOptimal:
		return accessTransferReadBit
	case imageLayoutTransferDstOptimal:
		return accessTransferWriteBit
	default:
		return 0
	}
}

// bytesPerPixelFor maps the two atlas formats to their texel size.
func bytesPerPixelFor(format uint32) int {
	switch format {
	case formatR8Unorm:
		return 1
	case formatR8G8B8A8Unorm:
		return 4
	default:
		return 0
	}
}
