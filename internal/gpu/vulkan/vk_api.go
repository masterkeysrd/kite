//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

// Code generated from the Vulkan headers by internal/tools/genvulkan. DO NOT EDIT.
//
// One method per bound entry point, with the exact C parameter and return types mapped to
// their Go equivalents. Each method calls purego.SyscallN directly, so unlike a
// purego.RegisterFunc binding there is no reflect.MakeFunc wrapper and no per-call
// argument boxing on the hot render path.
//
// Pointer-free calls reuse the preallocated api.args array for zero-allocation dispatch.
// Calls taking Go pointers pass uintptr(unsafe.Pointer(p)) directly in the SyscallN
// argument list to satisfy Go's unsafe.Pointer Rule 4 (//go:uintptrescapes).
//
// The *Proc fields hold the resolved addresses; bindProcs fills them through the loader's
// vkGetInstanceProcAddr, and optional extension entry points stay 0 when unavailable.

package vulkan

import (
	"unsafe"

	"github.com/ebitengine/purego"
)

// api holds the resolved entry point addresses and the reusable word buffer used by
// pointer-free calls. A zero *Proc field means the driver never bound that function;
// calling it would panic, so callers probe optional procs instead.
type api struct {
	args                                        [16]uintptr
	enumeratePhysicalDevicesProc                uintptr
	getPhysicalDevicePropertiesProc             uintptr
	getPhysicalDeviceMemoryPropertiesProc       uintptr
	getPhysicalDeviceQueueFamilyPropertiesProc  uintptr
	getPhysicalDeviceFormatPropertiesProc       uintptr
	createDeviceProc                            uintptr
	destroyDeviceProc                           uintptr
	destroyInstanceProc                         uintptr
	enumerateDeviceExtensionPropertiesProc      uintptr
	getDeviceQueueProc                          uintptr
	createBufferProc                            uintptr
	destroyBufferProc                           uintptr
	createImageProc                             uintptr
	destroyImageProc                            uintptr
	getBufferMemoryRequirementsProc             uintptr
	getImageMemoryRequirementsProc              uintptr
	allocateMemoryProc                          uintptr
	freeMemoryProc                              uintptr
	bindBufferMemoryProc                        uintptr
	bindImageMemoryProc                         uintptr
	mapMemoryProc                               uintptr
	unmapMemoryProc                             uintptr
	flushMappedMemoryRangesProc                 uintptr
	invalidateMappedMemoryRangesProc            uintptr
	createImageViewProc                         uintptr
	destroyImageViewProc                        uintptr
	createSamplerProc                           uintptr
	destroySamplerProc                          uintptr
	createShaderModuleProc                      uintptr
	destroyShaderModuleProc                     uintptr
	createRenderPassProc                        uintptr
	destroyRenderPassProc                       uintptr
	createFramebufferProc                       uintptr
	destroyFramebufferProc                      uintptr
	createPipelineLayoutProc                    uintptr
	destroyPipelineLayoutProc                   uintptr
	createGraphicsPipelinesProc                 uintptr
	destroyPipelineProc                         uintptr
	createDescriptorSetLayoutProc               uintptr
	destroyDescriptorSetLayoutProc              uintptr
	createDescriptorPoolProc                    uintptr
	resetDescriptorPoolProc                     uintptr
	destroyDescriptorPoolProc                   uintptr
	allocDescriptorSetsProc                     uintptr
	writeDescriptorSetsProc                     uintptr
	createFenceProc                             uintptr
	destroyFenceProc                            uintptr
	waitForFencesProc                           uintptr
	resetFencesProc                             uintptr
	createCommandPoolProc                       uintptr
	destroyCommandPoolProc                      uintptr
	allocCommandBuffersProc                     uintptr
	freeCommandBuffersProc                      uintptr
	beginCommandBufferProc                      uintptr
	endCommandBufferProc                        uintptr
	resetCommandBufferProc                      uintptr
	createSemaphoreProc                         uintptr
	destroySemaphoreProc                        uintptr
	queueSubmitProc                             uintptr
	queueWaitIdleProc                           uintptr
	deviceWaitIdleProc                          uintptr
	cmdPipelineBarrierProc                      uintptr
	cmdCopyBufferToImageProc                    uintptr
	cmdCopyImageToBufferProc                    uintptr
	cmdBeginRenderPassProc                      uintptr
	cmdEndRenderPassProc                        uintptr
	cmdSetViewportProc                          uintptr
	cmdSetScissorProc                           uintptr
	cmdBindPipelineProc                         uintptr
	cmdBindDescriptorSetsProc                   uintptr
	cmdDrawProc                                 uintptr
	createSwapchainKHRProc                      uintptr
	destroySwapchainKHRProc                     uintptr
	getSwapchainImagesKHRProc                   uintptr
	acquireNextImageKHRProc                     uintptr
	queuePresentKHRProc                         uintptr
	getPhysicalDeviceSurfaceSupportKHRProc      uintptr
	getPhysicalDeviceSurfaceFormatsKHRProc      uintptr
	getPhysicalDeviceSurfaceCapabilitiesKHRProc uintptr
	getPhysicalDeviceSurfacePresentModesKHRProc uintptr
	destroySurfaceKHRProc                       uintptr
}

// bindProcs resolves every bound entry point through b. Optional procs are left at 0
// when the loader or device does not offer them.
func (a *api) bindProcs(b *binder) {
	b.address(&a.enumeratePhysicalDevicesProc, "vkEnumeratePhysicalDevices")
	b.address(&a.getPhysicalDevicePropertiesProc, "vkGetPhysicalDeviceProperties")
	b.address(&a.getPhysicalDeviceMemoryPropertiesProc, "vkGetPhysicalDeviceMemoryProperties")
	b.address(&a.getPhysicalDeviceQueueFamilyPropertiesProc, "vkGetPhysicalDeviceQueueFamilyProperties")
	b.address(&a.getPhysicalDeviceFormatPropertiesProc, "vkGetPhysicalDeviceFormatProperties")
	b.address(&a.createDeviceProc, "vkCreateDevice")
	b.address(&a.destroyDeviceProc, "vkDestroyDevice")
	b.address(&a.destroyInstanceProc, "vkDestroyInstance")
	b.address(&a.enumerateDeviceExtensionPropertiesProc, "vkEnumerateDeviceExtensionProperties")
	b.address(&a.getDeviceQueueProc, "vkGetDeviceQueue")
	b.address(&a.createBufferProc, "vkCreateBuffer")
	b.address(&a.destroyBufferProc, "vkDestroyBuffer")
	b.address(&a.createImageProc, "vkCreateImage")
	b.address(&a.destroyImageProc, "vkDestroyImage")
	b.address(&a.getBufferMemoryRequirementsProc, "vkGetBufferMemoryRequirements")
	b.address(&a.getImageMemoryRequirementsProc, "vkGetImageMemoryRequirements")
	b.address(&a.allocateMemoryProc, "vkAllocateMemory")
	b.address(&a.freeMemoryProc, "vkFreeMemory")
	b.address(&a.bindBufferMemoryProc, "vkBindBufferMemory")
	b.address(&a.bindImageMemoryProc, "vkBindImageMemory")
	b.address(&a.mapMemoryProc, "vkMapMemory")
	b.address(&a.unmapMemoryProc, "vkUnmapMemory")
	b.address(&a.flushMappedMemoryRangesProc, "vkFlushMappedMemoryRanges")
	b.address(&a.invalidateMappedMemoryRangesProc, "vkInvalidateMappedMemoryRanges")
	b.address(&a.createImageViewProc, "vkCreateImageView")
	b.address(&a.destroyImageViewProc, "vkDestroyImageView")
	b.address(&a.createSamplerProc, "vkCreateSampler")
	b.address(&a.destroySamplerProc, "vkDestroySampler")
	b.address(&a.createShaderModuleProc, "vkCreateShaderModule")
	b.address(&a.destroyShaderModuleProc, "vkDestroyShaderModule")
	b.address(&a.createRenderPassProc, "vkCreateRenderPass")
	b.address(&a.destroyRenderPassProc, "vkDestroyRenderPass")
	b.address(&a.createFramebufferProc, "vkCreateFramebuffer")
	b.address(&a.destroyFramebufferProc, "vkDestroyFramebuffer")
	b.address(&a.createPipelineLayoutProc, "vkCreatePipelineLayout")
	b.address(&a.destroyPipelineLayoutProc, "vkDestroyPipelineLayout")
	b.address(&a.createGraphicsPipelinesProc, "vkCreateGraphicsPipelines")
	b.address(&a.destroyPipelineProc, "vkDestroyPipeline")
	b.address(&a.createDescriptorSetLayoutProc, "vkCreateDescriptorSetLayout")
	b.address(&a.destroyDescriptorSetLayoutProc, "vkDestroyDescriptorSetLayout")
	b.address(&a.createDescriptorPoolProc, "vkCreateDescriptorPool")
	b.address(&a.resetDescriptorPoolProc, "vkResetDescriptorPool")
	b.address(&a.destroyDescriptorPoolProc, "vkDestroyDescriptorPool")
	b.address(&a.allocDescriptorSetsProc, "vkAllocateDescriptorSets")
	b.address(&a.writeDescriptorSetsProc, "vkUpdateDescriptorSets")
	b.address(&a.createFenceProc, "vkCreateFence")
	b.address(&a.destroyFenceProc, "vkDestroyFence")
	b.address(&a.waitForFencesProc, "vkWaitForFences")
	b.address(&a.resetFencesProc, "vkResetFences")
	b.address(&a.createCommandPoolProc, "vkCreateCommandPool")
	b.address(&a.destroyCommandPoolProc, "vkDestroyCommandPool")
	b.address(&a.allocCommandBuffersProc, "vkAllocateCommandBuffers")
	b.address(&a.freeCommandBuffersProc, "vkFreeCommandBuffers")
	b.address(&a.beginCommandBufferProc, "vkBeginCommandBuffer")
	b.address(&a.endCommandBufferProc, "vkEndCommandBuffer")
	b.address(&a.resetCommandBufferProc, "vkResetCommandBuffer")
	b.address(&a.createSemaphoreProc, "vkCreateSemaphore")
	b.address(&a.destroySemaphoreProc, "vkDestroySemaphore")
	b.address(&a.queueSubmitProc, "vkQueueSubmit")
	b.address(&a.queueWaitIdleProc, "vkQueueWaitIdle")
	b.address(&a.deviceWaitIdleProc, "vkDeviceWaitIdle")
	b.address(&a.cmdPipelineBarrierProc, "vkCmdPipelineBarrier")
	b.address(&a.cmdCopyBufferToImageProc, "vkCmdCopyBufferToImage")
	b.address(&a.cmdCopyImageToBufferProc, "vkCmdCopyImageToBuffer")
	b.address(&a.cmdBeginRenderPassProc, "vkCmdBeginRenderPass")
	b.address(&a.cmdEndRenderPassProc, "vkCmdEndRenderPass")
	b.address(&a.cmdSetViewportProc, "vkCmdSetViewport")
	b.address(&a.cmdSetScissorProc, "vkCmdSetScissor")
	b.address(&a.cmdBindPipelineProc, "vkCmdBindPipeline")
	b.address(&a.cmdBindDescriptorSetsProc, "vkCmdBindDescriptorSets")
	b.address(&a.cmdDrawProc, "vkCmdDraw")
	b.optionalAddress(&a.createSwapchainKHRProc, "vkCreateSwapchainKHR")
	b.optionalAddress(&a.destroySwapchainKHRProc, "vkDestroySwapchainKHR")
	b.optionalAddress(&a.getSwapchainImagesKHRProc, "vkGetSwapchainImagesKHR")
	b.optionalAddress(&a.acquireNextImageKHRProc, "vkAcquireNextImageKHR")
	b.optionalAddress(&a.queuePresentKHRProc, "vkQueuePresentKHR")
	b.optionalAddress(&a.getPhysicalDeviceSurfaceSupportKHRProc, "vkGetPhysicalDeviceSurfaceSupportKHR")
	b.optionalAddress(&a.getPhysicalDeviceSurfaceFormatsKHRProc, "vkGetPhysicalDeviceSurfaceFormatsKHR")
	b.optionalAddress(&a.getPhysicalDeviceSurfaceCapabilitiesKHRProc, "vkGetPhysicalDeviceSurfaceCapabilitiesKHR")
	b.optionalAddress(&a.getPhysicalDeviceSurfacePresentModesKHRProc, "vkGetPhysicalDeviceSurfacePresentModesKHR")
	b.optionalAddress(&a.destroySurfaceKHRProc, "vkDestroySurfaceKHR")
}

func (a *api) enumeratePhysicalDevices(instance uintptr, pPhysicalDeviceCount *uint32, pPhysicalDevices *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.enumeratePhysicalDevicesProc, instance, uintptr(unsafe.Pointer(pPhysicalDeviceCount)), uintptr(unsafe.Pointer(pPhysicalDevices)))
	return vkResult(int32(r))
}

func (a *api) getPhysicalDeviceProperties(physicalDevice uintptr, pProperties *physicalDeviceProperties) {
	purego.SyscallN(a.getPhysicalDevicePropertiesProc, physicalDevice, uintptr(unsafe.Pointer(pProperties)))
}

func (a *api) getPhysicalDeviceMemoryProperties(physicalDevice uintptr, pMemoryProperties *physicalDeviceMemoryProperties) {
	purego.SyscallN(a.getPhysicalDeviceMemoryPropertiesProc, physicalDevice, uintptr(unsafe.Pointer(pMemoryProperties)))
}

func (a *api) getPhysicalDeviceQueueFamilyProperties(physicalDevice uintptr, pQueueFamilyPropertyCount *uint32, pQueueFamilyProperties *queueFamilyProperties) {
	purego.SyscallN(a.getPhysicalDeviceQueueFamilyPropertiesProc, physicalDevice, uintptr(unsafe.Pointer(pQueueFamilyPropertyCount)), uintptr(unsafe.Pointer(pQueueFamilyProperties)))
}

func (a *api) getPhysicalDeviceFormatProperties(physicalDevice uintptr, format uint32, pFormatProperties *formatProperties) {
	purego.SyscallN(a.getPhysicalDeviceFormatPropertiesProc, physicalDevice, uintptr(format), uintptr(unsafe.Pointer(pFormatProperties)))
}

func (a *api) createDevice(physicalDevice uintptr, pCreateInfo *deviceCreateInfo, pAllocator uintptr, pDevice *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createDeviceProc, physicalDevice, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pDevice)))
	return vkResult(int32(r))
}

func (a *api) destroyDevice(device uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = pAllocator
	purego.SyscallN(a.destroyDeviceProc, a.args[:2]...)
}

func (a *api) destroyInstance(instance uintptr, pAllocator uintptr) {
	a.args[0] = instance
	a.args[1] = pAllocator
	purego.SyscallN(a.destroyInstanceProc, a.args[:2]...)
}

func (a *api) enumerateDeviceExtensionProperties(physicalDevice uintptr, pLayerName *byte, pPropertyCount *uint32, pProperties *extensionProperties) vkResult {
	r, _, _ := purego.SyscallN(a.enumerateDeviceExtensionPropertiesProc, physicalDevice, uintptr(unsafe.Pointer(pLayerName)), uintptr(unsafe.Pointer(pPropertyCount)), uintptr(unsafe.Pointer(pProperties)))
	return vkResult(int32(r))
}

func (a *api) getDeviceQueue(device uintptr, queueFamilyIndex uint32, queueIndex uint32, pQueue *uintptr) {
	purego.SyscallN(a.getDeviceQueueProc, device, uintptr(queueFamilyIndex), uintptr(queueIndex), uintptr(unsafe.Pointer(pQueue)))
}

func (a *api) createBuffer(device uintptr, pCreateInfo *bufferCreateInfo, pAllocator uintptr, pBuffer *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createBufferProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pBuffer)))
	return vkResult(int32(r))
}

func (a *api) destroyBuffer(device uintptr, buffer uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = buffer
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyBufferProc, a.args[:3]...)
}

func (a *api) createImage(device uintptr, pCreateInfo *imageCreateInfo, pAllocator uintptr, pImage *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createImageProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pImage)))
	return vkResult(int32(r))
}

func (a *api) destroyImage(device uintptr, image uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = image
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyImageProc, a.args[:3]...)
}

func (a *api) getBufferMemoryRequirements(device uintptr, buffer uintptr, pMemoryRequirements *memoryRequirements) {
	purego.SyscallN(a.getBufferMemoryRequirementsProc, device, buffer, uintptr(unsafe.Pointer(pMemoryRequirements)))
}

func (a *api) getImageMemoryRequirements(device uintptr, image uintptr, pMemoryRequirements *memoryRequirements) {
	purego.SyscallN(a.getImageMemoryRequirementsProc, device, image, uintptr(unsafe.Pointer(pMemoryRequirements)))
}

func (a *api) allocateMemory(device uintptr, pAllocateInfo *memoryAllocateInfo, pAllocator uintptr, pMemory *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.allocateMemoryProc, device, uintptr(unsafe.Pointer(pAllocateInfo)), pAllocator, uintptr(unsafe.Pointer(pMemory)))
	return vkResult(int32(r))
}

func (a *api) freeMemory(device uintptr, memory uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = memory
	a.args[2] = pAllocator
	purego.SyscallN(a.freeMemoryProc, a.args[:3]...)
}

func (a *api) bindBufferMemory(device uintptr, buffer uintptr, memory uintptr, memoryOffset uint64) vkResult {
	a.args[0] = device
	a.args[1] = buffer
	a.args[2] = memory
	a.args[3] = uintptr(memoryOffset)
	r, _, _ := purego.SyscallN(a.bindBufferMemoryProc, a.args[:4]...)
	return vkResult(int32(r))
}

func (a *api) bindImageMemory(device uintptr, image uintptr, memory uintptr, memoryOffset uint64) vkResult {
	a.args[0] = device
	a.args[1] = image
	a.args[2] = memory
	a.args[3] = uintptr(memoryOffset)
	r, _, _ := purego.SyscallN(a.bindImageMemoryProc, a.args[:4]...)
	return vkResult(int32(r))
}

func (a *api) mapMemory(device uintptr, memory uintptr, offset uint64, size uint64, flags uint32, ppData *unsafe.Pointer) vkResult {
	r, _, _ := purego.SyscallN(a.mapMemoryProc, device, memory, uintptr(offset), uintptr(size), uintptr(flags), uintptr(unsafe.Pointer(ppData)))
	return vkResult(int32(r))
}

func (a *api) unmapMemory(device uintptr, memory uintptr) {
	a.args[0] = device
	a.args[1] = memory
	purego.SyscallN(a.unmapMemoryProc, a.args[:2]...)
}

func (a *api) flushMappedMemoryRanges(device uintptr, memoryRangeCount uint32, pMemoryRanges *mappedMemoryRange) vkResult {
	r, _, _ := purego.SyscallN(a.flushMappedMemoryRangesProc, device, uintptr(memoryRangeCount), uintptr(unsafe.Pointer(pMemoryRanges)))
	return vkResult(int32(r))
}

func (a *api) invalidateMappedMemoryRanges(device uintptr, memoryRangeCount uint32, pMemoryRanges *mappedMemoryRange) vkResult {
	r, _, _ := purego.SyscallN(a.invalidateMappedMemoryRangesProc, device, uintptr(memoryRangeCount), uintptr(unsafe.Pointer(pMemoryRanges)))
	return vkResult(int32(r))
}

func (a *api) createImageView(device uintptr, pCreateInfo *imageViewCreateInfo, pAllocator uintptr, pView *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createImageViewProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pView)))
	return vkResult(int32(r))
}

func (a *api) destroyImageView(device uintptr, imageView uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = imageView
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyImageViewProc, a.args[:3]...)
}

func (a *api) createSampler(device uintptr, pCreateInfo *samplerCreateInfo, pAllocator uintptr, pSampler *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createSamplerProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pSampler)))
	return vkResult(int32(r))
}

func (a *api) destroySampler(device uintptr, sampler uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = sampler
	a.args[2] = pAllocator
	purego.SyscallN(a.destroySamplerProc, a.args[:3]...)
}

func (a *api) createShaderModule(device uintptr, pCreateInfo *shaderModuleCreateInfo, pAllocator uintptr, pShaderModule *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createShaderModuleProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pShaderModule)))
	return vkResult(int32(r))
}

func (a *api) destroyShaderModule(device uintptr, shaderModule uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = shaderModule
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyShaderModuleProc, a.args[:3]...)
}

func (a *api) createRenderPass(device uintptr, pCreateInfo *renderPassCreateInfo, pAllocator uintptr, pRenderPass *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createRenderPassProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pRenderPass)))
	return vkResult(int32(r))
}

func (a *api) destroyRenderPass(device uintptr, renderPass uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = renderPass
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyRenderPassProc, a.args[:3]...)
}

func (a *api) createFramebuffer(device uintptr, pCreateInfo *framebufferCreateInfo, pAllocator uintptr, pFramebuffer *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createFramebufferProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pFramebuffer)))
	return vkResult(int32(r))
}

func (a *api) destroyFramebuffer(device uintptr, framebuffer uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = framebuffer
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyFramebufferProc, a.args[:3]...)
}

func (a *api) createPipelineLayout(device uintptr, pCreateInfo *pipelineLayoutCreateInfo, pAllocator uintptr, pPipelineLayout *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createPipelineLayoutProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pPipelineLayout)))
	return vkResult(int32(r))
}

func (a *api) destroyPipelineLayout(device uintptr, pipelineLayout uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = pipelineLayout
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyPipelineLayoutProc, a.args[:3]...)
}

func (a *api) createGraphicsPipelines(device uintptr, pipelineCache uintptr, createInfoCount uint32, pCreateInfos *graphicsPipelineCreateInfo, pAllocator uintptr, pPipelines *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createGraphicsPipelinesProc, device, pipelineCache, uintptr(createInfoCount), uintptr(unsafe.Pointer(pCreateInfos)), pAllocator, uintptr(unsafe.Pointer(pPipelines)))
	return vkResult(int32(r))
}

func (a *api) destroyPipeline(device uintptr, pipeline uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = pipeline
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyPipelineProc, a.args[:3]...)
}

func (a *api) createDescriptorSetLayout(device uintptr, pCreateInfo *descriptorSetLayoutCreateInfo, pAllocator uintptr, pSetLayout *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createDescriptorSetLayoutProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pSetLayout)))
	return vkResult(int32(r))
}

func (a *api) destroyDescriptorSetLayout(device uintptr, descriptorSetLayout uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = descriptorSetLayout
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyDescriptorSetLayoutProc, a.args[:3]...)
}

func (a *api) createDescriptorPool(device uintptr, pCreateInfo *descriptorPoolCreateInfo, pAllocator uintptr, pDescriptorPool *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createDescriptorPoolProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pDescriptorPool)))
	return vkResult(int32(r))
}

func (a *api) resetDescriptorPool(device uintptr, descriptorPool uintptr, flags uint32) vkResult {
	a.args[0] = device
	a.args[1] = descriptorPool
	a.args[2] = uintptr(flags)
	r, _, _ := purego.SyscallN(a.resetDescriptorPoolProc, a.args[:3]...)
	return vkResult(int32(r))
}

func (a *api) destroyDescriptorPool(device uintptr, descriptorPool uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = descriptorPool
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyDescriptorPoolProc, a.args[:3]...)
}

func (a *api) allocDescriptorSets(device uintptr, pAllocateInfo *descriptorSetAllocateInfo, pDescriptorSets *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.allocDescriptorSetsProc, device, uintptr(unsafe.Pointer(pAllocateInfo)), uintptr(unsafe.Pointer(pDescriptorSets)))
	return vkResult(int32(r))
}

func (a *api) writeDescriptorSets(device uintptr, descriptorWriteCount uint32, pDescriptorWrites *writeDescriptorSet, descriptorCopyCount uint32, pDescriptorCopies uintptr) {
	purego.SyscallN(a.writeDescriptorSetsProc, device, uintptr(descriptorWriteCount), uintptr(unsafe.Pointer(pDescriptorWrites)), uintptr(descriptorCopyCount), pDescriptorCopies)
}

func (a *api) createFence(device uintptr, pCreateInfo *fenceCreateInfo, pAllocator uintptr, pFence *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createFenceProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pFence)))
	return vkResult(int32(r))
}

func (a *api) destroyFence(device uintptr, fence uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = fence
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyFenceProc, a.args[:3]...)
}

func (a *api) waitForFences(device uintptr, fenceCount uint32, pFences *uintptr, waitAll uint32, timeout uint64) vkResult {
	r, _, _ := purego.SyscallN(a.waitForFencesProc, device, uintptr(fenceCount), uintptr(unsafe.Pointer(pFences)), uintptr(waitAll), uintptr(timeout))
	return vkResult(int32(r))
}

func (a *api) resetFences(device uintptr, fenceCount uint32, pFences *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.resetFencesProc, device, uintptr(fenceCount), uintptr(unsafe.Pointer(pFences)))
	return vkResult(int32(r))
}

func (a *api) createCommandPool(device uintptr, pCreateInfo *commandPoolCreateInfo, pAllocator uintptr, pCommandPool *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createCommandPoolProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pCommandPool)))
	return vkResult(int32(r))
}

func (a *api) destroyCommandPool(device uintptr, commandPool uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = commandPool
	a.args[2] = pAllocator
	purego.SyscallN(a.destroyCommandPoolProc, a.args[:3]...)
}

func (a *api) allocCommandBuffers(device uintptr, pAllocateInfo *commandBufferAllocateInfo, pCommandBuffers *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.allocCommandBuffersProc, device, uintptr(unsafe.Pointer(pAllocateInfo)), uintptr(unsafe.Pointer(pCommandBuffers)))
	return vkResult(int32(r))
}

func (a *api) freeCommandBuffers(device uintptr, commandPool uintptr, commandBufferCount uint32, pCommandBuffers *uintptr) {
	purego.SyscallN(a.freeCommandBuffersProc, device, commandPool, uintptr(commandBufferCount), uintptr(unsafe.Pointer(pCommandBuffers)))
}

func (a *api) beginCommandBuffer(commandBuffer uintptr, pBeginInfo *commandBufferBeginInfo) vkResult {
	r, _, _ := purego.SyscallN(a.beginCommandBufferProc, commandBuffer, uintptr(unsafe.Pointer(pBeginInfo)))
	return vkResult(int32(r))
}

func (a *api) endCommandBuffer(commandBuffer uintptr) vkResult {
	a.args[0] = commandBuffer
	r, _, _ := purego.SyscallN(a.endCommandBufferProc, a.args[:1]...)
	return vkResult(int32(r))
}

func (a *api) resetCommandBuffer(commandBuffer uintptr, flags uint32) vkResult {
	a.args[0] = commandBuffer
	a.args[1] = uintptr(flags)
	r, _, _ := purego.SyscallN(a.resetCommandBufferProc, a.args[:2]...)
	return vkResult(int32(r))
}

func (a *api) createSemaphore(device uintptr, pCreateInfo *semaphoreCreateInfo, pAllocator uintptr, pSemaphore *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createSemaphoreProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pSemaphore)))
	return vkResult(int32(r))
}

func (a *api) destroySemaphore(device uintptr, semaphore uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = semaphore
	a.args[2] = pAllocator
	purego.SyscallN(a.destroySemaphoreProc, a.args[:3]...)
}

func (a *api) queueSubmit(queue uintptr, submitCount uint32, pSubmits *submitInfo, fence uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.queueSubmitProc, queue, uintptr(submitCount), uintptr(unsafe.Pointer(pSubmits)), fence)
	return vkResult(int32(r))
}

func (a *api) queueWaitIdle(queue uintptr) vkResult {
	a.args[0] = queue
	r, _, _ := purego.SyscallN(a.queueWaitIdleProc, a.args[:1]...)
	return vkResult(int32(r))
}

func (a *api) deviceWaitIdle(device uintptr) vkResult {
	a.args[0] = device
	r, _, _ := purego.SyscallN(a.deviceWaitIdleProc, a.args[:1]...)
	return vkResult(int32(r))
}

func (a *api) cmdPipelineBarrier(commandBuffer uintptr, srcStageMask uint32, dstStageMask uint32, dependencyFlags uint32, memoryBarrierCount uint32, pMemoryBarriers *memoryBarrier, bufferMemoryBarrierCount uint32, pBufferMemoryBarriers *bufferMemoryBarrier, imageMemoryBarrierCount uint32, pImageMemoryBarriers *imageMemoryBarrier) {
	purego.SyscallN(a.cmdPipelineBarrierProc, commandBuffer, uintptr(srcStageMask), uintptr(dstStageMask), uintptr(dependencyFlags), uintptr(memoryBarrierCount), uintptr(unsafe.Pointer(pMemoryBarriers)), uintptr(bufferMemoryBarrierCount), uintptr(unsafe.Pointer(pBufferMemoryBarriers)), uintptr(imageMemoryBarrierCount), uintptr(unsafe.Pointer(pImageMemoryBarriers)))
}

func (a *api) cmdCopyBufferToImage(commandBuffer uintptr, srcBuffer uintptr, dstImage uintptr, dstImageLayout uint32, regionCount uint32, pRegions *bufferImageCopy) {
	purego.SyscallN(a.cmdCopyBufferToImageProc, commandBuffer, srcBuffer, dstImage, uintptr(dstImageLayout), uintptr(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

func (a *api) cmdCopyImageToBuffer(commandBuffer uintptr, srcImage uintptr, srcImageLayout uint32, dstBuffer uintptr, regionCount uint32, pRegions *bufferImageCopy) {
	purego.SyscallN(a.cmdCopyImageToBufferProc, commandBuffer, srcImage, uintptr(srcImageLayout), dstBuffer, uintptr(regionCount), uintptr(unsafe.Pointer(pRegions)))
}

func (a *api) cmdBeginRenderPass(commandBuffer uintptr, pRenderPassBegin *renderPassBeginInfo, contents uint32) {
	purego.SyscallN(a.cmdBeginRenderPassProc, commandBuffer, uintptr(unsafe.Pointer(pRenderPassBegin)), uintptr(contents))
}

func (a *api) cmdEndRenderPass(commandBuffer uintptr) {
	a.args[0] = commandBuffer
	purego.SyscallN(a.cmdEndRenderPassProc, a.args[:1]...)
}

func (a *api) cmdSetViewport(commandBuffer uintptr, firstViewport uint32, viewportCount uint32, pViewports *viewport) {
	purego.SyscallN(a.cmdSetViewportProc, commandBuffer, uintptr(firstViewport), uintptr(viewportCount), uintptr(unsafe.Pointer(pViewports)))
}

func (a *api) cmdSetScissor(commandBuffer uintptr, firstScissor uint32, scissorCount uint32, pScissors *rect2D) {
	purego.SyscallN(a.cmdSetScissorProc, commandBuffer, uintptr(firstScissor), uintptr(scissorCount), uintptr(unsafe.Pointer(pScissors)))
}

func (a *api) cmdBindPipeline(commandBuffer uintptr, pipelineBindPoint uint32, pipeline uintptr) {
	a.args[0] = commandBuffer
	a.args[1] = uintptr(pipelineBindPoint)
	a.args[2] = pipeline
	purego.SyscallN(a.cmdBindPipelineProc, a.args[:3]...)
}

func (a *api) cmdBindDescriptorSets(commandBuffer uintptr, pipelineBindPoint uint32, layout uintptr, firstSet uint32, descriptorSetCount uint32, pDescriptorSets *uintptr, dynamicOffsetCount uint32, pDynamicOffsets *uint32) {
	purego.SyscallN(a.cmdBindDescriptorSetsProc, commandBuffer, uintptr(pipelineBindPoint), layout, uintptr(firstSet), uintptr(descriptorSetCount), uintptr(unsafe.Pointer(pDescriptorSets)), uintptr(dynamicOffsetCount), uintptr(unsafe.Pointer(pDynamicOffsets)))
}

func (a *api) cmdDraw(commandBuffer uintptr, vertexCount uint32, instanceCount uint32, firstVertex uint32, firstInstance uint32) {
	a.args[0] = commandBuffer
	a.args[1] = uintptr(vertexCount)
	a.args[2] = uintptr(instanceCount)
	a.args[3] = uintptr(firstVertex)
	a.args[4] = uintptr(firstInstance)
	purego.SyscallN(a.cmdDrawProc, a.args[:5]...)
}

func (a *api) createSwapchainKHR(device uintptr, pCreateInfo *swapchainCreateInfoKHR, pAllocator uintptr, pSwapchain *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.createSwapchainKHRProc, device, uintptr(unsafe.Pointer(pCreateInfo)), pAllocator, uintptr(unsafe.Pointer(pSwapchain)))
	return vkResult(int32(r))
}

func (a *api) destroySwapchainKHR(device uintptr, swapchain uintptr, pAllocator uintptr) {
	a.args[0] = device
	a.args[1] = swapchain
	a.args[2] = pAllocator
	purego.SyscallN(a.destroySwapchainKHRProc, a.args[:3]...)
}

func (a *api) getSwapchainImagesKHR(device uintptr, swapchain uintptr, pSwapchainImageCount *uint32, pSwapchainImages *uintptr) vkResult {
	r, _, _ := purego.SyscallN(a.getSwapchainImagesKHRProc, device, swapchain, uintptr(unsafe.Pointer(pSwapchainImageCount)), uintptr(unsafe.Pointer(pSwapchainImages)))
	return vkResult(int32(r))
}

func (a *api) acquireNextImageKHR(device uintptr, swapchain uintptr, timeout uint64, semaphore uintptr, fence uintptr, pImageIndex *uint32) vkResult {
	r, _, _ := purego.SyscallN(a.acquireNextImageKHRProc, device, swapchain, uintptr(timeout), semaphore, fence, uintptr(unsafe.Pointer(pImageIndex)))
	return vkResult(int32(r))
}

func (a *api) queuePresentKHR(queue uintptr, pPresentInfo *presentInfoKHR) vkResult {
	r, _, _ := purego.SyscallN(a.queuePresentKHRProc, queue, uintptr(unsafe.Pointer(pPresentInfo)))
	return vkResult(int32(r))
}

func (a *api) getPhysicalDeviceSurfaceSupportKHR(physicalDevice uintptr, queueFamilyIndex uint32, surface uintptr, pSupported *uint32) vkResult {
	r, _, _ := purego.SyscallN(a.getPhysicalDeviceSurfaceSupportKHRProc, physicalDevice, uintptr(queueFamilyIndex), surface, uintptr(unsafe.Pointer(pSupported)))
	return vkResult(int32(r))
}

func (a *api) getPhysicalDeviceSurfaceFormatsKHR(physicalDevice uintptr, surface uintptr, pSurfaceFormatCount *uint32, pSurfaceFormats *surfaceFormatKHR) vkResult {
	r, _, _ := purego.SyscallN(a.getPhysicalDeviceSurfaceFormatsKHRProc, physicalDevice, surface, uintptr(unsafe.Pointer(pSurfaceFormatCount)), uintptr(unsafe.Pointer(pSurfaceFormats)))
	return vkResult(int32(r))
}

func (a *api) getPhysicalDeviceSurfaceCapabilitiesKHR(physicalDevice uintptr, surface uintptr, pSurfaceCapabilities *surfaceCapabilitiesKHR) vkResult {
	r, _, _ := purego.SyscallN(a.getPhysicalDeviceSurfaceCapabilitiesKHRProc, physicalDevice, surface, uintptr(unsafe.Pointer(pSurfaceCapabilities)))
	return vkResult(int32(r))
}

func (a *api) getPhysicalDeviceSurfacePresentModesKHR(physicalDevice uintptr, surface uintptr, pPresentModeCount *uint32, pPresentModes *uint32) vkResult {
	r, _, _ := purego.SyscallN(a.getPhysicalDeviceSurfacePresentModesKHRProc, physicalDevice, surface, uintptr(unsafe.Pointer(pPresentModeCount)), uintptr(unsafe.Pointer(pPresentModes)))
	return vkResult(int32(r))
}

func (a *api) destroySurfaceKHR(instance uintptr, surface uintptr, pAllocator uintptr) {
	a.args[0] = instance
	a.args[1] = surface
	a.args[2] = pAllocator
	purego.SyscallN(a.destroySurfaceKHRProc, a.args[:3]...)
}
