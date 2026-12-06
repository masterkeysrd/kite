//go:build windows

package d3d11

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modD3D11        = windows.NewLazySystemDLL("d3d11.dll")
	procCreateDevice = modD3D11.NewProc("D3D11CreateDevice")

	modD3DCompiler = windows.NewLazySystemDLL("d3dcompiler_47.dll")
	procD3DCompile = modD3DCompiler.NewProc("D3DCompile")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidIDXGIDevice     = guid{0x54ec77fa, 0x1377, 0x44e6, [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}
	iidIDXGIAdapter    = guid{0x2411e7e1, 0x12ac, 0x4ccf, [8]byte{0xbd, 0x14, 0x97, 0x98, 0xe8, 0x53, 0x4d, 0xc0}}
	iidIDXGIFactory2   = guid{0x50c83a1c, 0xe072, 0x4c48, [8]byte{0x87, 0xb0, 0x36, 0x30, 0xfa, 0x36, 0xa6, 0xd0}}
	iidID3D11Texture2D = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
)

type hresult uint32

func (hr hresult) failed() bool {
	return int32(hr) < 0
}

func hrError(op string, hr hresult) error {
	if !hr.failed() {
		return nil
	}
	return fmt.Errorf("d3d11: %s failed: HRESULT 0x%08x", op, uint32(hr))
}

const (
	d3dDriverTypeHardware = 1
	d3dDriverTypeWarp     = 5

	d3d11SDKVersion = 7

	d3dFeatureLevel11_0 = 0xb000
	d3dFeatureLevel11_1 = 0xb100

	d3dPrimitiveTopologyTriangleStrip = 5

	d3dCompileEnableStrictness  = 1 << 11
	d3dCompileOptimizationLevel3 = 1 << 15

	dxgiFormatUnknown       = 0
	dxgiFormatR8G8B8A8Unorm = 28
	dxgiFormatR8Unorm       = 61
	dxgiFormatB8G8R8A8Unorm = 87

	dxgiUsageRenderTargetOutput = 0x20

	dxgiScalingStretch = 0
	dxgiScalingNone    = 1

	dxgiSwapEffectFlipSequential = 3
	dxgiSwapEffectFlipDiscard    = 4

	dxgiAlphaModeIgnore = 3

	dxgiMWANoAltEnter = 1 << 1

	dxgiStatusOccluded      hresult = 0x087A0001
	dxgiErrorDeviceRemoved  hresult = 0x887A0005
	dxgiErrorDeviceReset    hresult = 0x887A0007

	d3d11UsageDefault   = 0
	d3d11UsageImmutable = 1
	d3d11UsageDynamic   = 2
	d3d11UsageStaging   = 3

	d3d11BindConstantBuffer = 0x4
	d3d11BindShaderResource = 0x8
	d3d11BindRenderTarget   = 0x20

	d3d11CPUAccessWrite = 0x10000
	d3d11CPUAccessRead  = 0x20000

	d3d11ResourceMiscBufferStructured = 0x40

	d3d11MapRead         = 1
	d3d11MapWriteDiscard = 4

	d3d11SRVDimensionBuffer    = 1
	d3d11SRVDimensionTexture2D = 4

	d3d11BlendOne         = 2
	d3d11BlendInvSrcAlpha = 6
	d3d11BlendOpAdd       = 1

	d3d11ColorWriteEnableAll = 0x0f

	d3d11FillSolid = 3
	d3d11CullNone  = 1

	d3d11FilterMinMagMipLinear = 0x15
	d3d11TextureAddressClamp   = 3
	d3d11ComparisonNever       = 1

	d3d11Float32Max = 3.402823466e+38
)

// ABI structs matching the 64-bit Windows SDK headers (dxgi.h, dxgi1_2.h, d3d11.h).

type dxgiSampleDesc struct {
	Count   uint32
	Quality uint32
}

type dxgiSwapChainDesc1 struct {
	Width       uint32
	Height      uint32
	Format      uint32
	Stereo      int32
	SampleDesc  dxgiSampleDesc
	BufferUsage uint32
	BufferCount uint32
	Scaling     uint32
	SwapEffect  uint32
	AlphaMode   uint32
	Flags       uint32
}

type d3d11BufferDesc struct {
	ByteWidth           uint32
	Usage               uint32
	BindFlags           uint32
	CPUAccessFlags      uint32
	MiscFlags           uint32
	StructureByteStride uint32
}

type d3d11Texture2DDesc struct {
	Width          uint32
	Height         uint32
	MipLevels      uint32
	ArraySize      uint32
	Format         uint32
	SampleDesc     dxgiSampleDesc
	Usage          uint32
	BindFlags      uint32
	CPUAccessFlags uint32
	MiscFlags      uint32
}

type d3d11SubresourceData struct {
	PSysMem          unsafe.Pointer
	SysMemPitch      uint32
	SysMemSlicePitch uint32
}

type d3d11MappedSubresource struct {
	PData      unsafe.Pointer
	RowPitch   uint32
	DepthPitch uint32
}

type d3d11ShaderResourceViewDesc struct {
	Format        uint32
	ViewDimension uint32
	U0            uint32
	U1            uint32
	U2            uint32
	U3            uint32
}

type d3d11RenderTargetBlendDesc struct {
	BlendEnable           int32
	SrcBlend              uint32
	DestBlend             uint32
	BlendOp               uint32
	SrcBlendAlpha         uint32
	DestBlendAlpha        uint32
	BlendOpAlpha          uint32
	RenderTargetWriteMask uint8
	_                     [3]byte
}

type d3d11BlendDesc struct {
	AlphaToCoverageEnable  int32
	IndependentBlendEnable int32
	RenderTarget           [8]d3d11RenderTargetBlendDesc
}

type d3d11RasterizerDesc struct {
	FillMode              uint32
	CullMode              uint32
	FrontCounterClockwise int32
	DepthBias             int32
	DepthBiasClamp        float32
	SlopeScaledDepthBias  float32
	DepthClipEnable       int32
	ScissorEnable         int32
	MultisampleEnable     int32
	AntialiasedLineEnable int32
}

type d3d11SamplerDesc struct {
	Filter         uint32
	AddressU       uint32
	AddressV       uint32
	AddressW       uint32
	MipLODBias     float32
	MaxAnisotropy  uint32
	ComparisonFunc uint32
	BorderColor    [4]float32
	MinLOD         float32
	MaxLOD         float32
}

type d3d11Viewport struct {
	TopLeftX float32
	TopLeftY float32
	Width    float32
	Height   float32
	MinDepth float32
	MaxDepth float32
}

type d3d11Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

type d3d11Box struct {
	Left   uint32
	Top    uint32
	Front  uint32
	Right  uint32
	Bottom uint32
	Back   uint32
}

// COM interfaces and exact vtable layouts.

type iUnknown struct {
	vtbl *iUnknownVTable
}

type iUnknownVTable struct {
	QueryInterface uintptr // 0
	AddRef         uintptr // 1
	Release        uintptr // 2
}

func releaseCOM[T any](p **T) {
	if p == nil || *p == nil {
		return
	}
	unk := (*iUnknown)(unsafe.Pointer(*p))
	*p = nil
	syscall.SyscallN(unk.vtbl.Release, uintptr(unsafe.Pointer(unk)))
}

type id3dBlob struct {
	vtbl *id3dBlobVTable
}

type id3dBlobVTable struct {
	iUnknownVTable
	GetBufferPointer uintptr // 3
	GetBufferSize    uintptr // 4
}

func (b *id3dBlob) bufferPointer() uintptr {
	r1, _, _ := syscall.SyscallN(b.vtbl.GetBufferPointer, uintptr(unsafe.Pointer(b)))
	return r1
}

func (b *id3dBlob) bufferSize() uintptr {
	r1, _, _ := syscall.SyscallN(b.vtbl.GetBufferSize, uintptr(unsafe.Pointer(b)))
	return r1
}

func (b *id3dBlob) bytes() []byte {
	if b == nil {
		return nil
	}
	size := b.bufferSize()
	if size == 0 {
		return nil
	}
	ptr := b.bufferPointer()
	if ptr == 0 {
		return nil
	}
	raw := *(*unsafe.Pointer)(unsafe.Pointer(&ptr))
	out := make([]byte, size)
	copy(out, unsafe.Slice((*byte)(raw), size))
	return out
}

type idxgiObjectVTable struct {
	iUnknownVTable
	SetPrivateData          uintptr // 3
	SetPrivateDataInterface uintptr // 4
	GetPrivateData          uintptr // 5
	GetParent               uintptr // 6
}

type idxgiDeviceSubObjectVTable struct {
	idxgiObjectVTable
	GetDevice uintptr // 7
}

type idxgiDevice struct {
	vtbl *idxgiDeviceVTable
}

type idxgiDeviceVTable struct {
	idxgiObjectVTable
	GetAdapter             uintptr // 7
	CreateSurface          uintptr // 8
	QueryResourceResidency uintptr // 9
	SetGPUThreadPriority   uintptr // 10
	GetGPUThreadPriority   uintptr // 11
}

func (d *idxgiDevice) getAdapter() (*idxgiAdapter, error) {
	var adapter *idxgiAdapter
	r1, _, _ := syscall.SyscallN(d.vtbl.GetAdapter,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&adapter)))
	if err := hrError("IDXGIDevice::GetAdapter", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return adapter, nil
}

type idxgiAdapter struct {
	vtbl *idxgiAdapterVTable
}

type idxgiAdapterVTable struct {
	idxgiObjectVTable
	EnumOutputs           uintptr // 7
	GetDesc               uintptr // 8
	CheckInterfaceSupport uintptr // 9
}

func (a *idxgiAdapter) getParentFactory2() (*idxgiFactory2, error) {
	var factory *idxgiFactory2
	r1, _, _ := syscall.SyscallN(a.vtbl.GetParent,
		uintptr(unsafe.Pointer(a)),
		uintptr(unsafe.Pointer(&iidIDXGIFactory2)),
		uintptr(unsafe.Pointer(&factory)))
	if err := hrError("IDXGIAdapter::GetParent(IDXGIFactory2)", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return factory, nil
}

type idxgiFactoryVTable struct {
	idxgiObjectVTable
	EnumAdapters          uintptr // 7
	MakeWindowAssociation uintptr // 8
	GetWindowAssociation  uintptr // 9
	CreateSwapChain       uintptr // 10
	CreateSoftwareAdapter uintptr // 11
}

type idxgiFactory1VTable struct {
	idxgiFactoryVTable
	EnumAdapters1 uintptr // 12
	IsCurrent     uintptr // 13
}

type idxgiFactory2 struct {
	vtbl *idxgiFactory2VTable
}

type idxgiFactory2VTable struct {
	idxgiFactory1VTable
	IsWindowedStereoEnabled       uintptr // 14
	CreateSwapChainForHwnd        uintptr // 15
	CreateSwapChainForCoreWindow  uintptr // 16
	GetSharedResourceAdapterLuid  uintptr // 17
	RegisterStereoStatusWindow    uintptr // 18
	RegisterStereoStatusEvent     uintptr // 19
	UnregisterStereoStatus        uintptr // 20
	RegisterOcclusionStatusWindow uintptr // 21
	RegisterOcclusionStatusEvent  uintptr // 22
	UnregisterOcclusionStatus     uintptr // 23
	CreateSwapChainForComposition uintptr // 24
}

func (f *idxgiFactory2) makeWindowAssociation(hwnd uintptr, flags uint32) error {
	r1, _, _ := syscall.SyscallN(f.vtbl.MakeWindowAssociation,
		uintptr(unsafe.Pointer(f)),
		hwnd,
		uintptr(flags))
	return hrError("IDXGIFactory::MakeWindowAssociation", hresult(uint32(r1)))
}

func (f *idxgiFactory2) createSwapChainForHwnd(dev *id3d11Device, hwnd uintptr, desc *dxgiSwapChainDesc1) (*idxgiSwapChain1, hresult) {
	var sc *idxgiSwapChain1
	r1, _, _ := syscall.SyscallN(f.vtbl.CreateSwapChainForHwnd,
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(dev)),
		hwnd,
		uintptr(unsafe.Pointer(desc)),
		0,
		0,
		uintptr(unsafe.Pointer(&sc)))
	hr := hresult(uint32(r1))
	if hr.failed() {
		return nil, hr
	}
	return sc, hr
}

type idxgiSwapChainVTable struct {
	idxgiDeviceSubObjectVTable
	Present             uintptr // 8
	GetBuffer           uintptr // 9
	SetFullscreenState  uintptr // 10
	GetFullscreenState  uintptr // 11
	GetDesc             uintptr // 12
	ResizeBuffers       uintptr // 13
	ResizeTarget        uintptr // 14
	GetContainingOutput uintptr // 15
	GetFrameStatistics  uintptr // 16
	GetLastPresentCount uintptr // 17
}

type idxgiSwapChain1 struct {
	vtbl *idxgiSwapChain1VTable
}

type idxgiSwapChain1VTable struct {
	idxgiSwapChainVTable
	GetDesc1                 uintptr // 18
	GetFullscreenDesc        uintptr // 19
	GetHwnd                  uintptr // 20
	GetCoreWindow            uintptr // 21
	Present1                 uintptr // 22
	IsTemporaryMonoSupported uintptr // 23
	GetRestrictToOutput      uintptr // 24
	SetBackgroundColor       uintptr // 25
	GetBackgroundColor       uintptr // 26
	SetRotation              uintptr // 27
	GetRotation              uintptr // 28
}

func (sc *idxgiSwapChain1) present(syncInterval, flags uint32) hresult {
	r1, _, _ := syscall.SyscallN(sc.vtbl.Present,
		uintptr(unsafe.Pointer(sc)),
		uintptr(syncInterval),
		uintptr(flags))
	return hresult(uint32(r1))
}

func (sc *idxgiSwapChain1) getBufferTexture2D(index uint32) (*id3d11Texture2D, error) {
	var tex *id3d11Texture2D
	r1, _, _ := syscall.SyscallN(sc.vtbl.GetBuffer,
		uintptr(unsafe.Pointer(sc)),
		uintptr(index),
		uintptr(unsafe.Pointer(&iidID3D11Texture2D)),
		uintptr(unsafe.Pointer(&tex)))
	if err := hrError("IDXGISwapChain::GetBuffer", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return tex, nil
}

func (sc *idxgiSwapChain1) resizeBuffers(bufferCount, width, height, format, flags uint32) error {
	r1, _, _ := syscall.SyscallN(sc.vtbl.ResizeBuffers,
		uintptr(unsafe.Pointer(sc)),
		uintptr(bufferCount),
		uintptr(width),
		uintptr(height),
		uintptr(format),
		uintptr(flags))
	return hrError("IDXGISwapChain::ResizeBuffers", hresult(uint32(r1)))
}

type id3d11Device struct {
	vtbl *id3d11DeviceVTable
}

type id3d11DeviceVTable struct {
	iUnknownVTable
	CreateBuffer                         uintptr // 3
	CreateTexture1D                      uintptr // 4
	CreateTexture2D                      uintptr // 5
	CreateTexture3D                      uintptr // 6
	CreateShaderResourceView             uintptr // 7
	CreateUnorderedAccessView            uintptr // 8
	CreateRenderTargetView               uintptr // 9
	CreateDepthStencilView               uintptr // 10
	CreateInputLayout                    uintptr // 11
	CreateVertexShader                   uintptr // 12
	CreateGeometryShader                 uintptr // 13
	CreateGeometryShaderWithStreamOutput uintptr // 14
	CreatePixelShader                    uintptr // 15
	CreateHullShader                     uintptr // 16
	CreateDomainShader                   uintptr // 17
	CreateComputeShader                  uintptr // 18
	CreateClassLinkage                   uintptr // 19
	CreateBlendState                     uintptr // 20
	CreateDepthStencilState              uintptr // 21
	CreateRasterizerState                uintptr // 22
	CreateSamplerState                   uintptr // 23
	CreateQuery                          uintptr // 24
	CreatePredicate                      uintptr // 25
	CreateCounter                        uintptr // 26
	CreateDeferredContext                uintptr // 27
	OpenSharedResource                   uintptr // 28
	CheckFormatSupport                   uintptr // 29
	CheckMultisampleQualityLevels        uintptr // 30
	CheckCounterInfo                     uintptr // 31
	CheckCounter                         uintptr // 32
	CheckFeatureSupport                  uintptr // 33
	GetPrivateData                       uintptr // 34
	SetPrivateData                       uintptr // 35
	SetPrivateDataInterface              uintptr // 36
	GetFeatureLevel                      uintptr // 37
	GetCreationFlags                     uintptr // 38
	GetDeviceRemovedReason               uintptr // 39
	GetImmediateContext                  uintptr // 40
	SetExceptionMode                     uintptr // 41
	GetExceptionMode                     uintptr // 42
}

type id3d11DeviceChildVTable struct {
	iUnknownVTable
	GetDevice               uintptr // 3
	GetPrivateData          uintptr // 4
	SetPrivateData          uintptr // 5
	SetPrivateDataInterface uintptr // 6
}

// Opaque COM object handles inheriting from ID3D11DeviceChild / IUnknown.
type id3d11Buffer struct{ vtbl *iUnknownVTable }
type id3d11Texture2D struct{ vtbl *iUnknownVTable }
type id3d11ShaderResourceView struct{ vtbl *iUnknownVTable }
type id3d11RenderTargetView struct{ vtbl *iUnknownVTable }
type id3d11VertexShader struct{ vtbl *iUnknownVTable }
type id3d11PixelShader struct{ vtbl *iUnknownVTable }
type id3d11BlendState struct{ vtbl *iUnknownVTable }
type id3d11RasterizerState struct{ vtbl *iUnknownVTable }
type id3d11SamplerState struct{ vtbl *iUnknownVTable }

func (d *id3d11Device) queryDXGIDevice() (*idxgiDevice, error) {
	var dxgiDev *idxgiDevice
	r1, _, _ := syscall.SyscallN(d.vtbl.QueryInterface,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&iidIDXGIDevice)),
		uintptr(unsafe.Pointer(&dxgiDev)))
	if err := hrError("ID3D11Device::QueryInterface(IDXGIDevice)", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return dxgiDev, nil
}

func (d *id3d11Device) createBuffer(desc *d3d11BufferDesc, initData *d3d11SubresourceData) (*id3d11Buffer, error) {
	var buf *id3d11Buffer
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateBuffer,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(initData)),
		uintptr(unsafe.Pointer(&buf)))
	if err := hrError("ID3D11Device::CreateBuffer", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return buf, nil
}

func (d *id3d11Device) createTexture2D(desc *d3d11Texture2DDesc, initData *d3d11SubresourceData) (*id3d11Texture2D, error) {
	var tex *id3d11Texture2D
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateTexture2D,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(initData)),
		uintptr(unsafe.Pointer(&tex)))
	if err := hrError("ID3D11Device::CreateTexture2D", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return tex, nil
}

func (d *id3d11Device) createShaderResourceView(resource unsafe.Pointer, desc *d3d11ShaderResourceViewDesc) (*id3d11ShaderResourceView, error) {
	var srv *id3d11ShaderResourceView
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateShaderResourceView,
		uintptr(unsafe.Pointer(d)),
		uintptr(resource),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(&srv)))
	if err := hrError("ID3D11Device::CreateShaderResourceView", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return srv, nil
}

func (d *id3d11Device) createRenderTargetView(tex *id3d11Texture2D) (*id3d11RenderTargetView, error) {
	var rtv *id3d11RenderTargetView
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateRenderTargetView,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(tex)),
		0,
		uintptr(unsafe.Pointer(&rtv)))
	if err := hrError("ID3D11Device::CreateRenderTargetView", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return rtv, nil
}

func (d *id3d11Device) createVertexShader(bytecode []byte) (*id3d11VertexShader, error) {
	var vs *id3d11VertexShader
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateVertexShader,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(unsafe.SliceData(bytecode))),
		uintptr(len(bytecode)),
		0,
		uintptr(unsafe.Pointer(&vs)))
	runtime.KeepAlive(bytecode)
	if err := hrError("ID3D11Device::CreateVertexShader", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return vs, nil
}

func (d *id3d11Device) createPixelShader(bytecode []byte) (*id3d11PixelShader, error) {
	var ps *id3d11PixelShader
	r1, _, _ := syscall.SyscallN(d.vtbl.CreatePixelShader,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(unsafe.SliceData(bytecode))),
		uintptr(len(bytecode)),
		0,
		uintptr(unsafe.Pointer(&ps)))
	runtime.KeepAlive(bytecode)
	if err := hrError("ID3D11Device::CreatePixelShader", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return ps, nil
}

func (d *id3d11Device) createBlendState(desc *d3d11BlendDesc) (*id3d11BlendState, error) {
	var state *id3d11BlendState
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateBlendState,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(&state)))
	if err := hrError("ID3D11Device::CreateBlendState", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return state, nil
}

func (d *id3d11Device) createRasterizerState(desc *d3d11RasterizerDesc) (*id3d11RasterizerState, error) {
	var state *id3d11RasterizerState
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateRasterizerState,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(&state)))
	if err := hrError("ID3D11Device::CreateRasterizerState", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return state, nil
}

func (d *id3d11Device) createSamplerState(desc *d3d11SamplerDesc) (*id3d11SamplerState, error) {
	var state *id3d11SamplerState
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateSamplerState,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(desc)),
		uintptr(unsafe.Pointer(&state)))
	if err := hrError("ID3D11Device::CreateSamplerState", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return state, nil
}

func (d *id3d11Device) getDeviceRemovedReason() hresult {
	r1, _, _ := syscall.SyscallN(d.vtbl.GetDeviceRemovedReason, uintptr(unsafe.Pointer(d)))
	return hresult(uint32(r1))
}

type id3d11DeviceContext struct {
	vtbl *id3d11DeviceContextVTable
}

type id3d11DeviceContextVTable struct {
	id3d11DeviceChildVTable
	VSSetConstantBuffers                      uintptr // 7
	PSSetShaderResources                      uintptr // 8
	PSSetShader                               uintptr // 9
	PSSetSamplers                             uintptr // 10
	VSSetShader                               uintptr // 11
	DrawIndexed                               uintptr // 12
	Draw                                      uintptr // 13
	Map                                       uintptr // 14
	Unmap                                     uintptr // 15
	PSSetConstantBuffers                      uintptr // 16
	IASetInputLayout                          uintptr // 17
	IASetVertexBuffers                        uintptr // 18
	IASetIndexBuffer                          uintptr // 19
	DrawIndexedInstanced                      uintptr // 20
	DrawInstanced                             uintptr // 21
	GSSetConstantBuffers                      uintptr // 22
	GSSetShader                               uintptr // 23
	IASetPrimitiveTopology                    uintptr // 24
	VSSetShaderResources                      uintptr // 25
	VSSetSamplers                             uintptr // 26
	Begin                                     uintptr // 27
	End                                       uintptr // 28
	GetData                                   uintptr // 29
	SetPredication                            uintptr // 30
	GSSetShaderResources                      uintptr // 31
	GSSetSamplers                             uintptr // 32
	OMSetRenderTargets                        uintptr // 33
	OMSetRenderTargetsAndUnorderedAccessViews uintptr // 34
	OMSetBlendState                           uintptr // 35
	OMSetDepthStencilState                    uintptr // 36
	SOSetTargets                              uintptr // 37
	DrawAuto                                  uintptr // 38
	DrawIndexedInstancedIndirect              uintptr // 39
	DrawInstancedIndirect                     uintptr // 40
	Dispatch                                  uintptr // 41
	DispatchIndirect                          uintptr // 42
	RSSetState                                uintptr // 43
	RSSetViewports                            uintptr // 44
	RSSetScissorRects                         uintptr // 45
	CopySubresourceRegion                     uintptr // 46
	CopyResource                              uintptr // 47
	UpdateSubresource                         uintptr // 48
	CopyStructureCount                        uintptr // 49
	ClearRenderTargetView                     uintptr // 50
	ClearUnorderedAccessViewUint              uintptr // 51
	ClearUnorderedAccessViewFloat             uintptr // 52
	ClearDepthStencilView                     uintptr // 53
	GenerateMips                              uintptr // 54
	SetResourceMinLOD                         uintptr // 55
	GetResourceMinLOD                         uintptr // 56
	ResolveSubresource                        uintptr // 57
	ExecuteCommandList                        uintptr // 58
	HSSetShaderResources                      uintptr // 59
	HSSetShader                               uintptr // 60
	HSSetSamplers                             uintptr // 61
	HSSetConstantBuffers                      uintptr // 62
	DSSetShaderResources                      uintptr // 63
	DSSetShader                               uintptr // 64
	DSSetSamplers                             uintptr // 65
	DSSetConstantBuffers                      uintptr // 66
	CSSetShaderResources                      uintptr // 67
	CSSetUnorderedAccessViews                 uintptr // 68
	CSSetShader                               uintptr // 69
	CSSetSamplers                             uintptr // 70
	CSSetConstantBuffers                      uintptr // 71
	VSGetConstantBuffers                      uintptr // 72
	PSGetShaderResources                      uintptr // 73
	PSGetShader                               uintptr // 74
	PSGetSamplers                             uintptr // 75
	VSGetShader                               uintptr // 76
	PSGetConstantBuffers                      uintptr // 77
	IAGetInputLayout                          uintptr // 78
	IAGetVertexBuffers                        uintptr // 79
	IAGetIndexBuffer                          uintptr // 80
	GSGetConstantBuffers                      uintptr // 81
	GSGetShader                               uintptr // 82
	IAGetPrimitiveTopology                    uintptr // 83
	VSGetShaderResources                      uintptr // 84
	VSGetSamplers                             uintptr // 85
	GetPredication                            uintptr // 86
	GSGetShaderResources                      uintptr // 87
	GSGetSamplers                             uintptr // 88
	OMGetRenderTargets                        uintptr // 89
	OMGetRenderTargetsAndUnorderedAccessViews uintptr // 90
	OMGetBlendState                           uintptr // 91
	OMGetDepthStencilState                    uintptr // 92
	SOGetTargets                              uintptr // 93
	RSGetState                                uintptr // 94
	RSGetViewports                            uintptr // 95
	RSGetScissorRects                         uintptr // 96
	HSGetShaderResources                      uintptr // 97
	HSGetShader                               uintptr // 98
	HSGetSamplers                             uintptr // 99
	HSGetConstantBuffers                      uintptr // 100
	DSGetShaderResources                      uintptr // 101
	DSGetShader                               uintptr // 102
	DSGetSamplers                             uintptr // 103
	DSGetConstantBuffers                      uintptr // 104
	CSGetShaderResources                      uintptr // 105
	CSGetUnorderedAccessViews                 uintptr // 106
	CSGetShader                               uintptr // 107
	CSGetSamplers                             uintptr // 108
	CSGetConstantBuffers                      uintptr // 109
	ClearState                                uintptr // 110
	Flush                                     uintptr // 111
	GetType                                   uintptr // 112
	GetContextFlags                           uintptr // 113
	FinishCommandList                         uintptr // 114
}

func (c *id3d11DeviceContext) vsSetConstantBuffers(startSlot, numBuffers uint32, buffers **id3d11Buffer) {
	syscall.SyscallN(c.vtbl.VSSetConstantBuffers,
		uintptr(unsafe.Pointer(c)),
		uintptr(startSlot),
		uintptr(numBuffers),
		uintptr(unsafe.Pointer(buffers)))
}

func (c *id3d11DeviceContext) psSetConstantBuffers(startSlot, numBuffers uint32, buffers **id3d11Buffer) {
	syscall.SyscallN(c.vtbl.PSSetConstantBuffers,
		uintptr(unsafe.Pointer(c)),
		uintptr(startSlot),
		uintptr(numBuffers),
		uintptr(unsafe.Pointer(buffers)))
}

func (c *id3d11DeviceContext) vsSetShaderResources(startSlot, numViews uint32, views **id3d11ShaderResourceView) {
	syscall.SyscallN(c.vtbl.VSSetShaderResources,
		uintptr(unsafe.Pointer(c)),
		uintptr(startSlot),
		uintptr(numViews),
		uintptr(unsafe.Pointer(views)))
}

func (c *id3d11DeviceContext) psSetShaderResources(startSlot, numViews uint32, views **id3d11ShaderResourceView) {
	syscall.SyscallN(c.vtbl.PSSetShaderResources,
		uintptr(unsafe.Pointer(c)),
		uintptr(startSlot),
		uintptr(numViews),
		uintptr(unsafe.Pointer(views)))
}

func (c *id3d11DeviceContext) vsSetShader(vs *id3d11VertexShader) {
	syscall.SyscallN(c.vtbl.VSSetShader,
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(vs)),
		0,
		0)
}

func (c *id3d11DeviceContext) psSetShader(ps *id3d11PixelShader) {
	syscall.SyscallN(c.vtbl.PSSetShader,
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(ps)),
		0,
		0)
}

func (c *id3d11DeviceContext) psSetSamplers(startSlot, numSamplers uint32, samplers **id3d11SamplerState) {
	syscall.SyscallN(c.vtbl.PSSetSamplers,
		uintptr(unsafe.Pointer(c)),
		uintptr(startSlot),
		uintptr(numSamplers),
		uintptr(unsafe.Pointer(samplers)))
}

func (c *id3d11DeviceContext) mapResource(resource unsafe.Pointer, subresource, mapType, mapFlags uint32, out *d3d11MappedSubresource) error {
	r1, _, _ := syscall.SyscallN(c.vtbl.Map,
		uintptr(unsafe.Pointer(c)),
		uintptr(resource),
		uintptr(subresource),
		uintptr(mapType),
		uintptr(mapFlags),
		uintptr(unsafe.Pointer(out)))
	return hrError("ID3D11DeviceContext::Map", hresult(uint32(r1)))
}

func (c *id3d11DeviceContext) unmapResource(resource unsafe.Pointer, subresource uint32) {
	syscall.SyscallN(c.vtbl.Unmap,
		uintptr(unsafe.Pointer(c)),
		uintptr(resource),
		uintptr(subresource))
}

func (c *id3d11DeviceContext) iaSetInputLayout(layout uintptr) {
	syscall.SyscallN(c.vtbl.IASetInputLayout,
		uintptr(unsafe.Pointer(c)),
		layout)
}

func (c *id3d11DeviceContext) iaSetPrimitiveTopology(topology uint32) {
	syscall.SyscallN(c.vtbl.IASetPrimitiveTopology,
		uintptr(unsafe.Pointer(c)),
		uintptr(topology))
}

func (c *id3d11DeviceContext) drawInstanced(vertexCountPerInstance, instanceCount, startVertex, startInstance uint32) {
	syscall.SyscallN(c.vtbl.DrawInstanced,
		uintptr(unsafe.Pointer(c)),
		uintptr(vertexCountPerInstance),
		uintptr(instanceCount),
		uintptr(startVertex),
		uintptr(startInstance))
}

func (c *id3d11DeviceContext) omSetRenderTargets(numViews uint32, views **id3d11RenderTargetView) {
	syscall.SyscallN(c.vtbl.OMSetRenderTargets,
		uintptr(unsafe.Pointer(c)),
		uintptr(numViews),
		uintptr(unsafe.Pointer(views)),
		0)
}

func (c *id3d11DeviceContext) omSetBlendState(state *id3d11BlendState, blendFactor *[4]float32, sampleMask uint32) {
	syscall.SyscallN(c.vtbl.OMSetBlendState,
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(state)),
		uintptr(unsafe.Pointer(blendFactor)),
		uintptr(sampleMask))
}

func (c *id3d11DeviceContext) rsSetState(state *id3d11RasterizerState) {
	syscall.SyscallN(c.vtbl.RSSetState,
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(state)))
}

func (c *id3d11DeviceContext) rsSetViewports(numViewports uint32, viewports *d3d11Viewport) {
	syscall.SyscallN(c.vtbl.RSSetViewports,
		uintptr(unsafe.Pointer(c)),
		uintptr(numViewports),
		uintptr(unsafe.Pointer(viewports)))
}

func (c *id3d11DeviceContext) rsSetScissorRects(numRects uint32, rects *d3d11Rect) {
	syscall.SyscallN(c.vtbl.RSSetScissorRects,
		uintptr(unsafe.Pointer(c)),
		uintptr(numRects),
		uintptr(unsafe.Pointer(rects)))
}

func (c *id3d11DeviceContext) copyResource(dst, src unsafe.Pointer) {
	syscall.SyscallN(c.vtbl.CopyResource,
		uintptr(unsafe.Pointer(c)),
		uintptr(dst),
		uintptr(src))
}

func (c *id3d11DeviceContext) updateSubresource(dst unsafe.Pointer, subresource uint32, box *d3d11Box, srcData unsafe.Pointer, rowPitch, depthPitch uint32) {
	syscall.SyscallN(c.vtbl.UpdateSubresource,
		uintptr(unsafe.Pointer(c)),
		uintptr(dst),
		uintptr(subresource),
		uintptr(unsafe.Pointer(box)),
		uintptr(srcData),
		uintptr(rowPitch),
		uintptr(depthPitch))
}

func (c *id3d11DeviceContext) clearRenderTargetView(rtv *id3d11RenderTargetView, rgba *[4]float32) {
	syscall.SyscallN(c.vtbl.ClearRenderTargetView,
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(rtv)),
		uintptr(unsafe.Pointer(rgba)))
}

func (c *id3d11DeviceContext) clearState() {
	syscall.SyscallN(c.vtbl.ClearState, uintptr(unsafe.Pointer(c)))
}

func (c *id3d11DeviceContext) flush() {
	syscall.SyscallN(c.vtbl.Flush, uintptr(unsafe.Pointer(c)))
}

func d3d11CreateDevice(driverType uint32, flags uint32) (*id3d11Device, *id3d11DeviceContext, error) {
	if err := procCreateDevice.Find(); err != nil {
		return nil, nil, fmt.Errorf("d3d11: load D3D11CreateDevice: %w", err)
	}
	levels := [1]uint32{d3dFeatureLevel11_0}
	var dev *id3d11Device
	var ctx *id3d11DeviceContext
	var actualLevel uint32
	r1, _, _ := syscall.SyscallN(procCreateDevice.Addr(),
		0,
		uintptr(driverType),
		0,
		uintptr(flags),
		uintptr(unsafe.Pointer(&levels[0])),
		uintptr(len(levels)),
		uintptr(d3d11SDKVersion),
		uintptr(unsafe.Pointer(&dev)),
		uintptr(unsafe.Pointer(&actualLevel)),
		uintptr(unsafe.Pointer(&ctx)))
	runtime.KeepAlive(levels)
	if err := hrError("D3D11CreateDevice", hresult(uint32(r1))); err != nil {
		return nil, nil, err
	}
	return dev, ctx, nil
}

func compileHLSL(source, sourceName, entryPoint, target string) ([]byte, error) {
	if err := procD3DCompile.Find(); err != nil {
		return nil, fmt.Errorf("d3d11: load D3DCompile: %w", err)
	}
	srcBytes := []byte(source)
	nameBytes := append([]byte(sourceName), 0)
	entryBytes := append([]byte(entryPoint), 0)
	targetBytes := append([]byte(target), 0)

	var codeBlob *id3dBlob
	var errBlob *id3dBlob
	flags1 := uint32(d3dCompileEnableStrictness | d3dCompileOptimizationLevel3)
	r1, _, _ := syscall.SyscallN(procD3DCompile.Addr(),
		uintptr(unsafe.Pointer(unsafe.SliceData(srcBytes))),
		uintptr(len(srcBytes)),
		uintptr(unsafe.Pointer(&nameBytes[0])),
		0,
		0,
		uintptr(unsafe.Pointer(&entryBytes[0])),
		uintptr(unsafe.Pointer(&targetBytes[0])),
		uintptr(flags1),
		0,
		uintptr(unsafe.Pointer(&codeBlob)),
		uintptr(unsafe.Pointer(&errBlob)))
	runtime.KeepAlive(srcBytes)
	runtime.KeepAlive(nameBytes)
	runtime.KeepAlive(entryBytes)
	runtime.KeepAlive(targetBytes)
	defer releaseCOM(&codeBlob)
	defer releaseCOM(&errBlob)

	hr := hresult(uint32(r1))
	if hr.failed() {
		msg := string(errBlob.bytes())
		if msg != "" {
			return nil, fmt.Errorf("d3d11: D3DCompile(%s, %s) failed (0x%08x): %s", entryPoint, target, uint32(hr), msg)
		}
		return nil, hrError(fmt.Sprintf("D3DCompile(%s, %s)", entryPoint, target), hr)
	}
	bytecode := codeBlob.bytes()
	if len(bytecode) == 0 {
		return nil, fmt.Errorf("d3d11: D3DCompile(%s, %s) returned empty bytecode", entryPoint, target)
	}
	return bytecode, nil
}
