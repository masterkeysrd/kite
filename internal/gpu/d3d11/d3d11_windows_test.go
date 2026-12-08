//go:build windows

package d3d11

import (
	"bytes"
	"errors"
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

var (
	bounds     = gputest.Rect
	mixedScene = gputest.MixedScene
)

func TestCOMStructSizes(t *testing.T) {
	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"guid", unsafe.Sizeof(guid{}), 16},
		{"dxgiSampleDesc", unsafe.Sizeof(dxgiSampleDesc{}), 8},
		{"dxgiSwapChainDesc1", unsafe.Sizeof(dxgiSwapChainDesc1{}), 48},
		{"d3d11BufferDesc", unsafe.Sizeof(d3d11BufferDesc{}), 24},
		{"d3d11Texture2DDesc", unsafe.Sizeof(d3d11Texture2DDesc{}), 44},
		{"d3d11SubresourceData", unsafe.Sizeof(d3d11SubresourceData{}), 16},
		{"d3d11MappedSubresource", unsafe.Sizeof(d3d11MappedSubresource{}), 16},
		{"d3d11ShaderResourceViewDesc", unsafe.Sizeof(d3d11ShaderResourceViewDesc{}), 24},
		{"d3d11RenderTargetBlendDesc", unsafe.Sizeof(d3d11RenderTargetBlendDesc{}), 32},
		{"d3d11BlendDesc", unsafe.Sizeof(d3d11BlendDesc{}), 264},
		{"d3d11RasterizerDesc", unsafe.Sizeof(d3d11RasterizerDesc{}), 40},
		{"d3d11SamplerDesc", unsafe.Sizeof(d3d11SamplerDesc{}), 52},
		{"d3d11Viewport", unsafe.Sizeof(d3d11Viewport{}), 24},
		{"d3d11Rect", unsafe.Sizeof(d3d11Rect{}), 16},
		{"d3d11Box", unsafe.Sizeof(d3d11Box{}), 24},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("sizeof(%s) = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestCOMVTableSlots(t *testing.T) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	slot := func(offset uintptr) uintptr { return offset / ptrSize }

	checks := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"IUnknown::QueryInterface", slot(unsafe.Offsetof(iUnknownVTable{}.QueryInterface)), 0},
		{"IUnknown::AddRef", slot(unsafe.Offsetof(iUnknownVTable{}.AddRef)), 1},
		{"IUnknown::Release", slot(unsafe.Offsetof(iUnknownVTable{}.Release)), 2},

		{"ID3DBlob::GetBufferPointer", slot(unsafe.Offsetof(id3dBlobVTable{}.GetBufferPointer)), 3},
		{"ID3DBlob::GetBufferSize", slot(unsafe.Offsetof(id3dBlobVTable{}.GetBufferSize)), 4},

		{"IDXGIDevice::GetParent", slot(unsafe.Offsetof(idxgiDeviceVTable{}.GetParent)), 6},
		{"IDXGIDevice::GetAdapter", slot(unsafe.Offsetof(idxgiDeviceVTable{}.GetAdapter)), 7},
		{"IDXGIDevice::GetGPUThreadPriority", slot(unsafe.Offsetof(idxgiDeviceVTable{}.GetGPUThreadPriority)), 11},

		{"IDXGIAdapter::GetParent", slot(unsafe.Offsetof(idxgiAdapterVTable{}.GetParent)), 6},
		{"IDXGIAdapter::EnumOutputs", slot(unsafe.Offsetof(idxgiAdapterVTable{}.EnumOutputs)), 7},
		{"IDXGIAdapter::CheckInterfaceSupport", slot(unsafe.Offsetof(idxgiAdapterVTable{}.CheckInterfaceSupport)), 9},

		{"IDXGIFactory2::MakeWindowAssociation", slot(unsafe.Offsetof(idxgiFactory2VTable{}.MakeWindowAssociation)), 8},
		{"IDXGIFactory2::CreateSwapChain", slot(unsafe.Offsetof(idxgiFactory2VTable{}.CreateSwapChain)), 10},
		{"IDXGIFactory2::EnumAdapters1", slot(unsafe.Offsetof(idxgiFactory2VTable{}.EnumAdapters1)), 12},
		{"IDXGIFactory2::IsWindowedStereoEnabled", slot(unsafe.Offsetof(idxgiFactory2VTable{}.IsWindowedStereoEnabled)), 14},
		{"IDXGIFactory2::CreateSwapChainForHwnd", slot(unsafe.Offsetof(idxgiFactory2VTable{}.CreateSwapChainForHwnd)), 15},
		{"IDXGIFactory2::CreateSwapChainForComposition", slot(unsafe.Offsetof(idxgiFactory2VTable{}.CreateSwapChainForComposition)), 24},

		{"IDXGISwapChain1::GetDevice", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.GetDevice)), 7},
		{"IDXGISwapChain1::Present", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.Present)), 8},
		{"IDXGISwapChain1::GetBuffer", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.GetBuffer)), 9},
		{"IDXGISwapChain1::ResizeBuffers", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.ResizeBuffers)), 13},
		{"IDXGISwapChain1::GetLastPresentCount", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.GetLastPresentCount)), 17},
		{"IDXGISwapChain1::GetDesc1", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.GetDesc1)), 18},
		{"IDXGISwapChain1::Present1", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.Present1)), 22},
		{"IDXGISwapChain1::GetRotation", slot(unsafe.Offsetof(idxgiSwapChain1VTable{}.GetRotation)), 28},

		{"ID3D11Device::CreateBuffer", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateBuffer)), 3},
		{"ID3D11Device::CreateTexture2D", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateTexture2D)), 5},
		{"ID3D11Device::CreateShaderResourceView", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateShaderResourceView)), 7},
		{"ID3D11Device::CreateRenderTargetView", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateRenderTargetView)), 9},
		{"ID3D11Device::CreateVertexShader", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateVertexShader)), 12},
		{"ID3D11Device::CreatePixelShader", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreatePixelShader)), 15},
		{"ID3D11Device::CreateBlendState", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateBlendState)), 20},
		{"ID3D11Device::CreateRasterizerState", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateRasterizerState)), 22},
		{"ID3D11Device::CreateSamplerState", slot(unsafe.Offsetof(id3d11DeviceVTable{}.CreateSamplerState)), 23},
		{"ID3D11Device::GetDeviceRemovedReason", slot(unsafe.Offsetof(id3d11DeviceVTable{}.GetDeviceRemovedReason)), 39},
		{"ID3D11Device::GetImmediateContext", slot(unsafe.Offsetof(id3d11DeviceVTable{}.GetImmediateContext)), 40},
		{"ID3D11Device::GetExceptionMode", slot(unsafe.Offsetof(id3d11DeviceVTable{}.GetExceptionMode)), 42},

		{"ID3D11DeviceContext::GetDevice", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.GetDevice)), 3},
		{"ID3D11DeviceContext::SetPrivateDataInterface", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.SetPrivateDataInterface)), 6},
		{"ID3D11DeviceContext::VSSetConstantBuffers", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.VSSetConstantBuffers)), 7},
		{"ID3D11DeviceContext::PSSetShaderResources", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.PSSetShaderResources)), 8},
		{"ID3D11DeviceContext::PSSetShader", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.PSSetShader)), 9},
		{"ID3D11DeviceContext::PSSetSamplers", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.PSSetSamplers)), 10},
		{"ID3D11DeviceContext::VSSetShader", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.VSSetShader)), 11},
		{"ID3D11DeviceContext::Map", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.Map)), 14},
		{"ID3D11DeviceContext::Unmap", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.Unmap)), 15},
		{"ID3D11DeviceContext::PSSetConstantBuffers", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.PSSetConstantBuffers)), 16},
		{"ID3D11DeviceContext::IASetInputLayout", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.IASetInputLayout)), 17},
		{"ID3D11DeviceContext::DrawInstanced", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.DrawInstanced)), 21},
		{"ID3D11DeviceContext::IASetPrimitiveTopology", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.IASetPrimitiveTopology)), 24},
		{"ID3D11DeviceContext::VSSetShaderResources", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.VSSetShaderResources)), 25},
		{"ID3D11DeviceContext::OMSetRenderTargets", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.OMSetRenderTargets)), 33},
		{"ID3D11DeviceContext::OMSetBlendState", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.OMSetBlendState)), 35},
		{"ID3D11DeviceContext::RSSetState", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.RSSetState)), 43},
		{"ID3D11DeviceContext::RSSetViewports", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.RSSetViewports)), 44},
		{"ID3D11DeviceContext::RSSetScissorRects", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.RSSetScissorRects)), 45},
		{"ID3D11DeviceContext::CopyResource", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.CopyResource)), 47},
		{"ID3D11DeviceContext::UpdateSubresource", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.UpdateSubresource)), 48},
		{"ID3D11DeviceContext::ClearRenderTargetView", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.ClearRenderTargetView)), 50},
		{"ID3D11DeviceContext::ClearState", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.ClearState)), 110},
		{"ID3D11DeviceContext::Flush", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.Flush)), 111},
		{"ID3D11DeviceContext::FinishCommandList", slot(unsafe.Offsetof(id3d11DeviceContextVTable{}.FinishCommandList)), 114},

		{"IDCompositionVisual::SetOffsetXAnim", slot(unsafe.Offsetof(idCompositionVisualVTable{}.SetOffsetXAnim)), 3},
		{"IDCompositionVisual::SetContent", slot(unsafe.Offsetof(idCompositionVisualVTable{}.SetContent)), 15},
		{"IDCompositionVisual::SetCompositeMode", slot(unsafe.Offsetof(idCompositionVisualVTable{}.SetCompositeMode)), 19},

		{"IDCompositionTarget::SetRoot", slot(unsafe.Offsetof(idCompositionTargetVTable{}.SetRoot)), 3},

		{"IDCompositionDevice::Commit", slot(unsafe.Offsetof(idCompositionDeviceVTable{}.Commit)), 3},
		{"IDCompositionDevice::CreateTargetForHwnd", slot(unsafe.Offsetof(idCompositionDeviceVTable{}.CreateTargetForHwnd)), 6},
		{"IDCompositionDevice::CreateVisual", slot(unsafe.Offsetof(idCompositionDeviceVTable{}.CreateVisual)), 7},
		{"IDCompositionDevice::CheckDeviceState", slot(unsafe.Offsetof(idCompositionDeviceVTable{}.CheckDeviceState)), 26},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s vtable slot = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestOffscreenScene(t *testing.T) {
	const width, height = 128, 128
	d, err := NewOffscreenDriver(width, height, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})

	atlas := gpu.NewAtlas(16)
	glyph, err := atlas.Insert(gpu.GlyphAtlasKey(1, 2, 3), gpu.FormatR8, 2, 2, bytes.Repeat([]byte{128}, 4))
	if err != nil {
		t.Fatal(err)
	}
	image, err := atlas.Insert(gpu.ImageAtlasKey(1), gpu.FormatRGBA8, 2, 2, bytes.Repeat([]byte{190, 120, 60, 255}, 4))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.UploadAtlas(atlas.DrainUploads()); err != nil {
		t.Fatal(err)
	}

	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: 64, Height: 64}, 2)
	s.SetClearColor(gpu.RGBA8(20, 40, 60, 255))
	box := bounds(6, 6, 20, 18)
	white := gpu.RGBA8(255, 255, 255, 255)
	s.DrawShadow(gpu.Shadow{
		Bounds:       box,
		Offset:       geom.Point{X: 3, Y: 3},
		BlurRadius:   2,
		SpreadRadius: 1,
		CornerRadii:  gpu.UniformRadii(3),
		Color:        gpu.RGBA8(0, 0, 0, 255),
	})
	s.DrawQuad(gpu.Quad{
		Bounds:       box,
		Background:   gpu.RGBA8(30, 210, 90, 255),
		BorderColor:  white,
		BorderWidths: gpu.UniformBorder(2),
		CornerRadii:  gpu.UniformRadii(3),
	})
	s.PushClip(bounds(40, 6, 12, 12), gpu.UniformRadii(4))
	s.DrawQuad(gpu.Quad{Bounds: bounds(32, 0, 30, 30), Background: white})
	s.PopClip()
	s.DrawGlyphs(gpu.GlyphInstance{Bounds: bounds(6, 40, 12, 12), Region: glyph, Color: white})
	s.DrawImage(gpu.ImageQuad{Bounds: bounds(32, 40, 12, 12), Region: image, Tint: white, Opacity: 1})

	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}
	pixels := make([]byte, width*height*4)
	if err := d.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		name string
		x, y int
		rgba [4]byte
	}{
		{"clear", 1, 1, [4]byte{20, 40, 60, 255}},
		{"fill", 30, 30, [4]byte{30, 210, 90, 255}},
		{"border", 14, 30, [4]byte{255, 255, 255, 255}},
		{"outside clip", 76, 20, [4]byte{20, 40, 60, 255}},
		{"clip corner", 80, 12, [4]byte{20, 40, 60, 255}},
		{"inside clip", 90, 20, [4]byte{255, 255, 255, 255}},
		{"glyph", 20, 90, [4]byte{161, 169, 177, 255}},
		{"image", 74, 90, [4]byte{190, 120, 60, 255}},
	} {
		off := (p.y*width + p.x) * 4
		got := [4]byte(pixels[off : off+4])
		if got != p.rgba {
			t.Errorf("%s (%d,%d): got %v, want %v", p.name, p.x, p.y, got, p.rgba)
		}
	}
	tail := (30*width + 58) * 4
	if red := pixels[tail]; red < 4 || red > 6 {
		t.Errorf("shadow tail red = %d, want 5 ± 1", red)
	}
}

func TestOffscreenResizeAndReadbackPitch(t *testing.T) {
	d, err := NewOffscreenDriver(32, 32, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})

	// Resize to an odd width so staging RowPitch exceeds width*4.
	const width, height = 53, 37
	if err := d.Resize(width, height, 1); err != nil {
		t.Fatal(err)
	}
	s := gpu.NewScene()
	s.SetViewport(geom.Size{Width: width, Height: height}, 1)
	s.SetClearColor(gpu.RGBA8(10, 20, 30, 255))
	s.DrawQuad(gpu.Quad{
		Bounds:     bounds(10, 8, 20, 14),
		Background: gpu.RGBA8(200, 100, 50, 255),
	})
	if err := d.Render(s); err != nil {
		t.Fatal(err)
	}

	if err := d.ReadRGBA(make([]byte, width*height*4-1)); !errors.Is(err, errShortReadback) {
		t.Fatalf("short ReadRGBA err = %v, want %v", err, errShortReadback)
	}

	pixels := make([]byte, width*height*4)
	if err := d.ReadRGBA(pixels); err != nil {
		t.Fatal(err)
	}
	checkPixel := func(name string, x, y int, want [4]byte) {
		t.Helper()
		off := (y*width + x) * 4
		if got := [4]byte(pixels[off : off+4]); got != want {
			t.Errorf("%s (%d,%d): got %v, want %v", name, x, y, got, want)
		}
	}
	checkPixel("top-left clear", 0, 0, [4]byte{10, 20, 30, 255})
	checkPixel("bottom-right clear", width-1, height-1, [4]byte{10, 20, 30, 255})
	checkPixel("quad center", 20, 15, [4]byte{200, 100, 50, 255})

	// Close must be idempotent and subsequent operations must return errClosed.
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Render(s); !errors.Is(err, errClosed) {
		t.Errorf("Render after Close = %v, want %v", err, errClosed)
	}
}

func TestUploadAtlasValidation(t *testing.T) {
	d, err := NewOffscreenDriver(32, 32, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	bad := []gpu.AtlasUpload{{
		Page:       0,
		Format:     gpu.FormatRGBA8,
		PageWidth:  4,
		PageHeight: 4,
		X:          3,
		Y:          0,
		Width:      2,
		Height:     1,
		Pixels:     make([]byte, 8),
	}}
	if err := d.UploadAtlas(bad); !errors.Is(err, errInvalidAtlasUpload) {
		t.Fatalf("out-of-bounds UploadAtlas = %v, want %v", err, errInvalidAtlasUpload)
	}
}

func BenchmarkOffscreenRender(b *testing.B) {
	driver, err := NewOffscreenDriver(200, 160, 2)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := driver.Close(); err != nil {
			b.Error(err)
		}
	})

	uploads := []gpu.AtlasUpload{
		{Page: 2, Format: gpu.FormatR8, PageWidth: 1, PageHeight: 1, Width: 1, Height: 1, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatR8, PageWidth: 1, PageHeight: 1, Width: 1, Height: 1, Pixels: []byte{255}},
		{Page: 3, Format: gpu.FormatRGBA8, PageWidth: 1, PageHeight: 1, Width: 1, Height: 1, Pixels: []byte{255, 255, 255, 255}},
	}
	if err := driver.UploadAtlas(uploads); err != nil {
		b.Fatal(err)
	}
	scene := mixedScene()
	if err := driver.Render(scene); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Render(scene); err != nil {
			b.Fatal(err)
		}
	}
}
