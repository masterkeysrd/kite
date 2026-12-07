//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

// Code generated from the Vulkan headers by internal/tools/genvulkan. DO NOT EDIT.
//
// Every struct here mirrors the C layout field for field, and every constant is the value
// the header assigns. The mirrors assume size_t and VkDeviceSize are 8 bytes, which holds
// for every 64-bit platform Vulkan ships on; the build tag keeps 32-bit targets out of the
// package rather than letting them compile a wrong layout.
//
// vk_abi_test.go proves the mirrors against clang's own sizeof/offsetof numbers.

package vulkan

// abiField records one C struct member: its C name, the Go field mirroring it, and its
// byte offset in the C layout.
type abiField struct {
	cName     string
	fieldName string
	offset    int
}

type applicationInfo struct {
	SType              uint32
	PNext              uintptr
	PApplicationName   uintptr
	ApplicationVersion uint32
	PEngineName        uintptr
	EngineVersion      uint32
	ApiVersion         uint32
}

type instanceCreateInfo struct {
	SType                   uint32
	PNext                   uintptr
	Flags                   uint32
	PApplicationInfo        uintptr
	EnabledLayerCount       uint32
	PpEnabledLayerNames     uintptr
	EnabledExtensionCount   uint32
	PpEnabledExtensionNames uintptr
}

type deviceQueueCreateInfo struct {
	SType            uint32
	PNext            uintptr
	Flags            uint32
	QueueFamilyIndex uint32
	QueueCount       uint32
	PQueuePriorities uintptr
}

type physicalDeviceFeatures struct {
	RobustBufferAccess                      uint32
	FullDrawIndexUint32                     uint32
	ImageCubeArray                          uint32
	IndependentBlend                        uint32
	GeometryShader                          uint32
	TessellationShader                      uint32
	SampleRateShading                       uint32
	DualSrcBlend                            uint32
	LogicOp                                 uint32
	MultiDrawIndirect                       uint32
	DrawIndirectFirstInstance               uint32
	DepthClamp                              uint32
	DepthBiasClamp                          uint32
	FillModeNonSolid                        uint32
	DepthBounds                             uint32
	WideLines                               uint32
	LargePoints                             uint32
	AlphaToOne                              uint32
	MultiViewport                           uint32
	SamplerAnisotropy                       uint32
	TextureCompressionETC2                  uint32
	TextureCompressionASTC_LDR              uint32
	TextureCompressionBC                    uint32
	OcclusionQueryPrecise                   uint32
	PipelineStatisticsQuery                 uint32
	VertexPipelineStoresAndAtomics          uint32
	FragmentStoresAndAtomics                uint32
	ShaderTessellationAndGeometryPointSize  uint32
	ShaderImageGatherExtended               uint32
	ShaderStorageImageExtendedFormats       uint32
	ShaderStorageImageMultisample           uint32
	ShaderStorageImageReadWithoutFormat     uint32
	ShaderStorageImageWriteWithoutFormat    uint32
	ShaderUniformBufferArrayDynamicIndexing uint32
	ShaderSampledImageArrayDynamicIndexing  uint32
	ShaderStorageBufferArrayDynamicIndexing uint32
	ShaderStorageImageArrayDynamicIndexing  uint32
	ShaderClipDistance                      uint32
	ShaderCullDistance                      uint32
	ShaderFloat64                           uint32
	ShaderInt64                             uint32
	ShaderInt16                             uint32
	ShaderResourceResidency                 uint32
	ShaderResourceMinLod                    uint32
	SparseBinding                           uint32
	SparseResidencyBuffer                   uint32
	SparseResidencyImage2D                  uint32
	SparseResidencyImage3D                  uint32
	SparseResidency2Samples                 uint32
	SparseResidency4Samples                 uint32
	SparseResidency8Samples                 uint32
	SparseResidency16Samples                uint32
	SparseResidencyAliased                  uint32
	VariableMultisampleRate                 uint32
	InheritedQueries                        uint32
}

type deviceCreateInfo struct {
	SType                   uint32
	PNext                   uintptr
	Flags                   uint32
	QueueCreateInfoCount    uint32
	PQueueCreateInfos       uintptr
	EnabledLayerCount       uint32
	PpEnabledLayerNames     uintptr
	EnabledExtensionCount   uint32
	PpEnabledExtensionNames uintptr
	PEnabledFeatures        uintptr
}

type physicalDeviceSparseProperties struct {
	ResidencyStandard2DBlockShape            uint32
	ResidencyStandard2DMultisampleBlockShape uint32
	ResidencyStandard3DBlockShape            uint32
	ResidencyAlignedMipSize                  uint32
	ResidencyNonResidentStrict               uint32
}

type physicalDeviceLimits struct {
	MaxImageDimension1D                             uint32
	MaxImageDimension2D                             uint32
	MaxImageDimension3D                             uint32
	MaxImageDimensionCube                           uint32
	MaxImageArrayLayers                             uint32
	MaxTexelBufferElements                          uint32
	MaxUniformBufferRange                           uint32
	MaxStorageBufferRange                           uint32
	MaxPushConstantsSize                            uint32
	MaxMemoryAllocationCount                        uint32
	MaxSamplerAllocationCount                       uint32
	BufferImageGranularity                          uint64
	SparseAddressSpaceSize                          uint64
	MaxBoundDescriptorSets                          uint32
	MaxPerStageDescriptorSamplers                   uint32
	MaxPerStageDescriptorUniformBuffers             uint32
	MaxPerStageDescriptorStorageBuffers             uint32
	MaxPerStageDescriptorSampledImages              uint32
	MaxPerStageDescriptorStorageImages              uint32
	MaxPerStageDescriptorInputAttachments           uint32
	MaxPerStageResources                            uint32
	MaxDescriptorSetSamplers                        uint32
	MaxDescriptorSetUniformBuffers                  uint32
	MaxDescriptorSetUniformBuffersDynamic           uint32
	MaxDescriptorSetStorageBuffers                  uint32
	MaxDescriptorSetStorageBuffersDynamic           uint32
	MaxDescriptorSetSampledImages                   uint32
	MaxDescriptorSetStorageImages                   uint32
	MaxDescriptorSetInputAttachments                uint32
	MaxVertexInputAttributes                        uint32
	MaxVertexInputBindings                          uint32
	MaxVertexInputAttributeOffset                   uint32
	MaxVertexInputBindingStride                     uint32
	MaxVertexOutputComponents                       uint32
	MaxTessellationGenerationLevel                  uint32
	MaxTessellationPatchSize                        uint32
	MaxTessellationControlPerVertexInputComponents  uint32
	MaxTessellationControlPerVertexOutputComponents uint32
	MaxTessellationControlPerPatchOutputComponents  uint32
	MaxTessellationControlTotalOutputComponents     uint32
	MaxTessellationEvaluationInputComponents        uint32
	MaxTessellationEvaluationOutputComponents       uint32
	MaxGeometryShaderInvocations                    uint32
	MaxGeometryInputComponents                      uint32
	MaxGeometryOutputComponents                     uint32
	MaxGeometryOutputVertices                       uint32
	MaxGeometryTotalOutputComponents                uint32
	MaxFragmentInputComponents                      uint32
	MaxFragmentOutputAttachments                    uint32
	MaxFragmentDualSrcAttachments                   uint32
	MaxFragmentCombinedOutputResources              uint32
	MaxComputeSharedMemorySize                      uint32
	MaxComputeWorkGroupCount                        [3]uint32
	MaxComputeWorkGroupInvocations                  uint32
	MaxComputeWorkGroupSize                         [3]uint32
	SubPixelPrecisionBits                           uint32
	SubTexelPrecisionBits                           uint32
	MipmapPrecisionBits                             uint32
	MaxDrawIndexedIndexValue                        uint32
	MaxDrawIndirectCount                            uint32
	MaxSamplerLodBias                               float32
	MaxSamplerAnisotropy                            float32
	MaxViewports                                    uint32
	MaxViewportDimensions                           [2]uint32
	ViewportBoundsRange                             [2]float32
	ViewportSubPixelBits                            uint32
	MinMemoryMapAlignment                           uintptr
	MinTexelBufferOffsetAlignment                   uint64
	MinUniformBufferOffsetAlignment                 uint64
	MinStorageBufferOffsetAlignment                 uint64
	MinTexelOffset                                  int32
	MaxTexelOffset                                  uint32
	MinTexelGatherOffset                            int32
	MaxTexelGatherOffset                            uint32
	MinInterpolationOffset                          float32
	MaxInterpolationOffset                          float32
	SubPixelInterpolationOffsetBits                 uint32
	MaxFramebufferWidth                             uint32
	MaxFramebufferHeight                            uint32
	MaxFramebufferLayers                            uint32
	FramebufferColorSampleCounts                    uint32
	FramebufferDepthSampleCounts                    uint32
	FramebufferStencilSampleCounts                  uint32
	FramebufferNoAttachmentsSampleCounts            uint32
	MaxColorAttachments                             uint32
	SampledImageColorSampleCounts                   uint32
	SampledImageIntegerSampleCounts                 uint32
	SampledImageDepthSampleCounts                   uint32
	SampledImageStencilSampleCounts                 uint32
	StorageImageSampleCounts                        uint32
	MaxSampleMaskWords                              uint32
	TimestampComputeAndGraphics                     uint32
	TimestampPeriod                                 float32
	MaxClipDistances                                uint32
	MaxCullDistances                                uint32
	MaxCombinedClipAndCullDistances                 uint32
	DiscreteQueuePriorities                         uint32
	PointSizeRange                                  [2]float32
	LineWidthRange                                  [2]float32
	PointSizeGranularity                            float32
	LineWidthGranularity                            float32
	StrictLines                                     uint32
	StandardSampleLocations                         uint32
	OptimalBufferCopyOffsetAlignment                uint64
	OptimalBufferCopyRowPitchAlignment              uint64
	NonCoherentAtomSize                             uint64
}

type physicalDeviceProperties struct {
	ApiVersion        uint32
	DriverVersion     uint32
	VendorID          uint32
	DeviceID          uint32
	DeviceType        uint32
	DeviceName        [256]byte
	PipelineCacheUUID [16]uint8
	Limits            physicalDeviceLimits
	SparseProperties  physicalDeviceSparseProperties
}

type memoryType struct {
	PropertyFlags uint32
	HeapIndex     uint32
}

type memoryHeap struct {
	Size  uint64
	Flags uint32
}

type physicalDeviceMemoryProperties struct {
	MemoryTypeCount uint32
	MemoryTypes     [32]memoryType
	MemoryHeapCount uint32
	MemoryHeaps     [16]memoryHeap
}

type extent3D struct {
	Width  uint32
	Height uint32
	Depth  uint32
}

type queueFamilyProperties struct {
	QueueFlags                  uint32
	QueueCount                  uint32
	TimestampValidBits          uint32
	MinImageTransferGranularity extent3D
}

type offset3D struct {
	X int32
	Y int32
	Z int32
}

type offset2D struct {
	X int32
	Y int32
}

type extent2D struct {
	Width  uint32
	Height uint32
}

type rect2D struct {
	Offset offset2D
	Extent extent2D
}

type formatProperties struct {
	LinearTilingFeatures  uint32
	OptimalTilingFeatures uint32
	BufferFeatures        uint32
}

type memoryRequirements struct {
	Size           uint64
	Alignment      uint64
	MemoryTypeBits uint32
}

type memoryAllocateInfo struct {
	SType           uint32
	PNext           uintptr
	AllocationSize  uint64
	MemoryTypeIndex uint32
}

type importMemoryHostPointerInfoEXT struct {
	SType        uint32
	PNext        uintptr
	HandleType   uint32
	PHostPointer uintptr
}

type bufferCreateInfo struct {
	SType                 uint32
	PNext                 uintptr
	Flags                 uint32
	Size                  uint64
	Usage                 uint32
	SharingMode           uint32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   uintptr
}

type imageCreateInfo struct {
	SType                 uint32
	PNext                 uintptr
	Flags                 uint32
	ImageType             uint32
	Format                uint32
	Extent                extent3D
	MipLevels             uint32
	ArrayLayers           uint32
	Samples               uint32
	Tiling                uint32
	Usage                 uint32
	SharingMode           uint32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   uintptr
	InitialLayout         uint32
}

type componentMapping struct {
	R uint32
	G uint32
	B uint32
	A uint32
}

type imageSubresourceRange struct {
	AspectMask     uint32
	BaseMipLevel   uint32
	LevelCount     uint32
	BaseArrayLayer uint32
	LayerCount     uint32
}

type imageViewCreateInfo struct {
	SType            uint32
	PNext            uintptr
	Flags            uint32
	Image            uintptr
	ViewType         uint32
	Format           uint32
	Components       componentMapping
	SubresourceRange imageSubresourceRange
}

type imageSubresourceLayers struct {
	AspectMask     uint32
	MipLevel       uint32
	BaseArrayLayer uint32
	LayerCount     uint32
}

type bufferImageCopy struct {
	BufferOffset      uint64
	BufferRowLength   uint32
	BufferImageHeight uint32
	ImageSubresource  imageSubresourceLayers
	ImageOffset       offset3D
	ImageExtent       extent3D
}

type imageMemoryBarrier struct {
	SType               uint32
	PNext               uintptr
	SrcAccessMask       uint32
	DstAccessMask       uint32
	OldLayout           uint32
	NewLayout           uint32
	SrcQueueFamilyIndex uint32
	DstQueueFamilyIndex uint32
	Image               uintptr
	SubresourceRange    imageSubresourceRange
}

type memoryBarrier struct {
	SType         uint32
	PNext         uintptr
	SrcAccessMask uint32
	DstAccessMask uint32
}

type bufferMemoryBarrier struct {
	SType               uint32
	PNext               uintptr
	SrcAccessMask       uint32
	DstAccessMask       uint32
	SrcQueueFamilyIndex uint32
	DstQueueFamilyIndex uint32
	Buffer              uintptr
	Offset              uint64
	Size                uint64
}

type samplerCreateInfo struct {
	SType                   uint32
	PNext                   uintptr
	Flags                   uint32
	MagFilter               uint32
	MinFilter               uint32
	MipmapMode              uint32
	AddressModeU            uint32
	AddressModeV            uint32
	AddressModeW            uint32
	MipLodBias              float32
	AnisotropyEnable        uint32
	MaxAnisotropy           float32
	CompareEnable           uint32
	CompareOp               uint32
	MinLod                  float32
	MaxLod                  float32
	BorderColor             uint32
	UnnormalizedCoordinates uint32
}

type descriptorSetLayoutBinding struct {
	Binding            uint32
	DescriptorType     uint32
	DescriptorCount    uint32
	StageFlags         uint32
	PImmutableSamplers uintptr
}

type descriptorSetLayoutCreateInfo struct {
	SType        uint32
	PNext        uintptr
	Flags        uint32
	BindingCount uint32
	PBindings    uintptr
}

type pushConstantRange struct {
	StageFlags uint32
	Offset     uint32
	Size       uint32
}

type pipelineLayoutCreateInfo struct {
	SType                  uint32
	PNext                  uintptr
	Flags                  uint32
	SetLayoutCount         uint32
	PSetLayouts            uintptr
	PushConstantRangeCount uint32
	PPushConstantRanges    uintptr
}

type descriptorPoolSize struct {
	Type            uint32
	DescriptorCount uint32
}

type descriptorPoolCreateInfo struct {
	SType         uint32
	PNext         uintptr
	Flags         uint32
	MaxSets       uint32
	PoolSizeCount uint32
	PPoolSizes    uintptr
}

type descriptorImageInfo struct {
	Sampler     uintptr
	ImageView   uintptr
	ImageLayout uint32
}

type descriptorBufferInfo struct {
	Buffer uintptr
	Offset uint64
	Range  uint64
}

type writeDescriptorSet struct {
	SType            uint32
	PNext            uintptr
	DstSet           uintptr
	DstBinding       uint32
	DstArrayElement  uint32
	DescriptorCount  uint32
	DescriptorType   uint32
	PImageInfo       uintptr
	PBufferInfo      uintptr
	PTexelBufferView uintptr
}

type vertexInputBindingDescription struct {
	Binding   uint32
	Stride    uint32
	InputRate uint32
}

type vertexInputAttributeDescription struct {
	Location uint32
	Binding  uint32
	Format   uint32
	Offset   uint32
}

type pipelineVertexInputStateCreateInfo struct {
	SType                           uint32
	PNext                           uintptr
	Flags                           uint32
	VertexBindingDescriptionCount   uint32
	PVertexBindingDescriptions      uintptr
	VertexAttributeDescriptionCount uint32
	PVertexAttributeDescriptions    uintptr
}

type pipelineInputAssemblyStateCreateInfo struct {
	SType                  uint32
	PNext                  uintptr
	Flags                  uint32
	Topology               uint32
	PrimitiveRestartEnable uint32
}

type pipelineTessellationStateCreateInfo struct {
	SType              uint32
	PNext              uintptr
	Flags              uint32
	PatchControlPoints uint32
}

type viewport struct {
	X        float32
	Y        float32
	Width    float32
	Height   float32
	MinDepth float32
	MaxDepth float32
}

type pipelineViewportStateCreateInfo struct {
	SType         uint32
	PNext         uintptr
	Flags         uint32
	ViewportCount uint32
	PViewports    uintptr
	ScissorCount  uint32
	PScissors     uintptr
}

type pipelineRasterizationStateCreateInfo struct {
	SType                   uint32
	PNext                   uintptr
	Flags                   uint32
	DepthClampEnable        uint32
	RasterizerDiscardEnable uint32
	PolygonMode             uint32
	CullMode                uint32
	FrontFace               uint32
	DepthBiasEnable         uint32
	DepthBiasConstantFactor float32
	DepthBiasClamp          float32
	DepthBiasSlopeFactor    float32
	LineWidth               float32
}

type pipelineMultisampleStateCreateInfo struct {
	SType                 uint32
	PNext                 uintptr
	Flags                 uint32
	RasterizationSamples  uint32
	SampleShadingEnable   uint32
	MinSampleShading      float32
	PSampleMask           uintptr
	AlphaToCoverageEnable uint32
	AlphaToOneEnable      uint32
}

type stencilOpState struct {
	FailOp      uint32
	PassOp      uint32
	DepthFailOp uint32
	CompareOp   uint32
	CompareMask uint32
	WriteMask   uint32
	Reference   uint32
}

type pipelineDepthStencilStateCreateInfo struct {
	SType                 uint32
	PNext                 uintptr
	Flags                 uint32
	DepthTestEnable       uint32
	DepthWriteEnable      uint32
	DepthCompareOp        uint32
	DepthBoundsTestEnable uint32
	StencilTestEnable     uint32
	Front                 stencilOpState
	Back                  stencilOpState
	MinDepthBounds        float32
	MaxDepthBounds        float32
}

type pipelineColorBlendAttachmentState struct {
	BlendEnable         uint32
	SrcColorBlendFactor uint32
	DstColorBlendFactor uint32
	ColorBlendOp        uint32
	SrcAlphaBlendFactor uint32
	DstAlphaBlendFactor uint32
	AlphaBlendOp        uint32
	ColorWriteMask      uint32
}

type pipelineColorBlendStateCreateInfo struct {
	SType           uint32
	PNext           uintptr
	Flags           uint32
	LogicOpEnable   uint32
	LogicOp         uint32
	AttachmentCount uint32
	PAttachments    uintptr
	BlendConstants  [4]float32
}

type pipelineDynamicStateCreateInfo struct {
	SType             uint32
	PNext             uintptr
	Flags             uint32
	DynamicStateCount uint32
	PDynamicStates    uintptr
}

type specializationMapEntry struct {
	ConstantID uint32
	Offset     uint32
	Size       uintptr
}

type specializationInfo struct {
	MapEntryCount uint32
	PMapEntries   uintptr
	DataSize      uintptr
	PData         uintptr
}

type pipelineShaderStageCreateInfo struct {
	SType               uint32
	PNext               uintptr
	Flags               uint32
	Stage               uint32
	Module              uintptr
	PName               uintptr
	PSpecializationInfo uintptr
}

type graphicsPipelineCreateInfo struct {
	SType               uint32
	PNext               uintptr
	Flags               uint32
	StageCount          uint32
	PStages             uintptr
	PVertexInputState   uintptr
	PInputAssemblyState uintptr
	PTessellationState  uintptr
	PViewportState      uintptr
	PRasterizationState uintptr
	PMultisampleState   uintptr
	PDepthStencilState  uintptr
	PColorBlendState    uintptr
	PDynamicState       uintptr
	Layout              uintptr
	RenderPass          uintptr
	Subpass             uint32
	BasePipelineHandle  uintptr
	BasePipelineIndex   int32
}

type attachmentDescription struct {
	Flags          uint32
	Format         uint32
	Samples        uint32
	LoadOp         uint32
	StoreOp        uint32
	StencilLoadOp  uint32
	StencilStoreOp uint32
	InitialLayout  uint32
	FinalLayout    uint32
}

type attachmentReference struct {
	Attachment uint32
	Layout     uint32
}

type subpassDescription struct {
	Flags                   uint32
	PipelineBindPoint       uint32
	InputAttachmentCount    uint32
	PInputAttachments       uintptr
	ColorAttachmentCount    uint32
	PColorAttachments       uintptr
	PResolveAttachments     uintptr
	PDepthStencilAttachment uintptr
	PreserveAttachmentCount uint32
	PPreserveAttachments    uintptr
}

type subpassDependency struct {
	SrcSubpass      uint32
	DstSubpass      uint32
	SrcStageMask    uint32
	DstStageMask    uint32
	SrcAccessMask   uint32
	DstAccessMask   uint32
	DependencyFlags uint32
}

type renderPassCreateInfo struct {
	SType           uint32
	PNext           uintptr
	Flags           uint32
	AttachmentCount uint32
	PAttachments    uintptr
	SubpassCount    uint32
	PSubpasses      uintptr
	DependencyCount uint32
	PDependencies   uintptr
}

type framebufferCreateInfo struct {
	SType           uint32
	PNext           uintptr
	Flags           uint32
	RenderPass      uintptr
	AttachmentCount uint32
	PAttachments    uintptr
	Width           uint32
	Height          uint32
	Layers          uint32
}

type commandPoolCreateInfo struct {
	SType            uint32
	PNext            uintptr
	Flags            uint32
	QueueFamilyIndex uint32
}

type commandBufferAllocateInfo struct {
	SType              uint32
	PNext              uintptr
	CommandPool        uintptr
	Level              uint32
	CommandBufferCount uint32
}

type commandBufferInheritanceInfo struct {
	SType                uint32
	PNext                uintptr
	RenderPass           uintptr
	Subpass              uint32
	Framebuffer          uintptr
	OcclusionQueryEnable uint32
	QueryFlags           uint32
	PipelineStatistics   uint32
}

type commandBufferBeginInfo struct {
	SType            uint32
	PNext            uintptr
	Flags            uint32
	PInheritanceInfo uintptr
}

type clearDepthStencilValue struct {
	Depth   float32
	Stencil uint32
}

type clearValue struct {
	words [4]uint32
}

type renderPassBeginInfo struct {
	SType           uint32
	PNext           uintptr
	RenderPass      uintptr
	Framebuffer     uintptr
	RenderArea      rect2D
	ClearValueCount uint32
	PClearValues    uintptr
}

type fenceCreateInfo struct {
	SType uint32
	PNext uintptr
	Flags uint32
}

type semaphoreCreateInfo struct {
	SType uint32
	PNext uintptr
	Flags uint32
}

type submitInfo struct {
	SType                uint32
	PNext                uintptr
	WaitSemaphoreCount   uint32
	PWaitSemaphores      uintptr
	PWaitDstStageMask    uintptr
	CommandBufferCount   uint32
	PCommandBuffers      uintptr
	SignalSemaphoreCount uint32
	PSignalSemaphores    uintptr
}

type presentInfoKHR struct {
	SType              uint32
	PNext              uintptr
	WaitSemaphoreCount uint32
	PWaitSemaphores    uintptr
	SwapchainCount     uint32
	PSwapchains        uintptr
	PImageIndices      uintptr
	PResults           uintptr
}

type surfaceFormatKHR struct {
	Format     uint32
	ColorSpace uint32
}

type surfaceCapabilitiesKHR struct {
	MinImageCount           uint32
	MaxImageCount           uint32
	CurrentExtent           extent2D
	MinImageExtent          extent2D
	MaxImageExtent          extent2D
	MaxImageArrayLayers     uint32
	SupportedTransforms     uint32
	CurrentTransform        uint32
	SupportedCompositeAlpha uint32
	SupportedUsageFlags     uint32
}

type swapchainCreateInfoKHR struct {
	SType                 uint32
	PNext                 uintptr
	Flags                 uint32
	Surface               uintptr
	MinImageCount         uint32
	ImageFormat           uint32
	ImageColorSpace       uint32
	ImageExtent           extent2D
	ImageArrayLayers      uint32
	ImageUsage            uint32
	ImageSharingMode      uint32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   uintptr
	PreTransform          uint32
	CompositeAlpha        uint32
	PresentMode           uint32
	Clipped               uint32
	OldSwapchain          uintptr
}

type clearColorValue struct {
	words [4]uint32
}

type extensionProperties struct {
	ExtensionName [256]byte
	SpecVersion   uint32
}

type layerProperties struct {
	LayerName             [256]byte
	SpecVersion           uint32
	ImplementationVersion uint32
	Description           [256]byte
}

type mappedMemoryRange struct {
	SType  uint32
	PNext  uintptr
	Memory uintptr
	Offset uint64
	Size   uint64
}

type shaderModuleCreateInfo struct {
	SType    uint32
	PNext    uintptr
	Flags    uint32
	CodeSize uintptr
	PCode    uintptr
}

type descriptorSetAllocateInfo struct {
	SType              uint32
	PNext              uintptr
	DescriptorPool     uintptr
	DescriptorSetCount uint32
	PSetLayouts        uintptr
}

// vkResult mirrors C's signed VkResult: driver-visible failures are negative.
type vkResult = int32

// vkBool mirrors VkBool32, which is a 4-byte value rather than a Go bool.
type vkBool = uint32

// Driver constants. Values come from vulkan_core.h; the generator fails on any
// name it cannot find there, so these can never drift from the ABI.
const (
	success                                           vkResult = 0
	notReady                                          vkResult = 1
	timeout                                           vkResult = 2
	eventSet                                          vkResult = 3
	eventReset                                        vkResult = 4
	incomplete                                        vkResult = 5
	errorOutOfHostMemory                              vkResult = -1
	errorOutOfDeviceMemory                            vkResult = -2
	errorInitializationFailed                         vkResult = -3
	errorDeviceLost                                   vkResult = -4
	errorLayerNotPresent                              vkResult = -6
	errorExtensionNotPresent                          vkResult = -7
	errorFeatureNotPresent                            vkResult = -8
	errorIncompatibleDriver                           vkResult = -9
	errorTooManyObjects                               vkResult = -10
	errorFormatNotSupported                           vkResult = -11
	errorOutOfDateKhr                                 vkResult = -1000001004
	errorSurfaceLostKhr                               vkResult = -1000000000
	errorNativeWindowInUseKhr                         vkResult = -1000000001
	suboptimalKhr                                     vkResult = 1000001003
	errorUnknown                                      vkResult = -13
	structureTypeApplicationInfo                      uint32   = 0
	structureTypeInstanceCreateInfo                   uint32   = 1
	structureTypeDeviceCreateInfo                     uint32   = 3
	structureTypeDeviceQueueCreateInfo                uint32   = 2
	structureTypeMemoryAllocateInfo                   uint32   = 5
	structureTypeBufferCreateInfo                     uint32   = 12
	structureTypeImageCreateInfo                      uint32   = 14
	structureTypeImageViewCreateInfo                  uint32   = 15
	structureTypeSamplerCreateInfo                    uint32   = 31
	structureTypeDescriptorSetLayoutCreateInfo        uint32   = 32
	structureTypeDescriptorPoolCreateInfo             uint32   = 33
	structureTypeWriteDescriptorSet                   uint32   = 35
	structureTypePipelineLayoutCreateInfo             uint32   = 30
	structureTypeGraphicsPipelineCreateInfo           uint32   = 28
	structureTypePipelineShaderStageCreateInfo        uint32   = 18
	structureTypePipelineVertexInputStateCreateInfo   uint32   = 19
	structureTypePipelineInputAssemblyStateCreateInfo uint32   = 20
	structureTypePipelineTessellationStateCreateInfo  uint32   = 21
	structureTypePipelineViewportStateCreateInfo      uint32   = 22
	structureTypePipelineRasterizationStateCreateInfo uint32   = 23
	structureTypePipelineMultisampleStateCreateInfo   uint32   = 24
	structureTypePipelineDepthStencilStateCreateInfo  uint32   = 25
	structureTypePipelineColorBlendStateCreateInfo    uint32   = 26
	structureTypePipelineDynamicStateCreateInfo       uint32   = 27
	structureTypeRenderPassCreateInfo                 uint32   = 38
	structureTypeFramebufferCreateInfo                uint32   = 37
	structureTypeCommandPoolCreateInfo                uint32   = 39
	structureTypeCommandBufferAllocateInfo            uint32   = 40
	structureTypeCommandBufferBeginInfo               uint32   = 42
	structureTypeRenderPassBeginInfo                  uint32   = 43
	structureTypeFenceCreateInfo                      uint32   = 8
	structureTypeSemaphoreCreateInfo                  uint32   = 9
	structureTypeSubmitInfo                           uint32   = 4
	structureTypePresentInfoKhr                       uint32   = 1000001001
	structureTypeSwapchainCreateInfoKhr               uint32   = 1000001000
	structureTypeMemoryBarrier                        uint32   = 46
	structureTypeMappedMemoryRange                    uint32   = 6
	structureTypeShaderModuleCreateInfo               uint32   = 16
	structureTypeDescriptorSetAllocateInfo            uint32   = 34
	structureTypeBufferMemoryBarrier                  uint32   = 44
	structureTypeImageMemoryBarrier                   uint32   = 45
	structureTypePhysicalDeviceFeatures2              uint32   = 1000059000
	structureTypePhysicalDeviceProperties2            uint32   = 1000059001
	structureTypeExternalMemoryImageCreateInfo        uint32   = 1000072001
	structureTypeImportMemoryHostPointerInfoExt       uint32   = 1000178000
	structureTypeMetalSurfaceCreateInfoExt            uint32   = 1000217000
	structureTypeWaylandSurfaceCreateInfoKhr          uint32   = 1000006000
	structureTypeXlibSurfaceCreateInfoKhr             uint32   = 1000004000
	formatUndefined                                   uint32   = 0
	formatR8Unorm                                     uint32   = 9
	formatR8G8B8A8Unorm                               uint32   = 37
	attachmentLoadOpDontCare                          uint32   = 2
	formatR8G8B8A8Srgb                                uint32   = 43
	formatB8G8R8A8Unorm                               uint32   = 44
	formatB8G8R8A8Srgb                                uint32   = 50
	formatR16G16B16A16Sfloat                          uint32   = 97
	imageLayoutUndefined                              uint32   = 0
	imageLayoutGeneral                                uint32   = 1
	imageLayoutColorAttachmentOptimal                 uint32   = 2
	imageLayoutTransferSrcOptimal                     uint32   = 6
	imageLayoutTransferDstOptimal                     uint32   = 7
	imageLayoutShaderReadOnlyOptimal                  uint32   = 5
	imageLayoutPresentSrcKhr                          uint32   = 1000001002
	imageType1D                                       uint32   = 0
	imageType2D                                       uint32   = 1
	imageTilingOptimal                                uint32   = 0
	imageTilingLinear                                 uint32   = 1
	imageViewType2D                                   uint32   = 1
	sharingModeExclusive                              uint32   = 0
	sharingModeConcurrent                             uint32   = 1
	sampleCount1Bit                                   uint32   = 1
	filterNearest                                     uint32   = 0
	filterLinear                                      uint32   = 1
	samplerMipmapModeNearest                          uint32   = 0
	samplerAddressModeClampToEdge                     uint32   = 2
	borderColorFloatTransparentBlack                  uint32   = 0
	descriptorTypeUniformBuffer                       uint32   = 6
	descriptorTypeStorageBuffer                       uint32   = 7
	descriptorTypeCombinedImageSampler                uint32   = 1
	primitiveTopologyTriangleStrip                    uint32   = 4
	primitiveTopologyTriangleList                     uint32   = 3
	pipelineBindPointGraphics                         uint32   = 0
	dynamicStateViewport                              uint32   = 0
	dynamicStateScissor                               uint32   = 1
	attachmentLoadOpClear                             uint32   = 1
	attachmentLoadOpLoad                              uint32   = 0
	attachmentStoreOpStore                            uint32   = 0
	commandBufferLevelPrimary                         uint32   = 0
	compareOpAlways                                   uint32   = 7
	blendFactorOne                                    uint32   = 1
	blendFactorZero                                   uint32   = 0
	blendFactorOneMinusSrcAlpha                       uint32   = 7
	blendOpAdd                                        uint32   = 0
	logicOpClear                                      uint32   = 0
	frontFaceClockwise                                uint32   = 1
	frontFaceCounterClockwise                         uint32   = 0
	polygonModeFill                                   uint32   = 0
	physicalDeviceTypeDiscreteGpu                     uint32   = 2
	physicalDeviceTypeIntegratedGpu                   uint32   = 1
	physicalDeviceTypeVirtualGpu                      uint32   = 3
	physicalDeviceTypeCpu                             uint32   = 4
	memoryPropertyDeviceLocalBit                      uint32   = 1
	memoryPropertyHostVisibleBit                      uint32   = 2
	memoryPropertyHostCoherentBit                     uint32   = 4
	memoryPropertyHostCachedBit                       uint32   = 8
	memoryHeapDeviceLocalBit                          uint32   = 1
	queueGraphicsBit                                  uint32   = 1
	queueTransferBit                                  uint32   = 4
	queueComputeBit                                   uint32   = 2
	bufferUsageTransferSrcBit                         uint32   = 1
	bufferUsageTransferDstBit                         uint32   = 2
	bufferUsageUniformBufferBit                       uint32   = 16
	bufferUsageStorageBufferBit                       uint32   = 32
	bufferUsageVertexBufferBit                        uint32   = 128
	imageUsageTransferSrcBit                          uint32   = 1
	imageUsageTransferDstBit                          uint32   = 2
	imageUsageSampledBit                              uint32   = 4
	imageUsageColorAttachmentBit                      uint32   = 16
	imageAspectColorBit                               uint32   = 1
	accessTransferReadBit                             uint32   = 2048
	accessTransferWriteBit                            uint32   = 4096
	accessColorAttachmentWriteBit                     uint32   = 256
	accessColorAttachmentReadBit                      uint32   = 128
	accessShaderReadBit                               uint32   = 32
	accessHostWriteBit                                uint32   = 16384
	accessMemoryWriteBit                              uint32   = 65536
	accessMemoryReadBit                               uint32   = 32768
	shaderStageVertexBit                              uint32   = 1
	shaderStageFragmentBit                            uint32   = 16
	pipelineStageTopOfPipeBit                         uint32   = 1
	pipelineStageVertexShaderBit                      uint32   = 8
	pipelineStageFragmentShaderBit                    uint32   = 128
	pipelineStageColorAttachmentOutputBit             uint32   = 1024
	pipelineStageTransferBit                          uint32   = 4096
	pipelineStageBottomOfPipeBit                      uint32   = 8192
	pipelineStageHostBit                              uint32   = 16384
	pipelineStageAllCommandsBit                       uint32   = 65536
	commandPoolCreateResetCommandBufferBit            uint32   = 2
	commandBufferUsageOneTimeSubmitBit                uint32   = 1
	fenceCreateSignaledBit                            uint32   = 1
	colorComponentRBit                                uint32   = 1
	colorComponentGBit                                uint32   = 2
	colorComponentBBit                                uint32   = 4
	colorComponentABit                                uint32   = 8
	cullModeNone                                      uint32   = 0
	formatFeatureSampledImageBit                      uint32   = 1
	formatFeatureColorAttachmentBit                   uint32   = 128
	formatFeatureBlitSrcBit                           uint32   = 1024
	formatFeatureBlitDstBit                           uint32   = 2048
	formatFeatureTransferSrcBit                       uint32   = 16384
	formatFeatureTransferDstBit                       uint32   = 32768
	descriptorPoolCreateFreeDescriptorSetBit          uint32   = 1
	externalMemoryHandleTypeOpaqueWin32Bit            uint32   = 2
	externalMemoryHandleTypeOpaqueFdBit               uint32   = 1
	dependencyByRegionBit                             uint32   = 1
	componentSwizzleIdentity                          uint32   = 0
	imageLayoutPreinitialized                         uint32   = 8
	instanceCreateEnumeratePortabilityBitKhr          uint32   = 1
	presentModeFifoKhr                                uint32   = 2
	presentModeMailboxKhr                             uint32   = 1
	presentModeImmediateKhr                           uint32   = 0
	surfaceTransformIdentityBitKhr                    uint32   = 1
	compositeAlphaOpaqueBitKhr                        uint32   = 1
	compositeAlphaPreMultipliedBitKhr                 uint32   = 2
	compositeAlphaPostMultipliedBitKhr                uint32   = 4
	compositeAlphaInheritBitKhr                       uint32   = 8
	swapchainCreateProtectedBitKhr                    uint32   = 2
	colorSpaceSrgbNonlinearKhr                        uint32   = 0
	maxMemoryTypes                                    uint32   = 32
	maxMemoryHeaps                                    uint32   = 16
	maxPhysicalDeviceNameSize                         uint32   = 256
	uuidSize                                          uint32   = 16
	wholeSize                                         uint64   = 0xffffffffffffffff
	attachmentUnused                                  uint32   = 4294967295
	queueFamilyIgnored                                uint32   = 4294967295
	subpassExternal                                   uint32   = 4294967295
	apiVersion10                                      uint32   = 4194304
	apiVersion11                                      uint32   = 4198400
	apiVersion13                                      uint32   = 4206592
	vkTrue                                            vkBool   = 1
	vkFalse                                           vkBool   = 0
)
