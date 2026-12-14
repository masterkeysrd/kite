//go:build windows

package d3d11

//go:generate go run ../../../internal/tools/gencom

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modD3D11         = windows.NewLazySystemDLL("d3d11.dll")
	procCreateDevice = modD3D11.NewProc("D3D11CreateDevice")

	modD3DCompiler = windows.NewLazySystemDLL("d3dcompiler_47.dll")
	procD3DCompile = modD3DCompiler.NewProc("D3DCompile")

	modDComp              = windows.NewLazySystemDLL("dcomp.dll")
	procDCompCreateDevice = modDComp.NewProc("DCompositionCreateDevice")
)

const (
	d3dDriverTypeHardware = 1
	d3dDriverTypeWarp     = 5

	d3d11SDKVersion              = 7
	d3d11CreateDeviceBgraSupport = 0x20

	d3dFeatureLevel11_0 = 0xb000
	d3dFeatureLevel11_1 = 0xb100

	d3dPrimitiveTopologyTriangleStrip = 5

	d3dCompileEnableStrictness   = 1 << 11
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

	dxgiAlphaModePremultiplied = 1
	dxgiAlphaModeIgnore        = 3

	dxgiMWANoAltEnter = 1 << 1

	dxgiStatusOccluded     hresult = 0x087A0001
	dxgiErrorDeviceRemoved hresult = 0x887A0005
	dxgiErrorDeviceReset   hresult = 0x887A0007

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

// Manual COM helpers for methods with out-parameters, slice conversions,
// inherited vtable calls, or fixed trailing arguments. Standard COM structs,
// vtable layouts, IIDs, and 1:1 wrappers are generated in com_gen_windows.go.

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

func (f *idxgiFactory2) createSwapChainForComposition(dev *id3d11Device, desc *dxgiSwapChainDesc1) (*idxgiSwapChain1, hresult) {
	var sc *idxgiSwapChain1
	r1, _, _ := syscall.SyscallN(f.vtbl.CreateSwapChainForComposition,
		uintptr(unsafe.Pointer(f)),
		uintptr(unsafe.Pointer(dev)),
		uintptr(unsafe.Pointer(desc)),
		0,
		uintptr(unsafe.Pointer(&sc)))
	hr := hresult(uint32(r1))
	if hr.failed() {
		return nil, hr
	}
	return sc, hr
}

var (
	errRemoved = hrError("DirectComposition", dxgiErrorDeviceRemoved)
	errReset   = hrError("DirectComposition", dxgiErrorDeviceReset)
)

func chainError(op string, hr hresult) error {
	switch hr {
	case dxgiErrorDeviceRemoved:
		return errRemoved
	case dxgiErrorDeviceReset:
		return errReset
	default:
		return hrError(op, hr)
	}
}

func dcompCreateDevice(dxgiDev *idxgiDevice) (*idCompositionDevice, error) {
	if err := procDCompCreateDevice.Find(); err != nil {
		return nil, fmt.Errorf("d3d11: load DCompositionCreateDevice: %w", err)
	}
	var dev *idCompositionDevice
	r1, _, _ := syscall.SyscallN(procDCompCreateDevice.Addr(),
		uintptr(unsafe.Pointer(dxgiDev)),
		uintptr(unsafe.Pointer(&iidIDCompositionDevice)),
		uintptr(unsafe.Pointer(&dev)))
	if err := chainError("DCompositionCreateDevice", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return dev, nil
}

func (d *idCompositionDevice) createTargetForHwnd(hwnd uintptr, topmost bool) (*idCompositionTarget, error) {
	var target *idCompositionTarget
	var top uintptr
	if topmost {
		top = 1
	}
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateTargetForHwnd,
		uintptr(unsafe.Pointer(d)),
		hwnd,
		top,
		uintptr(unsafe.Pointer(&target)))
	if err := chainError("IDCompositionDevice::CreateTargetForHwnd", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return target, nil
}

func (d *idCompositionDevice) createVisual() (*idCompositionVisual, error) {
	var visual *idCompositionVisual
	r1, _, _ := syscall.SyscallN(d.vtbl.CreateVisual,
		uintptr(unsafe.Pointer(d)),
		uintptr(unsafe.Pointer(&visual)))
	if err := chainError("IDCompositionDevice::CreateVisual", hresult(uint32(r1))); err != nil {
		return nil, err
	}
	return visual, nil
}

const frameLatencyWaitable = 0x40

// TakeFrameLatency transfers the wait handle once per swapchain generation.
func (s *Surface) TakeFrameLatency() (uintptr, bool) {
	if !s.latencyPending {
		return 0, false
	}
	s.latencyPending = false
	if s.chainFlags&frameLatencyWaitable == 0 || s.swapChain == nil {
		return 0, true
	}
	var sc *idxgiSwapChain2
	hr, _, _ := syscall.SyscallN(s.swapChain.vtbl.QueryInterface,
		uintptr(unsafe.Pointer(s.swapChain)),
		uintptr(unsafe.Pointer(&iidIDXGISwapChain2)),
		uintptr(unsafe.Pointer(&sc)))
	if hresult(uint32(hr)).failed() || sc == nil {
		return 0, true
	}
	defer releaseCOM(&sc)
	handle, _, _ := syscall.SyscallN(sc.vtbl.GetFrameLatencyWaitableObject,
		uintptr(unsafe.Pointer(sc)))
	return handle, true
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
	if err := chainError("IDXGISwapChain::GetBuffer", hresult(uint32(r1))); err != nil {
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
	return chainError("IDXGISwapChain::ResizeBuffers", hresult(uint32(r1)))
}

func (sc *idxgiSwapChain1) setBackgroundColor(rgba *[4]float32) error {
	r1, _, _ := syscall.SyscallN(sc.vtbl.SetBackgroundColor,
		uintptr(unsafe.Pointer(sc)),
		uintptr(unsafe.Pointer(rgba)))
	return hrError("IDXGISwapChain1::SetBackgroundColor", hresult(uint32(r1)))
}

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
	if err := chainError("ID3D11Device::CreateRenderTargetView", hresult(uint32(r1))); err != nil {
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

func (c *id3d11DeviceContext) omSetRenderTargets(numViews uint32, views **id3d11RenderTargetView) {
	syscall.SyscallN(c.vtbl.OMSetRenderTargets,
		uintptr(unsafe.Pointer(c)),
		uintptr(numViews),
		uintptr(unsafe.Pointer(views)),
		0)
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
