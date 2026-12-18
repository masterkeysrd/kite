//go:build windows

package d3d11

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

var (
	errClosed             = errors.New("d3d11: driver closed")
	errSurfaceClosed      = errors.New("d3d11: surface closed")
	errNilScene           = errors.New("d3d11: nil scene")
	errInvalidAtlasUpload = errors.New("d3d11: invalid atlas upload")
	errShortReadback      = errors.New("d3d11: short RGBA destination")
	errNoOffscreenTarget  = errors.New("d3d11: readback requires offscreen target")
	errNoSwapchain        = errors.New("d3d11: surface has no swapchain")
)

const (
	quadVertexCount      = 4
	minInstanceCapacity  = 256
	swapChainBufferCount = 3
)

type textureKey struct {
	format backend.TextureFormat
	page   uint16
}

type atlasPage struct {
	tex    *id3d11Texture2D
	srv    *id3d11ShaderResourceView
	width  uint16
	height uint16
}

type effectTarget struct {
	tex    *id3d11Texture2D
	rtv    *id3d11RenderTargetView
	srv    *id3d11ShaderResourceView
	width  int
	height int
}

// Driver owns the shared Direct3D 11 device, immediate context, compiled HLSL
// shaders, pipeline states, DirectComposition device, and GPU texture atlas
// shared across all Surfaces in an application.
type Driver struct {
	placements *gpu.DeviceAtlas
	device     *id3d11Device
	ctx        *id3d11DeviceContext

	vertexShader      *id3d11VertexShader
	pixelShader       *id3d11PixelShader
	blendState        *id3d11BlendState
	replaceBlendState *id3d11BlendState
	rastState         *id3d11RasterizerState
	samplerState      *id3d11SamplerState

	viewportCB *id3d11Buffer
	batchCB    *id3d11Buffer

	dummyTex [2]*id3d11Texture2D
	dummySRV [2]*id3d11ShaderResourceView
	pages    map[textureKey]*atlasPage

	dcompDevice *idCompositionDevice
	dcompFailed bool

	closed bool
}

// Surface renders ordered 2D GPU scenes with Direct3D 11 onto either an HWND
// DXGI flip-model swapchain or an offscreen RGBA8 texture readable via ReadRGBA.
type Surface struct {
	driver *Driver

	hwnd           uintptr
	transparent    bool
	composition    bool
	attachPending  bool
	retained       *backend.DisplayList
	chainErr       error
	dcompFailed    bool
	dcompTarget    *idCompositionTarget
	dcompVisual    *idCompositionVisual
	swapChain      *idxgiSwapChain1
	chainFlags     uint32
	latencyPending bool
	offscreenTex   *id3d11Texture2D
	offscreenSRV   *id3d11ShaderResourceView
	stagingTex     *id3d11Texture2D
	rtv            *id3d11RenderTargetView

	instanceBuf *id3d11Buffer
	instanceSRV *id3d11ShaderResourceView
	instanceCap int

	scratchA     *effectTarget
	scratchB     *effectTarget
	sceneTarget  *effectTarget
	layerPool    []*effectTarget
	activeLayers []*effectTarget

	width        int
	height       int
	syncInterval uint32

	batcher gpubatch.Batcher

	// Reusable per-frame binding arrays kept on Surface to avoid heap escapes in Draw.
	frameRTV         [1]*id3d11RenderTargetView
	vsCBs            [2]*id3d11Buffer
	frameSampler     [1]*id3d11SamplerState
	frameInstanceSRV [1]*id3d11ShaderResourceView
	frameTexSRVs     [2]*id3d11ShaderResourceView
	clearRGBA        [4]float32
	lastBGColor      [4]float32
	bgColorSet       bool
	viewport         d3d11Viewport
	scissor          d3d11Rect
	mapped           d3d11MappedSubresource

	closed bool
}

// NewDriver creates the shared Direct3D 11 device (hardware with WARP fallback),
// compiles HLSL shaders once, and initializes shared pipeline states and
// placeholder textures.
func NewDriver() (*Driver, error) {
	dev, ctx, err := d3d11CreateDevice(d3dDriverTypeHardware, d3d11CreateDeviceBgraSupport)
	if err != nil {
		var warpErr error
		dev, ctx, warpErr = d3d11CreateDevice(d3dDriverTypeWarp, d3d11CreateDeviceBgraSupport)
		if warpErr != nil {
			return nil, fmt.Errorf("d3d11: hardware (%v) and WARP (%w) device creation failed", err, warpErr)
		}
	}

	d := &Driver{
		device: dev,
		ctx:    ctx,
		pages:  make(map[textureKey]*atlasPage),
	}
	if err := d.initPipeline(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

// NewHWNDSurface creates a Direct3D 11 surface targeting the given Win32 HWND.
// Swapchain creation is deferred until the first Resize call. When transparent
// is true, swapchain creation uses DirectComposition with premultiplied alpha
// so OS backdrops (Mica/Acrylic) show through, falling back to a standard HWND
// swapchain if DirectComposition is unavailable.
func (d *Driver) NewHWNDSurface(hwnd uintptr, transparent bool) (*Surface, error) {
	if d == nil || d.closed {
		return nil, errClosed
	}
	if hwnd == 0 {
		return nil, errors.New("d3d11: nil HWND")
	}
	s := d.newSurface(hwnd, transparent)
	if err := s.ensureInstanceBuffer(minInstanceCapacity); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// NewOffscreenSurface creates a Direct3D 11 surface backed by an offscreen RGBA8
// texture that can be read back with ReadRGBA.
func (d *Driver) NewOffscreenSurface(widthPx, heightPx int, scaleFactor float32) (*Surface, error) {
	if d == nil || d.closed {
		return nil, errClosed
	}
	s := d.newSurface(0, false)
	if err := s.ensureInstanceBuffer(minInstanceCapacity); err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := s.Resize(widthPx, heightPx, scaleFactor); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func (d *Driver) newSurface(hwnd uintptr, transparent bool) *Surface {
	s := &Surface{
		driver:       d,
		hwnd:         hwnd,
		transparent:  transparent,
		syncInterval: 1,
	}
	s.vsCBs[0] = d.viewportCB
	s.vsCBs[1] = d.batchCB
	s.frameSampler[0] = d.samplerState
	return s
}

func (d *Driver) initPipeline() error {
	vsBytecode, err := compileHLSL(shaderSource, "shaders.hlsl", "VSMain", "vs_5_0")
	if err != nil {
		return err
	}
	psBytecode, err := compileHLSL(shaderSource, "shaders.hlsl", "PSMain", "ps_5_0")
	if err != nil {
		return err
	}
	if d.vertexShader, err = d.device.createVertexShader(vsBytecode); err != nil {
		return err
	}
	if d.pixelShader, err = d.device.createPixelShader(psBytecode); err != nil {
		return err
	}

	blendDesc := d3d11BlendDesc{}
	blendDesc.RenderTarget[0] = d3d11RenderTargetBlendDesc{
		BlendEnable:           1,
		SrcBlend:              d3d11BlendOne,
		DestBlend:             d3d11BlendInvSrcAlpha,
		BlendOp:               d3d11BlendOpAdd,
		SrcBlendAlpha:         d3d11BlendOne,
		DestBlendAlpha:        d3d11BlendInvSrcAlpha,
		BlendOpAlpha:          d3d11BlendOpAdd,
		RenderTargetWriteMask: d3d11ColorWriteEnableAll,
	}
	if d.blendState, err = d.device.createBlendState(&blendDesc); err != nil {
		return err
	}

	replaceDesc := d3d11BlendDesc{}
	replaceDesc.RenderTarget[0] = d3d11RenderTargetBlendDesc{
		BlendEnable:           0,
		RenderTargetWriteMask: d3d11ColorWriteEnableAll,
	}
	if d.replaceBlendState, err = d.device.createBlendState(&replaceDesc); err != nil {
		return err
	}

	rastDesc := d3d11RasterizerDesc{
		FillMode:        d3d11FillSolid,
		CullMode:        d3d11CullNone,
		DepthClipEnable: 1,
		ScissorEnable:   1,
	}
	if d.rastState, err = d.device.createRasterizerState(&rastDesc); err != nil {
		return err
	}

	samplerDesc := d3d11SamplerDesc{
		Filter:         d3d11FilterMinMagMipLinear,
		AddressU:       d3d11TextureAddressClamp,
		AddressV:       d3d11TextureAddressClamp,
		AddressW:       d3d11TextureAddressClamp,
		MaxAnisotropy:  1,
		ComparisonFunc: d3d11ComparisonNever,
		MinLOD:         0,
		MaxLOD:         d3d11Float32Max,
	}
	if d.samplerState, err = d.device.createSamplerState(&samplerDesc); err != nil {
		return err
	}

	vpDesc := d3d11BufferDesc{
		ByteWidth:      uint32(unsafe.Sizeof(gpubatch.ViewportUniform{})),
		Usage:          d3d11UsageDynamic,
		BindFlags:      d3d11BindConstantBuffer,
		CPUAccessFlags: d3d11CPUAccessWrite,
	}
	if d.viewportCB, err = d.device.createBuffer(&vpDesc, nil); err != nil {
		return err
	}

	batchDesc := d3d11BufferDesc{
		ByteWidth:      uint32(unsafe.Sizeof(batchUniform{})),
		Usage:          d3d11UsageDynamic,
		BindFlags:      d3d11BindConstantBuffer,
		CPUAccessFlags: d3d11CPUAccessWrite,
	}
	if d.batchCB, err = d.device.createBuffer(&batchDesc, nil); err != nil {
		return err
	}

	if err := d.createPlaceholder(backend.FormatR8, dxgiFormatR8Unorm, []byte{255}); err != nil {
		return err
	}
	if err := d.createPlaceholder(backend.FormatRGBA8, dxgiFormatR8G8B8A8Unorm, []byte{255, 255, 255, 255}); err != nil {
		return err
	}

	return nil
}

func (d *Driver) createPlaceholder(format backend.TextureFormat, dxgiFmt uint32, pixel []byte) error {
	desc := d3d11Texture2DDesc{
		Width:      1,
		Height:     1,
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFmt,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageImmutable,
		BindFlags:  d3d11BindShaderResource,
	}
	initData := d3d11SubresourceData{
		PSysMem:     unsafe.Pointer(unsafe.SliceData(pixel)),
		SysMemPitch: uint32(len(pixel)),
	}
	tex, err := d.device.createTexture2D(&desc, &initData)
	runtime.KeepAlive(pixel)
	if err != nil {
		return err
	}
	srvDesc := d3d11ShaderResourceViewDesc{
		Format:        dxgiFmt,
		ViewDimension: d3d11SRVDimensionTexture2D,
		U0:            0,
		U1:            1,
	}
	srv, err := d.device.createShaderResourceView(unsafe.Pointer(tex), &srvDesc)
	if err != nil {
		releaseCOM(&tex)
		return err
	}
	d.dummyTex[format] = tex
	d.dummySRV[format] = srv
	return nil
}

func (d *Driver) ensureDCompDevice(dxgiDev *idxgiDevice) (*idCompositionDevice, error) {
	if d.dcompDevice != nil {
		return d.dcompDevice, nil
	}
	dev, err := dcompCreateDevice(dxgiDev)
	if err != nil {
		d.dcompFailed = true
		return nil, err
	}
	d.dcompDevice = dev
	return dev, nil
}

func (s *Surface) ensureInstanceBuffer(needed int) error {
	if needed <= s.instanceCap && s.instanceBuf != nil && s.instanceSRV != nil {
		return nil
	}
	capacity := max(needed, s.instanceCap*2, minInstanceCapacity)
	stride := uint32(unsafe.Sizeof(gpubatch.Instance{}))
	desc := d3d11BufferDesc{
		ByteWidth:           uint32(capacity) * stride,
		Usage:               d3d11UsageDynamic,
		BindFlags:           d3d11BindShaderResource,
		CPUAccessFlags:      d3d11CPUAccessWrite,
		MiscFlags:           d3d11ResourceMiscBufferStructured,
		StructureByteStride: stride,
	}
	buf, err := s.driver.device.createBuffer(&desc, nil)
	if err != nil {
		return err
	}
	srvDesc := d3d11ShaderResourceViewDesc{
		Format:        dxgiFormatUnknown,
		ViewDimension: d3d11SRVDimensionBuffer,
		U0:            0,
		U1:            uint32(capacity),
	}
	srv, err := s.driver.device.createShaderResourceView(unsafe.Pointer(buf), &srvDesc)
	if err != nil {
		releaseCOM(&buf)
		return err
	}
	releaseCOM(&s.instanceSRV)
	releaseCOM(&s.instanceBuf)
	s.instanceBuf = buf
	s.instanceSRV = srv
	s.instanceCap = capacity
	return nil
}

func (s *Surface) createSwapChain(widthPx, heightPx int) error {
	dxgiDev, err := s.driver.device.queryDXGIDevice()
	if err != nil {
		return err
	}
	defer releaseCOM(&dxgiDev)

	adapter, err := dxgiDev.getAdapter()
	if err != nil {
		return err
	}
	defer releaseCOM(&adapter)

	factory, err := adapter.getParentFactory2()
	if err != nil {
		return err
	}
	defer releaseCOM(&factory)

	if s.transparent {
		err := s.tryCreateCompositionSwapChain(dxgiDev, factory, widthPx, heightPx)
		if err == nil {
			return nil
		}
		if err := s.rejectComposition(err); err != nil {
			return err
		}
		if s.swapChain != nil {
			return nil
		}
	}

	candidates := [...]uint32{dxgiSwapEffectFlipDiscard, dxgiSwapEffectFlipSequential}
	var sc *idxgiSwapChain1
	var lastHR hresult
	for _, effect := range candidates {
		desc := bufferDesc(widthPx, heightPx, effect)
		desc.Scaling = dxgiScalingNone
		desc.AlphaMode = dxgiAlphaModeIgnore
		for _, desc.Flags = range [...]uint32{frameLatencyWaitable, 0} {
			sc, lastHR = factory.createSwapChainForHwnd(s.driver.device, s.hwnd, &desc)
			if lastHR == dxgiErrorDeviceRemoved || lastHR == dxgiErrorDeviceReset {
				return hrError("IDXGIFactory2::CreateSwapChainForHwnd", lastHR)
			}
			if sc != nil {
				break
			}
		}
		if sc != nil {
			s.chainFlags, s.latencyPending = desc.Flags, true
			break
		}
	}
	if sc == nil {
		return hrError("IDXGIFactory2::CreateSwapChainForHwnd", lastHR)
	}

	if err := factory.makeWindowAssociation(s.hwnd, dxgiMWANoAltEnter); err != nil {
		releaseCOM(&sc)
		return err
	}

	rtv, err := s.createSwapChainRTV(sc)
	if err != nil {
		releaseCOM(&sc)
		return err
	}
	s.swapChain = sc
	s.rtv = rtv
	s.composition = false
	s.bgColorSet = false
	return nil
}

func attachBuffer(v *idCompositionVisual, t *idCompositionTarget, sc *idxgiSwapChain1) error {
	if hr := v.setContent(unsafe.Pointer(sc)); hr.failed() {
		return chainError("IDCompositionVisual::SetContent", hr)
	}
	return chainError("IDCompositionTarget::SetRoot", t.setRoot(v))
}

func bufferDesc(width, height int, effect uint32) dxgiSwapChainDesc1 {
	return dxgiSwapChainDesc1{
		Width:       uint32(width),
		Height:      uint32(height),
		Format:      dxgiFormatB8G8R8A8Unorm,
		SampleDesc:  dxgiSampleDesc{Count: 1},
		BufferUsage: dxgiUsageRenderTargetOutput,
		BufferCount: swapChainBufferCount,
		Scaling:     dxgiScalingStretch,
		SwapEffect:  effect,
		AlphaMode:   dxgiAlphaModePremultiplied,
		Flags:       frameLatencyWaitable,
	}
}

func (s *Surface) tryCreateCompositionSwapChain(
	dxgiDev *idxgiDevice,
	factory *idxgiFactory2,
	widthPx, heightPx int,
) error {
	dev, err := s.driver.ensureDCompDevice(dxgiDev)
	if err != nil {
		return err
	}
	target, err := dev.createTargetForHwnd(s.hwnd, true)
	if err != nil {
		return err
	}
	visual, err := dev.createVisual()
	if err != nil {
		releaseCOM(&target)
		return err
	}
	var sc *idxgiSwapChain1
	defer func() {
		if sc == nil {
			releaseCOM(&visual)
			releaseCOM(&target)
		}
	}()
	var hr hresult
	var flags uint32
	for _, effect := range [...]uint32{dxgiSwapEffectFlipDiscard, dxgiSwapEffectFlipSequential} {
		desc := bufferDesc(widthPx, heightPx, effect)
		for _, desc.Flags = range [...]uint32{frameLatencyWaitable, 0} {
			sc, hr = factory.createSwapChainForComposition(s.driver.device, &desc)
			if hr == dxgiErrorDeviceRemoved || hr == dxgiErrorDeviceReset {
				return chainError("CreateSwapChainForComposition", hr)
			}
			if sc != nil {
				flags = desc.Flags
				break
			}
		}
		if sc != nil {
			break
		}
	}
	if sc == nil {
		return hrError("IDXGIFactory2::CreateSwapChainForComposition", hr)
	}
	rtv, err := s.createSwapChainRTV(sc)
	if err != nil {
		releaseCOM(&sc)
		return err
	}
	if s.swapChain != nil {
		s.releaseSwapChain()
	}
	s.dcompTarget, s.dcompVisual = target, visual
	s.swapChain, s.rtv = sc, rtv
	s.chainFlags, s.latencyPending = flags, true
	s.composition, s.attachPending = true, true
	s.bgColorSet = false
	return nil
}

func (s *Surface) createSwapChainRTV(sc *idxgiSwapChain1) (*id3d11RenderTargetView, error) {
	backBuf, err := sc.getBufferTexture2D(0)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(&backBuf)
	return s.driver.device.createRenderTargetView(backBuf)
}

// SetFrameCanvas supplies the color outside an unscaled HWND buffer.
func (s *Surface) SetFrameCanvas(c backend.Color) {
	s.clearRGBA = [4]float32{c.R, c.G, c.B, c.A}
}

// SetTransparent toggles whether the HWND swapchain should use DirectComposition
// with premultiplied alpha so Windows 11 DWM backdrops (Mica/Acrylic) show through.
func (s *Surface) SetTransparent(transparent bool) error {
	if s == nil || s.closed || s.driver == nil || s.driver.closed || s.hwnd == 0 {
		return nil
	}
	if s.chainErr != nil {
		return s.chainErr
	}
	s.transparent = transparent && !s.dcompFailed && !s.driver.dcompFailed
	if s.transparent == s.composition {
		return nil
	}
	if !s.transparent {
		s.releaseSwapChain()
	}
	s.chainErr = s.createSwapChain(max(1, s.width), max(1, s.height))
	return s.chainErr
}

// SupportsTransparent reports whether the composition chain was validated.
func (s *Surface) SupportsTransparent() bool {
	return s != nil && !s.closed && s.composition && s.chainErr == nil
}

func (s *Surface) rejectComposition(err error) error {
	if errors.Is(err, errRemoved) || errors.Is(err, errReset) {
		return &backend.BackendError{Err: err}
	}
	if reason := s.driver.device.getDeviceRemovedReason(); reason.failed() {
		return &backend.BackendError{Err: hrError("ID3D11Device::GetDeviceRemovedReason", reason)}
	}
	s.dcompFailed, s.transparent = true, false
	return nil
}

func (s *Surface) classify(err error) error {
	if err == nil || s == nil || s.driver == nil || s.driver.device == nil {
		return err
	}
	if _, fatal := errors.AsType[*backend.BackendError](err); fatal {
		return err
	}
	if reason := s.driver.device.getDeviceRemovedReason(); reason.failed() {
		return &backend.BackendError{Err: err}
	}
	return err
}

func (s *Surface) fallback(err error, width, height int) error {
	if !s.composition {
		return s.classify(err)
	}
	if fatal := s.rejectComposition(err); fatal != nil {
		return fatal
	}
	s.releaseSwapChain()
	s.attachPending = false
	return s.createSwapChain(width, height)
}

// SetSyncInterval configures the DXGI Present sync interval (1 for vsync on
// standalone windows, 0 for immediate presentation when paced externally via
// DwmFlush). Values above 4 are clamped to DXGI's maximum of 4.
func (s *Surface) SetSyncInterval(interval uint32) {
	if s == nil || s.closed {
		return
	}
	if interval > 4 {
		interval = 4
	}
	s.syncInterval = interval
}

func (s *Surface) releaseSwapChain() {
	if s.driver != nil && !s.driver.closed && s.driver.ctx != nil {
		s.driver.ctx.omSetRenderTargets(0, nil)
	}
	releaseCOM(&s.rtv)
	if s.dcompVisual != nil {
		_ = s.dcompVisual.setContent(nil)
	}
	if s.dcompTarget != nil {
		_ = s.dcompTarget.setRoot(nil)
	}
	if s.driver != nil && !s.driver.closed && s.driver.dcompDevice != nil {
		_ = s.driver.dcompDevice.commit()
	}
	releaseCOM(&s.swapChain)
	releaseCOM(&s.dcompVisual)
	releaseCOM(&s.dcompTarget)
	s.composition, s.attachPending = false, false
	s.bgColorSet = false
}

// Resize creates or resizes the swapchain or offscreen render target.
func (s *Surface) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if s == nil || s.closed {
		return errSurfaceClosed
	}
	if s.driver == nil || s.driver.closed {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("d3d11: invalid target dimensions or scale")
	}

	resizeWindow := func() error {
		if s.chainErr != nil {
			return s.chainErr
		}
		if s.swapChain != nil && s.width == widthPx && s.height == heightPx {
			return nil
		}

		resizeChain := func() error {
			s.driver.ctx.omSetRenderTargets(0, nil)
			releaseCOM(&s.rtv)
			err := s.swapChain.resizeBuffers(
				0, uint32(widthPx), uint32(heightPx), dxgiFormatUnknown, s.chainFlags,
			)
			if err == nil {
				s.rtv, err = s.createSwapChainRTV(s.swapChain)
			}
			if err == nil && s.composition && !s.attachPending {
				err = chainError("IDCompositionDevice::Commit", s.driver.dcompDevice.commit())
			}
			if err != nil {
				if err := s.fallback(err, widthPx, heightPx); err != nil {
					return err
				}
			}

			return nil
		}

		if s.swapChain == nil {
			if err := s.createSwapChain(widthPx, heightPx); err != nil {
				return s.classify(err)
			}
		} else {
			if err := resizeChain(); err != nil {
				return err
			}
		}
		if s.width != widthPx || s.height != heightPx {
			s.releaseEffectTargets()
		}
		s.width, s.height = widthPx, heightPx
		return nil
	}

	if s.hwnd != 0 {
		return resizeWindow()
	}

	if s.offscreenTex != nil && s.width == widthPx && s.height == heightPx {
		return nil
	}

	texDesc := d3d11Texture2DDesc{
		Width:      uint32(widthPx),
		Height:     uint32(heightPx),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFormatR8G8B8A8Unorm,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindRenderTarget | d3d11BindShaderResource,
	}
	colorTex, err := s.driver.device.createTexture2D(&texDesc, nil)
	if err != nil {
		return err
	}
	rtv, err := s.driver.device.createRenderTargetView(colorTex)
	if err != nil {
		releaseCOM(&colorTex)
		return err
	}
	srvDesc := d3d11ShaderResourceViewDesc{
		Format:        dxgiFormatR8G8B8A8Unorm,
		ViewDimension: d3d11SRVDimensionTexture2D,
		U0:            0,
		U1:            1,
	}
	offscreenSRV, err := s.driver.device.createShaderResourceView(unsafe.Pointer(colorTex), &srvDesc)
	if err != nil {
		releaseCOM(&rtv)
		releaseCOM(&colorTex)
		return err
	}
	stagingDesc := d3d11Texture2DDesc{
		Width:          uint32(widthPx),
		Height:         uint32(heightPx),
		MipLevels:      1,
		ArraySize:      1,
		Format:         dxgiFormatR8G8B8A8Unorm,
		SampleDesc:     dxgiSampleDesc{Count: 1},
		Usage:          d3d11UsageStaging,
		CPUAccessFlags: d3d11CPUAccessRead,
	}
	stagingTex, err := s.driver.device.createTexture2D(&stagingDesc, nil)
	if err != nil {
		releaseCOM(&offscreenSRV)
		releaseCOM(&rtv)
		releaseCOM(&colorTex)
		return err
	}

	s.driver.ctx.omSetRenderTargets(0, nil)
	s.releaseEffectTargets()
	releaseCOM(&s.offscreenSRV)
	releaseCOM(&s.rtv)
	releaseCOM(&s.offscreenTex)
	releaseCOM(&s.stagingTex)
	s.offscreenTex = colorTex
	s.offscreenSRV = offscreenSRV
	s.rtv = rtv
	s.stagingTex = stagingTex
	s.width, s.height = widthPx, heightPx
	return nil
}

func dxgiAtlasFormat(f backend.TextureFormat) uint32 {
	if f == backend.FormatRGBA8 {
		return dxgiFormatR8G8B8A8Unorm
	}
	return dxgiFormatR8Unorm
}

// UploadAtlas validates and uploads glyph and image atlas sub-rectangles.
func (d *Driver) UploadAtlas(atlas *gpu.DeviceAtlas, uploads []gpu.Upload) error {
	if d == nil || d.closed {
		return errClosed
	}
	d.placements = atlas
	if len(uploads) == 0 {
		return nil
	}
	for _, upload := range uploads {
		w, h := int(upload.Width), int(upload.Height)
		stride := w * upload.Format.BytesPerPixel()
		if stride == 0 || h == 0 || len(upload.Pixels) != stride*h ||
			int(upload.X)+w > int(upload.PageWidth) || int(upload.Y)+h > int(upload.PageHeight) {
			return errInvalidAtlasUpload
		}
	}

	for _, upload := range uploads {
		key := textureKey{upload.Format, upload.Page}
		page := d.pages[key]
		if page == nil || page.width != upload.PageWidth || page.height != upload.PageHeight {
			dxgiFmt := dxgiAtlasFormat(upload.Format)
			desc := d3d11Texture2DDesc{
				Width:      uint32(upload.PageWidth),
				Height:     uint32(upload.PageHeight),
				MipLevels:  1,
				ArraySize:  1,
				Format:     dxgiFmt,
				SampleDesc: dxgiSampleDesc{Count: 1},
				Usage:      d3d11UsageDefault,
				BindFlags:  d3d11BindShaderResource,
			}
			tex, err := d.device.createTexture2D(&desc, nil)
			if err != nil {
				return err
			}
			srvDesc := d3d11ShaderResourceViewDesc{
				Format:        dxgiFmt,
				ViewDimension: d3d11SRVDimensionTexture2D,
				U0:            0,
				U1:            1,
			}
			srv, err := d.device.createShaderResourceView(unsafe.Pointer(tex), &srvDesc)
			if err != nil {
				releaseCOM(&tex)
				return err
			}
			if page != nil {
				releaseCOM(&page.srv)
				releaseCOM(&page.tex)
			}
			page = &atlasPage{
				tex:    tex,
				srv:    srv,
				width:  upload.PageWidth,
				height: upload.PageHeight,
			}
			d.pages[key] = page
		}

		box := d3d11Box{
			Left:   uint32(upload.X),
			Top:    uint32(upload.Y),
			Front:  0,
			Right:  uint32(upload.X) + uint32(upload.Width),
			Bottom: uint32(upload.Y) + uint32(upload.Height),
			Back:   1,
		}
		rowPitch := uint32(int(upload.Width) * upload.Format.BytesPerPixel())
		d.ctx.updateSubresource(
			unsafe.Pointer(page.tex),
			0,
			&box,
			unsafe.Pointer(unsafe.SliceData(upload.Pixels)),
			rowPitch,
			0,
		)
		runtime.KeepAlive(upload.Pixels)
	}
	return nil
}

var _ gpu.DrawnFrame = (*Surface)(nil)

// Draw fills the back buffer without presenting it.
func (s *Surface) Draw(scene *backend.DisplayList) (gpu.DrawnFrame, error) {
	if err := s.draw(scene); err != nil {
		return nil, s.classify(err)
	}
	if s.attachPending {
		s.retained = scene
	}
	return s, nil
}

func (s *Surface) draw(scene *backend.DisplayList) error {
	if s == nil || s.closed {
		return errSurfaceClosed
	}
	if s.driver == nil || s.driver.closed {
		return errClosed
	}
	if scene == nil {
		return errNilScene
	}
	if s.chainErr != nil {
		return s.chainErr
	}
	if s.hwnd != 0 && (s.swapChain == nil || s.rtv == nil) {
		return errNoSwapchain
	}
	if s.hwnd == 0 && (s.offscreenTex == nil || s.rtv == nil) {
		return errNoOffscreenTarget
	}

	d := s.driver
	ctx := d.ctx

	batches := s.batcher.Build(scene, d.placements)
	for _, batch := range batches {
		if batch.Textured && d.pages[textureKey{batch.Format, batch.Page}] == nil {
			return fmt.Errorf("d3d11: atlas page %d format %d not uploaded", batch.Page, batch.Format)
		}
	}

	if err := ctx.mapResource(unsafe.Pointer(d.viewportCB), 0, d3d11MapWriteDiscard, 0, &s.mapped); err != nil {
		return err
	}
	vp, scale := scene.Viewport()
	*(*gpubatch.ViewportUniform)(s.mapped.PData) = gpubatch.ViewportUniform{
		Size:  [2]float32{vp.Width, vp.Height},
		Scale: scale,
	}
	ctx.unmapResource(unsafe.Pointer(d.viewportCB), 0)

	instances := s.batcher.Instances
	if len(instances) > 0 {
		if err := s.ensureInstanceBuffer(len(instances)); err != nil {
			return err
		}
		if err := ctx.mapResource(unsafe.Pointer(s.instanceBuf), 0, d3d11MapWriteDiscard, 0, &s.mapped); err != nil {
			return err
		}
		copy(unsafe.Slice((*gpubatch.Instance)(s.mapped.PData), len(instances)), instances)
		ctx.unmapResource(unsafe.Pointer(s.instanceBuf), 0)
	}

	s.frameInstanceSRV[0] = s.instanceSRV
	ctx.vsSetShaderResources(0, 1, &s.frameInstanceSRV[0])
	ctx.psSetShaderResources(0, 1, &s.frameInstanceSRV[0])

	if s.batcher.Effects {
		if err := s.renderEffects(batches); err != nil {
			return err
		}
	} else {
		s.frameRTV[0] = s.rtv
		ctx.omSetRenderTargets(1, &s.frameRTV[0])

		if s.swapChain != nil && !s.composition && (!s.bgColorSet || s.lastBGColor != s.clearRGBA) {
			_ = s.swapChain.setBackgroundColor(&s.clearRGBA)
			s.lastBGColor = s.clearRGBA
			s.bgColorSet = true
		}
		ctx.clearRenderTargetView(s.rtv, &s.clearRGBA)

		s.viewport = d3d11Viewport{
			Width:    float32(s.width),
			Height:   float32(s.height),
			MinDepth: 0,
			MaxDepth: 1,
		}
		s.scissor = d3d11Rect{
			Right:  int32(s.width),
			Bottom: int32(s.height),
		}
		ctx.rsSetViewports(1, &s.viewport)
		ctx.rsSetScissorRects(1, &s.scissor)
		ctx.rsSetState(d.rastState)
		ctx.omSetBlendState(d.blendState, nil, 0xffffffff)
		ctx.iaSetInputLayout(0)
		ctx.iaSetPrimitiveTopology(d3dPrimitiveTopologyTriangleStrip)
		ctx.vsSetShader(d.vertexShader)
		ctx.psSetShader(d.pixelShader)
		ctx.vsSetConstantBuffers(0, 2, &s.vsCBs[0])
		ctx.psSetConstantBuffers(0, 1, &s.vsCBs[0])
		ctx.psSetSamplers(0, 1, &s.frameSampler[0])

		for _, batch := range batches {
			if err := ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &s.mapped); err != nil {
				return err
			}
			*(*batchUniform)(s.mapped.PData) = batchUniform{
				FirstInstance: uint32(batch.First),
			}
			ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

			s.frameTexSRVs[0] = d.dummySRV[backend.FormatR8]
			s.frameTexSRVs[1] = d.dummySRV[backend.FormatRGBA8]
			if batch.Textured {
				s.frameTexSRVs[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}].srv
			}
			ctx.psSetShaderResources(1, 2, &s.frameTexSRVs[0])
			ctx.drawInstanced(quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))
		}
	}

	return nil
}

// TryPresent submits the back buffer on the renderer.
func (s *Surface) TryPresent(gpu.PresentWake) (bool, error) { return true, s.Present() }

func (s *Surface) finishAttachment(
	err error,
	restore func() error,
	redraw func(*backend.DisplayList) error,
) error {
	list := s.retained
	s.retained = nil
	if err == nil {
		s.attachPending = false
		return nil
	}
	if fatal := s.rejectComposition(err); fatal != nil {
		return fatal
	}
	if err := restore(); err != nil {
		return err
	}
	return redraw(list)
}

func (s *Surface) restoreOpaque() error {
	s.releaseSwapChain()
	return s.createSwapChain(s.width, s.height)
}

// Present hands the back buffer to DXGI, if the surface is on screen.
func (s *Surface) Present() error {
	d := s.driver
	if s.attachPending {
		err := attachBuffer(s.dcompVisual, s.dcompTarget, s.swapChain)
		if err == nil {
			err = chainError("IDCompositionDevice::Commit", d.dcompDevice.commit())
		}
		if err := s.finishAttachment(err, s.restoreOpaque, s.draw); err != nil {
			return err
		}
	}
	if s.swapChain != nil {
		hr := s.swapChain.present(s.syncInterval, 0)
		if hr == dxgiStatusOccluded {
			return nil
		}
		if hr == dxgiErrorDeviceRemoved || hr == dxgiErrorDeviceReset {
			reason := d.device.getDeviceRemovedReason()
			err := fmt.Errorf("d3d11: Present failed (device lost 0x%08x, reason 0x%08x)",
				uint32(hr), uint32(reason))
			return &backend.BackendError{Err: err}
		}
		if hr.failed() {
			return hrError("IDXGISwapChain::Present", hr)
		}
	}
	return nil
}

func (s *Surface) createEffectTarget() (*effectTarget, error) {
	texDesc := d3d11Texture2DDesc{
		Width:      uint32(s.width),
		Height:     uint32(s.height),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFormatR8G8B8A8Unorm,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindRenderTarget | d3d11BindShaderResource,
	}
	tex, err := s.driver.device.createTexture2D(&texDesc, nil)
	if err != nil {
		return nil, err
	}
	rtv, err := s.driver.device.createRenderTargetView(tex)
	if err != nil {
		releaseCOM(&tex)
		return nil, err
	}
	srvDesc := d3d11ShaderResourceViewDesc{
		Format:        dxgiFormatR8G8B8A8Unorm,
		ViewDimension: d3d11SRVDimensionTexture2D,
		U0:            0,
		U1:            1,
	}
	srv, err := s.driver.device.createShaderResourceView(unsafe.Pointer(tex), &srvDesc)
	if err != nil {
		releaseCOM(&rtv)
		releaseCOM(&tex)
		return nil, err
	}
	return &effectTarget{tex: tex, rtv: rtv, srv: srv, width: s.width, height: s.height}, nil
}

func (s *Surface) destroyEffectTarget(t *effectTarget) {
	if t == nil {
		return
	}
	releaseCOM(&t.srv)
	releaseCOM(&t.rtv)
	releaseCOM(&t.tex)
}

func (s *Surface) releaseEffectTargets() {
	s.destroyEffectTarget(s.scratchA)
	s.scratchA = nil
	s.destroyEffectTarget(s.scratchB)
	s.scratchB = nil
	s.destroyEffectTarget(s.sceneTarget)
	s.sceneTarget = nil
	for _, t := range s.layerPool {
		s.destroyEffectTarget(t)
	}
	s.layerPool = s.layerPool[:0]
}

func (s *Surface) ensureEffectTarget(slot **effectTarget) error {
	if *slot != nil && (*slot).width == s.width && (*slot).height == s.height {
		return nil
	}
	s.destroyEffectTarget(*slot)
	*slot = nil
	t, err := s.createEffectTarget()
	if err != nil {
		return err
	}
	*slot = t
	return nil
}

func (s *Surface) acquireLayerTarget() (*effectTarget, error) {
	for len(s.layerPool) > 0 {
		last := len(s.layerPool) - 1
		t := s.layerPool[last]
		s.layerPool = s.layerPool[:last]
		if t.width == s.width && t.height == s.height {
			return t, nil
		}
		s.destroyEffectTarget(t)
	}
	return s.createEffectTarget()
}

func (s *Surface) drawSingleEffect(
	targetRTV *id3d11RenderTargetView,
	srv0, srv1 *id3d11ShaderResourceView,
	instIdx int,
) error {
	d := s.driver
	ctx := d.ctx

	s.frameTexSRVs[0] = d.dummySRV[backend.FormatR8]
	s.frameTexSRVs[1] = d.dummySRV[backend.FormatRGBA8]
	ctx.psSetShaderResources(1, 2, &s.frameTexSRVs[0])

	s.frameRTV[0] = targetRTV
	ctx.omSetRenderTargets(1, &s.frameRTV[0])
	ctx.omSetBlendState(d.replaceBlendState, nil, 0xffffffff)

	if err := ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &s.mapped); err != nil {
		return err
	}
	*(*batchUniform)(s.mapped.PData) = batchUniform{FirstInstance: uint32(instIdx)}
	ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

	if srv0 != nil {
		s.frameTexSRVs[0] = srv0
	}
	if srv1 != nil {
		s.frameTexSRVs[1] = srv1
	}
	ctx.psSetShaderResources(1, 2, &s.frameTexSRVs[0])
	ctx.drawInstanced(quadVertexCount, 1, 0, uint32(instIdx))

	s.frameTexSRVs[0] = d.dummySRV[backend.FormatR8]
	s.frameTexSRVs[1] = d.dummySRV[backend.FormatRGBA8]
	ctx.psSetShaderResources(1, 2, &s.frameTexSRVs[0])
	return nil
}

func (s *Surface) renderEffects(batches []gpubatch.DrawBatch) error {
	if err := s.ensureEffectTarget(&s.scratchA); err != nil {
		return err
	}
	if err := s.ensureEffectTarget(&s.scratchB); err != nil {
		return err
	}
	var mainTarget *effectTarget
	if s.hwnd != 0 {
		if err := s.ensureEffectTarget(&s.sceneTarget); err != nil {
			return err
		}
		mainTarget = s.sceneTarget
	} else {
		mainTarget = &effectTarget{
			tex:    s.offscreenTex,
			rtv:    s.rtv,
			srv:    s.offscreenSRV,
			width:  s.width,
			height: s.height,
		}
	}

	d := s.driver
	ctx := d.ctx

	if s.swapChain != nil && !s.composition && (!s.bgColorSet || s.lastBGColor != s.clearRGBA) {
		_ = s.swapChain.setBackgroundColor(&s.clearRGBA)
		s.lastBGColor = s.clearRGBA
		s.bgColorSet = true
	}

	s.viewport = d3d11Viewport{
		Width:    float32(s.width),
		Height:   float32(s.height),
		MinDepth: 0,
		MaxDepth: 1,
	}
	s.scissor = d3d11Rect{
		Right:  int32(s.width),
		Bottom: int32(s.height),
	}
	ctx.rsSetViewports(1, &s.viewport)
	ctx.rsSetScissorRects(1, &s.scissor)
	ctx.rsSetState(d.rastState)
	ctx.iaSetInputLayout(0)
	ctx.iaSetPrimitiveTopology(d3dPrimitiveTopologyTriangleStrip)
	ctx.vsSetShader(d.vertexShader)
	ctx.psSetShader(d.pixelShader)
	ctx.vsSetConstantBuffers(0, 2, &s.vsCBs[0])
	ctx.psSetConstantBuffers(0, 1, &s.vsCBs[0])
	ctx.psSetSamplers(0, 1, &s.frameSampler[0])

	s.activeLayers = append(s.activeLayers[:0], mainTarget)
	cur := mainTarget
	s.frameRTV[0] = cur.rtv
	ctx.omSetRenderTargets(1, &s.frameRTV[0])
	ctx.clearRenderTargetView(cur.rtv, &s.clearRGBA)
	ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

	var zeroRGBA [4]float32
	for _, step := range s.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			batch := batches[step.BatchIndex]
			if err := ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &s.mapped); err != nil {
				return err
			}
			*(*batchUniform)(s.mapped.PData) = batchUniform{FirstInstance: uint32(batch.First)}
			ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

			s.frameTexSRVs[0] = d.dummySRV[backend.FormatR8]
			s.frameTexSRVs[1] = d.dummySRV[backend.FormatRGBA8]
			if batch.Textured {
				s.frameTexSRVs[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}].srv
			}
			ctx.psSetShaderResources(1, 2, &s.frameTexSRVs[0])
			ctx.drawInstanced(quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))

		case gpubatch.StepBackdropFilter:
			ctx.omSetRenderTargets(0, nil)
			if err := s.drawSingleEffect(s.scratchA.rtv, nil, cur.srv, step.CopyIndex); err != nil {
				return err
			}
			if step.HasBlur {
				if err := s.drawSingleEffect(s.scratchB.rtv, nil, s.scratchA.srv, step.InstanceIndex); err != nil {
					return err
				}
				if err := s.drawSingleEffect(cur.rtv, s.scratchA.srv, s.scratchB.srv, step.InstanceIndex+1); err != nil {
					return err
				}
			} else {
				if err := s.drawSingleEffect(cur.rtv, s.scratchA.srv, nil, step.InstanceIndex); err != nil {
					return err
				}
			}
			ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

		case gpubatch.StepPushLayer:
			layerT, err := s.acquireLayerTarget()
			if err != nil {
				return err
			}
			s.activeLayers = append(s.activeLayers, layerT)
			cur = layerT
			s.frameRTV[0] = cur.rtv
			ctx.omSetRenderTargets(1, &s.frameRTV[0])
			ctx.clearRenderTargetView(cur.rtv, &zeroRGBA)
			ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

		case gpubatch.StepPopLayer:
			if len(s.activeLayers) <= 1 {
				continue
			}
			src := s.activeLayers[len(s.activeLayers)-1]
			s.activeLayers = s.activeLayers[:len(s.activeLayers)-1]
			cur = s.activeLayers[len(s.activeLayers)-1]

			if step.CopyIndex >= 0 {
				ctx.omSetRenderTargets(0, nil)
				if err := s.drawSingleEffect(s.scratchA.rtv, nil, cur.srv, step.CopyIndex); err != nil {
					s.layerPool = append(s.layerPool, src)
					return err
				}
				if err := s.drawSingleEffect(cur.rtv, s.scratchA.srv, src.srv, step.InstanceIndex); err != nil {
					s.layerPool = append(s.layerPool, src)
					return err
				}
			} else {
				s.frameRTV[0] = cur.rtv
				ctx.omSetRenderTargets(1, &s.frameRTV[0])
			}
			s.layerPool = append(s.layerPool, src)
			ctx.omSetBlendState(d.blendState, nil, 0xffffffff)
		}
	}

	for len(s.activeLayers) > 1 {
		last := len(s.activeLayers) - 1
		s.layerPool = append(s.layerPool, s.activeLayers[last])
		s.activeLayers = s.activeLayers[:last]
	}

	if s.hwnd != 0 {
		if err := s.drawSingleEffect(s.rtv, nil, mainTarget.srv, s.batcher.CopyIndex); err != nil {
			return err
		}
	}
	return nil
}

// ReadRGBA copies the offscreen render target into dst as tightly packed RGBA8 bytes.
func (s *Surface) ReadRGBA(dst []byte) error {
	if s == nil || s.closed {
		return errSurfaceClosed
	}
	if s.driver == nil || s.driver.closed {
		return errClosed
	}
	if s.offscreenTex == nil || s.stagingTex == nil {
		return errNoOffscreenTarget
	}
	rowBytes := s.width * 4
	needed := rowBytes * s.height
	if len(dst) < needed {
		return errShortReadback
	}

	ctx := s.driver.ctx
	ctx.copyResource(unsafe.Pointer(s.stagingTex), unsafe.Pointer(s.offscreenTex))

	var mapped d3d11MappedSubresource
	if err := ctx.mapResource(unsafe.Pointer(s.stagingTex), 0, d3d11MapRead, 0, &mapped); err != nil {
		return err
	}
	defer ctx.unmapResource(unsafe.Pointer(s.stagingTex), 0)

	pitch := int(mapped.RowPitch)
	if pitch < rowBytes {
		return fmt.Errorf("d3d11: staging row pitch %d smaller than row width %d", pitch, rowBytes)
	}
	totalSrc := (s.height-1)*pitch + rowBytes
	src := unsafe.Slice((*byte)(mapped.PData), totalSrc)
	if pitch == rowBytes {
		copy(dst[:needed], src[:needed])
	} else {
		for y := range s.height {
			copy(dst[y*rowBytes:(y+1)*rowBytes], src[y*pitch:y*pitch+rowBytes])
		}
	}
	return nil
}

// Close releases per-surface COM resources (swapchain, DirectComposition target
// and visual, offscreen textures, effect targets, and instance buffer) without
// releasing shared Driver state. Close is idempotent.
func (s *Surface) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true

	if s.driver != nil && !s.driver.closed && s.driver.ctx != nil {
		s.driver.ctx.omSetRenderTargets(0, nil)
	}
	s.releaseEffectTargets()
	releaseCOM(&s.rtv)
	releaseCOM(&s.offscreenSRV)
	releaseCOM(&s.stagingTex)
	releaseCOM(&s.offscreenTex)
	if s.dcompVisual != nil {
		_ = s.dcompVisual.setContent(nil)
	}
	if s.dcompTarget != nil {
		_ = s.dcompTarget.setRoot(nil)
	}
	if s.driver != nil && !s.driver.closed && s.driver.dcompDevice != nil {
		_ = s.driver.dcompDevice.commit()
	}
	releaseCOM(&s.dcompVisual)
	releaseCOM(&s.dcompTarget)
	releaseCOM(&s.swapChain)
	releaseCOM(&s.instanceSRV)
	releaseCOM(&s.instanceBuf)
	return nil
}

// Close releases all shared Driver COM objects in reverse creation order.
// Surfaces attached to this Driver should be closed before closing the Driver.
// Close is idempotent.
func (d *Driver) Close() error {
	if d == nil || d.closed {
		return nil
	}
	d.closed = true

	if d.ctx != nil {
		d.ctx.clearState()
		d.ctx.flush()
	}

	for key, page := range d.pages {
		releaseCOM(&page.srv)
		releaseCOM(&page.tex)
		delete(d.pages, key)
	}
	releaseCOM(&d.dummySRV[backend.FormatRGBA8])
	releaseCOM(&d.dummySRV[backend.FormatR8])
	releaseCOM(&d.dummyTex[backend.FormatRGBA8])
	releaseCOM(&d.dummyTex[backend.FormatR8])
	releaseCOM(&d.batchCB)
	releaseCOM(&d.viewportCB)
	releaseCOM(&d.samplerState)
	releaseCOM(&d.rastState)
	releaseCOM(&d.replaceBlendState)
	releaseCOM(&d.blendState)
	releaseCOM(&d.pixelShader)
	releaseCOM(&d.vertexShader)
	releaseCOM(&d.dcompDevice)
	releaseCOM(&d.ctx)
	releaseCOM(&d.device)
	return nil
}
