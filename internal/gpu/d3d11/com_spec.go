//go:build ignore

package d3d11

import "unsafe"

//gencom:slots 5
type id3dBlob interface {
	iUnknown
	//gencom:wrap bufferPointer
	GetBufferPointer() uintptr
	//gencom:wrap bufferSize
	GetBufferSize() uintptr
}

//gencom:vtable-only
//gencom:slots 7
type idxgiObject interface {
	iUnknown
	SetPrivateData()
	SetPrivateDataInterface()
	GetPrivateData()
	GetParent()
}

//gencom:vtable-only
//gencom:slots 8
type idxgiDeviceSubObject interface {
	idxgiObject
	GetDevice()
}

//gencom:iid 54ec77fa-1377-44e6-8c32-88fd5f44c84c
//gencom:iid-name iidIDXGIDevice
//gencom:slots 12
type idxgiDevice interface {
	idxgiObject
	GetAdapter()
	CreateSurface()
	QueryResourceResidency()
	SetGPUThreadPriority()
	GetGPUThreadPriority()
}

//gencom:iid 2411e7e1-12ac-4ccf-bd14-9798e8534dc0
//gencom:iid-name iidIDXGIAdapter
//gencom:slots 10
type idxgiAdapter interface {
	idxgiObject
	EnumOutputs()
	GetDesc()
	CheckInterfaceSupport()
}

//gencom:vtable-only
//gencom:slots 12
type idxgiFactory interface {
	idxgiObject
	EnumAdapters()
	MakeWindowAssociation()
	GetWindowAssociation()
	CreateSwapChain()
	CreateSoftwareAdapter()
}

//gencom:vtable-only
//gencom:slots 14
type idxgiFactory1 interface {
	idxgiFactory
	EnumAdapters1()
	IsCurrent()
}

//gencom:iid 50c83a1c-e072-4c48-87b0-3630fa36a6d0
//gencom:iid-name iidIDXGIFactory2
//gencom:slots 25
type idxgiFactory2 interface {
	idxgiFactory1
	IsWindowedStereoEnabled()
	CreateSwapChainForHwnd()
	CreateSwapChainForCoreWindow()
	GetSharedResourceAdapterLuid()
	RegisterStereoStatusWindow()
	RegisterStereoStatusEvent()
	UnregisterStereoStatus()
	RegisterOcclusionStatusWindow()
	RegisterOcclusionStatusEvent()
	UnregisterOcclusionStatus()
	CreateSwapChainForComposition()
}

//gencom:vtable-only
//gencom:slots 18
type idxgiSwapChain interface {
	idxgiDeviceSubObject
	Present()
	GetBuffer()
	SetFullscreenState()
	GetFullscreenState()
	GetDesc()
	ResizeBuffers()
	ResizeTarget()
	GetContainingOutput()
	GetFrameStatistics()
	GetLastPresentCount()
}

//gencom:slots 29
type idxgiSwapChain1 interface {
	idxgiSwapChain
	GetDesc1()
	GetFullscreenDesc()
	GetHwnd()
	GetCoreWindow()
	Present1()
	IsTemporaryMonoSupported()
	GetRestrictToOutput()
	SetBackgroundColor()
	GetBackgroundColor()
	SetRotation()
	GetRotation()
}

//gencom:iid a8be2ac4-199f-4946-b331-79599fb98de7
//gencom:iid-name iidIDXGISwapChain2
//gencom:slots 36
type idxgiSwapChain2 interface {
	idxgiSwapChain1
	SetSourceSize()
	GetSourceSize()
	SetMaximumFrameLatency()
	GetMaximumFrameLatency()
	GetFrameLatencyWaitableObject()
	SetMatrixTransform()
	GetMatrixTransform()
}

//gencom:slots 43
type id3d11Device interface {
	iUnknown
	CreateBuffer()
	CreateTexture1D()
	CreateTexture2D()
	CreateTexture3D()
	CreateShaderResourceView()
	CreateUnorderedAccessView()
	CreateRenderTargetView()
	CreateDepthStencilView()
	CreateInputLayout()
	CreateVertexShader()
	CreateGeometryShader()
	CreateGeometryShaderWithStreamOutput()
	CreatePixelShader()
	CreateHullShader()
	CreateDomainShader()
	CreateComputeShader()
	CreateClassLinkage()
	CreateBlendState()
	CreateDepthStencilState()
	CreateRasterizerState()
	CreateSamplerState()
	CreateQuery()
	CreatePredicate()
	CreateCounter()
	CreateDeferredContext()
	OpenSharedResource()
	CheckFormatSupport()
	CheckMultisampleQualityLevels()
	CheckCounterInfo()
	CheckCounter()
	CheckFeatureSupport()
	GetPrivateData()
	SetPrivateData()
	SetPrivateDataInterface()
	GetFeatureLevel()
	GetCreationFlags()
	//gencom:wrap getDeviceRemovedReason
	GetDeviceRemovedReason() hresult
	GetImmediateContext()
	SetExceptionMode()
	GetExceptionMode()
}

//gencom:vtable-only
//gencom:slots 7
type id3d11DeviceChild interface {
	iUnknown
	GetDevice()
	GetPrivateData()
	SetPrivateData()
	SetPrivateDataInterface()
}

//gencom:vtable-only
//gencom:slots 10
type id3d11Resource interface {
	id3d11DeviceChild
	GetType()
	SetEvictionPriority()
	GetEvictionPriority()
}

//gencom:slots 11
type id3d11Buffer interface {
	id3d11Resource
	GetDesc()
}

//gencom:iid 6f15aaf2-d208-4e89-9ab4-489535d34f9c
//gencom:iid-name iidID3D11Texture2D
//gencom:slots 11
type id3d11Texture2D interface {
	id3d11Resource
	GetDesc()
}

//gencom:vtable-only
//gencom:slots 8
type id3d11View interface {
	id3d11DeviceChild
	GetResource()
}

//gencom:slots 9
type id3d11ShaderResourceView interface {
	id3d11View
	GetDesc()
}

//gencom:slots 9
type id3d11RenderTargetView interface {
	id3d11View
	GetDesc()
}

//gencom:slots 7
type id3d11VertexShader interface {
	id3d11DeviceChild
}

//gencom:slots 7
type id3d11PixelShader interface {
	id3d11DeviceChild
}

//gencom:slots 8
type id3d11BlendState interface {
	id3d11DeviceChild
	GetDesc()
}

//gencom:slots 8
type id3d11RasterizerState interface {
	id3d11DeviceChild
	GetDesc()
}

//gencom:slots 8
type id3d11SamplerState interface {
	id3d11DeviceChild
	GetDesc()
}

//gencom:slots 115
type id3d11DeviceContext interface {
	id3d11DeviceChild
	//gencom:wrap vsSetConstantBuffers
	VSSetConstantBuffers(startSlot uint32, numBuffers uint32, buffers **id3d11Buffer)
	//gencom:wrap psSetShaderResources
	PSSetShaderResources(startSlot uint32, numViews uint32, views **id3d11ShaderResourceView)
	PSSetShader()
	//gencom:wrap psSetSamplers
	PSSetSamplers(startSlot uint32, numSamplers uint32, samplers **id3d11SamplerState)
	VSSetShader()
	DrawIndexed()
	Draw()
	//gencom:wrap mapResource ID3D11DeviceContext::Map
	Map(resource unsafe.Pointer, subresource uint32, mapType uint32, mapFlags uint32, out *d3d11MappedSubresource) error
	//gencom:wrap unmapResource
	Unmap(resource unsafe.Pointer, subresource uint32)
	//gencom:wrap psSetConstantBuffers
	PSSetConstantBuffers(startSlot uint32, numBuffers uint32, buffers **id3d11Buffer)
	//gencom:wrap iaSetInputLayout
	IASetInputLayout(layout uintptr)
	IASetVertexBuffers()
	IASetIndexBuffer()
	DrawIndexedInstanced()
	//gencom:wrap drawInstanced
	DrawInstanced(vertexCountPerInstance uint32, instanceCount uint32, startVertex uint32, startInstance uint32)
	GSSetConstantBuffers()
	GSSetShader()
	//gencom:wrap iaSetPrimitiveTopology
	IASetPrimitiveTopology(topology uint32)
	//gencom:wrap vsSetShaderResources
	VSSetShaderResources(startSlot uint32, numViews uint32, views **id3d11ShaderResourceView)
	VSSetSamplers()
	Begin()
	End()
	GetData()
	SetPredication()
	GSSetShaderResources()
	GSSetSamplers()
	OMSetRenderTargets()
	OMSetRenderTargetsAndUnorderedAccessViews()
	//gencom:wrap omSetBlendState
	OMSetBlendState(state *id3d11BlendState, blendFactor *[4]float32, sampleMask uint32)
	OMSetDepthStencilState()
	SOSetTargets()
	DrawAuto()
	DrawIndexedInstancedIndirect()
	DrawInstancedIndirect()
	Dispatch()
	DispatchIndirect()
	//gencom:wrap rsSetState
	RSSetState(state *id3d11RasterizerState)
	//gencom:wrap rsSetViewports
	RSSetViewports(numViewports uint32, viewports *d3d11Viewport)
	//gencom:wrap rsSetScissorRects
	RSSetScissorRects(numRects uint32, rects *d3d11Rect)
	CopySubresourceRegion()
	//gencom:wrap copyResource
	CopyResource(dst unsafe.Pointer, src unsafe.Pointer)
	//gencom:wrap updateSubresource
	UpdateSubresource(dst unsafe.Pointer, subresource uint32, box *d3d11Box, srcData unsafe.Pointer, rowPitch uint32, depthPitch uint32)
	CopyStructureCount()
	//gencom:wrap clearRenderTargetView
	ClearRenderTargetView(rtv *id3d11RenderTargetView, rgba *[4]float32)
	ClearUnorderedAccessViewUint()
	ClearUnorderedAccessViewFloat()
	ClearDepthStencilView()
	GenerateMips()
	SetResourceMinLOD()
	GetResourceMinLOD()
	ResolveSubresource()
	ExecuteCommandList()
	HSSetShaderResources()
	HSSetShader()
	HSSetSamplers()
	HSSetConstantBuffers()
	DSSetShaderResources()
	DSSetShader()
	DSSetSamplers()
	DSSetConstantBuffers()
	CSSetShaderResources()
	CSSetUnorderedAccessViews()
	CSSetShader()
	CSSetSamplers()
	CSSetConstantBuffers()
	VSGetConstantBuffers()
	PSGetShaderResources()
	PSGetShader()
	PSGetSamplers()
	VSGetShader()
	PSGetConstantBuffers()
	IAGetInputLayout()
	IAGetVertexBuffers()
	IAGetIndexBuffer()
	GSGetConstantBuffers()
	GSGetShader()
	IAGetPrimitiveTopology()
	VSGetShaderResources()
	VSGetSamplers()
	GetPredication()
	GSGetShaderResources()
	GSGetSamplers()
	OMGetRenderTargets()
	OMGetRenderTargetsAndUnorderedAccessViews()
	OMGetBlendState()
	OMGetDepthStencilState()
	SOGetTargets()
	RSGetState()
	RSGetViewports()
	RSGetScissorRects()
	HSGetShaderResources()
	HSGetShader()
	HSGetSamplers()
	HSGetConstantBuffers()
	DSGetShaderResources()
	DSGetShader()
	DSGetSamplers()
	DSGetConstantBuffers()
	CSGetShaderResources()
	CSGetUnorderedAccessViews()
	CSGetShader()
	CSGetSamplers()
	CSGetConstantBuffers()
	//gencom:wrap clearState
	ClearState()
	//gencom:wrap flush
	Flush()
	GetType()
	GetContextFlags()
	FinishCommandList()
}

//gencom:iid 4d93059d-097b-4651-9a60-f0f25116e2f3
//gencom:iid-name iidIDCompositionVisual
//gencom:slots 20
type idCompositionVisual interface {
	iUnknown
	SetOffsetXAnim()
	SetOffsetX()
	SetOffsetYAnim()
	SetOffsetY()
	SetTransformObject()
	SetTransformMatrix()
	SetTransformParent()
	SetEffect()
	SetBitmapInterpolationMode()
	SetBorderMode()
	SetClipObject()
	SetClipRect()
	//gencom:wrap setContent IDCompositionVisual::SetContent
	SetContent(content unsafe.Pointer) hresult
	AddVisual()
	RemoveVisual()
	RemoveAllVisuals()
	SetCompositeMode()
}

//gencom:iid eacdd04c-117e-4e17-88f4-d1b12b0e3d89
//gencom:iid-name iidIDCompositionTarget
//gencom:slots 4
type idCompositionTarget interface {
	iUnknown
	//gencom:wrap setRoot IDCompositionTarget::SetRoot
	SetRoot(visual *idCompositionVisual) hresult
}

//gencom:iid c37ea93a-e7aa-450d-b16f-9746cb0407f3
//gencom:iid-name iidIDCompositionDevice
//gencom:slots 27
type idCompositionDevice interface {
	iUnknown
	//gencom:wrap commit IDCompositionDevice::Commit
	Commit() hresult
	WaitForCommitCompletion()
	GetFrameStatistics()
	CreateTargetForHwnd()
	CreateVisual()
	CreateSurface()
	CreateVirtualSurface()
	CreateSurfaceFromHandle()
	CreateSurfaceFromHwnd()
	CreateTranslateTransform()
	CreateScaleTransform()
	CreateRotateTransform()
	CreateSkewTransform()
	CreateMatrixTransform()
	CreateTransformGroup()
	CreateTranslateTransform3D()
	CreateScaleTransform3D()
	CreateRotateTransform3D()
	CreateMatrixTransform3D()
	CreateTransform3DGroup()
	CreateEffectGroup()
	CreateRectangleClip()
	CreateAnimation()
	CheckDeviceState()
}
