package abi

// FuncSpec maps a Go method name on *api to its Vulkan C symbol name.
type FuncSpec struct {
	GoName   string
	CName    string
	Optional bool
}

// structsList is the exact set of Vulkan structs mirrored in vk_abi.go.
var structsList = []string{
	"VkApplicationInfo", "VkInstanceCreateInfo", "VkDeviceQueueCreateInfo", "VkDeviceCreateInfo",
	"VkPhysicalDeviceFeatures", "VkPhysicalDeviceSparseProperties", "VkPhysicalDeviceLimits",
	"VkPhysicalDeviceProperties", "VkMemoryType", "VkMemoryHeap", "VkPhysicalDeviceMemoryProperties",
	"VkQueueFamilyProperties", "VkExtent3D", "VkOffset3D", "VkOffset2D", "VkExtent2D", "VkRect2D",
	"VkFormatProperties", "VkMemoryRequirements", "VkMemoryAllocateInfo",
	"VkImportMemoryHostPointerInfoEXT", "VkBufferCreateInfo", "VkImageCreateInfo",
	"VkComponentMapping", "VkImageSubresourceRange", "VkImageViewCreateInfo",
	"VkImageSubresourceLayers", "VkBufferImageCopy", "VkImageMemoryBarrier", "VkMemoryBarrier",
	"VkBufferMemoryBarrier", "VkSamplerCreateInfo", "VkDescriptorSetLayoutBinding",
	"VkDescriptorSetLayoutCreateInfo", "VkPushConstantRange", "VkPipelineLayoutCreateInfo",
	"VkDescriptorPoolSize", "VkDescriptorPoolCreateInfo", "VkDescriptorImageInfo",
	"VkDescriptorBufferInfo", "VkWriteDescriptorSet", "VkVertexInputBindingDescription",
	"VkPipelineVertexInputStateCreateInfo", "VkPipelineInputAssemblyStateCreateInfo",
	"VkPipelineTessellationStateCreateInfo", "VkPipelineViewportStateCreateInfo",
	"VkPipelineRasterizationStateCreateInfo", "VkPipelineMultisampleStateCreateInfo",
	"VkPipelineDepthStencilStateCreateInfo", "VkPipelineColorBlendAttachmentState",
	"VkPipelineColorBlendStateCreateInfo", "VkPipelineDynamicStateCreateInfo",
	"VkPipelineShaderStageCreateInfo", "VkSpecializationInfo", "VkSpecializationMapEntry",
	"VkGraphicsPipelineCreateInfo", "VkAttachmentDescription", "VkAttachmentReference",
	"VkSubpassDescription", "VkSubpassDependency", "VkRenderPassCreateInfo",
	"VkFramebufferCreateInfo", "VkCommandPoolCreateInfo", "VkCommandBufferAllocateInfo",
	"VkCommandBufferBeginInfo", "VkClearDepthStencilValue", "VkViewport",
	"VkRenderPassBeginInfo", "VkFenceCreateInfo", "VkSemaphoreCreateInfo", "VkSubmitInfo",
	"VkPresentInfoKHR", "VkSurfaceFormatKHR", "VkSurfaceCapabilitiesKHR", "VkSwapchainCreateInfoKHR",
	"VkClearColorValue", "VkClearValue",
	"VkExtensionProperties", "VkLayerProperties", "VkMappedMemoryRange",
	"VkShaderModuleCreateInfo", "VkDescriptorSetAllocateInfo",
}

var structSet = func() map[string]bool {
	m := make(map[string]bool, len(structsList))
	for _, s := range structsList {
		m[s] = true
	}
	return m
}()

// unionBodies mirrors C unions as their largest member: only size and alignment matter when
// the driver passes one by pointer.
var unionBodies = map[string]string{
	"VkClearColorValue": "[4]uint32",
	"VkClearValue":      "[4]uint32",
}

var arrayDefines = map[string]int{
	"VK_MAX_MEMORY_TYPES":              32,
	"VK_MAX_MEMORY_HEAPS":              16,
	"VK_MAX_PHYSICAL_DEVICE_NAME_SIZE": 256,
	"VK_UUID_SIZE":                     16,
	"VK_MAX_EXTENSION_NAME_SIZE":       256,
	"VK_MAX_DESCRIPTION_SIZE":          256,
}

var typeAliases = map[string]string{
	"VkBool32":        "uint32",
	"VkDeviceSize":    "uint64",
	"VkDeviceAddress": "uint64",
	"VkSampleMask":    "uint32",
	"VkFlags":         "uint32",
	"VkFlags64":       "uint64",
}

var scalarTypes = map[string]string{
	"uint32_t": "uint32",
	"int32_t":  "int32",
	"uint64_t": "uint64",
	"int64_t":  "int64",
	"uint8_t":  "uint8",
	"int8_t":   "int8",
	"uint16_t": "uint16",
	"float":    "float32",
	"double":   "float64",
	"size_t":   "uintptr",
}

// useConstants lists the exact VK_ enumerants and macros the driver uses. Values are read
// from vulkan_core.h and generation fails if any name is missing.
var useConstants = []string{
	// VkResult
	"VK_SUCCESS", "VK_NOT_READY", "VK_TIMEOUT", "VK_EVENT_SET", "VK_EVENT_RESET",
	"VK_INCOMPLETE", "VK_ERROR_OUT_OF_HOST_MEMORY", "VK_ERROR_OUT_OF_DEVICE_MEMORY",
	"VK_ERROR_INITIALIZATION_FAILED", "VK_ERROR_DEVICE_LOST", "VK_ERROR_LAYER_NOT_PRESENT",
	"VK_ERROR_EXTENSION_NOT_PRESENT", "VK_ERROR_FEATURE_NOT_PRESENT",
	"VK_ERROR_INCOMPATIBLE_DRIVER",
	"VK_ERROR_TOO_MANY_OBJECTS", "VK_ERROR_FORMAT_NOT_SUPPORTED", "VK_ERROR_OUT_OF_DATE_KHR",
	"VK_ERROR_SURFACE_LOST_KHR", "VK_ERROR_NATIVE_WINDOW_IN_USE_KHR", "VK_SUBOPTIMAL_KHR",
	"VK_ERROR_UNKNOWN",
	// VkStructureType
	"VK_STRUCTURE_TYPE_APPLICATION_INFO", "VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO", "VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO", "VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO",
	"VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO", "VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO",
	"VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO", "VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO",
	"VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO", "VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET",
	"VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO", "VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_TESSELLATION_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_DEPTH_STENCIL_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO", "VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO",
	"VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO", "VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO",
	"VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO", "VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO",
	"VK_STRUCTURE_TYPE_FENCE_CREATE_INFO", "VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_SUBMIT_INFO", "VK_STRUCTURE_TYPE_PRESENT_INFO_KHR",
	"VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR", "VK_STRUCTURE_TYPE_MEMORY_BARRIER",
	"VK_STRUCTURE_TYPE_MAPPED_MEMORY_RANGE", "VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO",
	"VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER", "VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER",
	"VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2",
	"VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_PROPERTIES_2",
	"VK_STRUCTURE_TYPE_EXTERNAL_MEMORY_IMAGE_CREATE_INFO",
	"VK_STRUCTURE_TYPE_IMPORT_MEMORY_HOST_POINTER_INFO_EXT",
	"VK_STRUCTURE_TYPE_METAL_SURFACE_CREATE_INFO_EXT",
	"VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR",
	"VK_STRUCTURE_TYPE_XLIB_SURFACE_CREATE_INFO_KHR",
	// VkFormat
	"VK_FORMAT_UNDEFINED", "VK_FORMAT_R8_UNORM", "VK_FORMAT_R8G8B8A8_UNORM",
	"VK_ATTACHMENT_LOAD_OP_DONT_CARE",
	"VK_FORMAT_R8G8B8A8_SRGB", "VK_FORMAT_B8G8R8A8_UNORM", "VK_FORMAT_B8G8R8A8_SRGB",
	"VK_FORMAT_R16G16B16A16_SFLOAT",
	// VkImageLayout
	"VK_IMAGE_LAYOUT_UNDEFINED", "VK_IMAGE_LAYOUT_GENERAL",
	"VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL", "VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL",
	"VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL", "VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL",
	"VK_IMAGE_LAYOUT_PRESENT_SRC_KHR",
	// VkImageType / Tiling / ViewType / SharingMode / SampleCount
	"VK_IMAGE_TYPE_1D", "VK_IMAGE_TYPE_2D", "VK_IMAGE_TILING_OPTIMAL", "VK_IMAGE_TILING_LINEAR",
	"VK_IMAGE_VIEW_TYPE_2D", "VK_SHARING_MODE_EXCLUSIVE", "VK_SHARING_MODE_CONCURRENT",
	"VK_SAMPLE_COUNT_1_BIT",
	// Samplers
	"VK_FILTER_NEAREST", "VK_FILTER_LINEAR", "VK_SAMPLER_MIPMAP_MODE_NEAREST",
	"VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE", "VK_BORDER_COLOR_FLOAT_TRANSPARENT_BLACK",
	// Descriptors
	"VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER", "VK_DESCRIPTOR_TYPE_STORAGE_BUFFER",
	"VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER",
	// Pipeline
	"VK_PRIMITIVE_TOPOLOGY_TRIANGLE_STRIP", "VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST",
	"VK_PIPELINE_BIND_POINT_GRAPHICS", "VK_DYNAMIC_STATE_VIEWPORT", "VK_DYNAMIC_STATE_SCISSOR",
	"VK_ATTACHMENT_LOAD_OP_CLEAR", "VK_ATTACHMENT_LOAD_OP_LOAD", "VK_ATTACHMENT_STORE_OP_STORE",
	"VK_COMMAND_BUFFER_LEVEL_PRIMARY", "VK_COMPARE_OP_ALWAYS", "VK_BLEND_FACTOR_ONE",
	"VK_BLEND_FACTOR_ZERO", "VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA", "VK_BLEND_OP_ADD",
	"VK_LOGIC_OP_CLEAR", "VK_FRONT_FACE_CLOCKWISE", "VK_FRONT_FACE_COUNTER_CLOCKWISE",
	"VK_POLYGON_MODE_FILL",
	"VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU", "VK_PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU",
	"VK_PHYSICAL_DEVICE_TYPE_VIRTUAL_GPU", "VK_PHYSICAL_DEVICE_TYPE_CPU",
	// Memory / buffer / image flags
	"VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT", "VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT",
	"VK_MEMORY_PROPERTY_HOST_COHERENT_BIT", "VK_MEMORY_PROPERTY_HOST_CACHED_BIT",
	"VK_MEMORY_HEAP_DEVICE_LOCAL_BIT", "VK_QUEUE_GRAPHICS_BIT", "VK_QUEUE_TRANSFER_BIT",
	"VK_QUEUE_COMPUTE_BIT", "VK_BUFFER_USAGE_TRANSFER_SRC_BIT", "VK_BUFFER_USAGE_TRANSFER_DST_BIT",
	"VK_BUFFER_USAGE_UNIFORM_BUFFER_BIT", "VK_BUFFER_USAGE_STORAGE_BUFFER_BIT",
	"VK_BUFFER_USAGE_VERTEX_BUFFER_BIT", "VK_IMAGE_USAGE_TRANSFER_SRC_BIT",
	"VK_IMAGE_USAGE_TRANSFER_DST_BIT", "VK_IMAGE_USAGE_SAMPLED_BIT",
	"VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT", "VK_IMAGE_ASPECT_COLOR_BIT",
	"VK_ACCESS_TRANSFER_READ_BIT", "VK_ACCESS_TRANSFER_WRITE_BIT",
	"VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT", "VK_ACCESS_COLOR_ATTACHMENT_READ_BIT",
	"VK_ACCESS_SHADER_READ_BIT", "VK_ACCESS_HOST_WRITE_BIT", "VK_ACCESS_MEMORY_WRITE_BIT",
	"VK_ACCESS_MEMORY_READ_BIT",
	"VK_SHADER_STAGE_VERTEX_BIT", "VK_SHADER_STAGE_FRAGMENT_BIT",
	"VK_PIPELINE_STAGE_TOP_OF_PIPE_BIT", "VK_PIPELINE_STAGE_VERTEX_SHADER_BIT",
	"VK_PIPELINE_STAGE_FRAGMENT_SHADER_BIT", "VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT",
	"VK_PIPELINE_STAGE_TRANSFER_BIT", "VK_PIPELINE_STAGE_BOTTOM_OF_PIPE_BIT",
	"VK_PIPELINE_STAGE_HOST_BIT", "VK_PIPELINE_STAGE_ALL_COMMANDS_BIT",
	"VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT", "VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT",
	"VK_FENCE_CREATE_SIGNALED_BIT", "VK_COLOR_COMPONENT_R_BIT", "VK_COLOR_COMPONENT_G_BIT",
	"VK_COLOR_COMPONENT_B_BIT", "VK_COLOR_COMPONENT_A_BIT", "VK_CULL_MODE_NONE",
	"VK_FORMAT_FEATURE_SAMPLED_IMAGE_BIT", "VK_FORMAT_FEATURE_COLOR_ATTACHMENT_BIT",
	"VK_FORMAT_FEATURE_BLIT_SRC_BIT", "VK_FORMAT_FEATURE_BLIT_DST_BIT",
	"VK_FORMAT_FEATURE_TRANSFER_SRC_BIT", "VK_FORMAT_FEATURE_TRANSFER_DST_BIT",
	"VK_DESCRIPTOR_POOL_CREATE_FREE_DESCRIPTOR_SET_BIT",
	"VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_WIN32_BIT",
	"VK_EXTERNAL_MEMORY_HANDLE_TYPE_OPAQUE_FD_BIT",
	"VK_DEPENDENCY_BY_REGION_BIT", "VK_COMPONENT_SWIZZLE_IDENTITY",
	"VK_IMAGE_LAYOUT_PREINITIALIZED",
	"VK_INSTANCE_CREATE_ENUMERATE_PORTABILITY_BIT_KHR",
	// Swapchain / surface
	"VK_PRESENT_MODE_FIFO_KHR", "VK_PRESENT_MODE_MAILBOX_KHR", "VK_PRESENT_MODE_IMMEDIATE_KHR",
	"VK_SURFACE_TRANSFORM_IDENTITY_BIT_KHR", "VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR",
	"VK_COMPOSITE_ALPHA_PRE_MULTIPLIED_BIT_KHR", "VK_COMPOSITE_ALPHA_POST_MULTIPLIED_BIT_KHR",
	"VK_COMPOSITE_ALPHA_INHERIT_BIT_KHR",
	"VK_SWAPCHAIN_CREATE_PROTECTED_BIT_KHR", "VK_COLOR_SPACE_SRGB_NONLINEAR_KHR",
	// Macros
	"VK_MAX_MEMORY_TYPES", "VK_MAX_MEMORY_HEAPS", "VK_MAX_PHYSICAL_DEVICE_NAME_SIZE",
	"VK_UUID_SIZE", "VK_WHOLE_SIZE", "VK_ATTACHMENT_UNUSED", "VK_QUEUE_FAMILY_IGNORED",
	"VK_SUBPASS_EXTERNAL", "VK_API_VERSION_1_0", "VK_API_VERSION_1_1", "VK_API_VERSION_1_3",
	"VK_TRUE", "VK_FALSE",
}

// macroTypes overrides the Go type for macros whose C width differs from uint32.
var macroTypes = map[string]string{
	"VK_WHOLE_SIZE":           "uint64",
	"VK_SUBPASS_EXTERNAL":     "uint32",
	"VK_ATTACHMENT_UNUSED":    "uint32",
	"VK_QUEUE_FAMILY_IGNORED": "uint32",
	"VK_TRUE":                 "vkBool",
	"VK_FALSE":                "vkBool",
}

// useFunctions lists the exact vk* entry points bound on *api.
var useFunctions = []FuncSpec{
	{GoName: "enumeratePhysicalDevices", CName: "vkEnumeratePhysicalDevices"},
	{GoName: "getPhysicalDeviceProperties", CName: "vkGetPhysicalDeviceProperties"},
	{GoName: "getPhysicalDeviceMemoryProperties", CName: "vkGetPhysicalDeviceMemoryProperties"},
	{GoName: "getPhysicalDeviceQueueFamilyProperties", CName: "vkGetPhysicalDeviceQueueFamilyProperties"},
	{GoName: "getPhysicalDeviceFormatProperties", CName: "vkGetPhysicalDeviceFormatProperties"},
	{GoName: "createDevice", CName: "vkCreateDevice"},
	{GoName: "destroyDevice", CName: "vkDestroyDevice"},
	{GoName: "destroyInstance", CName: "vkDestroyInstance"},
	{GoName: "enumerateDeviceExtensionProperties", CName: "vkEnumerateDeviceExtensionProperties"},
	{GoName: "getDeviceQueue", CName: "vkGetDeviceQueue"},
	{GoName: "createBuffer", CName: "vkCreateBuffer"},
	{GoName: "destroyBuffer", CName: "vkDestroyBuffer"},
	{GoName: "createImage", CName: "vkCreateImage"},
	{GoName: "destroyImage", CName: "vkDestroyImage"},
	{GoName: "getBufferMemoryRequirements", CName: "vkGetBufferMemoryRequirements"},
	{GoName: "getImageMemoryRequirements", CName: "vkGetImageMemoryRequirements"},
	{GoName: "allocateMemory", CName: "vkAllocateMemory"},
	{GoName: "freeMemory", CName: "vkFreeMemory"},
	{GoName: "bindBufferMemory", CName: "vkBindBufferMemory"},
	{GoName: "bindImageMemory", CName: "vkBindImageMemory"},
	{GoName: "mapMemory", CName: "vkMapMemory"},
	{GoName: "unmapMemory", CName: "vkUnmapMemory"},
	{GoName: "flushMappedMemoryRanges", CName: "vkFlushMappedMemoryRanges"},
	{GoName: "invalidateMappedMemoryRanges", CName: "vkInvalidateMappedMemoryRanges"},
	{GoName: "createImageView", CName: "vkCreateImageView"},
	{GoName: "destroyImageView", CName: "vkDestroyImageView"},
	{GoName: "createSampler", CName: "vkCreateSampler"},
	{GoName: "destroySampler", CName: "vkDestroySampler"},
	{GoName: "createShaderModule", CName: "vkCreateShaderModule"},
	{GoName: "destroyShaderModule", CName: "vkDestroyShaderModule"},
	{GoName: "createRenderPass", CName: "vkCreateRenderPass"},
	{GoName: "destroyRenderPass", CName: "vkDestroyRenderPass"},
	{GoName: "createFramebuffer", CName: "vkCreateFramebuffer"},
	{GoName: "destroyFramebuffer", CName: "vkDestroyFramebuffer"},
	{GoName: "createPipelineLayout", CName: "vkCreatePipelineLayout"},
	{GoName: "destroyPipelineLayout", CName: "vkDestroyPipelineLayout"},
	{GoName: "createGraphicsPipelines", CName: "vkCreateGraphicsPipelines"},
	{GoName: "destroyPipeline", CName: "vkDestroyPipeline"},
	{GoName: "createDescriptorSetLayout", CName: "vkCreateDescriptorSetLayout"},
	{GoName: "destroyDescriptorSetLayout", CName: "vkDestroyDescriptorSetLayout"},
	{GoName: "createDescriptorPool", CName: "vkCreateDescriptorPool"},
	{GoName: "resetDescriptorPool", CName: "vkResetDescriptorPool"},
	{GoName: "destroyDescriptorPool", CName: "vkDestroyDescriptorPool"},
	{GoName: "allocDescriptorSets", CName: "vkAllocateDescriptorSets"},
	{GoName: "writeDescriptorSets", CName: "vkUpdateDescriptorSets"},
	{GoName: "createFence", CName: "vkCreateFence"},
	{GoName: "destroyFence", CName: "vkDestroyFence"},
	{GoName: "waitForFences", CName: "vkWaitForFences"},
	{GoName: "resetFences", CName: "vkResetFences"},
	{GoName: "createCommandPool", CName: "vkCreateCommandPool"},
	{GoName: "destroyCommandPool", CName: "vkDestroyCommandPool"},
	{GoName: "allocCommandBuffers", CName: "vkAllocateCommandBuffers"},
	{GoName: "freeCommandBuffers", CName: "vkFreeCommandBuffers"},
	{GoName: "beginCommandBuffer", CName: "vkBeginCommandBuffer"},
	{GoName: "endCommandBuffer", CName: "vkEndCommandBuffer"},
	{GoName: "resetCommandBuffer", CName: "vkResetCommandBuffer"},
	{GoName: "createSemaphore", CName: "vkCreateSemaphore"},
	{GoName: "destroySemaphore", CName: "vkDestroySemaphore"},
	{GoName: "queueSubmit", CName: "vkQueueSubmit"},
	{GoName: "queueWaitIdle", CName: "vkQueueWaitIdle"},
	{GoName: "deviceWaitIdle", CName: "vkDeviceWaitIdle"},
	{GoName: "cmdPipelineBarrier", CName: "vkCmdPipelineBarrier"},
	{GoName: "cmdCopyBufferToImage", CName: "vkCmdCopyBufferToImage"},
	{GoName: "cmdCopyImageToBuffer", CName: "vkCmdCopyImageToBuffer"},
	{GoName: "cmdBeginRenderPass", CName: "vkCmdBeginRenderPass"},
	{GoName: "cmdEndRenderPass", CName: "vkCmdEndRenderPass"},
	{GoName: "cmdSetViewport", CName: "vkCmdSetViewport"},
	{GoName: "cmdSetScissor", CName: "vkCmdSetScissor"},
	{GoName: "cmdBindPipeline", CName: "vkCmdBindPipeline"},
	{GoName: "cmdBindDescriptorSets", CName: "vkCmdBindDescriptorSets"},
	{GoName: "cmdDraw", CName: "vkCmdDraw"},
	{GoName: "createSwapchainKHR", CName: "vkCreateSwapchainKHR", Optional: true},
	{GoName: "destroySwapchainKHR", CName: "vkDestroySwapchainKHR", Optional: true},
	{GoName: "getSwapchainImagesKHR", CName: "vkGetSwapchainImagesKHR", Optional: true},
	{GoName: "acquireNextImageKHR", CName: "vkAcquireNextImageKHR", Optional: true},
	{GoName: "queuePresentKHR", CName: "vkQueuePresentKHR", Optional: true},
	{GoName: "getPhysicalDeviceSurfaceSupportKHR", CName: "vkGetPhysicalDeviceSurfaceSupportKHR", Optional: true},
	{GoName: "getPhysicalDeviceSurfaceFormatsKHR", CName: "vkGetPhysicalDeviceSurfaceFormatsKHR", Optional: true},
	{GoName: "getPhysicalDeviceSurfaceCapabilitiesKHR", CName: "vkGetPhysicalDeviceSurfaceCapabilitiesKHR", Optional: true},
	{GoName: "getPhysicalDeviceSurfacePresentModesKHR", CName: "vkGetPhysicalDeviceSurfacePresentModesKHR", Optional: true},
	{GoName: "destroySurfaceKHR", CName: "vkDestroySurfaceKHR", Optional: true},
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
}
