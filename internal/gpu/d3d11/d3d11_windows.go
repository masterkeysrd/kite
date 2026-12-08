//go:build windows

package d3d11

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"unsafe"

	"github.com/masterkeysrd/kite/internal/gpu"
	gpubatch "github.com/masterkeysrd/kite/internal/gpu/batch"
)

var (
	errClosed             = errors.New("d3d11: driver closed")
	errNilScene           = errors.New("d3d11: nil scene")
	errInvalidAtlasUpload = errors.New("d3d11: invalid atlas upload")
	errShortReadback      = errors.New("d3d11: short RGBA destination")
	errNoOffscreenTarget  = errors.New("d3d11: readback requires offscreen target")
	errNoSwapchain        = errors.New("d3d11: driver has no swapchain")
)

const (
	quadVertexCount     = 4
	minInstanceCapacity = 256
)

type textureKey struct {
	format gpu.TextureFormat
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

// Driver renders ordered 2D GPU scenes with Direct3D 11 onto either an HWND
// DXGI flip-model swapchain or an offscreen RGBA8 texture readable via ReadRGBA.
type Driver struct {
	device *id3d11Device
	ctx    *id3d11DeviceContext

	vertexShader      *id3d11VertexShader
	pixelShader       *id3d11PixelShader
	blendState        *id3d11BlendState
	replaceBlendState *id3d11BlendState
	rastState         *id3d11RasterizerState
	samplerState      *id3d11SamplerState

	viewportCB *id3d11Buffer
	batchCB    *id3d11Buffer

	instanceBuf *id3d11Buffer
	instanceSRV *id3d11ShaderResourceView
	instanceCap int

	dummyTex [2]*id3d11Texture2D
	dummySRV [2]*id3d11ShaderResourceView
	pages    map[textureKey]*atlasPage

	hwnd           uintptr
	transparent    bool
	composition    bool
	swapchainDirty bool
	dcompFailed    bool
	dcompDevice    *idCompositionDevice
	dcompTarget  *idCompositionTarget
	dcompVisual  *idCompositionVisual
	swapChain    *idxgiSwapChain1
	offscreenTex *id3d11Texture2D
	offscreenSRV *id3d11ShaderResourceView
	stagingTex   *id3d11Texture2D
	rtv          *id3d11RenderTargetView

	scratchA     *effectTarget
	scratchB     *effectTarget
	sceneTarget  *effectTarget
	layerPool    []*effectTarget
	activeLayers []*effectTarget

	width  int
	height int

	batcher gpubatch.Batcher

	// Reusable per-frame binding arrays kept on Driver to avoid heap escapes in Render.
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

// NewHWNDDriver creates a Direct3D 11 driver targeting the given Win32 HWND.
// Swapchain creation is deferred until the first Resize call.
func NewHWNDDriver(hwnd uintptr) (*Driver, error) {
	return NewHWNDDriverWithOptions(hwnd, false)
}

// NewHWNDDriverWithOptions creates a Direct3D 11 driver targeting the given
// Win32 HWND. When transparent is true, swapchain creation uses DirectComposition
// with premultiplied alpha so OS backdrops (Mica/Acrylic) show through, falling
// back to a standard HWND swapchain if DirectComposition is unavailable.
func NewHWNDDriverWithOptions(hwnd uintptr, transparent bool) (*Driver, error) {
	if hwnd == 0 {
		return nil, errors.New("d3d11: nil HWND")
	}
	return newDriver(hwnd, transparent, 0, 0, 1)
}

// NewOffscreenDriver creates a Direct3D 11 driver backed by an offscreen RGBA8
// texture that can be read back with ReadRGBA.
func NewOffscreenDriver(widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	return newDriver(0, false, widthPx, heightPx, scaleFactor)
}

func newDriver(hwnd uintptr, transparent bool, widthPx, heightPx int, scaleFactor float32) (*Driver, error) {
	dev, ctx, err := d3d11CreateDevice(d3dDriverTypeHardware, d3d11CreateDeviceBgraSupport)
	if err != nil {
		var warpErr error
		dev, ctx, warpErr = d3d11CreateDevice(d3dDriverTypeWarp, d3d11CreateDeviceBgraSupport)
		if warpErr != nil {
			return nil, fmt.Errorf("d3d11: hardware (%v) and WARP (%w) device creation failed", err, warpErr)
		}
	}

	d := &Driver{
		device:      dev,
		ctx:         ctx,
		hwnd:        hwnd,
		transparent: transparent,
		pages:       make(map[textureKey]*atlasPage),
	}

	if err := d.initPipeline(); err != nil {
		d.Close()
		return nil, err
	}
	if hwnd == 0 {
		if err := d.Resize(widthPx, heightPx, scaleFactor); err != nil {
			d.Close()
			return nil, err
		}
	}
	return d, nil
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
	d.frameSampler[0] = d.samplerState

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
	d.vsCBs[0] = d.viewportCB
	d.vsCBs[1] = d.batchCB

	if err := d.createPlaceholder(gpu.FormatR8, dxgiFormatR8Unorm, []byte{255}); err != nil {
		return err
	}
	if err := d.createPlaceholder(gpu.FormatRGBA8, dxgiFormatR8G8B8A8Unorm, []byte{255, 255, 255, 255}); err != nil {
		return err
	}

	return d.ensureInstanceBuffer(minInstanceCapacity)
}

func (d *Driver) createPlaceholder(format gpu.TextureFormat, dxgiFmt uint32, pixel []byte) error {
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

func (d *Driver) ensureInstanceBuffer(needed int) error {
	if needed <= d.instanceCap && d.instanceBuf != nil && d.instanceSRV != nil {
		return nil
	}
	capacity := max(needed, d.instanceCap*2, minInstanceCapacity)
	stride := uint32(unsafe.Sizeof(gpubatch.Instance{}))
	desc := d3d11BufferDesc{
		ByteWidth:           uint32(capacity) * stride,
		Usage:               d3d11UsageDynamic,
		BindFlags:           d3d11BindShaderResource,
		CPUAccessFlags:      d3d11CPUAccessWrite,
		MiscFlags:           d3d11ResourceMiscBufferStructured,
		StructureByteStride: stride,
	}
	buf, err := d.device.createBuffer(&desc, nil)
	if err != nil {
		return err
	}
	srvDesc := d3d11ShaderResourceViewDesc{
		Format:        dxgiFormatUnknown,
		ViewDimension: d3d11SRVDimensionBuffer,
		U0:            0,
		U1:            uint32(capacity),
	}
	srv, err := d.device.createShaderResourceView(unsafe.Pointer(buf), &srvDesc)
	if err != nil {
		releaseCOM(&buf)
		return err
	}
	releaseCOM(&d.instanceSRV)
	releaseCOM(&d.instanceBuf)
	d.instanceBuf = buf
	d.instanceSRV = srv
	d.instanceCap = capacity
	return nil
}

func (d *Driver) createSwapChain(widthPx, heightPx int) error {
	dxgiDev, err := d.device.queryDXGIDevice()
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

	if d.transparent {
		if d.tryCreateCompositionSwapChain(dxgiDev, factory, widthPx, heightPx) {
			d.dcompFailed = false
			return nil
		}
		d.dcompFailed = true
	}

	type candidate struct {
		swapEffect uint32
		scaling    uint32
	}
	candidates := [...]candidate{
		{dxgiSwapEffectFlipDiscard, dxgiScalingNone},
		{dxgiSwapEffectFlipDiscard, dxgiScalingStretch},
		{dxgiSwapEffectFlipSequential, dxgiScalingNone},
		{dxgiSwapEffectFlipSequential, dxgiScalingStretch},
	}

	var sc *idxgiSwapChain1
	var lastHR hresult
	for _, c := range candidates {
		desc := dxgiSwapChainDesc1{
			Width:       uint32(widthPx),
			Height:      uint32(heightPx),
			Format:      dxgiFormatB8G8R8A8Unorm,
			SampleDesc:  dxgiSampleDesc{Count: 1},
			BufferUsage: dxgiUsageRenderTargetOutput,
			BufferCount: 2,
			Scaling:     c.scaling,
			SwapEffect:  c.swapEffect,
			AlphaMode:   dxgiAlphaModeIgnore,
		}
		sc, lastHR = factory.createSwapChainForHwnd(d.device, d.hwnd, &desc)
		if sc != nil {
			break
		}
	}
	if sc == nil {
		return hrError("IDXGIFactory2::CreateSwapChainForHwnd", lastHR)
	}

	if err := factory.makeWindowAssociation(d.hwnd, dxgiMWANoAltEnter); err != nil {
		releaseCOM(&sc)
		return err
	}

	rtv, err := d.createSwapChainRTV(sc)
	if err != nil {
		releaseCOM(&sc)
		return err
	}
	d.swapChain = sc
	d.rtv = rtv
	d.composition = false
	d.bgColorSet = false
	return nil
}

func (d *Driver) tryCreateCompositionSwapChain(dxgiDev *idxgiDevice, factory *idxgiFactory2, widthPx, heightPx int) bool {
	dcompDev, err := dcompCreateDevice(dxgiDev)
	if err != nil {
		return false
	}
	dcompTarget, err := dcompDev.createTargetForHwnd(d.hwnd, true)
	if err != nil {
		releaseCOM(&dcompDev)
		return false
	}
	dcompVisual, err := dcompDev.createVisual()
	if err != nil {
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}

	swapEffects := [...]uint32{
		dxgiSwapEffectFlipDiscard,
		dxgiSwapEffectFlipSequential,
	}
	var sc *idxgiSwapChain1
	for _, effect := range swapEffects {
		desc := dxgiSwapChainDesc1{
			Width:       uint32(widthPx),
			Height:      uint32(heightPx),
			Format:      dxgiFormatB8G8R8A8Unorm,
			SampleDesc:  dxgiSampleDesc{Count: 1},
			BufferUsage: dxgiUsageRenderTargetOutput,
			BufferCount: 2,
			Scaling:     dxgiScalingStretch,
			SwapEffect:  effect,
			AlphaMode:   dxgiAlphaModePremultiplied,
		}
		sc, _ = factory.createSwapChainForComposition(d.device, &desc)
		if sc != nil {
			break
		}
	}
	if sc == nil {
		releaseCOM(&dcompVisual)
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}

	if err := dcompVisual.setContent(unsafe.Pointer(sc)); err != nil {
		releaseCOM(&sc)
		releaseCOM(&dcompVisual)
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}
	if err := dcompTarget.setRoot(dcompVisual); err != nil {
		_ = dcompVisual.setContent(nil)
		releaseCOM(&sc)
		releaseCOM(&dcompVisual)
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}
	if err := dcompDev.commit(); err != nil {
		_ = dcompVisual.setContent(nil)
		_ = dcompTarget.setRoot(nil)
		releaseCOM(&sc)
		releaseCOM(&dcompVisual)
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}

	rtv, err := d.createSwapChainRTV(sc)
	if err != nil {
		_ = dcompVisual.setContent(nil)
		_ = dcompTarget.setRoot(nil)
		_ = dcompDev.commit()
		releaseCOM(&sc)
		releaseCOM(&dcompVisual)
		releaseCOM(&dcompTarget)
		releaseCOM(&dcompDev)
		return false
	}

	_ = factory.makeWindowAssociation(d.hwnd, dxgiMWANoAltEnter)
	d.dcompDevice = dcompDev
	d.dcompTarget = dcompTarget
	d.dcompVisual = dcompVisual
	d.swapChain = sc
	d.rtv = rtv
	d.composition = true
	d.bgColorSet = false
	return true
}

func (d *Driver) createSwapChainRTV(sc *idxgiSwapChain1) (*id3d11RenderTargetView, error) {
	backBuf, err := sc.getBufferTexture2D(0)
	if err != nil {
		return nil, err
	}
	defer releaseCOM(&backBuf)
	return d.device.createRenderTargetView(backBuf)
}

// SetTransparent toggles whether the HWND swapchain should use DirectComposition
// with premultiplied alpha so Windows 11 DWM backdrops (Mica/Acrylic) show through.
func (d *Driver) SetTransparent(transparent bool) {
	if d == nil || d.closed || d.hwnd == 0 {
		return
	}
	if transparent {
		d.transparent = true
		if d.swapChain != nil && !d.composition && !d.dcompFailed {
			d.swapchainDirty = true
		}
		return
	}
	d.transparent = false
}

// SupportsTransparent reports whether DirectComposition premultiplied-alpha
// presentation is available for this HWND.
func (d *Driver) SupportsTransparent() bool {
	if d == nil || d.closed || d.hwnd == 0 {
		return false
	}
	if d.composition {
		return true
	}
	if d.dcompFailed {
		return false
	}
	return procDCompCreateDevice.Find() == nil
}

func (d *Driver) releaseSwapChain() {
	if d.ctx != nil {
		d.ctx.omSetRenderTargets(0, nil)
	}
	releaseCOM(&d.rtv)
	if d.dcompVisual != nil {
		_ = d.dcompVisual.setContent(nil)
	}
	if d.dcompTarget != nil {
		_ = d.dcompTarget.setRoot(nil)
	}
	if d.dcompDevice != nil {
		_ = d.dcompDevice.commit()
	}
	releaseCOM(&d.swapChain)
	releaseCOM(&d.dcompVisual)
	releaseCOM(&d.dcompTarget)
	releaseCOM(&d.dcompDevice)
	d.composition = false
	d.bgColorSet = false
}

// Resize creates or resizes the swapchain or offscreen render target.
func (d *Driver) Resize(widthPx, heightPx int, scaleFactor float32) error {
	if d.closed {
		return errClosed
	}
	if widthPx <= 0 || heightPx <= 0 || scaleFactor <= 0 ||
		math.IsNaN(float64(scaleFactor)) || math.IsInf(float64(scaleFactor), 0) {
		return errors.New("d3d11: invalid target dimensions or scale")
	}

	if d.hwnd != 0 {
		if d.swapchainDirty {
			d.releaseSwapChain()
			d.swapchainDirty = false
		}
		if d.swapChain == nil {
			if err := d.createSwapChain(widthPx, heightPx); err != nil {
				return err
			}
			d.width, d.height = widthPx, heightPx
			return nil
		}
		if d.width == widthPx && d.height == heightPx {
			return nil
		}
		d.ctx.omSetRenderTargets(0, nil)
		releaseCOM(&d.rtv)
		if err := d.swapChain.resizeBuffers(0, uint32(widthPx), uint32(heightPx), dxgiFormatUnknown, 0); err != nil {
			return err
		}
		rtv, err := d.createSwapChainRTV(d.swapChain)
		if err != nil {
			return err
		}
		d.rtv = rtv
		if d.composition && d.dcompDevice != nil {
			_ = d.dcompDevice.commit()
		}
		if d.width != widthPx || d.height != heightPx {
			d.releaseEffectTargets()
		}
		d.width, d.height = widthPx, heightPx
		return nil
	}

	if d.offscreenTex != nil && d.width == widthPx && d.height == heightPx {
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
	colorTex, err := d.device.createTexture2D(&texDesc, nil)
	if err != nil {
		return err
	}
	rtv, err := d.device.createRenderTargetView(colorTex)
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
	offscreenSRV, err := d.device.createShaderResourceView(unsafe.Pointer(colorTex), &srvDesc)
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
	stagingTex, err := d.device.createTexture2D(&stagingDesc, nil)
	if err != nil {
		releaseCOM(&offscreenSRV)
		releaseCOM(&rtv)
		releaseCOM(&colorTex)
		return err
	}

	d.ctx.omSetRenderTargets(0, nil)
	d.releaseEffectTargets()
	releaseCOM(&d.offscreenSRV)
	releaseCOM(&d.rtv)
	releaseCOM(&d.offscreenTex)
	releaseCOM(&d.stagingTex)
	d.offscreenTex = colorTex
	d.offscreenSRV = offscreenSRV
	d.rtv = rtv
	d.stagingTex = stagingTex
	d.width, d.height = widthPx, heightPx
	return nil
}

func dxgiAtlasFormat(f gpu.TextureFormat) uint32 {
	if f == gpu.FormatRGBA8 {
		return dxgiFormatR8G8B8A8Unorm
	}
	return dxgiFormatR8Unorm
}

// UploadAtlas validates and uploads glyph and image atlas sub-rectangles.
func (d *Driver) UploadAtlas(uploads []gpu.AtlasUpload) error {
	if d.closed {
		return errClosed
	}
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

// Render records and submits one frame for scene.
func (d *Driver) Render(scene *gpu.Scene) error {
	if d.closed {
		return errClosed
	}
	if scene == nil {
		return errNilScene
	}
	if d.hwnd != 0 && d.swapchainDirty && d.width > 0 && d.height > 0 {
		d.releaseSwapChain()
		d.swapchainDirty = false
		if err := d.createSwapChain(d.width, d.height); err != nil {
			return err
		}
	}
	if d.hwnd != 0 && (d.swapChain == nil || d.rtv == nil) {
		return errNoSwapchain
	}
	if d.hwnd == 0 && (d.offscreenTex == nil || d.rtv == nil) {
		return errNoOffscreenTarget
	}

	batches := d.batcher.Build(scene)
	for _, batch := range batches {
		if batch.Textured && d.pages[textureKey{batch.Format, batch.Page}] == nil {
			return fmt.Errorf("d3d11: atlas page %d format %d not uploaded", batch.Page, batch.Format)
		}
	}

	if err := d.ctx.mapResource(unsafe.Pointer(d.viewportCB), 0, d3d11MapWriteDiscard, 0, &d.mapped); err != nil {
		return err
	}
	vp := scene.Viewport()
	*(*gpubatch.ViewportUniform)(d.mapped.PData) = gpubatch.ViewportUniform{
		Size:  [2]float32{vp.Width, vp.Height},
		Scale: scene.ScaleFactor(),
	}
	d.ctx.unmapResource(unsafe.Pointer(d.viewportCB), 0)

	instances := d.batcher.Instances
	if len(instances) > 0 {
		if err := d.ensureInstanceBuffer(len(instances)); err != nil {
			return err
		}
		if err := d.ctx.mapResource(unsafe.Pointer(d.instanceBuf), 0, d3d11MapWriteDiscard, 0, &d.mapped); err != nil {
			return err
		}
		copy(unsafe.Slice((*gpubatch.Instance)(d.mapped.PData), len(instances)), instances)
		d.ctx.unmapResource(unsafe.Pointer(d.instanceBuf), 0)
	}

	d.frameInstanceSRV[0] = d.instanceSRV
	d.ctx.vsSetShaderResources(0, 1, &d.frameInstanceSRV[0])
	d.ctx.psSetShaderResources(0, 1, &d.frameInstanceSRV[0])

	if scene.HasEffects() {
		if err := d.renderEffects(scene, batches); err != nil {
			return err
		}
	} else {
		d.frameRTV[0] = d.rtv
		d.ctx.omSetRenderTargets(1, &d.frameRTV[0])

		clear := scene.ClearColor().Premultiplied()
		d.clearRGBA = [4]float32{clear.R, clear.G, clear.B, clear.A}
		if d.swapChain != nil && !d.composition && (!d.bgColorSet || d.lastBGColor != d.clearRGBA) {
			_ = d.swapChain.setBackgroundColor(&d.clearRGBA)
			d.lastBGColor = d.clearRGBA
			d.bgColorSet = true
		}
		d.ctx.clearRenderTargetView(d.rtv, &d.clearRGBA)

		d.viewport = d3d11Viewport{
			Width:    float32(d.width),
			Height:   float32(d.height),
			MinDepth: 0,
			MaxDepth: 1,
		}
		d.scissor = d3d11Rect{
			Right:  int32(d.width),
			Bottom: int32(d.height),
		}
		d.ctx.rsSetViewports(1, &d.viewport)
		d.ctx.rsSetScissorRects(1, &d.scissor)
		d.ctx.rsSetState(d.rastState)
		d.ctx.omSetBlendState(d.blendState, nil, 0xffffffff)
		d.ctx.iaSetInputLayout(0)
		d.ctx.iaSetPrimitiveTopology(d3dPrimitiveTopologyTriangleStrip)
		d.ctx.vsSetShader(d.vertexShader)
		d.ctx.psSetShader(d.pixelShader)
		d.ctx.vsSetConstantBuffers(0, 2, &d.vsCBs[0])
		d.ctx.psSetConstantBuffers(0, 1, &d.vsCBs[0])
		d.ctx.psSetSamplers(0, 1, &d.frameSampler[0])

		for _, batch := range batches {
			if err := d.ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &d.mapped); err != nil {
				return err
			}
			*(*batchUniform)(d.mapped.PData) = batchUniform{
				FirstInstance: uint32(batch.First),
			}
			d.ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

			d.frameTexSRVs[0] = d.dummySRV[gpu.FormatR8]
			d.frameTexSRVs[1] = d.dummySRV[gpu.FormatRGBA8]
			if batch.Textured {
				d.frameTexSRVs[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}].srv
			}
			d.ctx.psSetShaderResources(1, 2, &d.frameTexSRVs[0])
			d.ctx.drawInstanced(quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))
		}
	}

	if d.swapChain != nil {
		hr := d.swapChain.present(1, 0)
		if hr == dxgiStatusOccluded {
			return nil
		}
		if hr == dxgiErrorDeviceRemoved || hr == dxgiErrorDeviceReset {
			reason := d.device.getDeviceRemovedReason()
			return fmt.Errorf("d3d11: Present failed (device lost 0x%08x, reason 0x%08x)", uint32(hr), uint32(reason))
		}
		if hr.failed() {
			return hrError("IDXGISwapChain::Present", hr)
		}
	}
	return nil
}

func (d *Driver) createEffectTarget() (*effectTarget, error) {
	texDesc := d3d11Texture2DDesc{
		Width:      uint32(d.width),
		Height:     uint32(d.height),
		MipLevels:  1,
		ArraySize:  1,
		Format:     dxgiFormatR8G8B8A8Unorm,
		SampleDesc: dxgiSampleDesc{Count: 1},
		Usage:      d3d11UsageDefault,
		BindFlags:  d3d11BindRenderTarget | d3d11BindShaderResource,
	}
	tex, err := d.device.createTexture2D(&texDesc, nil)
	if err != nil {
		return nil, err
	}
	rtv, err := d.device.createRenderTargetView(tex)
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
	srv, err := d.device.createShaderResourceView(unsafe.Pointer(tex), &srvDesc)
	if err != nil {
		releaseCOM(&rtv)
		releaseCOM(&tex)
		return nil, err
	}
	return &effectTarget{tex: tex, rtv: rtv, srv: srv, width: d.width, height: d.height}, nil
}

func (d *Driver) destroyEffectTarget(t *effectTarget) {
	if t == nil {
		return
	}
	releaseCOM(&t.srv)
	releaseCOM(&t.rtv)
	releaseCOM(&t.tex)
}

func (d *Driver) releaseEffectTargets() {
	d.destroyEffectTarget(d.scratchA)
	d.scratchA = nil
	d.destroyEffectTarget(d.scratchB)
	d.scratchB = nil
	d.destroyEffectTarget(d.sceneTarget)
	d.sceneTarget = nil
	for _, t := range d.layerPool {
		d.destroyEffectTarget(t)
	}
	d.layerPool = d.layerPool[:0]
}

func (d *Driver) ensureEffectTarget(slot **effectTarget) error {
	if *slot != nil && (*slot).width == d.width && (*slot).height == d.height {
		return nil
	}
	d.destroyEffectTarget(*slot)
	*slot = nil
	t, err := d.createEffectTarget()
	if err != nil {
		return err
	}
	*slot = t
	return nil
}

func (d *Driver) acquireLayerTarget() (*effectTarget, error) {
	for len(d.layerPool) > 0 {
		last := len(d.layerPool) - 1
		t := d.layerPool[last]
		d.layerPool = d.layerPool[:last]
		if t.width == d.width && t.height == d.height {
			return t, nil
		}
		d.destroyEffectTarget(t)
	}
	return d.createEffectTarget()
}

func (d *Driver) drawSingleEffect(
	targetRTV *id3d11RenderTargetView,
	srv0, srv1 *id3d11ShaderResourceView,
	instIdx int,
) error {
	d.frameTexSRVs[0] = d.dummySRV[gpu.FormatR8]
	d.frameTexSRVs[1] = d.dummySRV[gpu.FormatRGBA8]
	d.ctx.psSetShaderResources(1, 2, &d.frameTexSRVs[0])

	d.frameRTV[0] = targetRTV
	d.ctx.omSetRenderTargets(1, &d.frameRTV[0])
	d.ctx.omSetBlendState(d.replaceBlendState, nil, 0xffffffff)

	if err := d.ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &d.mapped); err != nil {
		return err
	}
	*(*batchUniform)(d.mapped.PData) = batchUniform{FirstInstance: uint32(instIdx)}
	d.ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

	if srv0 != nil {
		d.frameTexSRVs[0] = srv0
	}
	if srv1 != nil {
		d.frameTexSRVs[1] = srv1
	}
	d.ctx.psSetShaderResources(1, 2, &d.frameTexSRVs[0])
	d.ctx.drawInstanced(quadVertexCount, 1, 0, uint32(instIdx))

	d.frameTexSRVs[0] = d.dummySRV[gpu.FormatR8]
	d.frameTexSRVs[1] = d.dummySRV[gpu.FormatRGBA8]
	d.ctx.psSetShaderResources(1, 2, &d.frameTexSRVs[0])
	return nil
}

func (d *Driver) renderEffects(scene *gpu.Scene, batches []gpubatch.DrawBatch) error {
	if err := d.ensureEffectTarget(&d.scratchA); err != nil {
		return err
	}
	if err := d.ensureEffectTarget(&d.scratchB); err != nil {
		return err
	}
	var mainTarget *effectTarget
	if d.hwnd != 0 {
		if err := d.ensureEffectTarget(&d.sceneTarget); err != nil {
			return err
		}
		mainTarget = d.sceneTarget
	} else {
		mainTarget = &effectTarget{
			tex:    d.offscreenTex,
			rtv:    d.rtv,
			srv:    d.offscreenSRV,
			width:  d.width,
			height: d.height,
		}
	}

	clear := scene.ClearColor().Premultiplied()
	d.clearRGBA = [4]float32{clear.R, clear.G, clear.B, clear.A}
	if d.swapChain != nil && !d.composition && (!d.bgColorSet || d.lastBGColor != d.clearRGBA) {
		_ = d.swapChain.setBackgroundColor(&d.clearRGBA)
		d.lastBGColor = d.clearRGBA
		d.bgColorSet = true
	}

	d.viewport = d3d11Viewport{
		Width:    float32(d.width),
		Height:   float32(d.height),
		MinDepth: 0,
		MaxDepth: 1,
	}
	d.scissor = d3d11Rect{
		Right:  int32(d.width),
		Bottom: int32(d.height),
	}
	d.ctx.rsSetViewports(1, &d.viewport)
	d.ctx.rsSetScissorRects(1, &d.scissor)
	d.ctx.rsSetState(d.rastState)
	d.ctx.iaSetInputLayout(0)
	d.ctx.iaSetPrimitiveTopology(d3dPrimitiveTopologyTriangleStrip)
	d.ctx.vsSetShader(d.vertexShader)
	d.ctx.psSetShader(d.pixelShader)
	d.ctx.vsSetConstantBuffers(0, 2, &d.vsCBs[0])
	d.ctx.psSetConstantBuffers(0, 1, &d.vsCBs[0])
	d.ctx.psSetSamplers(0, 1, &d.frameSampler[0])

	d.activeLayers = append(d.activeLayers[:0], mainTarget)
	cur := mainTarget
	d.frameRTV[0] = cur.rtv
	d.ctx.omSetRenderTargets(1, &d.frameRTV[0])
	d.ctx.clearRenderTargetView(cur.rtv, &d.clearRGBA)
	d.ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

	var zeroRGBA [4]float32
	for _, step := range d.batcher.Steps {
		switch step.Kind {
		case gpubatch.StepDraw:
			batch := batches[step.BatchIndex]
			if err := d.ctx.mapResource(unsafe.Pointer(d.batchCB), 0, d3d11MapWriteDiscard, 0, &d.mapped); err != nil {
				return err
			}
			*(*batchUniform)(d.mapped.PData) = batchUniform{FirstInstance: uint32(batch.First)}
			d.ctx.unmapResource(unsafe.Pointer(d.batchCB), 0)

			d.frameTexSRVs[0] = d.dummySRV[gpu.FormatR8]
			d.frameTexSRVs[1] = d.dummySRV[gpu.FormatRGBA8]
			if batch.Textured {
				d.frameTexSRVs[batch.Format] = d.pages[textureKey{batch.Format, batch.Page}].srv
			}
			d.ctx.psSetShaderResources(1, 2, &d.frameTexSRVs[0])
			d.ctx.drawInstanced(quadVertexCount, uint32(batch.Count), 0, uint32(batch.First))

		case gpubatch.StepBackdropFilter:
			d.ctx.omSetRenderTargets(0, nil)
			if err := d.drawSingleEffect(d.scratchA.rtv, nil, cur.srv, step.CopyIndex); err != nil {
				return err
			}
			if step.HasBlur {
				if err := d.drawSingleEffect(d.scratchB.rtv, nil, d.scratchA.srv, step.InstanceIndex); err != nil {
					return err
				}
				if err := d.drawSingleEffect(cur.rtv, d.scratchA.srv, d.scratchB.srv, step.InstanceIndex+1); err != nil {
					return err
				}
			} else {
				if err := d.drawSingleEffect(cur.rtv, d.scratchA.srv, nil, step.InstanceIndex); err != nil {
					return err
				}
			}
			d.ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

		case gpubatch.StepPushBlend:
			layerT, err := d.acquireLayerTarget()
			if err != nil {
				return err
			}
			d.activeLayers = append(d.activeLayers, layerT)
			cur = layerT
			d.frameRTV[0] = cur.rtv
			d.ctx.omSetRenderTargets(1, &d.frameRTV[0])
			d.ctx.clearRenderTargetView(cur.rtv, &zeroRGBA)
			d.ctx.omSetBlendState(d.blendState, nil, 0xffffffff)

		case gpubatch.StepPopBlend:
			if len(d.activeLayers) <= 1 {
				continue
			}
			src := d.activeLayers[len(d.activeLayers)-1]
			d.activeLayers = d.activeLayers[:len(d.activeLayers)-1]
			cur = d.activeLayers[len(d.activeLayers)-1]

			if step.CopyIndex >= 0 {
				d.ctx.omSetRenderTargets(0, nil)
				if err := d.drawSingleEffect(d.scratchA.rtv, nil, cur.srv, step.CopyIndex); err != nil {
					d.layerPool = append(d.layerPool, src)
					return err
				}
				if err := d.drawSingleEffect(cur.rtv, d.scratchA.srv, src.srv, step.InstanceIndex); err != nil {
					d.layerPool = append(d.layerPool, src)
					return err
				}
			} else {
				d.frameRTV[0] = cur.rtv
				d.ctx.omSetRenderTargets(1, &d.frameRTV[0])
			}
			d.layerPool = append(d.layerPool, src)
			d.ctx.omSetBlendState(d.blendState, nil, 0xffffffff)
		}
	}

	for len(d.activeLayers) > 1 {
		last := len(d.activeLayers) - 1
		d.layerPool = append(d.layerPool, d.activeLayers[last])
		d.activeLayers = d.activeLayers[:last]
	}

	if d.hwnd != 0 {
		if err := d.drawSingleEffect(d.rtv, nil, mainTarget.srv, d.batcher.CopyIndex); err != nil {
			return err
		}
	}
	return nil
}

// ReadRGBA copies the offscreen render target into dst as tightly packed RGBA8 bytes.
func (d *Driver) ReadRGBA(dst []byte) error {
	if d.closed {
		return errClosed
	}
	if d.offscreenTex == nil || d.stagingTex == nil {
		return errNoOffscreenTarget
	}
	rowBytes := d.width * 4
	needed := rowBytes * d.height
	if len(dst) < needed {
		return errShortReadback
	}

	d.ctx.copyResource(unsafe.Pointer(d.stagingTex), unsafe.Pointer(d.offscreenTex))

	var mapped d3d11MappedSubresource
	if err := d.ctx.mapResource(unsafe.Pointer(d.stagingTex), 0, d3d11MapRead, 0, &mapped); err != nil {
		return err
	}
	defer d.ctx.unmapResource(unsafe.Pointer(d.stagingTex), 0)

	pitch := int(mapped.RowPitch)
	if pitch < rowBytes {
		return fmt.Errorf("d3d11: staging row pitch %d smaller than row width %d", pitch, rowBytes)
	}
	totalSrc := (d.height-1)*pitch + rowBytes
	src := unsafe.Slice((*byte)(mapped.PData), totalSrc)
	if pitch == rowBytes {
		copy(dst[:needed], src[:needed])
	} else {
		for y := range d.height {
			copy(dst[y*rowBytes:(y+1)*rowBytes], src[y*pitch:y*pitch+rowBytes])
		}
	}
	return nil
}

// Close releases all owned COM objects in reverse creation order. Close is idempotent.
func (d *Driver) Close() error {
	if d.closed {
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
	releaseCOM(&d.instanceSRV)
	releaseCOM(&d.instanceBuf)
	releaseCOM(&d.dummySRV[gpu.FormatRGBA8])
	releaseCOM(&d.dummySRV[gpu.FormatR8])
	releaseCOM(&d.dummyTex[gpu.FormatRGBA8])
	releaseCOM(&d.dummyTex[gpu.FormatR8])
	releaseCOM(&d.rtv)
	releaseCOM(&d.offscreenSRV)
	releaseCOM(&d.stagingTex)
	releaseCOM(&d.offscreenTex)
	d.releaseEffectTargets()
	if d.dcompVisual != nil {
		_ = d.dcompVisual.setContent(nil)
	}
	if d.dcompTarget != nil {
		_ = d.dcompTarget.setRoot(nil)
	}
	if d.dcompDevice != nil {
		_ = d.dcompDevice.commit()
	}
	releaseCOM(&d.dcompVisual)
	releaseCOM(&d.dcompTarget)
	releaseCOM(&d.dcompDevice)
	releaseCOM(&d.swapChain)
	releaseCOM(&d.batchCB)
	releaseCOM(&d.viewportCB)
	releaseCOM(&d.samplerState)
	releaseCOM(&d.rastState)
	releaseCOM(&d.replaceBlendState)
	releaseCOM(&d.blendState)
	releaseCOM(&d.pixelShader)
	releaseCOM(&d.vertexShader)
	releaseCOM(&d.ctx)
	releaseCOM(&d.device)
	return nil
}
